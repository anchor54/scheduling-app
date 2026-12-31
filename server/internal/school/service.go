// Package school holds every scheduling rule. HTTP handlers only call this package,
// and every write runs in one transaction, one writer per school at a time.
package school

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/anchor54/scheduling-app/server/internal/auth"
	"github.com/anchor54/scheduling-app/server/internal/db"
)

const (
	Student = "student"
	Teacher = "teacher"
	Admin   = "admin"
)

// horizonDays is how far ahead weekly classes are placed in the calendar.
// Students and teachers can pick times up to pickDays ahead, inside that horizon.
const (
	horizonDays = 63
	pickDays    = 35
)

// Err is a problem the person can act on. Code is stable; Message is shown as is.
type Err struct {
	Status  int
	Code    string
	Message string
}

func (e *Err) Error() string { return e.Message }

func bad(msg string) error      { return &Err{400, "invalid", msg} }
func conflict(msg string) error { return &Err{409, "conflict", msg} }

var (
	ErrNotFound     = &Err{404, "not_found", "We couldn't find that."}
	ErrUnauthorized = &Err{401, "unauthorized", "Please sign in again."}
	ErrForbidden    = &Err{403, "forbidden", "Your account can't do that."}
	ErrTaken        = &Err{409, "time_taken", "Someone just took that time. Please pick another."}
)

type Service struct {
	DB     *db.DB
	Tokens auth.Tokens
	Hasher auth.Hasher
	Now    func() time.Time
}

type School struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Timezone    string `json:"timezone"`
	Currency    string `json:"currency"`
	MonthlyFee  int64  `json:"monthlyFee"`
	ExtraFee    int64  `json:"extraFee"`
	ClassMin    int    `json:"classMin"`
	StudentCode string `json:"studentCode,omitempty"`
	TeacherCode string `json:"teacherCode,omitempty"`
}

type User struct {
	ID         int64  `json:"id"`
	SchoolID   int64  `json:"-"`
	Role       string `json:"role"`
	Name       string `json:"name"`
	Email      string `json:"email"`
	Phone      string `json:"phone"`
	Instrument string `json:"instrument"`
	Room       string `json:"room"`
	Capacity   int    `json:"capacity"`

	hash                      string
	repeatWeeks               int
	repeatAnchor, repeatUntil string
}

const userCols = "id, school_id, role, name, email, phone, instrument, password_hash, room, capacity, repeat_weeks, repeat_anchor, repeat_until"

func scanUser(s db.Scan) (u User, err error) {
	err = s(&u.ID, &u.SchoolID, &u.Role, &u.Name, &u.Email, &u.Phone, &u.Instrument, &u.hash, &u.Room, &u.Capacity,
		&u.repeatWeeks, &u.repeatAnchor, &u.repeatUntil)
	return
}

func scanSchool(s db.Scan) (c School, err error) {
	err = s(&c.ID, &c.Name, &c.Timezone, &c.Currency, &c.MonthlyFee, &c.ExtraFee, &c.ClassMin, &c.StudentCode, &c.TeacherCode)
	return
}

const schoolCols = "id, name, timezone, currency, monthly_fee, extra_fee, class_min, student_code, teacher_code"

// env is one transaction in one school: its clock, time zone and queries.
type env struct {
	q      *db.Q
	school School
	loc    *time.Location
	now    time.Time
}

func (s *Service) in(ctx context.Context, schoolID int64, write bool, fn func(e *env) error) error {
	key := int64(0)
	if write {
		key = schoolID
	}
	return s.DB.Tx(ctx, key, func(q *db.Q) error {
		c, err := db.One(q, scanSchool, "SELECT "+schoolCols+" FROM schools WHERE id = ?", schoolID)
		if err != nil {
			return notFound(err)
		}
		loc, err := time.LoadLocation(c.Timezone)
		if err != nil {
			return err
		}
		return fn(&env{q: q, school: c, loc: loc, now: s.Now().In(loc)})
	})
}

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func (e *env) user(id int64, role string) (User, error) {
	u, err := db.One(e.q, scanUser, "SELECT "+userCols+" FROM users WHERE id = ? AND school_id = ? AND role = ? AND deleted_at = 0", id, e.school.ID, role)
	return u, notFound(err)
}

func (e *env) users(role string) ([]User, error) {
	return db.All(e.q, scanUser, "SELECT "+userCols+" FROM users WHERE school_id = ? AND role = ? AND deleted_at = 0 ORDER BY name, id", e.school.ID, role)
}

func (e *env) notify(userID int64, title, body string) error {
	return e.q.Exec("INSERT INTO notices (user_id, title, body, created_at) VALUES (?, ?, ?, ?)", userID, title, body, e.now.Unix())
}

// teaches reports whether a teacher's comma-separated instruments include one.
func (u User) teaches(instrument string) bool {
	for _, x := range strings.Split(u.Instrument, ",") {
		if strings.EqualFold(strings.TrimSpace(x), strings.TrimSpace(instrument)) {
			return true
		}
	}
	return false
}

// ---- days and times ----

const dayFmt = "2006-01-02"

func (e *env) today() string { return e.now.Format(dayFmt) }

func (e *env) parseDay(v string) (time.Time, error) {
	t, err := time.ParseInLocation(dayFmt, v, e.loc)
	if err != nil {
		return t, bad("Dates must look like 2027-01-19.")
	}
	return t, nil
}

func (e *env) at(day time.Time, min int) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), 0, min, 0, 0, e.loc)
}

func (e *env) when(day string, min int) (time.Time, error) {
	d, err := e.parseDay(day)
	if err != nil {
		return d, err
	}
	if min < 0 || min >= 24*60 {
		return d, bad("That isn't a time of day.")
	}
	return e.at(d, min), nil
}

func (e *env) unix(t int64) time.Time { return time.Unix(t, 0).In(e.loc) }

func minutes(t time.Time) int { return t.Hour()*60 + t.Minute() }

func (e *env) month(v string) (time.Time, time.Time, error) {
	if v == "" {
		v = e.now.Format("2006-01")
	}
	from, err := time.ParseInLocation("2006-01", v, e.loc)
	if err != nil {
		return from, from, bad("Months must look like 2027-01.")
	}
	return from, from.AddDate(0, 1, 0), nil
}

// monthAfter is the same day next month, or that month's last day if it is shorter.
func monthAfter(t time.Time) time.Time {
	first := time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, t.Location())
	last := first.AddDate(0, 1, -1).Day()
	return time.Date(first.Year(), first.Month(), min(t.Day(), last), 23, 59, 59, 0, t.Location())
}

func monday(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day()-(int(t.Weekday())+6)%7, 0, 0, 0, 0, t.Location())
}

func daysBetween(a, b time.Time) int {
	x := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, time.UTC)
	y := time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, time.UTC)
	return int(y.Sub(x).Hours() / 24)
}

func clock(min int) string {
	return time.Date(2000, 1, 1, 0, min, 0, 0, time.UTC).Format("3:04 pm")
}

func (e *env) say(t time.Time) string { return t.Format("Mon 2 Jan, 3:04 pm") }

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
