package school

import (
	"sort"
	"time"

	"github.com/anchor54/scheduling-app/server/internal/db"
)

// Range is one stretch of teaching time on a weekday.
type Range struct {
	Weekday int `json:"weekday"`
	Start   int `json:"start"`
	End     int `json:"end"`
}

// plan is everything that decides when a teacher can teach.
type plan struct {
	teacher User
	hours   []Range
	off     []TimeOff
}

type TimeOff struct {
	ID    int64  `json:"id"`
	Day   string `json:"day"`
	Start int    `json:"start"` // 0 and 0 = all day
	End   int    `json:"end"`
}

func scanOff(s db.Scan) (o TimeOff, err error) { err = s(&o.ID, &o.Day, &o.Start, &o.End); return }
func scanRange(s db.Scan) (r Range, err error) { err = s(&r.Weekday, &r.Start, &r.End); return }

func (e *env) plan(t User) (plan, error) {
	h, err := db.All(e.q, scanRange, "SELECT weekday, start_min, end_min FROM hours WHERE teacher_id = ? ORDER BY weekday, start_min", t.ID)
	if err != nil {
		return plan{}, err
	}
	off, err := db.All(e.q, scanOff, "SELECT id, day, start_min, end_min FROM time_off WHERE teacher_id = ? AND day >= ? ORDER BY day, start_min", t.ID, e.today())
	return plan{t, h, off}, err
}

// weekOn reports whether the weekly hours apply on this day (every second week, end date).
func (p plan) weekOn(day time.Time) bool {
	if p.teacher.repeatUntil != "" && day.Format(dayFmt) > p.teacher.repeatUntil {
		return false
	}
	if p.teacher.repeatWeeks == 2 && p.teacher.repeatAnchor != "" {
		a, err := time.ParseInLocation(dayFmt, p.teacher.repeatAnchor, day.Location())
		if err == nil && (daysBetween(monday(a), monday(day))/7)%2 != 0 {
			return false
		}
	}
	return true
}

func (p plan) inHours(weekday, start, length int) bool {
	for _, r := range p.hours {
		if r.Weekday == weekday && start >= r.Start && start+length <= r.End {
			return true
		}
	}
	return false
}

func (p plan) isOff(day string, start, length int) bool {
	for _, o := range p.off {
		if o.Day == day && (o.End == 0 || (start < o.End && o.Start < start+length)) {
			return true
		}
	}
	return false
}

func (p plan) covers(t time.Time, length int) bool {
	return p.weekOn(t) && p.inHours(int(t.Weekday()), minutes(t), length) && !p.isOff(t.Format(dayFmt), minutes(t), length)
}

// starts lists the class times a weekday offers.
func (p plan) starts(weekday, length int) []int {
	out := []int{}
	for _, r := range p.hours {
		if r.Weekday == weekday {
			for m := r.Start; m+length <= r.End; m += length {
				out = append(out, m)
			}
		}
	}
	return out
}

// ---- classes and bookings ----

type class struct {
	id, teacherID    int64
	startsAt, endsAt int64
	room             string
	cancelled        bool
}

const classCols = "c.id, c.teacher_id, c.starts_at, c.ends_at, c.room, c.cancelled"

func scanClass(s db.Scan) (c class, err error) {
	var x int
	err = s(&c.id, &c.teacherID, &c.startsAt, &c.endsAt, &c.room, &x)
	c.cancelled = x == 1
	return
}

type booking struct {
	id, studentID int64
	name          string
	kind, status  string
	weeklyID      int64
	class         class
}

const bookingSQL = "SELECT b.id, b.student_id, u.name, b.kind, b.status, b.weekly_id, " + classCols +
	" FROM bookings b JOIN classes c ON c.id = b.class_id JOIN users u ON u.id = b.student_id"

func scanBooking(s db.Scan) (b booking, err error) {
	var x int
	c := &b.class
	err = s(&b.id, &b.studentID, &b.name, &b.kind, &b.status, &b.weeklyID, &c.id, &c.teacherID, &c.startsAt, &c.endsAt, &c.room, &x)
	c.cancelled = x == 1
	return
}

func (b booking) live() bool {
	return b.status == "booked" || b.status == "attended" || b.status == "missed"
}

func (e *env) bookings(where string, args ...any) ([]booking, error) {
	return db.All(e.q, scanBooking, bookingSQL+" WHERE "+where+" ORDER BY c.starts_at, b.id", args...)
}

func (e *env) booking(id, studentID int64) (booking, error) {
	b, err := db.One(e.q, scanBooking, bookingSQL+" WHERE b.id = ? AND b.student_id = ?", id, studentID)
	return b, notFound(err)
}

func (e *env) classes(where string, args ...any) ([]class, error) {
	return db.All(e.q, scanClass, "SELECT "+classCols+" FROM classes c WHERE "+where+" ORDER BY c.starts_at", args...)
}

const seats = "(SELECT COUNT(*) FROM bookings b WHERE b.class_id = c.id AND b.status IN ('booked', 'attended', 'missed'))"

type busy struct {
	class
	taken int
}

func (e *env) busy(teacherID int64, from, to time.Time) ([]busy, error) {
	return db.All(e.q, func(s db.Scan) (b busy, err error) {
		var x int
		err = s(&b.id, &b.teacherID, &b.startsAt, &b.endsAt, &b.room, &x, &b.taken)
		return
	}, "SELECT "+classCols+", "+seats+" FROM classes c WHERE c.teacher_id = ? AND c.cancelled = 0 AND c.starts_at < ? AND c.ends_at > ? ORDER BY c.starts_at",
		teacherID, to.Unix(), from.Unix())
}

// openOn lists the start times on a day with at least `need` free places.
// emptyOnly keeps only times with no class at all (for moving a whole class).
func (e *env) openOn(p plan, day time.Time, need int, emptyOnly bool) ([]int, error) {
	out := []int{}
	length := e.school.ClassMin
	classes, err := e.busy(p.teacher.ID, e.at(day, 0), e.at(day, 24*60))
	if err != nil {
		return nil, err
	}
	for _, m := range p.starts(int(day.Weekday()), length) {
		t := e.at(day, m)
		if !t.After(e.now) || !p.covers(t, length) {
			continue
		}
		free := p.teacher.Capacity
		for _, c := range classes {
			if c.startsAt == t.Unix() && !emptyOnly {
				free = p.teacher.Capacity - c.taken
			} else if c.startsAt < t.Unix()+int64(length*60) && c.endsAt > t.Unix() {
				free = 0
			}
		}
		if free >= need {
			out = append(out, m)
		}
	}
	return out, nil
}

// place finds or creates the teacher's class at a time and checks it has a free place.
func (e *env) place(p plan, t time.Time, need int, anyTime bool) (int64, error) {
	if !t.After(e.now) {
		return 0, bad("That time has already passed.")
	}
	if t.After(e.now.AddDate(0, 0, horizonDays+1)) {
		return 0, bad("That date is too far ahead.")
	}
	length := e.school.ClassMin
	end := t.Add(time.Duration(length) * time.Minute)
	if !anyTime && !p.covers(t, length) {
		return 0, ErrTaken
	}
	around, err := e.busy(p.teacher.ID, t, end)
	if err != nil {
		return 0, err
	}
	for _, c := range around {
		if c.startsAt != t.Unix() || p.teacher.Capacity-c.taken < need {
			return 0, ErrTaken
		}
		return c.id, nil
	}
	return e.newClass(p.teacher.ID, t, 0)
}

func (e *env) newClass(teacherID int64, t time.Time, cancelled int) (int64, error) {
	return e.q.Insert("INSERT INTO classes (school_id, teacher_id, starts_at, ends_at, cancelled) VALUES (?, ?, ?, ?, ?)",
		e.school.ID, teacherID, t.Unix(), t.Add(time.Duration(e.school.ClassMin)*time.Minute).Unix(), cancelled)
}

// book gives a student a place in a class.
func (e *env) book(classID, studentID int64, kind string, t time.Time) (int64, error) {
	n, err := e.q.Int("SELECT COUNT(*) FROM bookings b JOIN classes c ON c.id = b.class_id WHERE b.student_id = ? AND b.status IN ('booked', 'attended', 'missed') AND c.starts_at < ? AND c.ends_at > ?",
		studentID, t.Add(time.Duration(e.school.ClassMin)*time.Minute).Unix(), t.Unix())
	if err != nil {
		return 0, err
	}
	if n > 0 {
		return 0, conflict("There is already a class booked at that time.")
	}
	return e.q.Insert("INSERT INTO bookings (class_id, student_id, kind, status, created_at) VALUES (?, ?, ?, 'booked', ?)", classID, studentID, kind, e.now.Unix())
}

func (e *env) setStatus(bookingID int64, status string) error {
	return e.q.Exec("UPDATE bookings SET status = ? WHERE id = ?", status, bookingID)
}

// tidy frees the teacher's time once nobody is left in a class.
func (e *env) tidy(classID int64) error {
	n, err := e.q.Int("SELECT COUNT(*) FROM bookings WHERE class_id = ? AND status IN ('booked', 'attended', 'missed')", classID)
	if err != nil || n > 0 {
		return err
	}
	return e.q.Exec("UPDATE classes SET cancelled = 1 WHERE id = ?", classID)
}

// moveBooking swaps a booking for one at another time, keeping its kind and any credit it used.
func (e *env) moveBooking(b booking, p plan, t time.Time, anyTime bool) (int64, error) {
	if b.class.teacherID == p.teacher.ID && b.class.startsAt == t.Unix() {
		return 0, bad("The class is already at that time.")
	}
	if err := e.setStatus(b.id, "moved"); err != nil {
		return 0, err
	}
	if err := e.tidy(b.class.id); err != nil {
		return 0, err
	}
	classID, err := e.place(p, t, 1, anyTime)
	if err != nil {
		return 0, err
	}
	id, err := e.book(classID, b.studentID, b.kind, t)
	if err != nil {
		return 0, err
	}
	return id, e.q.Exec("UPDATE credits SET used_by = ? WHERE used_by = ?", id, b.id)
}

// ---- weekly times ----

type weekly struct {
	id, studentID, teacherID int64
	weekday, start           int
	from, until              string
}

const weeklyCols = "id, student_id, teacher_id, weekday, start_min, from_day, until_day"

func scanWeekly(s db.Scan) (w weekly, err error) {
	err = s(&w.id, &w.studentID, &w.teacherID, &w.weekday, &w.start, &w.from, &w.until)
	return
}

func (e *env) weeklies(where string, args ...any) ([]weekly, error) {
	return db.All(e.q, scanWeekly, "SELECT "+weeklyCols+" FROM weekly WHERE until_day = '' AND "+where+" ORDER BY weekday, start_min, id", args...)
}

// fill puts a student's weekly classes in the calendar up to the horizon. It never
// repeats a week it has already handled, so moved and cancelled classes stay that way.
// If the teacher is already off that day, the student gets a credit instead.
func (e *env) fill(w weekly, p plan) error {
	from, err := e.parseDay(w.from)
	if err != nil {
		return err
	}
	if today := e.at(e.now, 0); from.Before(today) {
		from = today
	}
	seen, err := db.All(e.q, func(s db.Scan) (v string, err error) { err = s(&v); return },
		"SELECT weekly_day FROM bookings WHERE weekly_id = ?", w.id)
	if err != nil {
		return err
	}
	done := map[string]bool{}
	for _, x := range seen {
		done[x] = true
	}
	day := e.at(from, 0)
	for int(day.Weekday()) != w.weekday {
		day = day.AddDate(0, 0, 1)
	}
	for last := e.now.AddDate(0, 0, horizonDays); day.Before(last); day = day.AddDate(0, 0, 7) {
		key, t := day.Format(dayFmt), e.at(day, w.start)
		if done[key] || !t.After(e.now) || !p.weekOn(day) {
			continue
		}
		add := func(classID int64, status string) (int64, error) {
			return e.q.Insert("INSERT INTO bookings (class_id, student_id, kind, status, weekly_id, weekly_day, created_at) VALUES (?, ?, 'weekly', ?, ?, ?, ?)",
				classID, w.studentID, status, w.id, key, e.now.Unix())
		}
		if p.isOff(key, w.start, e.school.ClassMin) {
			classID, err := e.newClass(w.teacherID, t, 1)
			if err != nil {
				return err
			}
			id, err := add(classID, "cancelled")
			if err != nil {
				return err
			}
			if err := e.credit(w.studentID, id, "teacher_cancelled", t); err != nil {
				return err
			}
			continue
		}
		classID, err := e.place(p, t, 1, false)
		if err == ErrTaken {
			continue
		}
		if err != nil {
			return err
		}
		if _, err := add(classID, "booked"); err != nil {
			return err
		}
	}
	return nil
}

// weeklyTimes lists the weekly times with at least `need` places free every week.
func (e *env) weeklyTimes(p plan, need int) ([]WeekTime, error) {
	ws, err := e.weeklies("teacher_id = ?", p.teacher.ID)
	if err != nil {
		return nil, err
	}
	classes, err := e.busy(p.teacher.ID, e.now, e.now.AddDate(0, 0, horizonDays))
	if err != nil {
		return nil, err
	}
	taken := map[WeekTime]int{}
	for _, w := range ws {
		taken[WeekTime{w.weekday, w.start}]++
	}
	length := e.school.ClassMin
	out := []WeekTime{}
	for wd := 0; wd < 7; wd++ {
		for _, m := range p.starts(wd, length) {
			k := WeekTime{wd, m}
			ok := p.teacher.Capacity-taken[k] >= need
			for _, c := range classes {
				t := e.unix(c.startsAt)
				if int(t.Weekday()) != wd {
					continue
				}
				if minutes(t) == m {
					ok = ok && p.teacher.Capacity-c.taken >= need
				} else if minutes(t) < m+length && m < minutes(e.unix(c.endsAt)) {
					ok = false
				}
			}
			if ok {
				out = append(out, k)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return mondayFirst(out[i].Weekday) < mondayFirst(out[j].Weekday) })
	return out, nil
}

type WeekTime struct {
	Weekday int `json:"weekday"`
	Start   int `json:"start"`
}

func mondayFirst(wd int) int { return (wd + 6) % 7 }
func (w WeekTime) String() string {
	return time.Weekday(w.Weekday).String() + "s, " + clock(w.Start)
}

// ---- credits ----

type credit struct {
	id, bookingID, classAt, expiresAt int64
	reason                            string
}

func scanCredit(s db.Scan) (c credit, err error) {
	err = s(&c.id, &c.bookingID, &c.classAt, &c.expiresAt, &c.reason)
	return
}

// credit gives a make-up. One caused by the teacher never ends; the others last
// one month from the class they replace.
func (e *env) credit(studentID, bookingID int64, reason string, classAt time.Time) error {
	expires := int64(0)
	if reason != "teacher_cancelled" {
		expires = monthAfter(classAt).Unix()
	}
	return e.q.Exec("INSERT INTO credits (student_id, booking_id, reason, class_at, expires_at, created_at) VALUES (?, ?, ?, ?, ?, ?)",
		studentID, bookingID, reason, classAt.Unix(), expires, e.now.Unix())
}

// credits lists the unused ones, the first to end first and those with no end last.
func (e *env) credits(studentID int64) ([]credit, error) {
	return db.All(e.q, scanCredit, "SELECT id, booking_id, class_at, expires_at, reason FROM credits WHERE student_id = ? AND used_by = 0 AND (expires_at = 0 OR expires_at >= ?) ORDER BY CASE WHEN expires_at = 0 THEN 1 ELSE 0 END, expires_at, class_at",
		studentID, e.now.Unix())
}

// teacherCancels removes one student from a class on the teacher's side.
// It returns true when the student was given a credit (demos aren't paid for, so they get none).
func (e *env) teacherCancels(b booking) (bool, error) {
	if err := e.setStatus(b.id, "cancelled"); err != nil {
		return false, err
	}
	if b.kind == "demo" {
		return false, nil
	}
	return true, e.credit(b.studentID, b.id, "teacher_cancelled", e.unix(b.class.startsAt))
}
