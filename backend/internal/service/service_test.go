package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/anchor54/scheduling-app/backend/internal/auth"
	d "github.com/anchor54/scheduling-app/backend/internal/domain"
	"github.com/anchor54/scheduling-app/backend/internal/service"
	"github.com/anchor54/scheduling-app/backend/internal/store"
	"github.com/anchor54/scheduling-app/backend/internal/store/memstore"
)

// newStore lets the Postgres build tag swap in a real database (see pg_test.go).
var newStore = func(t *testing.T) store.Store { return memstore.New() }

var ist = mustLoc("Asia/Kolkata")

func mustLoc(name string) *time.Location {
	l, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return l
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }

// world is a studio with one admin, two active teachers and helpers to make students.
type world struct {
	t     *testing.T
	ctx   context.Context
	st    store.Store
	svc   *service.Service
	clk   *clock
	admin d.User
	meera int64
	arjun int64
}

// Tuesday 1 Dec 2026, 09:00 IST.
var start = time.Date(2026, 12, 1, 9, 0, 0, 0, ist)

func newWorld(t *testing.T) *world {
	t.Helper()
	clk := &clock{t: start}
	st := newStore(t)
	svc := service.New(st, service.Options{Location: ist, Now: clk.now, Hasher: auth.Hasher{Iterations: 1000},
		Tokens: auth.Tokens{Secret: []byte("test")}})
	w := &world{t: t, ctx: context.Background(), st: st, svc: svc, clk: clk}
	var err error
	w.admin, err = svc.CreateAdmin(w.ctx, "Admin", "admin@x.test", "password123")
	must(t, err)
	w.meera = w.teacher("Meera", "meera@x.test", "Piano")
	w.arjun = w.teacher("Arjun", "arjun@x.test", "Guitar")
	return w
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func wantErr(t *testing.T, err, target error) {
	t.Helper()
	if !errors.Is(err, target) {
		t.Fatalf("want error %v, got %v", target, err)
	}
}

func (w *world) teacher(name, email, instrument string) int64 {
	w.t.Helper()
	s, err := w.svc.Register(w.ctx, service.RegisterInput{Role: d.RoleTeacher, Name: name, Email: email, Password: "password123", Instruments: []string{instrument}})
	must(w.t, err)
	apps, err := w.st.ListApplications(w.ctx, store.ApplicationFilter{UserID: s.Me.User.ID})
	must(w.t, err)
	_, err = w.svc.DecideApplication(w.ctx, apps[0].ID, "approve", "")
	must(w.t, err)
	return s.Me.User.ID
}

func (w *world) prospect(name, email string) int64 {
	w.t.Helper()
	s, err := w.svc.Register(w.ctx, service.RegisterInput{Role: d.RoleStudent, Name: name, Email: email, Password: "password123"})
	must(w.t, err)
	return s.Me.User.ID
}

// slots publishes the teacher's 16:00–19:00 slots (45 min) on the given weekdays for 5 weeks from tomorrow.
func (w *world) slots(teacher int64, weekdays ...int) []d.Slot {
	w.t.Helper()
	res, err := w.svc.CreateSlots(w.ctx, teacher, service.SlotRunInput{Weekdays: weekdays, StartTime: "16:00", EndTime: "19:00",
		From: "2026-12-02", Until: "2027-01-08"})
	must(w.t, err)
	return res.Slots
}

func (w *world) slotAt(teacher int64, local string) d.Slot {
	w.t.Helper()
	at, err := time.ParseInLocation("2006-01-02 15:04", local, ist)
	must(w.t, err)
	ss, err := w.st.ListSlots(w.ctx, store.SlotFilter{TeacherID: teacher, From: at, To: at.Add(time.Minute), Status: d.SlotOpen})
	must(w.t, err)
	if len(ss) != 1 {
		w.t.Fatalf("no slot for teacher %d at %s", teacher, local)
	}
	return ss[0]
}

// enrolled makes an active student who took a demo with the teacher, on a Mon+Wed 16:00 plan.
func (w *world) enrolled(name, email string, teacher int64, perMonth int) int64 {
	w.t.Helper()
	id := w.prospect(name, email)
	w.pastDemo(id, teacher)
	app, err := w.svc.SubmitEnrollment(w.ctx, id, service.EnrollInput{TeacherID: teacher, ClassesPerMonth: perMonth,
		Pattern: []d.PlanSlot{{Weekday: 1, Time: "16:00"}, {Weekday: 3, Time: "16:00"}}, AgreeFee: true, AgreePolicy: true})
	must(w.t, err)
	_, err = w.svc.DecideApplication(w.ctx, app.ID, "approve", "")
	must(w.t, err)
	return id
}

// pastDemo records an attended demo last week (as if the teacher marked it).
func (w *world) pastDemo(student, teacher int64) {
	w.t.Helper()
	at := start.AddDate(0, 0, -7)
	sl := d.Slot{TeacherID: teacher, StartsAt: at, EndsAt: at.Add(45 * time.Minute), Seats: 2, Status: d.SlotOpen}
	must(w.t, w.st.CreateSlot(w.ctx, &sl))
	must(w.t, w.st.CreateBooking(w.ctx, &d.Booking{SlotID: sl.ID, StudentID: student, TeacherID: teacher, StartsAt: sl.StartsAt,
		EndsAt: sl.EndsAt, Kind: d.KindDemo, Status: d.BookingAttended}))
}

func (w *world) bookings(student int64, statuses ...d.BookingStatus) []d.Booking {
	w.t.Helper()
	bs, err := w.st.ListBookings(w.ctx, store.BookingFilter{StudentID: student, Statuses: statuses})
	must(w.t, err)
	return bs
}

func (w *world) home(student int64) service.StudentHome {
	w.t.Helper()
	h, err := w.svc.StudentHome(w.ctx, student)
	must(w.t, err)
	return h
}

// ---------------------------------------------------------------------------

func TestRegisterAndLogin(t *testing.T) {
	w := newWorld(t)
	w.prospect("Neel", "neel@x.test")
	_, err := w.svc.Register(w.ctx, service.RegisterInput{Role: d.RoleStudent, Name: "Dup", Email: "NEEL@x.test", Password: "password123"})
	wantErr(t, err, d.ErrConflict)
	_, err = w.svc.Register(w.ctx, service.RegisterInput{Role: d.RoleAdmin, Name: "X", Email: "x@x.test", Password: "password123"})
	wantErr(t, err, d.ErrInvalid)

	sess, err := w.svc.Login(w.ctx, "Neel@X.test", "password123")
	must(t, err)
	if sess.Me.User.Status != d.StatusProspect || sess.Me.Student.MonthlyBudget != 8 {
		t.Fatalf("unexpected new student: %+v", sess.Me)
	}
	a, err := w.svc.Authenticate(w.ctx, sess.Token)
	must(t, err)
	if a.Role != d.RoleStudent {
		t.Fatal("wrong role")
	}
	_, err = w.svc.Login(w.ctx, "neel@x.test", "wrong-password")
	wantErr(t, err, d.ErrUnauthorized)
}

func TestTrialForNewStudentWaitsForTeacherThenBills(t *testing.T) {
	w := newWorld(t)
	w.slots(w.meera, 3)
	neel := w.prospect("Neel", "neel@x.test")
	sl := w.slotAt(w.meera, "2026-12-02 16:00")

	b, err := w.svc.BookDemo(w.ctx, neel, sl.ID)
	must(t, err)
	if b.Status != d.BookingPending || b.CountsToBudget {
		t.Fatalf("trial should be pending and free, got %+v", b)
	}
	_, err = w.svc.BookDemo(w.ctx, neel, w.slotAt(w.meera, "2026-12-02 16:45").ID)
	wantErr(t, err, d.ErrDemoTaken)

	inv, _ := w.svc.Invoices(w.ctx, neel)
	if len(inv) != 0 {
		t.Fatal("nothing is charged before the teacher confirms")
	}
	_, err = w.svc.DecideBooking(w.ctx, w.meera, b.ID, true, 0)
	must(t, err)
	inv, _ = w.svc.Invoices(w.ctx, neel)
	if len(inv) != 1 || inv[0].Amount != d.DefaultSettings().TrialFee {
		t.Fatalf("trial fee invoice expected once confirmed, got %+v", inv)
	}
	_, err = w.svc.DecideBooking(w.ctx, w.meera, b.ID, true, 0)
	wantErr(t, err, d.ErrAlreadyDecided)
}

func TestEnrolmentNeedsDemoAndAdminApproval(t *testing.T) {
	w := newWorld(t)
	w.slots(w.meera, 1, 3)
	neel := w.prospect("Neel", "neel@x.test")
	in := service.EnrollInput{TeacherID: w.meera, ClassesPerMonth: 4, AgreeFee: true, AgreePolicy: true,
		Pattern: []d.PlanSlot{{Weekday: 1, Time: "16:00"}}}
	_, err := w.svc.SubmitEnrollment(w.ctx, neel, in)
	wantErr(t, err, d.ErrNoDemo)

	w.pastDemo(neel, w.meera)
	app, err := w.svc.SubmitEnrollment(w.ctx, neel, in)
	must(t, err)
	if u, _ := w.st.GetUser(w.ctx, neel); u.Status != d.StatusPending {
		t.Fatal("student should be pending while in review")
	}

	_, err = w.svc.DecideApplication(w.ctx, app.ID, "request_info", "Please sign the guardian form")
	must(t, err)
	_, err = w.svc.RespondToInfoRequest(w.ctx, neel, app.ID, "Signed and uploaded")
	must(t, err)
	_, err = w.svc.DecideApplication(w.ctx, app.ID, "approve", "")
	must(t, err)

	if u, _ := w.st.GetUser(w.ctx, neel); u.Status != d.StatusActive {
		t.Fatal("student should be active after approval")
	}
	// Mondays at 16:00 from 1 Dec within a 28-day horizon: 7, 14, 21, 28 Dec.
	weekly := w.bookings(neel, d.BookingConfirmed)
	if len(weekly) != 4 {
		t.Fatalf("want 4 weekly classes, got %d", len(weekly))
	}
	if h := w.home(neel); h.Budget.Used != 4 || h.Budget.Total != 4 {
		t.Fatalf("budget = %+v", h.Budget)
	}
}

func TestWeeklyClassesStopAtMonthlyBudget(t *testing.T) {
	w := newWorld(t)
	w.slots(w.meera, 1, 3)
	aarav := w.enrolled("Aarav", "aarav@x.test", w.meera, 3)
	if n := len(w.bookings(aarav, d.BookingConfirmed)); n != 3 {
		t.Fatalf("budget of 3 should cap December at 3 classes, got %d", n)
	}
	pv, err := w.svc.PreviewPlan(w.ctx, aarav, service.PlanInput{TeacherID: w.meera, Pattern: []d.PlanSlot{{Weekday: 1, Time: "16:00"}, {Weekday: 3, Time: "16:00"}}})
	must(t, err)
	over := 0
	for _, pd := range pv.Dates {
		if pd.Status == "over_budget" {
			over++
		}
	}
	// 9 Mon/Wed dates in December after 1 Dec; replacing the current plan frees 3, so 3 fit and 6 are skipped.
	if pv.Scheduled != 3 || over != 6 {
		t.Fatalf("preview scheduled=%d over=%d (%+v)", pv.Scheduled, over, pv.Dates)
	}

	// The admin raises the budget: the plan is topped up.
	_, err = w.svc.SetBudget(w.ctx, aarav, 8)
	must(t, err)
	if n := len(w.bookings(aarav, d.BookingConfirmed)); n != 8 {
		t.Fatalf("want 8 after raising the budget, got %d", n)
	}
}

func TestPausedAccountCannotBookUntilPaid(t *testing.T) {
	w := newWorld(t)
	w.slots(w.meera, 1, 3, 5)
	w.slots(w.arjun, 5)
	aarav := w.enrolled("Aarav", "aarav@x.test", w.meera, 8)
	inv, err := w.svc.CreateInvoice(w.ctx, service.InvoiceInput{StudentID: aarav, Amount: 400000, Description: "December fee", DueDate: "2026-12-01"})
	must(t, err)

	w.clk.advance(24 * time.Hour) // 2 Dec: the fee is overdue
	n, err := w.svc.PauseOverdue(w.ctx)
	must(t, err)
	if n != 1 || !w.home(aarav).Paused {
		t.Fatal("student should be paused")
	}
	_, err = w.svc.BookDemo(w.ctx, aarav, w.slotAt(w.arjun, "2026-12-04 16:00").ID)
	wantErr(t, err, d.ErrPaused)
	_, err = w.svc.RequestPlan(w.ctx, aarav, service.PlanInput{TeacherID: w.meera, Pattern: []d.PlanSlot{{Weekday: 5, Time: "16:00"}}})
	wantErr(t, err, d.ErrPaused)

	_, err = w.svc.PayInvoice(w.ctx, service.Actor{ID: aarav, Role: d.RoleStudent}, inv.ID)
	must(t, err)
	if w.home(aarav).Paused {
		t.Fatal("paying should unpause")
	}
	_, err = w.svc.BookDemo(w.ctx, aarav, w.slotAt(w.arjun, "2026-12-04 16:00").ID)
	must(t, err)
}

func TestMonthlyChangeLimitAndLateCancel(t *testing.T) {
	w := newWorld(t)
	w.slots(w.meera, 1, 3)
	aarav := w.enrolled("Aarav", "aarav@x.test", w.meera, 8)
	upcoming := w.bookings(aarav, d.BookingConfirmed)

	// Wed 2 Dec 16:00 is 31h away: an early cancel gives the class back.
	res, err := w.svc.CancelBooking(w.ctx, aarav, upcoming[0].ID)
	must(t, err)
	if res.Late || res.Booking.CountsToBudget || res.Allowance.Left != 2 {
		t.Fatalf("early cancel: %+v", res)
	}
	if h := w.home(aarav); h.Budget.Used != 7 {
		t.Fatalf("early cancel should free a class, used=%d", h.Budget.Used)
	}

	// Move to Mon 7 Dec 17:30 18h before it: a late cancel still spends the class.
	w.clk.t = time.Date(2026, 12, 6, 22, 0, 0, 0, ist)
	res, err = w.svc.CancelBooking(w.ctx, aarav, upcoming[1].ID)
	must(t, err)
	if !res.Late || !res.Booking.CountsToBudget {
		t.Fatalf("late cancel should still count: %+v", res)
	}

	_, err = w.svc.CancelBooking(w.ctx, aarav, upcoming[2].ID)
	must(t, err)
	// Fourth change this month goes to the admin and the class stays booked.
	res, err = w.svc.CancelBooking(w.ctx, aarav, upcoming[3].ID)
	must(t, err)
	if res.Request == nil || res.Request.ApproverRole != d.RoleAdmin || res.Booking.Status != d.BookingConfirmed {
		t.Fatalf("over-limit cancel should wait for the admin: %+v", res)
	}
	_, err = w.svc.CancelBooking(w.ctx, aarav, upcoming[3].ID)
	wantErr(t, err, d.ErrConflict)

	_, err = w.svc.DecideRequest(w.ctx, service.Actor{ID: w.admin.ID, Role: d.RoleAdmin}, res.Request.ID, true)
	must(t, err)
	b, _ := w.st.GetBooking(w.ctx, upcoming[3].ID)
	if b.Status != d.BookingCancelled {
		t.Fatal("admin approval should cancel the class")
	}

	// The limit resets next month.
	w.clk.t = time.Date(2027, 1, 1, 9, 0, 0, 0, ist)
	a, err := w.svc.Allowance(w.ctx, aarav)
	must(t, err)
	if a.Left != 3 {
		t.Fatalf("new month should reset the allowance, got %+v", a)
	}
}

func TestMoveWaitsForTeacherAndKeepsOriginal(t *testing.T) {
	w := newWorld(t)
	w.slots(w.meera, 1, 3, 4)
	aarav := w.enrolled("Aarav", "aarav@x.test", w.meera, 8)
	orig := w.bookings(aarav, d.BookingConfirmed)[0] // Wed 2 Dec 16:00
	target := w.slotAt(w.meera, "2026-12-03 17:30")

	res, err := w.svc.MoveBooking(w.ctx, aarav, orig.ID, target.ID)
	must(t, err)
	if res.Request.ApproverRole != d.RoleTeacher || res.Allowance.Left != 2 {
		t.Fatalf("move should go to the teacher and use a change: %+v", res)
	}
	still, _ := w.st.GetBooking(w.ctx, orig.ID)
	if still.SlotID != orig.SlotID || still.Status != d.BookingConfirmed {
		t.Fatal("original stays booked until the teacher approves")
	}

	// Another teacher can't decide it.
	_, err = w.svc.DecideRequest(w.ctx, service.Actor{ID: w.arjun, Role: d.RoleTeacher}, res.Request.ID, true)
	wantErr(t, err, d.ErrNotFound)

	_, err = w.svc.DecideRequest(w.ctx, service.Actor{ID: w.meera, Role: d.RoleTeacher}, res.Request.ID, true)
	must(t, err)
	moved, _ := w.st.GetBooking(w.ctx, orig.ID)
	if moved.SlotID != target.ID || !moved.StartsAt.Equal(target.StartsAt) {
		t.Fatalf("booking should be in the target slot: %+v", moved)
	}
}

func TestMoveToAnotherTeacherIsRejected(t *testing.T) {
	w := newWorld(t)
	w.slots(w.meera, 1, 3)
	w.slots(w.arjun, 4)
	aarav := w.enrolled("Aarav", "aarav@x.test", w.meera, 8)
	orig := w.bookings(aarav, d.BookingConfirmed)[0]
	_, err := w.svc.MoveBooking(w.ctx, aarav, orig.ID, w.slotAt(w.arjun, "2026-12-03 16:00").ID)
	wantErr(t, err, d.ErrInvalid)
}

func TestMakeupOnlyForMissedAndOverBudgetIsPaid(t *testing.T) {
	w := newWorld(t)
	w.slots(w.meera, 1, 3)
	w.slots(w.arjun, 4, 5)
	aarav := w.enrolled("Aarav", "aarav@x.test", w.meera, 8)
	first := w.bookings(aarav, d.BookingConfirmed)[0] // Wed 2 Dec

	_, err := w.svc.BookMakeup(w.ctx, aarav, service.MakeupInput{MissedBookingID: first.ID, SlotID: w.slotAt(w.arjun, "2026-12-03 16:00").ID})
	wantErr(t, err, d.ErrInvalid) // not missed yet

	w.clk.t = time.Date(2026, 12, 2, 17, 0, 0, 0, ist)
	_, err = w.svc.MarkAttendance(w.ctx, w.meera, first.ID, d.BookingMissed, "")
	must(t, err)

	// Budget is full (8/8): a make-up must be a paid extra. Any teacher can take it.
	_, err = w.svc.BookMakeup(w.ctx, aarav, service.MakeupInput{MissedBookingID: first.ID, SlotID: w.slotAt(w.arjun, "2026-12-03 16:00").ID})
	wantErr(t, err, d.ErrOverBudget)
	mk, err := w.svc.BookMakeup(w.ctx, aarav, service.MakeupInput{MissedBookingID: first.ID, SlotID: w.slotAt(w.arjun, "2026-12-03 16:00").ID, PaidExtra: true})
	must(t, err)
	if mk.Status != d.BookingPending || mk.CountsToBudget || !mk.PaidExtra || mk.TeacherID != w.arjun {
		t.Fatalf("paid make-up: %+v", mk)
	}
	_, err = w.svc.BookMakeup(w.ctx, aarav, service.MakeupInput{MissedBookingID: first.ID, SlotID: w.slotAt(w.arjun, "2026-12-04 16:00").ID, PaidExtra: true})
	wantErr(t, err, d.ErrConflict) // one make-up per missed class

	_, err = w.svc.DecideBooking(w.ctx, w.arjun, mk.ID, true, 0)
	must(t, err)
	inv, _ := w.svc.Invoices(w.ctx, aarav)
	if len(inv) != 1 || inv[0].Amount != d.DefaultSettings().ExtraClassFee {
		t.Fatalf("extra class should be billed: %+v", inv)
	}
}

func TestWeeklyPlanOnlyWithDemoTeacherAndSuggestionFlow(t *testing.T) {
	w := newWorld(t)
	w.slots(w.meera, 1, 3, 5)
	w.slots(w.arjun, 2)
	aarav := w.enrolled("Aarav", "aarav@x.test", w.meera, 8)

	_, err := w.svc.RequestPlan(w.ctx, aarav, service.PlanInput{TeacherID: w.arjun, Pattern: []d.PlanSlot{{Weekday: 2, Time: "16:00"}}})
	wantErr(t, err, d.ErrNoDemo)
	_, err = w.svc.RequestPlan(w.ctx, aarav, service.PlanInput{TeacherID: w.meera, Pattern: []d.PlanSlot{{Weekday: 2, Time: "16:00"}}})
	wantErr(t, err, d.ErrInvalid) // Meera has no Tuesday slots

	plan, err := w.svc.RequestPlan(w.ctx, aarav, service.PlanInput{TeacherID: w.meera, Pattern: []d.PlanSlot{{Weekday: 5, Time: "16:00"}}})
	must(t, err)
	before := len(w.bookings(aarav, d.BookingConfirmed))

	_, err = w.svc.DecidePlan(w.ctx, w.meera, plan.ID, "suggest", []d.PlanSlot{{Weekday: 5, Time: "17:30"}})
	must(t, err)
	if len(w.bookings(aarav, d.BookingConfirmed)) != before {
		t.Fatal("current classes stay while the request is open")
	}
	got, err := w.svc.RespondToSuggestion(w.ctx, aarav, plan.ID, true)
	must(t, err)
	if got.Status != d.PlanAccepted || got.Pattern[0].Time != "17:30" {
		t.Fatalf("accepted plan: %+v", got)
	}
	for _, b := range w.bookings(aarav, d.BookingConfirmed) {
		if b.Kind == d.KindWeekly {
			local := b.StartsAt.In(ist)
			if local.Weekday() != time.Friday || local.Format("15:04") != "17:30" {
				t.Fatalf("old weekly classes should be replaced, found %s", local)
			}
		}
	}
}

func TestSeatsAreAStudioDefault(t *testing.T) {
	w := newWorld(t)
	w.slots(w.arjun, 4)
	sl := w.slotAt(w.arjun, "2026-12-03 16:00")
	if sl.Seats != 2 {
		t.Fatalf("default seats = %d", sl.Seats)
	}
	a := w.prospect("A", "a@x.test")
	b := w.prospect("B", "b@x.test")
	c := w.prospect("C", "c@x.test")
	_, err := w.svc.BookDemo(w.ctx, a, sl.ID)
	must(t, err)
	_, err = w.svc.BookDemo(w.ctx, b, sl.ID)
	must(t, err)
	_, err = w.svc.BookDemo(w.ctx, c, sl.ID)
	wantErr(t, err, d.ErrSlotFull)

	set, _ := w.svc.GetSettings(w.ctx)
	set.SeatsPerSlot = 3
	_, err = w.svc.PutSettings(w.ctx, set)
	must(t, err)
	_, err = w.svc.BookDemo(w.ctx, c, sl.ID)
	must(t, err)
}

func TestNewSlotsReplaceEmptyAndSkipBooked(t *testing.T) {
	w := newWorld(t)
	w.slots(w.meera, 3)
	neel := w.prospect("Neel", "neel@x.test")
	booked := w.slotAt(w.meera, "2026-12-02 16:00")
	_, err := w.svc.BookDemo(w.ctx, neel, booked.ID)
	must(t, err)

	// One-hour slots on Wed 2 Dec 16:00–18:00 overlap 16:00 (booked), 16:45 and 17:30 (empty).
	in := service.SlotRunInput{Weekdays: []int{3}, StartTime: "16:00", EndTime: "18:00", SlotMinutes: 60, From: "2026-12-02"}
	pv, err := w.svc.PreviewSlots(w.ctx, w.meera, in)
	must(t, err)
	if len(pv.Clashes) != 1 || pv.Clashes[0].Existing.ID != booked.ID || len(pv.Clashes[0].Students) != 1 {
		t.Fatalf("one booked clash expected: %+v", pv.Clashes)
	}
	res, err := w.svc.CreateSlots(w.ctx, w.meera, in)
	must(t, err)
	if len(res.Slots) != 1 || len(res.Replaced) != 2 {
		t.Fatalf("created=%d replaced=%d", len(res.Slots), len(res.Replaced))
	}
	if s, _ := w.st.GetSlot(w.ctx, booked.ID); s.Status != d.SlotOpen {
		t.Fatal("the booked slot must be kept")
	}
}

func TestTeacherEditsCountOncePerChangeAndOverLimitGoesToAdmin(t *testing.T) {
	w := newWorld(t)
	w.slots(w.meera, 1, 3)
	aarav := w.enrolled("Aarav", "aarav@x.test", w.meera, 8)

	// Editing an empty slot is free.
	empty := w.slotAt(w.meera, "2026-12-02 17:30")
	res, err := w.svc.EditSlot(w.ctx, w.meera, empty.ID, service.SlotEdit{Start: "18:15"}, false)
	must(t, err)
	if res.CountsAs != 0 || !res.Applied || res.Allowance.Left != 3 {
		t.Fatalf("empty slot edit: %+v", res)
	}

	// "This and following" on the Wednesday series moves every booked Wednesday, and counts once.
	wed := w.slotAt(w.meera, "2026-12-02 16:00")
	dry, err := w.svc.EditSlot(w.ctx, w.meera, wed.ID, service.SlotEdit{Scope: "following", Start: "16:30", End: "17:15"}, true)
	must(t, err)
	if dry.Applied || dry.CountsAs != 1 || len(dry.Affected) < 5 {
		t.Fatalf("dry run: %+v", dry)
	}
	res, err = w.svc.EditSlot(w.ctx, w.meera, wed.ID, service.SlotEdit{Scope: "following", Start: "16:30", End: "17:15"}, false)
	must(t, err)
	if !res.Applied || res.Allowance.Left != 2 {
		t.Fatalf("following edit: %+v", res)
	}
	for _, b := range w.bookings(aarav, d.BookingConfirmed) {
		if l := b.StartsAt.In(ist); l.Weekday() == time.Wednesday && l.Format("15:04") != "16:30" {
			t.Fatalf("Wednesday class not moved: %s", l)
		}
	}

	// Two more booked changes use up the limit; the next one waits for the admin.
	mon7 := w.slotAt(w.meera, "2026-12-07 16:00")
	_, err = w.svc.EditSlot(w.ctx, w.meera, mon7.ID, service.SlotEdit{Start: "16:15", End: "17:00"}, false)
	must(t, err)
	mon14 := w.slotAt(w.meera, "2026-12-14 16:00")
	_, err = w.svc.EditSlot(w.ctx, w.meera, mon14.ID, service.SlotEdit{Start: "16:15", End: "17:00"}, false)
	must(t, err)
	mon21 := w.slotAt(w.meera, "2026-12-21 16:00")
	res, err = w.svc.EditSlot(w.ctx, w.meera, mon21.ID, service.SlotEdit{Cancel: true}, false)
	must(t, err)
	if !res.NeedsAdmin || res.Applied || res.Request == nil {
		t.Fatalf("4th change should wait for the admin: %+v", res)
	}
	if s, _ := w.st.GetSlot(w.ctx, mon21.ID); s.Status != d.SlotOpen {
		t.Fatal("slot stays until the admin approves")
	}
	_, err = w.svc.DecideRequest(w.ctx, service.Actor{ID: w.admin.ID, Role: d.RoleAdmin}, res.Request.ID, true)
	must(t, err)
	if s, _ := w.st.GetSlot(w.ctx, mon21.ID); s.Status != d.SlotCancelled {
		t.Fatal("admin approval should cancel the slot")
	}

	// The cancelled class gives the class back and can be made up (F2-S-Pick).
	var cancelled d.Booking
	for _, b := range w.bookings(aarav, d.BookingCancelled) {
		if b.SlotID == mon21.ID {
			cancelled = b
		}
	}
	if cancelled.ID == 0 || cancelled.CountsToBudget {
		t.Fatalf("teacher-cancelled class should not count: %+v", cancelled)
	}
	used := w.home(aarav).Budget.Used
	_, err = w.svc.BookMakeup(w.ctx, aarav, service.MakeupInput{MissedBookingID: cancelled.ID, SlotID: w.slotAt(w.meera, "2026-12-23 17:30").ID})
	must(t, err)
	if w.home(aarav).Budget.Used != used+1 {
		t.Fatal("the make-up spends the freed class")
	}
}

func TestMovedSlotCannotLandOnBookedSlot(t *testing.T) {
	w := newWorld(t)
	w.slots(w.meera, 3)
	a := w.prospect("A", "a@x.test")
	_, err := w.svc.BookDemo(w.ctx, a, w.slotAt(w.meera, "2026-12-02 17:30").ID)
	must(t, err)
	_, err = w.svc.EditSlot(w.ctx, w.meera, w.slotAt(w.meera, "2026-12-02 16:00").ID, service.SlotEdit{Start: "17:30"}, false)
	wantErr(t, err, d.ErrInvalid)
}

func TestAttendanceOnlyAfterStartAndWithdrawalCancelsFuture(t *testing.T) {
	w := newWorld(t)
	w.slots(w.meera, 1, 3)
	aarav := w.enrolled("Aarav", "aarav@x.test", w.meera, 8)
	first := w.bookings(aarav, d.BookingConfirmed)[0]
	_, err := w.svc.MarkAttendance(w.ctx, w.meera, first.ID, d.BookingAttended, "")
	wantErr(t, err, d.ErrInvalid)

	app, err := w.svc.RequestWithdrawal(w.ctx, aarav, "2026-12-02", "Moving cities")
	must(t, err)
	_, err = w.svc.RequestWithdrawal(w.ctx, aarav, "2026-12-02", "again")
	wantErr(t, err, d.ErrConflict)
	_, err = w.svc.DecideApplication(w.ctx, app.ID, "approve", "")
	must(t, err)
	if n := len(w.bookings(aarav, d.BookingConfirmed)); n != 0 {
		t.Fatalf("future classes should be cancelled, %d left", n)
	}
	u, _ := w.st.GetUser(w.ctx, aarav)
	if u.Status != d.StatusWithdrawn {
		t.Fatal("student should be withdrawn")
	}
	plans, _ := w.st.ListPlans(w.ctx, store.PlanFilter{StudentID: aarav, Statuses: []d.PlanStatus{d.PlanAccepted}})
	if len(plans) != 0 {
		t.Fatal("plan should end")
	}
	n, err := w.svc.MaterializeAll(w.ctx)
	must(t, err)
	if n != 0 {
		t.Fatal("nothing should be booked for a withdrawn student")
	}
}

func TestMaterializeIsIdempotentAndRollsForward(t *testing.T) {
	w := newWorld(t)
	w.slots(w.meera, 1, 3)
	aarav := w.enrolled("Aarav", "aarav@x.test", w.meera, 31)
	before := len(w.bookings(aarav))
	n, err := w.svc.MaterializeAll(w.ctx)
	must(t, err)
	if n != 0 || len(w.bookings(aarav)) != before {
		t.Fatal("running twice must not double-book")
	}
	// A cancelled weekly class is never rebooked by the daily job.
	_, err = w.svc.CancelBooking(w.ctx, aarav, w.bookings(aarav, d.BookingConfirmed)[0].ID)
	must(t, err)
	n, _ = w.svc.MaterializeAll(w.ctx)
	if n != 0 {
		t.Fatal("cancelled dates must stay cancelled")
	}
	w.clk.advance(7 * 24 * time.Hour)
	n, err = w.svc.MaterializeAll(w.ctx)
	must(t, err)
	if n != 2 {
		t.Fatalf("a week later, one more Mon and Wed should be booked; got %d", n)
	}
}

func TestTasksAndMaterialsAreScopedToTheTeachersStudents(t *testing.T) {
	w := newWorld(t)
	w.slots(w.meera, 1, 3)
	aarav := w.enrolled("Aarav", "aarav@x.test", w.meera, 8)
	stranger := w.prospect("Stranger", "s@x.test")

	m, err := w.svc.AddMaterial(w.ctx, w.meera, service.MaterialInput{Title: "Minuet in G", Kind: "score", URL: "https://example.com/minuet.pdf"})
	must(t, err)
	_, err = w.svc.AssignTasks(w.ctx, w.meera, []service.TaskInput{{StudentID: stranger, Title: "Scales"}})
	wantErr(t, err, d.ErrNotFound)
	tasks, err := w.svc.AssignTasks(w.ctx, w.meera, []service.TaskInput{{StudentID: aarav, Title: "Bars 1–8", MaterialID: &m.ID, DueDate: "2026-12-07"}})
	must(t, err)
	mats, err := w.svc.Materials(w.ctx, service.Actor{ID: aarav, Role: d.RoleStudent})
	must(t, err)
	if len(mats) != 1 {
		t.Fatal("attaching material to a task shares it")
	}
	_, err = w.svc.SetTaskDone(w.ctx, stranger, tasks[0].ID, true)
	wantErr(t, err, d.ErrNotFound)
	done, err := w.svc.SetTaskDone(w.ctx, aarav, tasks[0].ID, true)
	must(t, err)
	if !done.Done {
		t.Fatal("task should be done")
	}
}

func TestHistoryListsMakeupableClasses(t *testing.T) {
	w := newWorld(t)
	w.slots(w.meera, 1, 3)
	aarav := w.enrolled("Aarav", "aarav@x.test", w.meera, 8)
	bs := w.bookings(aarav, d.BookingConfirmed)
	_, err := w.svc.CancelBooking(w.ctx, aarav, bs[1].ID) // student's own cancel: not makeupable
	must(t, err)
	w.clk.t = time.Date(2026, 12, 2, 17, 0, 0, 0, ist)
	_, err = w.svc.MarkAttendance(w.ctx, w.meera, bs[0].ID, d.BookingMissed, "")
	must(t, err)
	w.clk.t = time.Date(2026, 12, 8, 9, 0, 0, 0, ist)
	h, err := w.svc.StudentHistory(w.ctx, aarav)
	must(t, err)
	if len(h.Makeupable) != 1 || h.Makeupable[0] != bs[0].ID || h.Missed != 1 || h.Cancelled != 1 {
		t.Fatalf("history: missed=%d cancelled=%d makeupable=%v", h.Missed, h.Cancelled, h.Makeupable)
	}
}
