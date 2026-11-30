// Package service implements the studio's rules on top of a Store.
// Every write runs in a transaction; HTTP handlers call only this package.
package service

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/anchor54/scheduling-app/backend/internal/auth"
	d "github.com/anchor54/scheduling-app/backend/internal/domain"
	"github.com/anchor54/scheduling-app/backend/internal/store"
)

type Service struct {
	st     store.Store
	loc    *time.Location
	now    func() time.Time
	hasher auth.Hasher
	tokens auth.Tokens
}

type Options struct {
	Location *time.Location
	Now      func() time.Time
	Hasher   auth.Hasher
	Tokens   auth.Tokens
}

func New(st store.Store, o Options) *Service {
	if o.Location == nil {
		o.Location = time.UTC
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Tokens.Now == nil {
		o.Tokens.Now = o.Now
	}
	return &Service{st: st, loc: o.Location, now: o.Now, hasher: o.Hasher, tokens: o.Tokens}
}

// Actor is the authenticated caller.
type Actor struct {
	ID   int64
	Role d.Role
}

func (s *Service) Location() *time.Location { return s.loc }

func (s *Service) tx(ctx context.Context, fn func(tx store.Store) error) error {
	return s.st.WithTx(ctx, fn)
}

// monthRange returns [start of month, start of next month) for t in the studio's time zone.
func (s *Service) monthRange(t time.Time) (time.Time, time.Time) {
	t = t.In(s.loc)
	start := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, s.loc)
	return start, start.AddDate(0, 1, 0)
}

func (s *Service) dayRange(t time.Time) (time.Time, time.Time) {
	t = t.In(s.loc)
	start := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, s.loc)
	return start, start.AddDate(0, 0, 1)
}

func (s *Service) parseDate(v string) (time.Time, error) {
	t, err := time.ParseInLocation("2006-01-02", v, s.loc)
	if err != nil {
		return time.Time{}, d.Invalid("dates must look like 2026-12-01")
	}
	return t, nil
}

func (s *Service) today() string { return s.now().In(s.loc).Format("2006-01-02") }

func parseClock(v string) (int, int, error) {
	t, err := time.Parse("15:04", v)
	if err != nil {
		return 0, 0, d.Invalid("times must look like 16:30")
	}
	return t.Hour(), t.Minute(), nil
}

func (s *Service) notify(ctx context.Context, tx store.Store, userID int64, kind, title, body string) error {
	return tx.CreateNotification(ctx, &d.Notification{UserID: userID, Kind: kind, Title: title, Body: body, CreatedAt: s.now()})
}

func (s *Service) notifyAdmins(ctx context.Context, tx store.Store, kind, title, body string) error {
	admins, err := tx.ListUsers(ctx, store.UserFilter{Role: d.RoleAdmin, Status: []d.UserStatus{d.StatusActive}})
	if err != nil {
		return err
	}
	for _, a := range admins {
		if err := s.notify(ctx, tx, a.ID, kind, title, body); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) fmtWhen(t time.Time) string { return t.In(s.loc).Format("Mon 2 Jan 3:04 PM") }

func (s *Service) settings(ctx context.Context, tx store.Store) (d.Settings, error) {
	return tx.GetSettings(ctx)
}

// budgetUsed counts the classes that spend the student's allowance in the month containing t.
func (s *Service) budgetUsed(ctx context.Context, tx store.Store, studentID int64, t time.Time) (int, error) {
	from, to := s.monthRange(t)
	bs, err := tx.ListBookings(ctx, store.BookingFilter{StudentID: studentID, From: from, To: to, CountsOnly: true})
	return len(bs), err
}

func (s *Service) budgetTotal(ctx context.Context, tx store.Store, studentID int64) (int, error) {
	p, err := tx.GetStudentProfile(ctx, studentID)
	if err != nil {
		return 0, err
	}
	return p.MonthlyBudget, nil
}

// changesLeft is how many moves/cancels the user has left this month.
func (s *Service) changesLeft(ctx context.Context, tx store.Store, userID int64) (used, left int, err error) {
	set, err := s.settings(ctx, tx)
	if err != nil {
		return 0, 0, err
	}
	from, to := s.monthRange(s.now())
	used, err = tx.CountChanges(ctx, userID, from, to)
	if err != nil {
		return 0, 0, err
	}
	return used, max(0, set.ChangeLimit-used), nil
}

func (s *Service) recordChange(ctx context.Context, tx store.Store, userID int64, kind string) error {
	return tx.AddChange(ctx, &d.ChangeEntry{UserID: userID, Kind: kind, At: s.now()})
}

func (s *Service) seatsTaken(ctx context.Context, tx store.Store, slotID int64) (int, error) {
	bs, err := tx.ListBookings(ctx, store.BookingFilter{SlotID: slotID})
	if err != nil {
		return 0, err
	}
	n := 0
	for _, b := range bs {
		if b.Status.HoldsSeat() {
			n++
		}
	}
	return n, nil
}

// activeStudent loads a student who may book classes.
func (s *Service) activeStudent(ctx context.Context, tx store.Store, id int64) (d.User, error) {
	u, err := tx.GetUser(ctx, id)
	if err != nil {
		return u, err
	}
	if u.Role != d.RoleStudent {
		return u, d.ErrForbidden
	}
	switch u.Status {
	case d.StatusActive:
		return u, nil
	case d.StatusPaused:
		return u, d.ErrPaused
	default:
		return u, d.ErrNotEnrolled
	}
}

type newBooking struct {
	student   int64
	slotID    int64
	kind      d.BookingKind
	status    d.BookingStatus
	counts    bool
	paidExtra bool
	makeupFor *int64
	planID    *int64
}

// book places a student in a slot after checking the slot is open, in the future, has a seat,
// and the student isn't already in it.
func (s *Service) book(ctx context.Context, tx store.Store, nb newBooking) (d.Booking, error) {
	if err := tx.Lock(ctx, "slot:"+strconv.FormatInt(nb.slotID, 10)); err != nil {
		return d.Booking{}, err
	}
	slot, err := tx.GetSlot(ctx, nb.slotID)
	if err != nil {
		return d.Booking{}, err
	}
	if slot.Status != d.SlotOpen {
		return d.Booking{}, d.Invalid("this slot is no longer open")
	}
	if !slot.StartsAt.After(s.now()) {
		return d.Booking{}, d.ErrSlotPast
	}
	existing, err := tx.ListBookings(ctx, store.BookingFilter{SlotID: slot.ID})
	if err != nil {
		return d.Booking{}, err
	}
	taken := 0
	for _, b := range existing {
		if b.Status.HoldsSeat() {
			taken++
			if b.StudentID == nb.student {
				return d.Booking{}, fmt.Errorf("%w: you are already booked in this slot", d.ErrConflict)
			}
		}
	}
	if taken >= slot.Seats {
		return d.Booking{}, d.ErrSlotFull
	}
	b := d.Booking{
		SlotID: slot.ID, StudentID: nb.student, TeacherID: slot.TeacherID, StartsAt: slot.StartsAt, EndsAt: slot.EndsAt,
		Kind: nb.kind, Status: nb.status, CountsToBudget: nb.counts, PaidExtra: nb.paidExtra,
		MakeupFor: nb.makeupFor, PlanID: nb.planID, CreatedAt: s.now(),
	}
	return b, tx.CreateBooking(ctx, &b)
}

func (s *Service) lockStudent(ctx context.Context, tx store.Store, id int64) error {
	return tx.Lock(ctx, "student:"+strconv.FormatInt(id, 10))
}

func ptr[T any](v T) *T { return &v }

// Now is the service clock (overridable in tests).
func (s *Service) Now() time.Time { return s.now() }
