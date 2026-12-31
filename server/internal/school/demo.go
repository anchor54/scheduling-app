package school

import (
	"context"
	"time"

	"github.com/anchor54/scheduling-app/server/internal/db"
)

// DemoPassword signs in to every demo account.
const DemoPassword = "password123"

// SeedDemo fills an empty database with a school that has been running for four weeks.
// It goes through the real rules with the clock turned back, so the history adds up.
func (s *Service) SeedDemo(ctx context.Context) error {
	var n int
	if err := s.DB.Tx(ctx, 0, func(q *db.Q) (err error) { n, err = q.Int("SELECT COUNT(*) FROM schools"); return }); err != nil || n > 0 {
		return err
	}
	clock := s.Now
	defer func() { s.Now = clock }()
	const zone = "Asia/Kolkata"
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return err
	}
	real := clock().In(loc)
	today := time.Date(real.Year(), real.Month(), real.Day(), 0, 0, 0, 0, loc)
	set := func(days, hour int) {
		t := today.AddDate(0, 0, days).Add(time.Duration(hour) * time.Hour)
		s.Now = func() time.Time { return t }
	}
	set(-29, 9)

	owner, err := s.CreateSchool(ctx, NewSchool{"Northside Music", zone, "Priya Menon", "admin@demo.test", DemoPassword})
	if err != nil {
		return err
	}
	admin := owner.Me.User
	if err := s.DB.Tx(ctx, 0, func(q *db.Q) error {
		return q.Exec("UPDATE schools SET student_code = 'NORTH1', teacher_code = 'TEACH123' WHERE id = ?", admin.SchoolID)
	}); err != nil {
		return err
	}
	join := func(code, name, email, instrument string) (User, error) {
		x, err := s.Join(ctx, Join{code, name, email + "@demo.test", "98765 43210", DemoPassword, instrument})
		return x.Me.User, err
	}
	wd := int(today.Weekday())
	on := func(offset, from, to int) Range { return Range{(wd + offset) % 7, from * 60, to * 60} }

	type teacher struct {
		name, email, instrument, room string
		capacity                      int
		hours                         []Range
		user                          User
	}
	teachers := []*teacher{
		{name: "Meera Rao", email: "meera", instrument: "Guitar", room: "Room 2", capacity: 3, hours: []Range{on(0, 15, 20), on(2, 15, 20), on(4, 10, 13), on(4, 14, 17)}},
		{name: "Anita Paul", email: "anita", instrument: "Guitar", room: "Room 5", capacity: 2, hours: []Range{on(1, 15, 19), on(4, 11, 15)}},
		{name: "Sam Fernandes", email: "sam", instrument: "Guitar", room: "Room 1", capacity: 2, hours: []Range{on(0, 15, 18), on(3, 15, 18)}},
		{name: "Leela Joshi", email: "leela", instrument: "Piano", room: "Room 3", capacity: 1, hours: []Range{on(0, 16, 20), on(2, 16, 20), on(5, 10, 14)}},
		{name: "Omar Khan", email: "omar", instrument: "Drums", room: "Room 4", capacity: 2, hours: []Range{on(0, 15, 19), on(4, 10, 16)}},
	}
	for _, t := range teachers {
		if t.user, err = join("TEACH123", t.name, t.email, t.instrument); err != nil {
			return err
		}
		if err := s.EditUser(ctx, admin, t.user.ID, Teacher, Edit{Room: &t.room, Capacity: &t.capacity}); err != nil {
			return err
		}
		if _, err := s.SaveAvailability(ctx, t.user, SaveHours{Hours: t.hours, RepeatWeeks: 1}); err != nil {
			return err
		}
	}
	students := []struct {
		name, email     string
		teacher, offset int
		hour            int
	}{
		{"Aarav Sen", "aarav", 0, 0, 17}, {"Diya Nair", "diya", 0, 0, 17}, {"Kabir Shah", "kabir", 0, 0, 17},
		{"Arjun Mehta", "arjun", 0, 0, 15}, {"Neha Jain", "neha", 0, 2, 15}, {"Rohan Pillai", "rohan", 0, 2, 17},
		{"Farah Ali", "farah", 0, 2, 17}, {"Ishaan Roy", "ishaan", 0, 2, 19}, {"Isha Verma", "isha", 2, 0, 15},
		{"Yash Gill", "yash", 2, 0, 16}, {"Tara Bose", "tara", 3, 0, 16}, {"Zoya Ali", "zoya", 3, 0, 17}, {"Dev Kulkarni", "dev", 4, 0, 15},
	}
	var aarav int64
	for _, x := range students {
		t := teachers[x.teacher]
		u, err := join("NORTH1", x.name, x.email, t.instrument)
		if err != nil {
			return err
		}
		if x.email == "aarav" {
			aarav = u.ID
		}
		if _, err := s.SetWeekly(ctx, u, t.user.ID, WeekTime{(wd + x.offset) % 7, x.hour * 60}); err != nil {
			return err
		}
	}

	for day := -28; day < 0; day++ {
		set(day, 21)
		if err := s.Daily(ctx); err != nil {
			return err
		}
		date := today.AddDate(0, 0, day).Format(dayFmt)
		for _, t := range teachers {
			d, err := s.TeacherDay(ctx, t.user, date)
			if err != nil {
				return err
			}
			for _, c := range d.Classes {
				marks := []Mark{}
				for _, a := range c.Attendees {
					marks = append(marks, Mark{a.BookingID, !(a.StudentID == aarav && day == -7)})
				}
				if _, err := s.Attendance(ctx, t.user, c.ID, marks); err != nil {
					return err
				}
			}
			// Meera cancels her classes on the day two weeks ago, a day ahead.
			if t.email == "meera" && day == -15 {
				d, err := s.TeacherDay(ctx, t.user, today.AddDate(0, 0, -14).Format(dayFmt))
				if err != nil {
					return err
				}
				for _, c := range d.Classes {
					if _, err := s.CancelClass(ctx, t.user, c.ID); err != nil {
						return err
					}
				}
			}
		}
	}

	s.Now = clock
	if err := s.Daily(ctx); err != nil {
		return err
	}
	if _, err := join("NORTH1", "Riya Kapoor", "riya", "Guitar"); err != nil {
		return err
	}
	// Everyone has paid except Arjun and Tara. Old notices are read.
	return s.DB.Tx(ctx, 0, func(q *db.Q) error {
		if err := q.Exec("UPDATE invoices SET paid_at = created_at WHERE student_id NOT IN (SELECT id FROM users WHERE email IN ('arjun@demo.test', 'tara@demo.test'))"); err != nil {
			return err
		}
		return q.Exec("UPDATE notices SET read_at = created_at")
	})
}
