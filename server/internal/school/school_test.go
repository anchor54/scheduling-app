package school

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anchor54/scheduling-app/server/internal/auth"
	"github.com/anchor54/scheduling-app/server/internal/db"
)

var ctx = context.Background()

// world is one school on Tuesday 12 January 2027, 9:00 am, in Kolkata.
type world struct {
	*testing.T
	s     *Service
	now   time.Time
	admin User
	meera User // guitar: Tue and Thu 3 to 8 pm, Sat 10 am to 1 pm and 2 to 5 pm; 3 places
	anita User // guitar: Wed 3 to 7 pm; 1 place
	omar  User // drums: Wed 3 to 7 pm
}

const tue, wed, thu, sat = 2, 3, 4, 6

func setup(t *testing.T) *world {
	url := ":memory:"
	if pg := os.Getenv("TEST_DATABASE_URL"); pg != "" { // wiped before every test
		url = pg
		c, err := sql.Open("postgres", pg)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.Exec("DROP SCHEMA public CASCADE; CREATE SCHEMA public"); err != nil {
			t.Fatal(err)
		}
		c.Close()
	}
	d, err := db.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	w := &world{T: t}
	w.s = &Service{DB: d, Hasher: auth.Hasher{Iterations: 1}, Tokens: auth.Tokens{Secret: []byte("test")}, Now: func() time.Time { return w.now }}
	w.to("2027-01-12", 9)
	x, err := w.s.CreateSchool(ctx, NewSchool{"Northside", "Asia/Kolkata", "Priya", "admin@x.test", "password1"})
	w.ok(err)
	w.admin = x.Me.User
	w.meera = w.teacher("Meera", "Guitar", 3, []Range{{tue, 900, 1200}, {thu, 900, 1200}, {sat, 600, 780}, {sat, 840, 1020}})
	w.anita = w.teacher("Anita", "Guitar", 1, []Range{{wed, 900, 1140}})
	w.omar = w.teacher("Omar", "Drums", 1, []Range{{wed, 900, 1140}})
	return w
}

func (w *world) to(day string, hour int) {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	d, err := time.ParseInLocation(dayFmt, day, loc)
	w.ok(err)
	w.now = d.Add(time.Duration(hour) * time.Hour)
}
func (w *world) ok(err error) {
	w.Helper()
	if err != nil {
		w.Fatal(err)
	}
}
func (w *world) fails(err error, want string) {
	w.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		w.Fatalf("want an error with %q, got %v", want, err)
	}
}
func (w *world) join(teacher bool, name, instrument string) User {
	w.Helper()
	c, err := w.s.SchoolInfo(ctx, w.admin)
	w.ok(err)
	code := c.StudentCode
	if teacher {
		code = c.TeacherCode
	}
	x, err := w.s.Join(ctx, Join{Code: code, Name: name, Email: name + "@x.test", Password: "password1", Instrument: instrument})
	w.ok(err)
	return x.Me.User
}
func (w *world) teacher(name, instrument string, capacity int, hours []Range) User {
	w.Helper()
	t := w.join(true, name, instrument)
	w.ok(w.s.EditUser(ctx, w.admin, t.ID, Teacher, Edit{Capacity: &capacity}))
	_, err := w.s.SaveAvailability(ctx, t, SaveHours{Hours: hours, RepeatWeeks: 1})
	w.ok(err)
	t.Capacity = capacity
	return t
}
func (w *world) weekly(u, t User, weekday, start int) {
	w.Helper()
	_, err := w.s.SetWeekly(ctx, u, t.ID, WeekTime{weekday, start})
	w.ok(err)
}
func (w *world) home(u User) Home {
	w.Helper()
	h, err := w.s.Home(ctx, u)
	w.ok(err)
	return h
}
func (w *world) month(u User, m string) Month {
	w.Helper()
	v, err := w.s.Month(ctx, u, m)
	w.ok(err)
	return v
}
func (w *world) classOn(t User, day string, start int) ClassView {
	w.Helper()
	d, err := w.s.TeacherDay(ctx, t, day)
	w.ok(err)
	for _, c := range d.Classes {
		if c.Start == start {
			return c
		}
	}
	w.Fatalf("no class for %s on %s", t.Name, day)
	return ClassView{}
}
func (w *world) mark(t User, c ClassView, present bool) error {
	ms := []Mark{}
	for _, a := range c.Attendees {
		ms = append(ms, Mark{a.BookingID, present})
	}
	_, err := w.s.Attendance(ctx, t, c.ID, ms)
	return err
}

func (w *world) useBy(u User, want ...string) {
	w.Helper()
	got := []string{}
	for _, c := range w.home(u).Credits {
		got = append(got, c.UseBy)
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		w.Fatalf("credits end %q, want %q", got, want)
	}
}

func TestWeeklyClassFillsTheCalendarAndBillsOnce(t *testing.T) {
	w := setup(t)
	a := w.join(false, "aarav", "Guitar")
	w.weekly(a, w.meera, tue, 1020)
	if n := w.home(a).Next; n == nil || n.Day != "2027-01-19" || n.Start != 1020 {
		t.Fatalf("next class: %+v", n)
	}
	w.ok(w.s.Daily(ctx))
	w.ok(w.s.Daily(ctx))
	m := w.month(a, "2027-02")
	if m.Count.Total != 4 || len(m.Invoices) != 1 {
		t.Fatalf("february has %d classes, %d invoices", m.Count.Total, len(m.Invoices))
	}
}

func TestMissedClassGivesOneMonthCredit(t *testing.T) {
	w := setup(t)
	a := w.join(false, "aarav", "Guitar")
	w.weekly(a, w.meera, tue, 1020)
	c := w.classOn(w.meera, "2027-01-19", 1020)
	w.fails(w.mark(w.meera, c, false), "once the class starts")
	w.to("2027-01-19", 18)
	w.ok(w.mark(w.meera, c, false))
	w.ok(w.mark(w.meera, c, false)) // marking twice doesn't add another
	w.useBy(a, "2027-02-19")
	w.ok(w.mark(w.meera, c, true)) // a corrected mistake takes it back
	w.useBy(a)
	w.ok(w.mark(w.meera, c, false))
	w.to("2027-02-20", 9)
	w.useBy(a)
}

func TestCreditMonthEnds(t *testing.T) {
	for from, want := range map[string]string{"2027-01-31": "2027-02-28", "2027-03-31": "2027-04-30", "2027-12-15": "2028-01-15"} {
		d, _ := time.Parse(dayFmt, from)
		if got := monthAfter(d).Format(dayFmt); got != want {
			t.Errorf("%s + 1 month = %s, want %s", from, got, want)
		}
	}
}

func TestTeacherCancelsGivesEveryoneACreditWithNoEnd(t *testing.T) {
	w := setup(t)
	a, b, d := w.join(false, "aarav", "Guitar"), w.join(false, "diya", "Guitar"), w.join(false, "riya", "Guitar")
	w.weekly(a, w.meera, tue, 1020)
	w.weekly(b, w.meera, tue, 1020)
	_, err := w.s.BookDemo(ctx, d, Slot{w.meera.ID, "2027-01-19", 1020})
	w.ok(err)
	c := w.classOn(w.meera, "2027-01-19", 1020)
	n, err := w.s.CancelClass(ctx, w.meera, c.ID)
	w.ok(err)
	if n.Credits != 2 {
		t.Fatalf("%d credits, want 2 (a demo isn't paid for)", n.Credits)
	}
	w.useBy(a, "")
	w.useBy(b, "")
	w.useBy(d)
	if len(w.home(d).Notices) != 1 {
		t.Fatal("the demo student wasn't told")
	}
	w.to("2027-06-01", 9)
	w.useBy(a, "") // still there months later
}

func TestMakeupUsesTheCreditThatEndsFirst(t *testing.T) {
	w := setup(t)
	a := w.join(false, "aarav", "Guitar")
	w.weekly(a, w.meera, tue, 1020)
	_, err := w.s.CancelClass(ctx, w.meera, w.classOn(w.meera, "2027-01-19", 1020).ID)
	w.ok(err)
	w.ok(w.s.Cancel(ctx, a, w.home(a).Next.BookingID)) // 26 January
	w.useBy(a, "2027-02-26", "")
	v, err := w.s.Makeup(ctx, a, Slot{w.anita.ID, "2027-01-20", 900}) // a substitute
	w.ok(err)
	w.useBy(a, "")
	w.ok(w.s.Cancel(ctx, a, v.BookingID)) // hands the same credit back
	w.useBy(a, "2027-02-26", "")
	// On a day after the first one ends, the credit with no end is used.
	_, err = w.s.Makeup(ctx, a, Slot{w.meera.ID, "2027-02-27", 600})
	w.ok(err)
	w.useBy(a, "2027-02-26")
	_, err = w.s.Makeup(ctx, a, Slot{w.meera.ID, "2027-03-06", 600})
	w.fails(err, "up to 26 February")
	_, err = w.s.Makeup(ctx, a, Slot{w.omar.ID, "2027-01-20", 900})
	w.fails(err, "doesn't teach Guitar")
}

func TestMissedMakeupGivesNoNewCredit(t *testing.T) {
	w := setup(t)
	a := w.join(false, "aarav", "Guitar")
	w.weekly(a, w.meera, tue, 1020)
	w.ok(w.s.Cancel(ctx, a, w.home(a).Next.BookingID))
	_, err := w.s.Makeup(ctx, a, Slot{w.anita.ID, "2027-01-20", 900})
	w.ok(err)
	w.to("2027-01-20", 17)
	w.ok(w.mark(w.anita, w.classOn(w.anita, "2027-01-20", 900), false))
	w.useBy(a)
}

func TestRescheduleRules(t *testing.T) {
	w := setup(t)
	a, b := w.join(false, "aarav", "Guitar"), w.join(false, "diya", "Guitar")
	w.weekly(a, w.meera, tue, 1020)
	id := w.home(a).Next.BookingID
	_, err := w.s.Reschedule(ctx, b, id, Slot{w.anita.ID, "2027-01-20", 900})
	if !errors.Is(err, ErrNotFound) {
		t.Fatal("another student could move the class")
	}
	_, err = w.s.Reschedule(ctx, a, id, Slot{w.meera.ID, "2027-02-27", 600})
	w.fails(err, "up to 19 February")
	_, err = w.s.Reschedule(ctx, a, id, Slot{w.meera.ID, "2027-01-20", 900})
	w.fails(err, "took that time") // Meera doesn't work on Wednesdays
	_, err = w.s.Reschedule(ctx, a, id, Slot{w.meera.ID, "2027-01-26", 1020})
	w.fails(err, "already a class booked")
	v, err := w.s.Reschedule(ctx, a, id, Slot{w.anita.ID, "2027-01-20", 900})
	w.ok(err)
	if v.Kind != "weekly" || v.Teacher.Name != "Anita" {
		t.Fatalf("%+v", v)
	}
	w.ok(w.s.Daily(ctx)) // must not bring the moved class back
	if n := w.month(a, "2027-01").Count; n.Total != 2 || n.Left != 2 {
		t.Fatalf("%+v", n)
	}
	_, err = w.s.Makeup(ctx, b, Slot{w.anita.ID, "2027-01-20", 900})
	w.fails(err, "no make-up credits")
	_, err = w.s.Extra(ctx, b, Slot{w.anita.ID, "2027-01-20", 900})
	w.fails(err, "took that time") // Anita has one place
}

func TestLastPlaceGoesToOneStudent(t *testing.T) {
	w := setup(t)
	us := []User{}
	for _, n := range []string{"a", "b", "c", "d", "e", "f"} {
		us = append(us, w.join(false, n, "Guitar"))
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	won := 0
	for _, u := range us {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := w.s.Extra(ctx, u, Slot{w.anita.ID, "2027-01-20", 900})
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				won++
			} else if err != ErrTaken {
				t.Errorf("unexpected: %v", err)
			}
		}()
	}
	wg.Wait()
	if won != 1 {
		t.Fatalf("%d students got the last place", won)
	}
}

func TestRemovingADayAsksAboutBookedClasses(t *testing.T) {
	w := setup(t)
	neha, i1, i2, single := w.join(false, "neha", "Guitar"), w.join(false, "ishaan", "Guitar"), w.join(false, "farah", "Guitar"), w.join(false, "tara", "Guitar")
	w.weekly(neha, w.meera, thu, 900)
	w.weekly(i1, w.meera, thu, 1140)
	w.weekly(i2, w.meera, thu, 1140)
	_, err := w.s.Extra(ctx, single, Slot{w.meera.ID, "2027-01-21", 1140})
	w.ok(err)

	noThu := SaveHours{Hours: []Range{{tue, 900, 1200}, {sat, 600, 780}, {sat, 840, 1020}}, RepeatWeeks: 1}
	r, err := w.s.SaveAvailability(ctx, w.meera, noThu)
	w.ok(err)
	if r.Saved || len(r.Affected) != 3 {
		t.Fatalf("saved=%v affected=%d", r.Saved, len(r.Affected))
	}
	if a := r.Affected; a[0].Credits != 3 || a[1].Credits != 6 || a[2].Credits != 1 {
		t.Fatalf("credits offered: %d %d %d", a[0].Credits, a[1].Credits, a[2].Credits)
	}
	if v, _ := w.s.Availability(ctx, w.meera); len(v.Hours) != 4 {
		t.Fatal("hours changed before the teacher decided")
	}
	if len(r.Affected[0].WeekOptions) == 0 || len(r.Affected[2].DayOptions) == 0 {
		t.Fatal("no times offered to move to")
	}
	noThu.Decisions = []Decision{
		{Key: "w4-900", Weekday: sat, Start: 900},
		{Key: "w4-1140", Cancel: true},
		{Key: r.Affected[2].Key, Cancel: true},
	}
	r, err = w.s.SaveAvailability(ctx, w.meera, noThu)
	w.ok(err)
	// Two weekly students with Thursdays 14, 21 and 28 January left, plus the extra class.
	if !r.Saved || r.Moved != 1 || r.Credits != 7 {
		t.Fatalf("%+v", r)
	}
	if h := w.home(neha); h.Weekly == nil || h.Weekly.Weekday != sat || h.Next.Day != "2027-01-16" {
		t.Fatalf("neha: %+v", h.Weekly)
	}
	w.useBy(i1, "", "", "")
	w.useBy(single, "")
	// A new weekly time starts next month, because this month became credits.
	w.weekly(i1, w.meera, tue, 900)
	if n := w.home(i1).Next; n.Day != "2027-02-02" {
		t.Fatalf("new weekly time starts on %s", n.Day)
	}
}

func TestSplitHours(t *testing.T) {
	w := setup(t)
	a := w.join(false, "aarav", "Guitar")
	_, err := w.s.Extra(ctx, a, Slot{w.meera.ID, "2027-01-16", 780}) // 1 pm, in the gap
	w.fails(err, "took that time")
	_, err = w.s.Extra(ctx, a, Slot{w.meera.ID, "2027-01-16", 840})
	w.ok(err)
	_, err = w.s.SaveAvailability(ctx, w.anita, SaveHours{Hours: []Range{{wed, 600, 780}, {wed, 720, 900}}, RepeatWeeks: 1})
	w.fails(err, "overlap")
}

func TestTimeOff(t *testing.T) {
	w := setup(t)
	a, b := w.join(false, "aarav", "Guitar"), w.join(false, "diya", "Guitar")
	w.weekly(a, w.meera, tue, 1020)
	r, err := w.s.AddTimeOff(ctx, w.meera, TimeOffInput{Day: "2027-01-19", Check: true})
	w.ok(err)
	if r.Classes != 1 || r.Students != 1 {
		t.Fatalf("%+v", r)
	}
	w.useBy(a)
	_, err = w.s.AddTimeOff(ctx, w.meera, TimeOffInput{Day: "2027-01-19"})
	w.ok(err)
	w.useBy(a, "")
	w.weekly(b, w.meera, tue, 1020) // starts while Meera is already known to be away
	w.useBy(b, "")
	if w.home(b).Next.Day != "2027-01-26" {
		t.Fatal("booked on a day off")
	}
}

func TestEverySecondWeek(t *testing.T) {
	w := setup(t)
	_, err := w.s.SaveAvailability(ctx, w.anita, SaveHours{Hours: []Range{{wed, 900, 1140}}, RepeatWeeks: 2, Until: "2027-02-20"})
	w.ok(err)
	a := w.join(false, "aarav", "Guitar")
	w.weekly(a, w.anita, wed, 900)
	days := []string{}
	for _, m := range []string{"2027-01", "2027-02", "2027-03"} {
		for _, c := range w.month(a, m).Classes {
			days = append(days, c.Day)
		}
	}
	if got := strings.Join(days, " "); got != "2027-01-13 2027-01-27 2027-02-10" {
		t.Fatal(got)
	}
}

func TestTeacherMovesWholeClass(t *testing.T) {
	w := setup(t)
	a, b := w.join(false, "aarav", "Guitar"), w.join(false, "diya", "Guitar")
	w.weekly(a, w.meera, tue, 1020)
	w.weekly(b, w.meera, tue, 1020)
	c := w.classOn(w.meera, "2027-01-19", 1020)
	if _, err := w.s.MoveClass(ctx, w.anita, c.ID, MoveInput{Day: "2027-01-20", Start: 900}); !errors.Is(err, ErrNotFound) {
		t.Fatal("another teacher could move the class")
	}
	_, err := w.s.MoveClass(ctx, w.meera, c.ID, MoveInput{Day: "2027-01-20", Start: 900})
	w.fails(err, "outside your hours")
	_, err = w.s.MoveClass(ctx, w.meera, c.ID, MoveInput{Day: "2027-01-21", Start: 1080})
	w.ok(err)
	w.ok(w.s.Daily(ctx))
	if h := w.home(b); h.Next.Day != "2027-01-21" || len(h.Notices) != 1 {
		t.Fatalf("%+v", h.Next)
	}
}

func TestSchoolsAreSeparate(t *testing.T) {
	w := setup(t)
	a := w.join(false, "aarav", "Guitar")
	w.weekly(a, w.meera, tue, 1020)
	x, err := w.s.CreateSchool(ctx, NewSchool{"Other", "Europe/London", "Eve", "eve@x.test", "password1"})
	w.ok(err)
	eve := x.Me.User
	c := w.classOn(w.meera, "2027-01-19", 1020)
	inv := w.month(a, "").Invoices[0].ID
	for name, err := range map[string]error{
		"class":   second(w.s.Class(ctx, eve, c.ID)),
		"cancel":  second(w.s.CancelClass(ctx, eve, c.ID)),
		"student": second(w.s.Student(ctx, eve, a.ID)),
		"teacher": second(w.s.Teacher(ctx, eve, w.meera.ID, "")),
		"invoice": w.s.SetPaid(ctx, eve, inv, true),
		"edit":    w.s.EditUser(ctx, eve, a.ID, Student, Edit{}),
	} {
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: another school's admin got %v", name, err)
		}
	}
}

func second[T any](_ T, err error) error { return err }

func TestDeletingAccounts(t *testing.T) {
	w := setup(t)
	a := w.join(false, "aarav", "Guitar")
	w.weekly(a, w.meera, tue, 1020)
	w.fails(w.s.DeleteMe(ctx, w.meera), "still have booked classes")
	w.fails(w.s.DeleteMe(ctx, w.admin), "only admin")
	x, err := w.s.Login(ctx, "aarav@x.test", "password1")
	w.ok(err)
	w.ok(w.s.DeleteMe(ctx, a))
	if _, err := w.s.Authenticate(ctx, x.Token); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("a deleted account can still sign in")
	}
	w.ok(w.s.DeleteMe(ctx, w.meera)) // her calendar is empty now
	w.join(false, "aarav", "Guitar") // the email can be used again
}

func TestClassDays(t *testing.T) {
	w := setup(t)
	a := w.join(false, "aarav", "Guitar")
	w.weekly(a, w.meera, tue, 1020)
	in := w.home(a).Next.Day
	days, err := w.s.ClassDays(ctx, w.meera, in[:7])
	w.ok(err)
	if len(days) == 0 || days[0] != in {
		t.Fatalf("got %v, want it to start with %s", days, in)
	}
	for _, d := range days {
		w.classOn(w.meera, d, 1020)
	}
	if other, err := w.s.ClassDays(ctx, w.anita, in[:7]); err != nil || len(other) != 0 {
		t.Fatalf("another teacher sees %v, %v", other, err)
	}
}

func TestTaught(t *testing.T) {
	w := setup(t)
	a, b := w.join(false, "aarav", "Guitar"), w.join(false, "diya", "Guitar")
	w.weekly(a, w.meera, thu, 960)
	w.weekly(b, w.meera, thu, 1080)
	taught := func(u User) []DayTaught {
		t.Helper()
		ds, err := w.s.Taught(ctx, u, "2027-01-11", "2027-01-17")
		w.ok(err)
		return ds
	}
	w.to("2027-01-14", 16) // the first class has only just started
	if ds := taught(w.meera); len(ds) != 0 {
		t.Fatalf("unfinished classes counted: %+v", ds)
	}
	w.to("2027-01-14", 18) // one over, one starting
	if ds := taught(w.meera); len(ds) != 1 || ds[0] != (DayTaught{"2027-01-14", 1, 60, 960, 1020}) {
		t.Fatalf("%+v", ds)
	}
	w.to("2027-01-15", 9)
	if ds := taught(w.meera); len(ds) != 1 || ds[0] != (DayTaught{"2027-01-14", 2, 120, 960, 1140}) {
		t.Fatalf("%+v", ds)
	}
	if ds := taught(w.anita); len(ds) != 0 {
		t.Fatalf("another teacher sees %+v", ds)
	}
	w.fails(second(w.s.Taught(ctx, w.meera, "2027-01-01", "2027-12-31")), "two months")
}

func TestDemoSchool(t *testing.T) {
	w := setup(t)
	w.s.DB = nil
	d, err := db.Open(ctx, ":memory:")
	w.ok(err)
	defer d.Close()
	w.s.DB = d
	w.ok(w.s.SeedDemo(ctx))
	x, err := w.s.Login(ctx, "aarav@demo.test", DemoPassword)
	w.ok(err)
	if h := w.home(x.Me.User); len(h.Credits) != 2 || h.Credits[1].UseBy != "" || h.Next == nil {
		t.Fatalf("%+v", h)
	}
	// A year of classes, added only once.
	count := func() (n int) {
		w.ok(d.Tx(ctx, 0, func(q *db.Q) (err error) { n, err = q.Int("SELECT COUNT(*) FROM classes"); return }))
		return
	}
	before := count()
	if before < 400 {
		t.Fatalf("only %d classes", before)
	}
	w.ok(w.s.SeedDemo(ctx))
	if after := count(); after != before {
		t.Fatalf("seeding again went from %d to %d classes", before, after)
	}
}
