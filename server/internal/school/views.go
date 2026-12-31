package school

import (
	"time"

	"github.com/anchor54/scheduling-app/server/internal/db"
)

type Person struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type Attendee struct {
	BookingID int64  `json:"bookingId"`
	StudentID int64  `json:"studentId"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Status    string `json:"status"`
}

// ClassView gives the day and time in the school's time zone, so apps never convert.
type ClassView struct {
	ID         int64      `json:"id"`
	BookingID  int64      `json:"bookingId,omitempty"` // the student's own place
	Day        string     `json:"day"`
	Start      int        `json:"start"`
	Length     int        `json:"length"`
	Teacher    Person     `json:"teacher"`
	Instrument string     `json:"instrument"`
	Room       string     `json:"room"`
	Kind       string     `json:"kind,omitempty"`
	Status     string     `json:"status"` // booked, attended, missed, cancelled, or unmarked once it has passed
	Started    bool       `json:"started"`
	Attendees  []Attendee `json:"attendees"`
}

func (e *env) teacherMap() (map[int64]User, error) {
	us, err := db.All(e.q, scanUser, "SELECT "+userCols+" FROM users WHERE school_id = ? AND role = 'teacher'", e.school.ID)
	m := map[int64]User{}
	for _, u := range us {
		m[u.ID] = u
	}
	return m, err
}

func (e *env) view(c class, t User) (ClassView, error) {
	at := e.unix(c.startsAt)
	v := ClassView{ID: c.id, Day: at.Format(dayFmt), Start: minutes(at), Length: int(c.endsAt-c.startsAt) / 60,
		Teacher: Person{t.ID, t.Name}, Instrument: t.Instrument, Room: c.room, Status: "booked",
		Started: !at.After(e.now), Attendees: []Attendee{}}
	if v.Room == "" {
		v.Room = t.Room
	}
	if c.cancelled {
		v.Status = "cancelled"
	}
	bs, err := e.bookings("b.class_id = ? AND b.status IN ('booked', 'attended', 'missed')", c.id)
	for _, b := range bs {
		v.Attendees = append(v.Attendees, Attendee{b.id, b.studentID, b.name, b.kind, b.status})
	}
	return v, err
}

func (e *env) viewFor(b booking, teachers map[int64]User) (ClassView, error) {
	v, err := e.view(b.class, teachers[b.class.teacherID])
	v.BookingID, v.Kind, v.Status = b.id, b.kind, b.status
	for i := range v.Attendees { // students see each other's names, nothing more
		if x := &v.Attendees[i]; x.StudentID != b.studentID {
			*x = Attendee{Name: x.Name}
		}
	}
	if b.status == "booked" && b.class.endsAt <= e.now.Unix() {
		v.Status = "unmarked"
	}
	return v, err
}

func (e *env) views(bs []booking) ([]ClassView, error) {
	out := []ClassView{}
	ts, err := e.teacherMap()
	if err != nil {
		return nil, err
	}
	for _, b := range bs {
		v, err := e.viewFor(b, ts)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

type CreditView struct {
	ID       int64  `json:"id"`
	Reason   string `json:"reason"`
	ClassDay string `json:"classDay"`
	UseBy    string `json:"useBy"` // "" = no end date
}

func (e *env) creditViews(studentID int64) ([]CreditView, error) {
	cs, err := e.credits(studentID)
	out := []CreditView{}
	for _, c := range cs {
		v := CreditView{ID: c.id, Reason: c.reason, ClassDay: e.unix(c.classAt).Format(dayFmt)}
		if c.expiresAt != 0 {
			v.UseBy = e.unix(c.expiresAt).Format(dayFmt)
		}
		out = append(out, v)
	}
	return out, err
}

type WeeklyView struct {
	Weekday    int    `json:"weekday"`
	Start      int    `json:"start"`
	From       string `json:"from"`
	Teacher    Person `json:"teacher"`
	Instrument string `json:"instrument"`
}

func (e *env) weeklyOf(studentID int64) (*WeeklyView, error) {
	ws, err := e.weeklies("student_id = ?", studentID)
	if err != nil || len(ws) == 0 {
		return nil, err
	}
	ts, err := e.teacherMap()
	t := ts[ws[0].teacherID]
	return &WeeklyView{ws[0].weekday, ws[0].start, ws[0].from, Person{t.ID, t.Name}, t.Instrument}, err
}

type MonthCount struct {
	Total    int `json:"total"`
	Left     int `json:"left"`
	Attended int `json:"attended"`
	Marked   int `json:"marked"`
}

func (e *env) count(studentID int64, from, to time.Time) (m MonthCount, err error) {
	bs, err := e.bookings("b.student_id = ? AND b.status <> 'moved' AND c.starts_at >= ? AND c.starts_at < ?", studentID, from.Unix(), to.Unix())
	for _, b := range bs {
		if b.kind == "weekly" {
			m.Total++
			if b.status == "booked" && b.class.startsAt > e.now.Unix() {
				m.Left++
			}
		}
		if b.status == "attended" {
			m.Attended++
		}
		if b.status == "attended" || b.status == "missed" {
			m.Marked++
		}
	}
	return m, err
}
