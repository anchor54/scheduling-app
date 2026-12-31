package school

import (
	"context"
	"math/rand/v2"
	"time"

	"github.com/anchor54/scheduling-app/server/internal/db"
)

// DemoPassword signs in to every demo account.
const DemoPassword = "password123"

// SeedDemo fills an empty database with a school that has been running for four weeks,
// then adds a lighter history of the year before.
// It goes through the real rules with the clock turned back, so the history adds up.
func (s *Service) SeedDemo(ctx context.Context) error {
	var n int
	if err := s.DB.Tx(ctx, 0, func(q *db.Q) (err error) { n, err = q.Int("SELECT COUNT(*) FROM schools"); return }); err != nil {
		return err
	}
	if n > 0 {
		return s.seedYear(ctx)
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
	if err := s.DB.Tx(ctx, 0, func(q *db.Q) error {
		if err := q.Exec("UPDATE invoices SET paid_at = created_at WHERE student_id NOT IN (SELECT id FROM users WHERE email IN ('arjun@demo.test', 'tara@demo.test'))"); err != nil {
			return err
		}
		return q.Exec("UPDATE notices SET read_at = created_at")
	}); err != nil {
		return err
	}
	return s.seedYear(ctx)
}

// How busy the school is each month: slow around exams in March and in the
// rains, busiest in the summer holidays.
var season = [13]float64{0, 0.8, 0.75, 0.4, 0.9, 1.3, 1.15, 0.75, 0.65, 0.7, 0.9, 0.7, 0.9}

// seedYear gives the demo school finished classes from a year ago up to its first
// class, so months can be compared. It writes them directly, without credits or
// notices, and does nothing once the school has older classes. The same database
// always gets the same history.
func (s *Service) seedYear(ctx context.Context) error {
	var id int
	if err := s.DB.Tx(ctx, 0, func(q *db.Q) (err error) {
		id, err = q.Int("SELECT COALESCE(MAX(school_id), 0) FROM users WHERE email = 'admin@demo.test' AND role = 'admin' AND deleted_at = 0")
		return
	}); err != nil || id == 0 {
		return err
	}
	return s.in(ctx, int64(id), true, func(e *env) error {
		first, err := e.q.Int("SELECT COALESCE(MIN(starts_at), 0) FROM classes WHERE school_id = ?", e.school.ID)
		if err != nil || first == 0 || e.unix(int64(first)).Before(e.now.AddDate(0, -2, 0)) {
			return err
		}
		end := e.at(e.unix(int64(first)), 0)
		teachers, err := e.users(Teacher)
		if err != nil {
			return err
		}
		students, err := e.users(Student)
		if err != nil {
			return err
		}
		r := rand.New(rand.NewPCG(2026, 7))
		length := e.school.ClassMin
		type month struct {
			student int64
			month   string
		}
		billed := map[month]bool{}

		for i, t := range teachers {
			hours, err := db.All(e.q, func(sc db.Scan) (h Range, err error) { err = sc(&h.Weekday, &h.Start, &h.End); return },
				"SELECT weekday, start_min, end_min FROM hours WHERE teacher_id = ? ORDER BY weekday, start_min", t.ID)
			if err != nil {
				return err
			}
			awayWeek := 8 + r.IntN(36) // each teacher takes one week off
			for week, mon := 0, monday(e.now.AddDate(-1, 0, 0)); mon.Before(end); week, mon = week+1, mon.AddDate(0, 0, 7) {
				if week == awayWeek {
					continue
				}
				// The first teacher starts the year quiet and fills up. No two weeks are quite alike.
				busy := 0.45
				if i == 0 {
					busy = 0.35 + 0.4*float64(week)/52
				}
				busy *= 0.7 + 0.6*r.Float64()
				placed := map[int64]int{} // classes this week for each student
				for _, h := range hours {
					day := mon.AddDate(0, 0, (h.Weekday+6)%7)
					if day.Before(e.now.AddDate(-1, 0, 0)) || !day.Before(end) || (day.Month() == time.November && day.Day() >= 6 && day.Day() <= 12) { // closed for Diwali
						continue
					}
					for start := h.Start; start+length <= h.End; start += length {
						chance := busy * season[day.Month()]
						switch {
						case start >= 17*60:
							chance *= 1.3
						case start < 12*60:
							chance *= 0.6
						}
						if h.Weekday == int(time.Saturday) {
							chance *= 1.3
						}
						if r.Float64() >= chance {
							continue
						}
						at := e.at(day, start)
						var class int64
						seats := 1 + r.IntN(max(1, t.Capacity))
						for _, n := range r.Perm(len(students)) {
							u := students[n]
							if seats == 0 {
								break
							}
							if u.Instrument != t.Instrument || u.Email == "riya@demo.test" || placed[u.ID] >= 3 { // Riya is new
								continue
							}
							clash, err := e.q.Int("SELECT COUNT(*) FROM bookings b JOIN classes c ON c.id = b.class_id WHERE b.student_id = ? AND c.starts_at < ? AND c.ends_at > ?",
								u.ID, at.Unix()+int64(length)*60, at.Unix())
							if err != nil {
								return err
							}
							if clash > 0 {
								continue
							}
							if class == 0 {
								if class, err = e.q.Insert("INSERT INTO classes (school_id, teacher_id, starts_at, ends_at, room) VALUES (?, ?, ?, ?, ?)",
									e.school.ID, t.ID, at.Unix(), at.Unix()+int64(length)*60, t.Room); err != nil {
									return err
								}
							}
							kind, status := "weekly", "attended"
							if placed[u.ID] > 0 {
								kind = "makeup"
							}
							if r.Float64() < 0.08 {
								status = "missed"
							}
							if _, err := e.q.Insert("INSERT INTO bookings (class_id, student_id, kind, status, created_at) VALUES (?, ?, ?, ?, ?)",
								class, u.ID, kind, status, at.AddDate(0, 0, -7).Unix()); err != nil {
								return err
							}
							placed[u.ID]++
							seats--
							billed[month{u.ID, day.Format("2006-01")}] = true
						}
					}
				}
			}
		}
		// A paid monthly fee for every month someone came.
		for m := range billed {
			from, _, _ := e.month(m.month)
			if err := e.q.Exec("INSERT INTO invoices (student_id, month, description, amount, due_day, paid_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING",
				m.student, m.month, from.Format("January")+" classes", e.school.MonthlyFee, from.AddDate(0, 0, 4).Format(dayFmt), from.AddDate(0, 0, 3).Unix(), from.Unix()); err != nil {
				return err
			}
		}
		return nil
	})
}
