package school

import (
	"context"
	"strings"
)

type TeacherColumn struct {
	Teacher Person      `json:"teacher"`
	Classes []ClassView `json:"classes"`
}

type SchoolDay struct {
	Day      string          `json:"day"`
	Teachers []TeacherColumn `json:"teachers"`
}

// SchoolDay shows teachers who work or have a class that day.
func (s *Service) SchoolDay(ctx context.Context, a User, day string) (d SchoolDay, err error) {
	err = s.in(ctx, a.SchoolID, false, func(e *env) error {
		if day == "" {
			day = e.today()
		}
		at, err := e.parseDay(day)
		if err != nil {
			return err
		}
		d = SchoolDay{Day: day, Teachers: []TeacherColumn{}}
		ts, err := e.users(Teacher)
		if err != nil {
			return err
		}
		for _, t := range ts {
			cs, err := e.dayOf(t, at)
			if err != nil {
				return err
			}
			p, err := e.plan(t)
			if err != nil {
				return err
			}
			if len(cs) > 0 || (p.weekOn(at) && len(p.starts(int(at.Weekday()), e.school.ClassMin)) > 0) {
				d.Teachers = append(d.Teachers, TeacherColumn{Person{t.ID, t.Name}, cs})
			}
		}
		return nil
	})
	return
}

type AddClass struct {
	StudentID int64  `json:"studentId"`
	TeacherID int64  `json:"teacherId"`
	Day       string `json:"day"`
	Start     int    `json:"start"`
	Kind      string `json:"kind"` // makeup, extra or demo
}

// AddClass books a single class for a student, inside or outside the teacher's hours.
func (s *Service) AddClass(ctx context.Context, a User, in AddClass) (v ClassView, err error) {
	err = s.in(ctx, a.SchoolID, true, func(e *env) error {
		if in.Kind != "makeup" && in.Kind != "extra" && in.Kind != "demo" {
			return bad("Choose a make-up, extra or demo class.")
		}
		st, err := e.user(in.StudentID, Student)
		if err != nil {
			return err
		}
		p, at, err := e.pick(st, Slot{in.TeacherID, in.Day, in.Start})
		if err != nil {
			return err
		}
		id, err := e.addSingle(st, p, at, in.Kind, true)
		if err != nil {
			return err
		}
		if err := e.notify(st.ID, "A class was booked for you", e.say(at)+" with "+p.teacher.Name+"."); err != nil {
			return err
		}
		if err := e.notify(p.teacher.ID, "New class with "+st.Name, e.say(at)+"."); err != nil {
			return err
		}
		v, err = e.own(id, st.ID)
		return err
	})
	return
}

type StudentRow struct {
	ID         int64       `json:"id"`
	Name       string      `json:"name"`
	Instrument string      `json:"instrument"`
	Weekly     *WeeklyView `json:"weekly"`
	Next       string      `json:"next"` // day of the next class, for students with no weekly time
	Count      MonthCount  `json:"count"`
	Credits    int         `json:"credits"`
	Payment    string      `json:"payment"` // paid, unpaid, overdue or none
	DueDay     string      `json:"dueDay"`
}

func (e *env) row(u User) (StudentRow, error) {
	r := StudentRow{ID: u.ID, Name: u.Name, Instrument: u.Instrument, Payment: "none"}
	from, to, _ := e.month("")
	var err error
	if r.Weekly, err = e.weeklyOf(u.ID); err != nil {
		return r, err
	}
	if r.Count, err = e.count(u.ID, from, to); err != nil {
		return r, err
	}
	cs, err := e.credits(u.ID)
	if err != nil {
		return r, err
	}
	r.Credits = len(cs)
	bs, err := e.bookings("b.student_id = ? AND b.status = 'booked' AND c.starts_at > ?", u.ID, e.now.Unix())
	if err != nil {
		return r, err
	}
	if len(bs) > 0 {
		r.Next = e.unix(bs[0].class.startsAt).Format(dayFmt)
	}
	is, err := e.invoices(u.ID)
	for _, i := range is {
		switch {
		case i.PaidDay != "":
			if r.Payment == "none" {
				r.Payment = "paid"
			}
		case r.DueDay == "" || i.DueDay < r.DueDay:
			r.DueDay, r.Payment = i.DueDay, "unpaid"
			if i.DueDay < e.today() {
				r.Payment = "overdue"
			}
		}
	}
	return r, err
}

func (s *Service) Students(ctx context.Context, a User) (out []StudentRow, err error) {
	out = []StudentRow{}
	err = s.in(ctx, a.SchoolID, false, func(e *env) error {
		us, err := e.users(Student)
		if err != nil {
			return err
		}
		for _, u := range us {
			r, err := e.row(u)
			if err != nil {
				return err
			}
			out = append(out, r)
		}
		return nil
	})
	return
}

type StudentDetail struct {
	StudentRow
	Email      string       `json:"email"`
	Phone      string       `json:"phone"`
	CreditList []CreditView `json:"creditList"`
	ExtraFee   int64        `json:"extraFee"`
	Extras     int          `json:"extras"`   // extra classes still to come
	Upcoming   []ClassView  `json:"upcoming"` // this month and next
	Past       []ClassView  `json:"past"`
	Invoices   []Invoice    `json:"invoices"`
}

func (s *Service) Student(ctx context.Context, a User, id int64) (d StudentDetail, err error) {
	err = s.in(ctx, a.SchoolID, false, func(e *env) error {
		u, err := e.user(id, Student)
		if err != nil {
			return err
		}
		d.Email, d.Phone, d.ExtraFee = u.Email, u.Phone, e.school.ExtraFee
		if d.StudentRow, err = e.row(u); err != nil {
			return err
		}
		if d.CreditList, err = e.creditViews(id); err != nil {
			return err
		}
		next, err := e.bookings("b.student_id = ? AND b.status = 'booked' AND c.starts_at > ? AND c.starts_at < ?", id, e.now.Unix(), e.now.AddDate(0, 0, pickDays).Unix())
		if err != nil {
			return err
		}
		for _, b := range next {
			if b.kind == "extra" {
				d.Extras++
			}
		}
		if d.Upcoming, err = e.views(next); err != nil {
			return err
		}
		past, err := e.bookings("b.student_id = ? AND b.status <> 'moved' AND b.status <> 'cancelled' AND c.starts_at <= ? AND c.starts_at > ?", id, e.now.Unix(), e.now.AddDate(0, -3, 0).Unix())
		if err != nil {
			return err
		}
		if d.Past, err = e.views(past); err != nil {
			return err
		}
		for i, j := 0, len(d.Past)-1; i < j; i, j = i+1, j-1 { // newest first
			d.Past[i], d.Past[j] = d.Past[j], d.Past[i]
		}
		d.Invoices, err = e.invoices(id)
		return err
	})
	return
}

func (s *Service) SetPaid(ctx context.Context, a User, invoiceID int64, paid bool) error {
	return s.in(ctx, a.SchoolID, true, func(e *env) error {
		n, err := e.q.Int("SELECT COUNT(*) FROM invoices i JOIN users u ON u.id = i.student_id WHERE i.id = ? AND u.school_id = ?", invoiceID, e.school.ID)
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		at := int64(0)
		if paid {
			at = e.now.Unix()
		}
		return e.q.Exec("UPDATE invoices SET paid_at = ? WHERE id = ?", at, invoiceID)
	})
}

type TeacherRow struct {
	User
	Students int `json:"students"`
}

func (s *Service) TeacherList(ctx context.Context, a User) (out []TeacherRow, err error) {
	out = []TeacherRow{}
	err = s.in(ctx, a.SchoolID, false, func(e *env) error {
		ts, err := e.users(Teacher)
		if err != nil {
			return err
		}
		for _, t := range ts {
			n, err := e.q.Int("SELECT COUNT(*) FROM weekly WHERE teacher_id = ? AND until_day = ''", t.ID)
			if err != nil {
				return err
			}
			out = append(out, TeacherRow{t, n})
		}
		return nil
	})
	return
}

type TeacherDetail struct {
	TeacherRow
	Availability Availability `json:"availability"`
	Hours        Hours        `json:"hours"`
	Taken        []ClassView  `json:"taken"` // newest first
}

func (s *Service) Teacher(ctx context.Context, a User, id int64, month string) (d TeacherDetail, err error) {
	err = s.in(ctx, a.SchoolID, false, func(e *env) error {
		t, err := e.user(id, Teacher)
		if err != nil {
			return err
		}
		d.User = t
		if d.Students, err = e.q.Int("SELECT COUNT(*) FROM weekly WHERE teacher_id = ? AND until_day = ''", id); err != nil {
			return err
		}
		p, err := e.plan(t)
		if err != nil {
			return err
		}
		d.Availability = Availability{p.hours, t.repeatWeeks, t.repeatUntil, p.off}
		if d.Hours, err = e.hoursOf(id, month); err != nil {
			return err
		}
		from, to, err := e.month(month)
		if err != nil {
			return err
		}
		cs, err := e.busy(id, from, to)
		if err != nil {
			return err
		}
		d.Taken = []ClassView{}
		for i := len(cs) - 1; i >= 0; i-- {
			if cs[i].endsAt <= e.now.Unix() && cs[i].taken > 0 {
				v, err := e.view(cs[i].class, t)
				if err != nil {
					return err
				}
				d.Taken = append(d.Taken, v)
			}
		}
		return nil
	})
	return
}

// Edit is what an admin can change about a person, and what people change about themselves.
type Edit struct {
	Name       *string `json:"name"`
	Email      *string `json:"email"`
	Phone      *string `json:"phone"`
	Instrument *string `json:"instrument"`
	Room       *string `json:"room"`     // admin only
	Capacity   *int    `json:"capacity"` // admin only
}

func (e *env) edit(u User, in Edit, byAdmin bool) error {
	if in.Name != nil {
		if u.Name = strings.TrimSpace(*in.Name); u.Name == "" {
			return bad("Please enter a name.")
		}
	}
	if in.Email != nil {
		var err error
		if u.Email, err = cleanEmail(*in.Email); err != nil {
			return err
		}
		if err := e.freeEmail(u.Email, u.ID); err != nil {
			return err
		}
	}
	if in.Phone != nil {
		u.Phone = strings.TrimSpace(*in.Phone)
	}
	if in.Instrument != nil {
		if u.Instrument = strings.TrimSpace(*in.Instrument); u.Instrument == "" && u.Role != Admin {
			return bad("Please enter an instrument.")
		}
	}
	if byAdmin && in.Room != nil {
		u.Room = strings.TrimSpace(*in.Room)
	}
	if byAdmin && in.Capacity != nil {
		if u.Capacity = *in.Capacity; u.Capacity < 1 || u.Capacity > 50 {
			return bad("A class can have 1 to 50 students.")
		}
	}
	return e.q.Exec("UPDATE users SET name = ?, email = ?, phone = ?, instrument = ?, room = ?, capacity = ? WHERE id = ?",
		u.Name, u.Email, u.Phone, u.Instrument, u.Room, u.Capacity, u.ID)
}

func (s *Service) EditUser(ctx context.Context, a User, id int64, role string, in Edit) error {
	return s.in(ctx, a.SchoolID, true, func(e *env) error {
		u, err := e.user(id, role)
		if err != nil {
			return err
		}
		return e.edit(u, in, true)
	})
}

// SchoolInfo includes the join codes, for admins.
func (s *Service) SchoolInfo(ctx context.Context, a User) (c School, err error) {
	err = s.in(ctx, a.SchoolID, false, func(e *env) error { c = e.school; return nil })
	return
}
