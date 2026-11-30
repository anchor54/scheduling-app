package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	d "github.com/anchor54/scheduling-app/backend/internal/domain"
	"github.com/anchor54/scheduling-app/backend/internal/store"
)

func skippable(err error) bool {
	return errors.Is(err, d.ErrSlotFull) || errors.Is(err, d.ErrConflict) || errors.Is(err, d.ErrSlotPast) || errors.Is(err, d.ErrInvalid)
}

// BookDemo books a demo (trial) with a teacher. Demos are free; one per teacher.
// Enrolled students get it instantly; new students wait for the teacher to confirm (N-Booked).
func (s *Service) BookDemo(ctx context.Context, studentID, slotID int64) (d.Booking, error) {
	var b d.Booking
	err := s.tx(ctx, func(tx store.Store) error {
		u, err := tx.GetUser(ctx, studentID)
		if err != nil {
			return err
		}
		if u.Role != d.RoleStudent {
			return d.ErrForbidden
		}
		status := d.BookingConfirmed
		switch u.Status {
		case d.StatusActive:
		case d.StatusProspect, d.StatusPending:
			status = d.BookingPending
		case d.StatusPaused:
			return d.ErrPaused
		default:
			return d.ErrNotEnrolled
		}
		if err := s.lockStudent(ctx, tx, studentID); err != nil {
			return err
		}
		slot, err := tx.GetSlot(ctx, slotID)
		if err != nil {
			return err
		}
		prior, err := tx.ListBookings(ctx, store.BookingFilter{StudentID: studentID, TeacherID: slot.TeacherID, Kinds: []d.BookingKind{d.KindDemo}})
		if err != nil {
			return err
		}
		for _, p := range prior {
			if p.Status != d.BookingDeclined && p.Status != d.BookingCancelled {
				return d.ErrDemoTaken
			}
		}
		b, err = s.book(ctx, tx, newBooking{student: studentID, slotID: slotID, kind: d.KindDemo, status: status})
		if err != nil {
			return err
		}
		title := "Demo booked"
		if status == d.BookingPending {
			title = "Trial request"
		}
		return s.notify(ctx, tx, slot.TeacherID, "demo", title, u.Name+" — "+s.fmtWhen(slot.StartsAt))
	})
	return b, err
}

type MakeupInput struct {
	MissedBookingID int64 `json:"missed_booking_id"`
	SlotID          int64 `json:"slot_id"`
	PaidExtra       bool  `json:"paid_extra"`
}

// BookMakeup makes up a missed class, or one the teacher cancelled, with any teacher (F3-S-MPick).
// It spends a class; over budget it must be booked as a paid extra. The chosen teacher approves.
func (s *Service) BookMakeup(ctx context.Context, studentID int64, in MakeupInput) (d.Booking, error) {
	var b d.Booking
	err := s.tx(ctx, func(tx store.Store) error {
		u, err := s.activeStudent(ctx, tx, studentID)
		if err != nil {
			return err
		}
		if err := s.lockStudent(ctx, tx, studentID); err != nil {
			return err
		}
		missed, err := tx.GetBooking(ctx, in.MissedBookingID)
		if err != nil || missed.StudentID != studentID {
			return d.ErrNotFound
		}
		ok, err := s.makeupEligible(ctx, tx, missed)
		if err != nil {
			return err
		}
		if !ok {
			return d.Invalid("only missed classes, or classes your teacher cancelled, can be made up")
		}
		prior, err := tx.ListBookings(ctx, store.BookingFilter{MakeupFor: missed.ID})
		if err != nil {
			return err
		}
		for _, p := range prior {
			if p.Status != d.BookingDeclined && p.Status != d.BookingCancelled {
				return fmt.Errorf("%w: this class already has a make-up", d.ErrConflict)
			}
		}
		slot, err := tx.GetSlot(ctx, in.SlotID)
		if err != nil {
			return err
		}
		counts, paid := true, false
		used, err := s.budgetUsed(ctx, tx, studentID, slot.StartsAt)
		if err != nil {
			return err
		}
		total, err := s.budgetTotal(ctx, tx, studentID)
		if err != nil {
			return err
		}
		if used >= total {
			if !in.PaidExtra {
				return d.ErrOverBudget
			}
			counts, paid = false, true
		}
		b, err = s.book(ctx, tx, newBooking{student: studentID, slotID: in.SlotID, kind: d.KindMakeup,
			status: d.BookingPending, counts: counts, paidExtra: paid, makeupFor: ptr(missed.ID)})
		if err != nil {
			return err
		}
		return s.notify(ctx, tx, slot.TeacherID, "makeup_request", "Make-up request", u.Name+" — "+s.fmtWhen(slot.StartsAt))
	})
	return b, err
}

func (s *Service) makeupEligible(ctx context.Context, tx store.Store, b d.Booking) (bool, error) {
	if b.Kind == d.KindDemo {
		return false, nil
	}
	if b.Status == d.BookingMissed {
		return true, nil
	}
	if b.Status == d.BookingCancelled {
		slot, err := tx.GetSlot(ctx, b.SlotID)
		if err != nil {
			return false, err
		}
		return slot.Status == d.SlotCancelled, nil
	}
	return false, nil
}

// BookExtra books a paid class beyond the monthly budget; the teacher approves it.
func (s *Service) BookExtra(ctx context.Context, studentID, slotID int64) (d.Booking, error) {
	var b d.Booking
	err := s.tx(ctx, func(tx store.Store) error {
		u, err := s.activeStudent(ctx, tx, studentID)
		if err != nil {
			return err
		}
		b, err = s.book(ctx, tx, newBooking{student: studentID, slotID: slotID, kind: d.KindExtra, status: d.BookingPending, paidExtra: true})
		if err != nil {
			return err
		}
		return s.notify(ctx, tx, b.TeacherID, "extra_request", "Paid extra class request", u.Name+" — "+s.fmtWhen(b.StartsAt))
	})
	return b, err
}

// DecideBooking is the teacher's answer to a pending trial, make-up or paid extra.
// Declining may name another slot to suggest (shown to the student).
func (s *Service) DecideBooking(ctx context.Context, teacherID, bookingID int64, accept bool, suggestSlotID int64) (d.Booking, error) {
	var b d.Booking
	err := s.tx(ctx, func(tx store.Store) error {
		var err error
		b, err = tx.GetBooking(ctx, bookingID)
		if err != nil {
			return err
		}
		if b.TeacherID != teacherID {
			return d.ErrNotFound
		}
		if b.Status != d.BookingPending {
			return d.ErrAlreadyDecided
		}
		set, err := s.settings(ctx, tx)
		if err != nil {
			return err
		}
		if !accept {
			b.Status, b.CountsToBudget = d.BookingDeclined, false
			if err := tx.UpdateBooking(ctx, b); err != nil {
				return err
			}
			body := "Your request for " + s.fmtWhen(b.StartsAt) + " was declined."
			if suggestSlotID != 0 {
				sl, err := tx.GetSlot(ctx, suggestSlotID)
				if err == nil && sl.TeacherID == teacherID {
					body += " Your teacher suggests " + s.fmtWhen(sl.StartsAt) + "."
				}
			}
			return s.notify(ctx, tx, b.StudentID, "booking_declined", "Request declined", body)
		}
		b.Status = d.BookingConfirmed
		if err := tx.UpdateBooking(ctx, b); err != nil {
			return err
		}
		student, err := tx.GetUser(ctx, b.StudentID)
		if err != nil {
			return err
		}
		due := s.now().In(s.loc).AddDate(0, 0, 7).Format("2006-01-02")
		switch {
		case b.Kind == d.KindDemo && student.Status != d.StatusActive && set.TrialFee > 0:
			// "Nothing is charged until the teacher confirms the trial."
			if err := tx.CreateInvoice(ctx, &d.Invoice{StudentID: b.StudentID, Amount: set.TrialFee,
				Description: "Trial class " + s.fmtWhen(b.StartsAt), DueDate: due, CreatedAt: s.now()}); err != nil {
				return err
			}
		case b.PaidExtra && set.ExtraClassFee > 0:
			if err := tx.CreateInvoice(ctx, &d.Invoice{StudentID: b.StudentID, Amount: set.ExtraClassFee,
				Description: "Extra class " + s.fmtWhen(b.StartsAt), DueDate: due, CreatedAt: s.now()}); err != nil {
				return err
			}
		}
		return s.notify(ctx, tx, b.StudentID, "booking_confirmed", "Class confirmed", s.fmtWhen(b.StartsAt))
	})
	return b, err
}

type ChangeAllowance struct {
	Limit int `json:"limit"`
	Used  int `json:"used"`
	Left  int `json:"left"`
}

// Allowance is shown only when a move or cancel starts.
func (s *Service) Allowance(ctx context.Context, userID int64) (ChangeAllowance, error) {
	var a ChangeAllowance
	err := s.tx(ctx, func(tx store.Store) error {
		set, err := s.settings(ctx, tx)
		if err != nil {
			return err
		}
		a.Limit = set.ChangeLimit
		a.Used, a.Left, err = s.changesLeft(ctx, tx, userID)
		return err
	})
	return a, err
}

type ChangeResult struct {
	Booking   d.Booking       `json:"booking"`
	Request   *d.Request      `json:"request,omitempty"`
	Late      bool            `json:"late"`
	Allowance ChangeAllowance `json:"allowance"`
}

// CancelBooking: within the monthly change limit it applies at once; beyond it goes to the admin.
// Cancelling less than CancelNoticeHours ahead still spends the class.
// Withdrawing a request the teacher hasn't answered yet is always free.
func (s *Service) CancelBooking(ctx context.Context, studentID, bookingID int64) (ChangeResult, error) {
	var res ChangeResult
	err := s.tx(ctx, func(tx store.Store) error {
		if err := s.lockStudent(ctx, tx, studentID); err != nil {
			return err
		}
		b, err := tx.GetBooking(ctx, bookingID)
		if err != nil || b.StudentID != studentID {
			return d.ErrNotFound
		}
		if !b.StartsAt.After(s.now()) {
			return d.ErrSlotPast
		}
		set, err := s.settings(ctx, tx)
		if err != nil {
			return err
		}
		res.Late = b.StartsAt.Sub(s.now()) < time.Duration(set.CancelNoticeHours)*time.Hour
		switch b.Status {
		case d.BookingPending:
			b.Status, b.CountsToBudget = d.BookingCancelled, false
			res.Booking = b
			return tx.UpdateBooking(ctx, b)
		case d.BookingConfirmed:
		default:
			return d.Invalid("this class can't be cancelled")
		}
		open, err := tx.ListRequests(ctx, store.RequestFilter{BookingID: b.ID, Statuses: []d.RequestStatus{d.ReqPending}})
		if err != nil {
			return err
		}
		if len(open) > 0 {
			return fmt.Errorf("%w: a change to this class is already waiting", d.ErrConflict)
		}
		_, left, err := s.changesLeft(ctx, tx, studentID)
		if err != nil {
			return err
		}
		if left == 0 {
			r := d.Request{Kind: d.ReqCancel, Status: d.ReqPending, RequesterID: studentID, ApproverRole: d.RoleAdmin,
				BookingID: ptr(b.ID), Payload: map[string]any{"late": res.Late}, CreatedAt: s.now()}
			if err := tx.CreateRequest(ctx, &r); err != nil {
				return err
			}
			res.Request, res.Booking = &r, b
			return s.notifyAdmins(ctx, tx, "over_limit", "Over-limit cancel", "A student asked to cancel past the monthly limit")
		}
		if err := s.recordChange(ctx, tx, studentID, "cancel"); err != nil {
			return err
		}
		res.Booking, err = s.applyCancel(ctx, tx, b, res.Late)
		return err
	})
	if err == nil {
		res.Allowance, err = s.Allowance(ctx, studentID)
	}
	return res, err
}

func (s *Service) applyCancel(ctx context.Context, tx store.Store, b d.Booking, late bool) (d.Booking, error) {
	b.Status = d.BookingCancelled
	if !late {
		b.CountsToBudget = false
	}
	if err := tx.UpdateBooking(ctx, b); err != nil {
		return b, err
	}
	student, err := tx.GetUser(ctx, b.StudentID)
	if err != nil {
		return b, err
	}
	return b, s.notify(ctx, tx, b.TeacherID, "cancelled", "Class cancelled", student.Name+" cancelled "+s.fmtWhen(b.StartsAt))
}

// MoveBooking (S-Reschedule) asks to move a class to another slot of the same teacher.
// The original stays booked until the teacher approves; beyond the change limit the admin decides.
func (s *Service) MoveBooking(ctx context.Context, studentID, bookingID, targetSlotID int64) (ChangeResult, error) {
	var res ChangeResult
	err := s.tx(ctx, func(tx store.Store) error {
		if _, err := s.activeStudent(ctx, tx, studentID); err != nil {
			return err
		}
		if err := s.lockStudent(ctx, tx, studentID); err != nil {
			return err
		}
		b, err := tx.GetBooking(ctx, bookingID)
		if err != nil || b.StudentID != studentID {
			return d.ErrNotFound
		}
		if b.Status != d.BookingConfirmed || !b.StartsAt.After(s.now()) {
			return d.Invalid("only upcoming confirmed classes can be moved")
		}
		target, err := tx.GetSlot(ctx, targetSlotID)
		if err != nil {
			return err
		}
		if target.TeacherID != b.TeacherID {
			return d.Invalid("pick a slot with the same teacher")
		}
		if err := s.checkSlotFree(ctx, tx, target, studentID); err != nil {
			return err
		}
		open, err := tx.ListRequests(ctx, store.RequestFilter{BookingID: b.ID, Statuses: []d.RequestStatus{d.ReqPending}})
		if err != nil {
			return err
		}
		if len(open) > 0 {
			return fmt.Errorf("%w: a change to this class is already waiting", d.ErrConflict)
		}
		_, left, err := s.changesLeft(ctx, tx, studentID)
		if err != nil {
			return err
		}
		r := d.Request{Kind: d.ReqMove, Status: d.ReqPending, RequesterID: studentID, BookingID: ptr(b.ID),
			TargetSlotID: ptr(target.ID), Payload: map[string]any{}, CreatedAt: s.now()}
		if left > 0 {
			if err := s.recordChange(ctx, tx, studentID, "move"); err != nil {
				return err
			}
			r.ApproverRole, r.ApproverID = d.RoleTeacher, ptr(b.TeacherID)
		} else {
			r.ApproverRole = d.RoleAdmin
		}
		if err := tx.CreateRequest(ctx, &r); err != nil {
			return err
		}
		res.Request, res.Booking = &r, b
		if r.ApproverRole == d.RoleTeacher {
			return s.notify(ctx, tx, b.TeacherID, "move_request", "Reschedule request",
				s.fmtWhen(b.StartsAt)+" → "+s.fmtWhen(target.StartsAt))
		}
		return s.notifyAdmins(ctx, tx, "over_limit", "Over-limit reschedule", "A student asked to move a class past the monthly limit")
	})
	if err == nil {
		res.Allowance, err = s.Allowance(ctx, studentID)
	}
	return res, err
}

func (s *Service) checkSlotFree(ctx context.Context, tx store.Store, sl d.Slot, studentID int64) error {
	if sl.Status != d.SlotOpen {
		return d.Invalid("this slot is no longer open")
	}
	if !sl.StartsAt.After(s.now()) {
		return d.ErrSlotPast
	}
	bs, err := tx.ListBookings(ctx, store.BookingFilter{SlotID: sl.ID})
	if err != nil {
		return err
	}
	taken := 0
	for _, b := range bs {
		if b.Status.HoldsSeat() {
			taken++
			if b.StudentID == studentID {
				return fmt.Errorf("%w: you are already booked in this slot", d.ErrConflict)
			}
		}
	}
	if taken >= sl.Seats {
		return d.ErrSlotFull
	}
	return nil
}

// DecideRequest approves or declines a pending request. Teachers decide moves addressed to them;
// admins decide everything over the limit.
func (s *Service) DecideRequest(ctx context.Context, a Actor, requestID int64, approve bool) (d.Request, error) {
	var r d.Request
	err := s.tx(ctx, func(tx store.Store) error {
		var err error
		r, err = tx.GetRequest(ctx, requestID)
		if err != nil {
			return err
		}
		switch {
		case a.Role == d.RoleAdmin && r.ApproverRole == d.RoleAdmin:
		case a.Role == d.RoleTeacher && r.ApproverRole == d.RoleTeacher && r.ApproverID != nil && *r.ApproverID == a.ID:
		default:
			return d.ErrNotFound
		}
		if r.Status != d.ReqPending {
			return d.ErrAlreadyDecided
		}
		r.Status, r.DecidedAt = d.ReqDeclined, ptr(s.now())
		if approve {
			r.Status = d.ReqApproved
			if err := s.applyRequest(ctx, tx, r); err != nil {
				return err
			}
		}
		if err := tx.UpdateRequest(ctx, r); err != nil {
			return err
		}
		verb := "declined"
		if approve {
			verb = "approved"
		}
		return s.notify(ctx, tx, r.RequesterID, "request_"+verb, "Request "+verb, requestLabel(r.Kind)+" was "+verb)
	})
	return r, err
}

func requestLabel(k d.RequestKind) string {
	switch k {
	case d.ReqMove:
		return "Your reschedule"
	case d.ReqCancel:
		return "Your cancellation"
	case d.ReqSlotEdit:
		return "Your slot change"
	case d.ReqSlotCancel:
		return "Your slot cancellation"
	}
	return "Your request"
}

func (s *Service) applyRequest(ctx context.Context, tx store.Store, r d.Request) error {
	switch r.Kind {
	case d.ReqMove:
		b, err := tx.GetBooking(ctx, *r.BookingID)
		if err != nil {
			return err
		}
		if b.Status != d.BookingConfirmed {
			return d.Invalid("the class is no longer booked")
		}
		target, err := tx.GetSlot(ctx, *r.TargetSlotID)
		if err != nil {
			return err
		}
		if err := tx.Lock(ctx, fmt.Sprintf("slot:%d", target.ID)); err != nil {
			return err
		}
		if err := s.checkSlotFree(ctx, tx, target, b.StudentID); err != nil {
			return err
		}
		b.SlotID, b.StartsAt, b.EndsAt = target.ID, target.StartsAt, target.EndsAt
		return tx.UpdateBooking(ctx, b)
	case d.ReqCancel:
		b, err := tx.GetBooking(ctx, *r.BookingID)
		if err != nil {
			return err
		}
		if b.Status != d.BookingConfirmed {
			return nil
		}
		late, _ := r.Payload["late"].(bool)
		_, err = s.applyCancel(ctx, tx, b, late)
		return err
	case d.ReqSlotEdit, d.ReqSlotCancel:
		edit, err := slotEditFromPayload(r.Payload)
		if err != nil {
			return err
		}
		_, err = s.applySlotEdit(ctx, tx, r.RequesterID, *r.SlotID, edit)
		return err
	}
	return d.Invalid("unknown request")
}

// MarkAttendance is T-Class: Attended or Missed, plus a lesson note.
func (s *Service) MarkAttendance(ctx context.Context, teacherID, bookingID int64, status d.BookingStatus, note string) (d.Booking, error) {
	if status != d.BookingAttended && status != d.BookingMissed {
		return d.Booking{}, d.Invalid("status must be attended or missed")
	}
	var b d.Booking
	err := s.tx(ctx, func(tx store.Store) error {
		var err error
		b, err = tx.GetBooking(ctx, bookingID)
		if err != nil || b.TeacherID != teacherID {
			return d.ErrNotFound
		}
		if b.StartsAt.After(s.now()) {
			return d.Invalid("attendance can be marked once the class has started")
		}
		if b.Status != d.BookingConfirmed && b.Status != d.BookingAttended && b.Status != d.BookingMissed {
			return d.Invalid("this class wasn't confirmed")
		}
		b.Status, b.Note = status, note
		if err := tx.UpdateBooking(ctx, b); err != nil {
			return err
		}
		if status == d.BookingMissed {
			return s.notify(ctx, tx, b.StudentID, "missed", "You missed a class", s.fmtWhen(b.StartsAt)+" — book a make-up")
		}
		return nil
	})
	return b, err
}

// AddNote saves a lesson note without changing attendance.
func (s *Service) AddNote(ctx context.Context, teacherID, bookingID int64, note string) (d.Booking, error) {
	var b d.Booking
	err := s.tx(ctx, func(tx store.Store) error {
		var err error
		b, err = tx.GetBooking(ctx, bookingID)
		if err != nil || b.TeacherID != teacherID {
			return d.ErrNotFound
		}
		b.Note = note
		return tx.UpdateBooking(ctx, b)
	})
	return b, err
}

// BookingView is a booking with the names the screens need.
type BookingView struct {
	d.Booking
	StudentName string `json:"student_name"`
	TeacherName string `json:"teacher_name"`
}

func (s *Service) viewBookings(ctx context.Context, bs []d.Booking) ([]BookingView, error) {
	names := map[int64]string{}
	name := func(id int64) (string, error) {
		if n, ok := names[id]; ok {
			return n, nil
		}
		u, err := s.st.GetUser(ctx, id)
		if err != nil {
			return "", err
		}
		names[id] = u.Name
		return u.Name, nil
	}
	out := make([]BookingView, 0, len(bs))
	for _, b := range bs {
		sn, err := name(b.StudentID)
		if err != nil {
			return nil, err
		}
		tn, err := name(b.TeacherID)
		if err != nil {
			return nil, err
		}
		out = append(out, BookingView{Booking: b, StudentName: sn, TeacherName: tn})
	}
	return out, nil
}

// ListBookings returns the caller's classes in [from, to).
func (s *Service) ListBookings(ctx context.Context, a Actor, from, to time.Time, statuses []d.BookingStatus) ([]BookingView, error) {
	f := store.BookingFilter{From: from, To: to, Statuses: statuses}
	switch a.Role {
	case d.RoleStudent:
		f.StudentID = a.ID
	case d.RoleTeacher:
		f.TeacherID = a.ID
	}
	bs, err := s.st.ListBookings(ctx, f)
	if err != nil {
		return nil, err
	}
	return s.viewBookings(ctx, bs)
}

func (s *Service) GetBooking(ctx context.Context, a Actor, id int64) (BookingView, error) {
	b, err := s.st.GetBooking(ctx, id)
	if err != nil {
		return BookingView{}, err
	}
	if (a.Role == d.RoleStudent && b.StudentID != a.ID) || (a.Role == d.RoleTeacher && b.TeacherID != a.ID) {
		return BookingView{}, d.ErrNotFound
	}
	v, err := s.viewBookings(ctx, []d.Booking{b})
	if err != nil {
		return BookingView{}, err
	}
	return v[0], nil
}

// ListRequests returns requests the caller made or must decide.
func (s *Service) ListRequests(ctx context.Context, a Actor, pendingOnly bool) ([]d.Request, error) {
	f := store.RequestFilter{}
	if pendingOnly {
		f.Statuses = []d.RequestStatus{d.ReqPending}
	}
	switch a.Role {
	case d.RoleStudent:
		f.RequesterID = a.ID
	case d.RoleTeacher:
		mine, err := s.st.ListRequests(ctx, store.RequestFilter{RequesterID: a.ID, Statuses: f.Statuses})
		if err != nil {
			return nil, err
		}
		f.ApproverRole, f.ApproverID = d.RoleTeacher, a.ID
		toDecide, err := s.st.ListRequests(ctx, f)
		return append(toDecide, mine...), err
	case d.RoleAdmin:
		f.ApproverRole = d.RoleAdmin
	}
	return s.st.ListRequests(ctx, f)
}
