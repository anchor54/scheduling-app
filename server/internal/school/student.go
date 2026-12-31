package school

import (
	"context"
	"sort"
	"time"

	"github.com/anchor54/scheduling-app/server/internal/db"
)

type Notice struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Body  string `json:"body"`
}

type Home struct {
	Next    *ClassView   `json:"next"`
	Credits []CreditView `json:"credits"`
	Notices []Notice     `json:"notices"`
	Weekly  *WeeklyView  `json:"weekly"`
	// CanDemo is true for a new student who hasn't started or tried a class yet.
	CanDemo bool `json:"canDemo"`
}

func (e *env) notices(userID int64) ([]Notice, error) {
	return db.All(e.q, func(s db.Scan) (n Notice, err error) { err = s(&n.ID, &n.Title, &n.Body); return },
		"SELECT id, title, body FROM notices WHERE user_id = ? AND read_at = 0 ORDER BY id DESC LIMIT 5", userID)
}

func (s *Service) Home(ctx context.Context, a User) (h Home, err error) {
	err = s.in(ctx, a.SchoolID, false, func(e *env) error {
		bs, err := e.bookings("b.student_id = ? AND b.status = 'booked' AND c.ends_at > ?", a.ID, e.now.Unix())
		if err != nil {
			return err
		}
		if len(bs) > 0 {
			vs, err := e.views(bs[:1])
			if err != nil {
				return err
			}
			h.Next = &vs[0]
		}
		if h.Credits, err = e.creditViews(a.ID); err != nil {
			return err
		}
		if h.Notices, err = e.notices(a.ID); err != nil {
			return err
		}
		if h.Weekly, err = e.weeklyOf(a.ID); err != nil {
			return err
		}
		h.CanDemo, err = e.canDemo(a.ID)
		return err
	})
	return
}

func (e *env) canDemo(studentID int64) (bool, error) {
	n, err := e.q.Int("SELECT COUNT(*) FROM bookings WHERE student_id = ? AND status IN ('booked', 'attended') ", studentID)
	return n == 0, err
}

func (s *Service) ReadNotice(ctx context.Context, a User, id int64) error {
	return s.in(ctx, a.SchoolID, true, func(e *env) error {
		return e.q.Exec("UPDATE notices SET read_at = ? WHERE id = ? AND user_id = ?", e.now.Unix(), id, a.ID)
	})
}

type Month struct {
	Month    string       `json:"month"`
	Classes  []ClassView  `json:"classes"`
	Count    MonthCount   `json:"count"`
	Credits  []CreditView `json:"credits"`
	ExtraFee int64        `json:"extraFee"`
	Invoices []Invoice    `json:"invoices"`
}

func (s *Service) Month(ctx context.Context, a User, month string) (m Month, err error) {
	err = s.in(ctx, a.SchoolID, false, func(e *env) error {
		from, to, err := e.month(month)
		if err != nil {
			return err
		}
		m.Month, m.ExtraFee = from.Format("2006-01"), e.school.ExtraFee
		bs, err := e.bookings("b.student_id = ? AND b.status <> 'moved' AND c.starts_at >= ? AND c.starts_at < ?", a.ID, from.Unix(), to.Unix())
		if err != nil {
			return err
		}
		if m.Classes, err = e.views(bs); err != nil {
			return err
		}
		if m.Count, err = e.count(a.ID, from, to); err != nil {
			return err
		}
		if m.Credits, err = e.creditViews(a.ID); err != nil {
			return err
		}
		m.Invoices, err = e.invoices(a.ID)
		return err
	})
	return
}

// ClassOf shows a student one of their own classes.
func (s *Service) ClassOf(ctx context.Context, a User, bookingID int64) (v ClassView, err error) {
	err = s.in(ctx, a.SchoolID, false, func(e *env) error {
		b, err := e.booking(bookingID, a.ID)
		if err != nil {
			return err
		}
		vs, err := e.views([]booking{b})
		if err == nil {
			v = vs[0]
		}
		return err
	})
	return
}

type TeacherCard struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Instrument  string     `json:"instrument"`
	Weekdays    []int      `json:"weekdays"`
	WeeklyTimes []WeekTime `json:"weeklyTimes"`
	Current     bool       `json:"current"`
}

func (e *env) card(t User) (TeacherCard, error) {
	c := TeacherCard{ID: t.ID, Name: t.Name, Instrument: t.Instrument, Weekdays: []int{}}
	p, err := e.plan(t)
	if err != nil {
		return c, err
	}
	seen := map[int]bool{}
	for _, r := range p.hours {
		if !seen[r.Weekday] {
			seen[r.Weekday] = true
			c.Weekdays = append(c.Weekdays, r.Weekday)
		}
	}
	sort.Slice(c.Weekdays, func(i, j int) bool { return mondayFirst(c.Weekdays[i]) < mondayFirst(c.Weekdays[j]) })
	c.WeeklyTimes, err = e.weeklyTimes(p, 1)
	return c, err
}

func (s *Service) Teachers(ctx context.Context, a User) (out []TeacherCard, err error) {
	out = []TeacherCard{}
	err = s.in(ctx, a.SchoolID, false, func(e *env) error {
		ts, err := e.users(Teacher)
		if err != nil {
			return err
		}
		mine, err := e.weeklyOf(a.ID)
		if err != nil {
			return err
		}
		for _, t := range ts {
			c, err := e.card(t)
			if err != nil {
				return err
			}
			c.Current = mine != nil && mine.Teacher.ID == t.ID
			out = append(out, c)
		}
		return nil
	})
	return
}

// SetWeekly books or changes the student's weekly class. The old time ends today.
// If a teacher ended the old one and gave credits for this month, the new one starts
// next month, so no class is counted twice.
func (s *Service) SetWeekly(ctx context.Context, a User, teacherID int64, wt WeekTime) (v *WeeklyView, err error) {
	err = s.in(ctx, a.SchoolID, true, func(e *env) error {
		t, err := e.user(teacherID, Teacher)
		if err != nil {
			return err
		}
		from := e.at(e.now, 0).AddDate(0, 0, 1)
		_, next, _ := e.month("")
		n, err := e.q.Int("SELECT COUNT(*) FROM credits c JOIN bookings b ON b.id = c.booking_id JOIN weekly w ON w.id = b.weekly_id WHERE c.student_id = ? AND w.ended_by_teacher = 1 AND c.class_at >= ? AND c.class_at < ?",
			a.ID, e.now.Unix(), next.Unix())
		if err != nil {
			return err
		}
		if n > 0 {
			from = next
		}
		old, err := e.weeklies("student_id = ?", a.ID)
		if err != nil {
			return err
		}
		for _, w := range old {
			if w.teacherID == teacherID && w.weekday == wt.Weekday && w.start == wt.Start {
				return bad("That is already your weekly time.")
			}
			if err := e.endWeekly(w, "moved", false); err != nil {
				return err
			}
		}
		p, err := e.plan(t)
		if err != nil {
			return err
		}
		if err := e.startWeekly(a.ID, p, wt, from); err != nil {
			return err
		}
		if err := e.notify(t.ID, a.Name+" booked a weekly class", wt.String()+"."); err != nil {
			return err
		}
		v, err = e.weeklyOf(a.ID)
		return err
	})
	return
}

// endWeekly stops a weekly time and frees its future classes.
func (e *env) endWeekly(w weekly, status string, byTeacher bool) error {
	flag := 0
	if byTeacher {
		flag = 1
	}
	if err := e.q.Exec("UPDATE weekly SET until_day = ?, ended_by_teacher = ? WHERE id = ?", e.today(), flag, w.id); err != nil {
		return err
	}
	bs, err := e.bookings("b.weekly_id = ? AND b.status = 'booked' AND c.starts_at > ?", w.id, e.now.Unix())
	if err != nil {
		return err
	}
	for _, b := range bs {
		if err := e.setStatus(b.id, status); err != nil {
			return err
		}
		if err := e.tidy(b.class.id); err != nil {
			return err
		}
	}
	return nil
}

func (e *env) startWeekly(studentID int64, p plan, wt WeekTime, from time.Time) error {
	open, err := e.weeklyTimes(p, 1)
	if err != nil {
		return err
	}
	ok := false
	for _, x := range open {
		ok = ok || x == wt
	}
	if !ok {
		return ErrTaken
	}
	id, err := e.q.Insert("INSERT INTO weekly (student_id, teacher_id, weekday, start_min, from_day) VALUES (?, ?, ?, ?, ?)",
		studentID, p.teacher.ID, wt.Weekday, wt.Start, from.Format(dayFmt))
	if err != nil {
		return err
	}
	w := weekly{id: id, studentID: studentID, teacherID: p.teacher.ID, weekday: wt.Weekday, start: wt.Start, from: from.Format(dayFmt)}
	if err := e.fill(w, p); err != nil {
		return err
	}
	return e.bill(w)
}

type TeacherTimes struct {
	Teacher Person `json:"teacher"`
	Own     bool   `json:"own"`
	Starts  []int  `json:"starts"`
}

type DayTimes struct {
	Day      string         `json:"day"`
	Teachers []TeacherTimes `json:"teachers"`
}

// Times lists open single-class times for the next weeks: the student's own teacher
// first, then substitutes who teach the same instrument.
func (s *Service) Times(ctx context.Context, a User, bookingID, onlyTeacher int64) (out []DayTimes, err error) {
	out = []DayTimes{}
	err = s.in(ctx, a.SchoolID, false, func(e *env) error {
		own, last := onlyTeacher, e.now.AddDate(0, 0, pickDays)
		if bookingID != 0 {
			b, err := e.booking(bookingID, a.ID)
			if err != nil {
				return err
			}
			own = b.class.teacherID
			if l, err := e.lastMove(b); err != nil {
				return err
			} else if l.Before(last) {
				last = l
			}
		} else if own == 0 {
			if w, err := e.weeklyOf(a.ID); err != nil {
				return err
			} else if w != nil {
				own = w.Teacher.ID
			}
		}
		ts, err := e.users(Teacher)
		if err != nil {
			return err
		}
		sort.SliceStable(ts, func(i, j int) bool { return ts[i].ID == own && ts[j].ID != own })
		plans := []plan{}
		for _, t := range ts {
			if t.ID != own && (onlyTeacher != 0 || !t.teaches(a.Instrument)) {
				continue
			}
			p, err := e.plan(t)
			if err != nil {
				return err
			}
			plans = append(plans, p)
		}
		for day := e.at(e.now, 0); !day.After(last); day = day.AddDate(0, 0, 1) {
			d := DayTimes{Day: day.Format(dayFmt), Teachers: []TeacherTimes{}}
			for _, p := range plans {
				open, err := e.openOn(p, day, 1, false)
				if err != nil {
					return err
				}
				if len(open) > 0 {
					d.Teachers = append(d.Teachers, TeacherTimes{Person{p.teacher.ID, p.teacher.Name}, p.teacher.ID == own, open})
				}
			}
			out = append(out, d)
		}
		return nil
	})
	return
}

// lastMove is the latest moment a booking can be moved to: a month after the class,
// or the end of the credit it was booked with.
func (e *env) lastMove(b booking) (time.Time, error) {
	last := monthAfter(e.unix(b.class.startsAt))
	if b.kind == "makeup" {
		cs, err := db.All(e.q, scanCredit, "SELECT id, booking_id, class_at, expires_at, reason FROM credits WHERE used_by = ?", b.id)
		if err != nil {
			return last, err
		}
		for _, c := range cs {
			if c.expiresAt != 0 {
				last = e.unix(c.expiresAt)
			}
		}
	}
	return last, nil
}

// Slot is a class time a person picked.
type Slot struct {
	TeacherID int64  `json:"teacherId"`
	Day       string `json:"day"`
	Start     int    `json:"start"`
}

func (e *env) pick(a User, sl Slot) (plan, time.Time, error) {
	t, err := e.user(sl.TeacherID, Teacher)
	if err != nil {
		return plan{}, time.Time{}, err
	}
	at, err := e.when(sl.Day, sl.Start)
	if err != nil {
		return plan{}, at, err
	}
	p, err := e.plan(t)
	return p, at, err
}

func (e *env) movable(b booking) error {
	if b.status != "booked" {
		return bad("This class can't be changed any more.")
	}
	if b.class.startsAt <= e.now.Unix() {
		return bad("This class has already started.")
	}
	return nil
}

func (s *Service) Reschedule(ctx context.Context, a User, bookingID int64, sl Slot) (v ClassView, err error) {
	err = s.in(ctx, a.SchoolID, true, func(e *env) error {
		b, err := e.booking(bookingID, a.ID)
		if err != nil {
			return err
		}
		if err := e.movable(b); err != nil {
			return err
		}
		p, at, err := e.pick(a, sl)
		if err != nil {
			return err
		}
		if p.teacher.ID != b.class.teacherID && !p.teacher.teaches(a.Instrument) {
			return bad(p.teacher.Name + " doesn't teach " + a.Instrument + ".")
		}
		last, err := e.lastMove(b)
		if err != nil {
			return err
		}
		if at.After(last) {
			return bad("Please pick a day up to " + last.Format("2 January") + ".")
		}
		id, err := e.moveBooking(b, p, at, false)
		if err != nil {
			return err
		}
		if err := e.notify(b.class.teacherID, a.Name+" moved a class", e.say(e.unix(b.class.startsAt))+" is now "+e.say(at)+" with "+p.teacher.Name+"."); err != nil {
			return err
		}
		if p.teacher.ID != b.class.teacherID {
			if err := e.notify(p.teacher.ID, a.Name+" booked a class with you", e.say(at)+"."); err != nil {
				return err
			}
		}
		v, err = e.own(id, a.ID)
		return err
	})
	return
}

func (e *env) own(bookingID, studentID int64) (ClassView, error) {
	b, err := e.booking(bookingID, studentID)
	if err != nil {
		return ClassView{}, err
	}
	vs, err := e.views([]booking{b})
	if err != nil {
		return ClassView{}, err
	}
	return vs[0], nil
}

// Cancel gives a credit for a weekly or extra class. Cancelling a make-up hands back
// the credit it used, with its original end date.
func (s *Service) Cancel(ctx context.Context, a User, bookingID int64) error {
	return s.in(ctx, a.SchoolID, true, func(e *env) error {
		b, err := e.booking(bookingID, a.ID)
		if err != nil {
			return err
		}
		if err := e.movable(b); err != nil {
			return err
		}
		if err := e.setStatus(b.id, "cancelled"); err != nil {
			return err
		}
		if err := e.tidy(b.class.id); err != nil {
			return err
		}
		at := e.unix(b.class.startsAt)
		switch b.kind {
		case "makeup":
			err = e.q.Exec("UPDATE credits SET used_by = 0 WHERE used_by = ?", b.id)
		case "weekly", "extra":
			err = e.credit(a.ID, b.id, "student_cancelled", at)
		}
		if err != nil {
			return err
		}
		return e.notify(b.class.teacherID, a.Name+" cancelled a class", e.say(at)+".")
	})
}

// Makeup books a class with the credit that ends first and is still valid on that day.
func (s *Service) Makeup(ctx context.Context, a User, sl Slot) (v ClassView, err error) {
	return s.single(ctx, a, sl, "makeup")
}

// Extra books a paid class and adds it to the student's payments.
func (s *Service) Extra(ctx context.Context, a User, sl Slot) (v ClassView, err error) {
	return s.single(ctx, a, sl, "extra")
}

func (s *Service) BookDemo(ctx context.Context, a User, sl Slot) (v ClassView, err error) {
	return s.single(ctx, a, sl, "demo")
}

func (s *Service) single(ctx context.Context, a User, sl Slot, kind string) (v ClassView, err error) {
	err = s.in(ctx, a.SchoolID, true, func(e *env) error {
		p, at, err := e.pick(a, sl)
		if err != nil {
			return err
		}
		if kind != "demo" && !p.teacher.teaches(a.Instrument) {
			w, err := e.weeklyOf(a.ID)
			if err != nil {
				return err
			}
			if w == nil || w.Teacher.ID != p.teacher.ID {
				return bad(p.teacher.Name + " doesn't teach " + a.Instrument + ".")
			}
		}
		id, err := e.addSingle(a, p, at, kind, false)
		if err != nil {
			return err
		}
		what := map[string]string{"makeup": "a make-up class", "extra": "an extra class", "demo": "a demo class"}[kind]
		if err := e.notify(p.teacher.ID, a.Name+" booked "+what, e.say(at)+"."); err != nil {
			return err
		}
		v, err = e.own(id, a.ID)
		return err
	})
	return
}

func (e *env) addSingle(a User, p plan, at time.Time, kind string, anyTime bool) (int64, error) {
	var use *credit
	switch kind {
	case "makeup":
		cs, err := e.credits(a.ID)
		if err != nil {
			return 0, err
		}
		if len(cs) == 0 {
			return 0, bad("There are no make-up credits to use.")
		}
		for i := range cs {
			if cs[i].expiresAt == 0 || cs[i].expiresAt >= at.Unix() {
				use = &cs[i]
				break
			}
		}
		if use == nil {
			return 0, bad("That day is after the credit ends. Please pick a day up to " + e.unix(cs[len(cs)-1].expiresAt).Format("2 January") + ".")
		}
	case "demo":
		ok, err := e.canDemo(a.ID)
		if err != nil {
			return 0, err
		}
		if !ok {
			return 0, bad("Demo classes are for new students.")
		}
	}
	classID, err := e.place(p, at, 1, anyTime)
	if err != nil {
		return 0, err
	}
	id, err := e.book(classID, a.ID, kind, at)
	if err != nil {
		return 0, err
	}
	if use != nil {
		err = e.q.Exec("UPDATE credits SET used_by = ? WHERE id = ?", id, use.id)
	}
	if kind == "extra" && e.school.ExtraFee > 0 {
		err = e.q.Exec("INSERT INTO invoices (student_id, month, description, amount, due_day, booking_id, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
			a.ID, at.Format("2006-01"), "Extra class, "+at.Format("2 January"), e.school.ExtraFee, at.Format(dayFmt), id, e.now.Unix())
	}
	return id, err
}

// ---- payments ----

type Invoice struct {
	ID          int64  `json:"id"`
	Month       string `json:"month"`
	Description string `json:"description"`
	Amount      int64  `json:"amount"`
	DueDay      string `json:"dueDay"`
	PaidDay     string `json:"paidDay"`
}

func (e *env) invoices(studentID int64) ([]Invoice, error) {
	return db.All(e.q, func(s db.Scan) (i Invoice, err error) {
		var paid int64
		if err = s(&i.ID, &i.Month, &i.Description, &i.Amount, &i.DueDay, &paid); err == nil && paid != 0 {
			i.PaidDay = e.unix(paid).Format(dayFmt)
		}
		return
	}, "SELECT id, month, description, amount, due_day, paid_at FROM invoices WHERE student_id = ? ORDER BY month DESC, id DESC LIMIT 24", studentID)
}

// bill adds this month's fee once for a running weekly class.
func (e *env) bill(w weekly) error {
	from, to, _ := e.month("")
	if e.school.MonthlyFee <= 0 || w.from >= to.Format(dayFmt) {
		return nil
	}
	due := from.AddDate(0, 0, 4)
	if soon := e.now.AddDate(0, 0, 7); soon.After(due) && w.from > from.Format(dayFmt) {
		due = soon
	}
	return e.q.Exec("INSERT INTO invoices (student_id, month, description, amount, due_day, created_at) VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING",
		w.studentID, from.Format("2006-01"), from.Format("January")+" classes", e.school.MonthlyFee, due.Format(dayFmt), e.now.Unix())
}

// Daily fills the calendar ahead and adds monthly fees for every school.
func (s *Service) Daily(ctx context.Context) error {
	var ids []int64
	err := s.DB.Tx(ctx, 0, func(q *db.Q) (err error) {
		ids, err = db.All(q, func(sc db.Scan) (id int64, err error) { err = sc(&id); return }, "SELECT id FROM schools")
		return
	})
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.in(ctx, id, true, func(e *env) error {
			ts, err := e.users(Teacher)
			if err != nil {
				return err
			}
			for _, t := range ts {
				p, err := e.plan(t)
				if err != nil {
					return err
				}
				ws, err := e.weeklies("teacher_id = ?", t.ID)
				if err != nil {
					return err
				}
				for _, w := range ws {
					if err := e.fill(w, p); err != nil {
						return err
					}
					if err := e.bill(w); err != nil {
						return err
					}
				}
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}
