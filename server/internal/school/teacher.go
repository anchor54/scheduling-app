package school

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"time"
)

type Day struct {
	Day     string      `json:"day"`
	Classes []ClassView `json:"classes"`
	Notices []Notice    `json:"notices"`
}

func (e *env) dayOf(t User, day time.Time) ([]ClassView, error) {
	cs, err := e.busy(t.ID, day, e.at(day, 24*60))
	out := []ClassView{}
	if err != nil {
		return out, err
	}
	for _, c := range cs {
		v, err := e.view(c.class, t)
		if err != nil {
			return out, err
		}
		out = append(out, v)
	}
	return out, nil
}

func (s *Service) TeacherDay(ctx context.Context, a User, day string) (d Day, err error) {
	err = s.in(ctx, a.SchoolID, false, func(e *env) error {
		if day == "" {
			day = e.today()
		}
		at, err := e.parseDay(day)
		if err != nil {
			return err
		}
		d.Day = day
		if d.Classes, err = e.dayOf(a, at); err != nil {
			return err
		}
		d.Notices, err = e.notices(a.ID)
		return err
	})
	return
}

// ClassDays lists the days of a month on which a teacher has a class.
func (s *Service) ClassDays(ctx context.Context, a User, month string) (days []string, err error) {
	days = []string{}
	err = s.in(ctx, a.SchoolID, false, func(e *env) error {
		from, to, err := e.month(month)
		if err != nil {
			return err
		}
		cs, err := e.busy(a.ID, from, to)
		for _, c := range cs {
			if d := time.Unix(c.startsAt, 0).In(from.Location()).Format(dayFmt); !slices.Contains(days, d) {
				days = append(days, d)
			}
		}
		return err
	})
	return
}

// classIn loads a class; teachers only reach their own, admins reach the whole school.
func (e *env) classIn(a User, id int64) (class, User, error) {
	cs, err := e.classes("c.id = ? AND c.school_id = ?", id, e.school.ID)
	if err != nil {
		return class{}, User{}, err
	}
	if len(cs) == 0 || (a.Role == Teacher && cs[0].teacherID != a.ID) {
		return class{}, User{}, ErrNotFound
	}
	ts, err := e.teacherMap()
	return cs[0], ts[cs[0].teacherID], err
}

func (s *Service) Class(ctx context.Context, a User, id int64) (v ClassView, err error) {
	err = s.in(ctx, a.SchoolID, false, func(e *env) error {
		c, t, err := e.classIn(a, id)
		if err == nil {
			v, err = e.view(c, t)
		}
		return err
	})
	return
}

type Mark struct {
	BookingID int64 `json:"bookingId"`
	Present   bool  `json:"present"`
}

// Attendance marks who came. A missed weekly or extra class gives a credit; a missed
// make-up or demo doesn't. Correcting a mistake takes an unused credit back.
func (s *Service) Attendance(ctx context.Context, a User, classID int64, marks []Mark) (v ClassView, err error) {
	err = s.in(ctx, a.SchoolID, true, func(e *env) error {
		c, t, err := e.classIn(a, classID)
		if err != nil {
			return err
		}
		if c.startsAt > e.now.Unix() {
			return bad("You can mark attendance once the class starts.")
		}
		bs, err := e.bookings("b.class_id = ? AND b.status IN ('booked', 'attended', 'missed')", c.id)
		if err != nil {
			return err
		}
		for _, m := range marks {
			var b *booking
			for i := range bs {
				if bs[i].id == m.BookingID {
					b = &bs[i]
				}
			}
			if b == nil {
				return ErrNotFound
			}
			status := "missed"
			if m.Present {
				status = "attended"
			}
			if status == b.status {
				continue
			}
			if b.status == "missed" {
				used, err := e.q.Int("SELECT COUNT(*) FROM credits WHERE booking_id = ? AND used_by <> 0", b.id)
				if err != nil {
					return err
				}
				if used > 0 {
					return conflict(b.name + " has already used the credit for this class, so it can't be changed.")
				}
				if err := e.q.Exec("DELETE FROM credits WHERE booking_id = ?", b.id); err != nil {
					return err
				}
			}
			if status == "missed" && (b.kind == "weekly" || b.kind == "extra") {
				if err := e.credit(b.studentID, b.id, "missed", e.unix(c.startsAt)); err != nil {
					return err
				}
			}
			if err := e.setStatus(b.id, status); err != nil {
				return err
			}
		}
		v, err = e.view(c, t)
		return err
	})
	return
}

type Change struct {
	Credits int `json:"credits"`
	Moved   int `json:"moved"`
}

func (e *env) cancelClass(c class, why string) (n Change, err error) {
	bs, err := e.bookings("b.class_id = ? AND b.status = 'booked'", c.id)
	if err != nil {
		return n, err
	}
	for _, b := range bs {
		got, err := e.teacherCancels(b)
		if err != nil {
			return n, err
		}
		body := why
		if got {
			n.Credits++
			body += " You have a make-up credit with no end date."
		}
		if err := e.notify(b.studentID, "Your class on "+e.say(e.unix(c.startsAt))+" is cancelled", body); err != nil {
			return n, err
		}
	}
	return n, e.q.Exec("UPDATE classes SET cancelled = 1 WHERE id = ?", c.id)
}

func (e *env) future(c class) error {
	if c.cancelled {
		return bad("This class is already cancelled.")
	}
	if c.startsAt <= e.now.Unix() {
		return bad("This class has already started.")
	}
	return nil
}

func (s *Service) CancelClass(ctx context.Context, a User, id int64) (n Change, err error) {
	err = s.in(ctx, a.SchoolID, true, func(e *env) error {
		c, t, err := e.classIn(a, id)
		if err != nil {
			return err
		}
		if err := e.future(c); err != nil {
			return err
		}
		n, err = e.cancelClass(c, "Cancelled by "+t.Name+".")
		return err
	})
	return
}

type FreeDay struct {
	Day    string `json:"day"`
	Starts []int  `json:"starts"`
}

// FreeTimes lists the teacher's empty times, for moving a whole class.
func (s *Service) FreeTimes(ctx context.Context, a User, teacherID int64) (out []FreeDay, err error) {
	out = []FreeDay{}
	err = s.in(ctx, a.SchoolID, false, func(e *env) error {
		if a.Role == Teacher {
			teacherID = a.ID
		}
		t, err := e.user(teacherID, Teacher)
		if err != nil {
			return err
		}
		p, err := e.plan(t)
		if err != nil {
			return err
		}
		for i := 0; i <= pickDays; i++ {
			day := e.at(e.now, 0).AddDate(0, 0, i)
			open, err := e.openOn(p, day, 1, true)
			if err != nil {
				return err
			}
			if len(open) > 0 {
				out = append(out, FreeDay{day.Format(dayFmt), open})
			}
		}
		return nil
	})
	return
}

// MoveClass moves everyone in a class to another time. Admins may also change the
// teacher or room, and may use times outside the teacher's hours.
type MoveInput struct {
	TeacherID int64   `json:"teacherId"`
	Day       string  `json:"day"`
	Start     int     `json:"start"`
	Room      *string `json:"room"`
}

func (s *Service) MoveClass(ctx context.Context, a User, id int64, in MoveInput) (v ClassView, err error) {
	err = s.in(ctx, a.SchoolID, true, func(e *env) error {
		c, t, err := e.classIn(a, id)
		if err != nil {
			return err
		}
		if err := e.future(c); err != nil {
			return err
		}
		if a.Role == Admin && in.Room != nil {
			if err := e.q.Exec("UPDATE classes SET room = ? WHERE id = ?", *in.Room, id); err != nil {
				return err
			}
		}
		at, to := e.unix(c.startsAt), t
		if in.Day != "" {
			if at, err = e.when(in.Day, in.Start); err != nil {
				return err
			}
		}
		if a.Role == Admin && in.TeacherID != 0 {
			if to, err = e.user(in.TeacherID, Teacher); err != nil {
				return err
			}
		}
		if at.Unix() != c.startsAt || to.ID != t.ID {
			if !at.After(e.now) || at.After(e.now.AddDate(0, 0, horizonDays)) {
				return bad("Please pick a time in the next two months.")
			}
			p, err := e.plan(to)
			if err != nil {
				return err
			}
			length := int(c.endsAt-c.startsAt) / 60
			if a.Role == Teacher && !p.covers(at, length) {
				return bad("That time is outside your hours.")
			}
			end := at.Add(time.Duration(length) * time.Minute)
			around, err := e.busy(to.ID, at, end)
			if err != nil {
				return err
			}
			for _, x := range around {
				if x.id != c.id {
					return conflict(to.Name + " already has a class at that time.")
				}
			}
			bs, err := e.bookings("b.class_id = ? AND b.status = 'booked'", c.id)
			if err != nil {
				return err
			}
			for _, b := range bs {
				n, err := e.q.Int("SELECT COUNT(*) FROM bookings b JOIN classes c ON c.id = b.class_id WHERE b.student_id = ? AND b.id <> ? AND b.status = 'booked' AND c.starts_at < ? AND c.ends_at > ?",
					b.studentID, b.id, end.Unix(), at.Unix())
				if err != nil {
					return err
				}
				if n > 0 {
					return conflict(b.name + " already has another class at that time.")
				}
				if err := e.notify(b.studentID, "Your class has a new time", e.say(e.unix(c.startsAt))+" is now "+e.say(at)+" with "+to.Name+". If you can't make it, you can pick another time."); err != nil {
					return err
				}
			}
			if err := e.q.Exec("UPDATE classes SET teacher_id = ?, starts_at = ?, ends_at = ? WHERE id = ?", to.ID, at.Unix(), end.Unix(), id); err != nil {
				return err
			}
			if a.Role == Admin {
				if err := e.notify(to.ID, "A class was moved", "It is now "+e.say(at)+"."); err != nil {
					return err
				}
			}
		}
		c, t, err = e.classIn(User{Role: Admin}, id)
		if err != nil {
			return err
		}
		v, err = e.view(c, t)
		return err
	})
	return
}

// ---- availability ----

type Availability struct {
	Hours       []Range   `json:"hours"`
	RepeatWeeks int       `json:"repeatWeeks"` // 1 or 2
	Until       string    `json:"until"`       // "" = no end
	TimeOff     []TimeOff `json:"timeOff"`
}

func (s *Service) Availability(ctx context.Context, a User) (v Availability, err error) {
	err = s.in(ctx, a.SchoolID, false, func(e *env) error {
		t, err := e.user(a.ID, Teacher)
		if err != nil {
			return err
		}
		p, err := e.plan(t)
		v = Availability{p.hours, t.repeatWeeks, t.repeatUntil, p.off}
		return err
	})
	return
}

// Affected is a class, or a weekly time with everyone in it, that the new hours leave out.
type Affected struct {
	Key         string     `json:"key"`
	Weekly      *WeekTime  `json:"weekly,omitempty"`
	Day         string     `json:"day,omitempty"`
	Start       int        `json:"start"`
	Students    []string   `json:"students"`
	WeekOptions []WeekTime `json:"weekOptions,omitempty"`
	DayOptions  []FreeDay  `json:"dayOptions,omitempty"`
	Credits     int        `json:"credits"` // how many make-ups cancelling would give

	weeklies []weekly
	bookings []booking
}

type Decision struct {
	Key     string `json:"key"`
	Cancel  bool   `json:"cancel"`
	Weekday int    `json:"weekday"`
	Day     string `json:"day"`
	Start   int    `json:"start"`
}

type SaveHours struct {
	Hours       []Range    `json:"hours"`
	RepeatWeeks int        `json:"repeatWeeks"`
	Until       string     `json:"until"`
	Decisions   []Decision `json:"decisions"`
}

type SavedHours struct {
	Saved    bool       `json:"saved"`
	Affected []Affected `json:"affected"`
	Change
}

func checkHours(hours []Range, length int) ([]Range, error) {
	hs := append([]Range{}, hours...)
	sort.Slice(hs, func(i, j int) bool {
		if hs[i].Weekday != hs[j].Weekday {
			return hs[i].Weekday < hs[j].Weekday
		}
		return hs[i].Start < hs[j].Start
	})
	for i, h := range hs {
		if h.Weekday < 0 || h.Weekday > 6 || h.Start < 0 || h.End > 24*60 {
			return nil, bad("Those hours aren't valid.")
		}
		name := time.Weekday(h.Weekday).String()
		if h.End-h.Start < length {
			return nil, bad(fmt.Sprintf("%s hours need to fit at least one %d-minute class.", name, length))
		}
		if i > 0 && hs[i-1].Weekday == h.Weekday && h.Start < hs[i-1].End {
			return nil, bad(name + " has hours that overlap.")
		}
	}
	return hs, nil
}

// SaveAvailability changes a teacher's hours. If booked classes no longer fit, nothing
// is saved and they are listed with free times to move to; calling again with a
// decision for each one saves everything together.
func (s *Service) SaveAvailability(ctx context.Context, a User, in SaveHours) (out SavedHours, err error) {
	out.Affected = []Affected{}
	stop := fmt.Errorf("needs decisions")
	err = s.in(ctx, a.SchoolID, true, func(e *env) error {
		length := e.school.ClassMin
		hours, err := checkHours(in.Hours, length)
		if err != nil {
			return err
		}
		if in.RepeatWeeks != 1 && in.RepeatWeeks != 2 {
			return bad("Hours repeat every week or every two weeks.")
		}
		if in.Until != "" {
			if _, err := e.parseDay(in.Until); err != nil {
				return err
			}
			if in.Until < e.today() {
				return bad("The end date has already passed.")
			}
		}
		t, err := e.user(a.ID, Teacher)
		if err != nil {
			return err
		}
		// Every-two-weeks counts from this week, unless it already did.
		anchor := t.repeatAnchor
		if in.RepeatWeeks == 1 {
			anchor = ""
		} else if anchor == "" {
			anchor = e.today()
		}
		if err := e.q.Exec("UPDATE users SET repeat_weeks = ?, repeat_anchor = ?, repeat_until = ? WHERE id = ?", in.RepeatWeeks, anchor, in.Until, a.ID); err != nil {
			return err
		}
		if err := e.q.Exec("DELETE FROM hours WHERE teacher_id = ?", a.ID); err != nil {
			return err
		}
		for _, h := range hours {
			if err := e.q.Exec("INSERT INTO hours (teacher_id, weekday, start_min, end_min) VALUES (?, ?, ?, ?)", a.ID, h.Weekday, h.Start, h.End); err != nil {
				return err
			}
		}
		if t, err = e.user(a.ID, Teacher); err != nil {
			return err
		}
		p, err := e.plan(t)
		if err != nil {
			return err
		}
		if out.Affected, err = e.affected(p); err != nil {
			return err
		}
		choice := map[string]Decision{}
		for _, d := range in.Decisions {
			choice[d.Key] = d
		}
		for _, x := range out.Affected {
			if _, ok := choice[x.Key]; !ok {
				if err := e.options(p, out.Affected); err != nil {
					return err
				}
				return stop // roll back
			}
		}
		// Cancel first, so the freed students never block a move.
		for _, cancel := range []bool{true, false} {
			for _, x := range out.Affected {
				if d := choice[x.Key]; d.Cancel == cancel {
					if err := e.settle(p, x, d, &out.Change); err != nil {
						return err
					}
				}
			}
		}
		ws, err := e.weeklies("teacher_id = ?", a.ID)
		if err != nil {
			return err
		}
		for _, w := range ws {
			if err := e.fill(w, p); err != nil {
				return err
			}
		}
		out.Saved, out.Affected = true, []Affected{}
		return nil
	})
	if err == stop {
		err = nil
	}
	return
}

func (e *env) affected(p plan) ([]Affected, error) {
	length := e.school.ClassMin
	out := []Affected{}
	ws, err := e.weeklies("teacher_id = ?", p.teacher.ID)
	if err != nil {
		return nil, err
	}
	names := map[int64]string{}
	bs, err := e.bookings("c.teacher_id = ? AND b.status = 'booked' AND c.starts_at > ?", p.teacher.ID, e.now.Unix())
	if err != nil {
		return nil, err
	}
	for _, b := range bs {
		names[b.studentID] = b.name
	}
	gone := map[int64]bool{}
	group := map[WeekTime]int{}
	for _, w := range ws {
		if p.inHours(w.weekday, w.start, length) {
			continue
		}
		gone[w.id] = true
		k := WeekTime{w.weekday, w.start}
		i, ok := group[k]
		if !ok {
			i = len(out)
			group[k] = i
			out = append(out, Affected{Key: fmt.Sprintf("w%d-%d", k.Weekday, k.Start), Weekly: &k, Start: k.Start, Students: []string{}})
		}
		if names[w.studentID] == "" {
			u, err := e.user(w.studentID, Student)
			if err != nil {
				return nil, err
			}
			names[w.studentID] = u.Name
		}
		out[i].weeklies = append(out[i].weeklies, w)
		out[i].Students = append(out[i].Students, names[w.studentID])
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i].Weekly, out[j].Weekly
		return mondayFirst(a.Weekday)*1440+a.Start < mondayFirst(b.Weekday)*1440+b.Start
	})
	_, monthEnd, _ := e.month("")
	single := map[int64]int{}
	for _, b := range bs {
		at := e.unix(b.class.startsAt)
		if gone[b.weeklyID] && at.Before(monthEnd) {
			for i := range out {
				if slices.ContainsFunc(out[i].weeklies, func(w weekly) bool { return w.id == b.weeklyID }) {
					out[i].Credits++
				}
			}
		}
		if gone[b.weeklyID] || p.covers(at, length) {
			continue
		}
		i, ok := single[b.class.id]
		if !ok {
			i = len(out)
			single[b.class.id] = i
			out = append(out, Affected{Key: "c" + strconv.FormatInt(b.class.id, 10), Day: at.Format(dayFmt), Start: minutes(at), Students: []string{}})
		}
		out[i].bookings = append(out[i].bookings, b)
		if b.kind != "demo" {
			out[i].Credits++
		}
		out[i].Students = append(out[i].Students, b.name)
	}
	return out, nil
}

func (e *env) options(p plan, xs []Affected) error {
	var days []FreeDay
	for i := range xs {
		x := &xs[i]
		if x.Weekly != nil {
			ts, err := e.weeklyTimes(p, len(x.weeklies))
			if err != nil {
				return err
			}
			x.WeekOptions = ts
			continue
		}
		if days == nil {
			days = []FreeDay{}
			for n := 0; n <= pickDays; n++ {
				day := e.at(e.now, 0).AddDate(0, 0, n)
				open, err := e.openOn(p, day, len(x.bookings), false)
				if err != nil {
					return err
				}
				if len(open) > 0 {
					days = append(days, FreeDay{day.Format(dayFmt), open})
				}
			}
		}
		x.DayOptions = days
	}
	return nil
}

func (e *env) settle(p plan, x Affected, d Decision, n *Change) error {
	name := p.teacher.Name
	if x.Weekly == nil {
		at, err := e.when(d.Day, d.Start)
		if err != nil && !d.Cancel {
			return err
		}
		for _, b := range x.bookings {
			was := e.say(e.unix(b.class.startsAt))
			if d.Cancel {
				got, err := e.teacherCancels(b)
				if err != nil {
					return err
				}
				body := name + " no longer teaches at that time."
				if got {
					n.Credits++
					body += " You have a make-up credit with no end date."
				}
				if err := e.notify(b.studentID, "Your class on "+was+" is cancelled", body); err != nil {
					return err
				}
				if err := e.tidy(b.class.id); err != nil {
					return err
				}
				continue
			}
			if _, err := e.moveBooking(b, p, at, false); err != nil {
				return err
			}
			n.Moved++
			if err := e.notify(b.studentID, "Your class has a new time", was+" is now "+e.say(at)+". If you can't make it, you can pick another time."); err != nil {
				return err
			}
		}
		return nil
	}
	_, monthEnd, _ := e.month("")
	for _, w := range x.weeklies {
		if d.Cancel {
			bs, err := e.bookings("b.weekly_id = ? AND b.status = 'booked' AND c.starts_at > ? AND c.starts_at < ?", w.id, e.now.Unix(), monthEnd.Unix())
			if err != nil {
				return err
			}
			// One credit for each class the student has already paid for this month.
			for _, b := range bs {
				if _, err := e.teacherCancels(b); err != nil {
					return err
				}
				if err := e.tidy(b.class.id); err != nil {
					return err
				}
				n.Credits++
			}
			if err := e.endWeekly(w, "cancelled", true); err != nil {
				return err
			}
			body := "Your weekly class has ended."
			if len(bs) > 0 {
				body += " You have " + plural(len(bs), "make-up credit", "make-up credits") + " with no end date for the classes left this month."
			}
			if err := e.notify(w.studentID, name+" no longer teaches "+x.Weekly.String(), body+" Choose a new weekly time to carry on."); err != nil {
				return err
			}
			continue
		}
		if err := e.endWeekly(w, "moved", true); err != nil {
			return err
		}
		to := WeekTime{d.Weekday, d.Start}
		if err := e.startWeekly(w.studentID, p, to, e.at(e.now, 0).AddDate(0, 0, 1)); err != nil {
			return err
		}
		n.Moved++
		if err := e.notify(w.studentID, "Your weekly class has a new time", x.Weekly.String()+" is now "+to.String()+". You can change it in your account."); err != nil {
			return err
		}
	}
	return nil
}

type TimeOffInput struct {
	Day   string `json:"day"`
	Start int    `json:"start"`
	End   int    `json:"end"`
	// Check only counts the booked classes; nothing changes.
	Check bool `json:"check"`
}

type TimeOffResult struct {
	Classes  int `json:"classes"`
	Students int `json:"students"`
	Change
}

// AddTimeOff blocks a day or some hours. Booked classes in it are cancelled, and
// every student in them gets a credit.
func (s *Service) AddTimeOff(ctx context.Context, a User, in TimeOffInput) (r TimeOffResult, err error) {
	err = s.in(ctx, a.SchoolID, true, func(e *env) error {
		day, err := e.parseDay(in.Day)
		if err != nil {
			return err
		}
		if in.Day < e.today() {
			return bad("That day has already passed.")
		}
		if in.Start < 0 || in.End > 24*60 || (in.End != 0 && in.End <= in.Start) || (in.End == 0 && in.Start != 0) {
			return bad("The end time needs to be after the start time.")
		}
		o := TimeOff{Day: in.Day, Start: in.Start, End: in.End}
		cs, err := e.busy(a.ID, day, e.at(day, 24*60))
		if err != nil {
			return err
		}
		hit := []class{}
		for _, c := range cs {
			at := e.unix(c.startsAt)
			if c.startsAt > e.now.Unix() && (plan{off: []TimeOff{o}}).isOff(in.Day, minutes(at), int(c.endsAt-c.startsAt)/60) {
				hit = append(hit, c.class)
				r.Classes++
				r.Students += c.taken
			}
		}
		if in.Check {
			return nil
		}
		if err := e.q.Exec("INSERT INTO time_off (teacher_id, day, start_min, end_min) VALUES (?, ?, ?, ?)", a.ID, in.Day, in.Start, in.End); err != nil {
			return err
		}
		for _, c := range hit {
			n, err := e.cancelClass(c, a.Name+" is away.")
			if err != nil {
				return err
			}
			r.Credits += n.Credits
		}
		return nil
	})
	return
}

func (s *Service) RemoveTimeOff(ctx context.Context, a User, id int64) error {
	return s.in(ctx, a.SchoolID, true, func(e *env) error {
		return e.q.Exec("DELETE FROM time_off WHERE id = ? AND teacher_id = ?", id, a.ID)
	})
}

// ---- hours taught ----

type HoursWeek struct {
	From    string `json:"from"`
	To      string `json:"to"`
	Classes int    `json:"classes"`
	Minutes int    `json:"minutes"`
	Current bool   `json:"current"`
}

type Hours struct {
	Month   string      `json:"month"`
	Classes int         `json:"classes"`
	Minutes int         `json:"minutes"`
	Weeks   []HoursWeek `json:"weeks"`
}

func (e *env) hoursOf(teacherID int64, month string) (h Hours, err error) {
	from, to, err := e.month(month)
	if err != nil {
		return h, err
	}
	h = Hours{Month: from.Format("2006-01"), Weeks: []HoursWeek{}}
	cs, err := e.busy(teacherID, from, to)
	if err != nil {
		return h, err
	}
	for m := monday(from); m.Before(to) && !m.After(e.now); m = m.AddDate(0, 0, 7) {
		start, end := m, m.AddDate(0, 0, 7)
		if start.Before(from) {
			start = from
		}
		if end.After(to) {
			end = to
		}
		w := HoursWeek{From: start.Format(dayFmt), To: end.AddDate(0, 0, -1).Format(dayFmt), Current: e.now.Before(end)}
		for _, c := range cs {
			if c.startsAt >= start.Unix() && c.startsAt < end.Unix() && c.endsAt <= e.now.Unix() && c.taken > 0 {
				w.Classes++
				w.Minutes += int(c.endsAt-c.startsAt) / 60
			}
		}
		h.Classes += w.Classes
		h.Minutes += w.Minutes
		h.Weeks = append([]HoursWeek{w}, h.Weeks...)
	}
	return h, nil
}

// DayTaught is what a teacher finished on one day. Start and End are the first
// class's start and the last one's end, in minutes after midnight.
type DayTaught struct {
	Day     string `json:"day"`
	Classes int    `json:"classes"`
	Minutes int    `json:"minutes"`
	Start   int    `json:"start"`
	End     int    `json:"end"`
}

// Taught lists the days from one date to another, both included, on which a
// teacher has finished a class. Like hoursOf, it counts only classes that are
// over and had someone booked.
func (s *Service) Taught(ctx context.Context, a User, from, to string) (days []DayTaught, err error) {
	days = []DayTaught{}
	err = s.in(ctx, a.SchoolID, false, func(e *env) error {
		first, err := e.parseDay(from)
		if err != nil {
			return err
		}
		last, err := e.parseDay(to)
		if err != nil {
			return err
		}
		if n := daysBetween(first, last); n < 0 || n > 62 {
			return bad("Pick up to two months.")
		}
		cs, err := e.busy(a.ID, first, e.at(last, 24*60))
		for _, c := range cs {
			if c.endsAt > e.now.Unix() || c.taken == 0 {
				continue
			}
			start, length := e.unix(c.startsAt), int(c.endsAt-c.startsAt)/60
			day := start.Format(dayFmt)
			if len(days) == 0 || days[len(days)-1].Day != day {
				days = append(days, DayTaught{Day: day, Start: minutes(start)})
			}
			d := &days[len(days)-1]
			d.Classes++
			d.Minutes += length
			d.End = max(d.End, minutes(start)+length)
		}
		return err
	})
	return
}
