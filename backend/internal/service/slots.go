package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	d "github.com/anchor54/scheduling-app/backend/internal/domain"
	"github.com/anchor54/scheduling-app/backend/internal/store"
)

// SlotRunInput is F2-T-Block: days, a start and end time, how long each lesson is, and a date range.
type SlotRunInput struct {
	Weekdays    []int  `json:"weekdays"`
	StartTime   string `json:"start_time"`
	EndTime     string `json:"end_time"`
	SlotMinutes int    `json:"slot_minutes"` // 0 = the teacher's lesson length
	From        string `json:"from"`
	Until       string `json:"until"` // inclusive; empty = From only
}

type Clash struct {
	Existing d.Slot        `json:"existing"`
	Students []BookingView `json:"students"`
	Proposed d.Slot        `json:"proposed"`
}

type SlotRunResult struct {
	Slots    []d.Slot `json:"slots"`    // created (or to be created, on preview)
	Replaced []d.Slot `json:"replaced"` // empty slots replaced silently
	Clashes  []Clash  `json:"clashes"`  // booked slots in the way; those times are skipped
}

const maxRunDays = 366

func (s *Service) expandRun(teacherID int64, in SlotRunInput, lesson int, seats int) ([]d.Slot, error) {
	from, err := s.parseDate(in.From)
	if err != nil {
		return nil, err
	}
	until := from
	if in.Until != "" {
		if until, err = s.parseDate(in.Until); err != nil {
			return nil, err
		}
	}
	if until.Before(from) || until.Sub(from) > maxRunDays*24*time.Hour {
		return nil, d.Invalid("the end date must be after the start date and within a year")
	}
	sh, sm, err := parseClock(in.StartTime)
	if err != nil {
		return nil, err
	}
	eh, em, err := parseClock(in.EndTime)
	if err != nil {
		return nil, err
	}
	minutes := in.SlotMinutes
	if minutes == 0 {
		minutes = lesson
	}
	if minutes < 15 || minutes > 240 {
		return nil, d.Invalid("lesson length must be 15–240 minutes")
	}
	if eh*60+em-(sh*60+sm) < minutes {
		return nil, d.Invalid("the end time must leave room for at least one lesson")
	}
	days := map[int]bool{}
	for _, w := range in.Weekdays {
		if w < 0 || w > 6 {
			return nil, d.Invalid("weekday must be 0 (Sunday) to 6 (Saturday)")
		}
		days[w] = true
	}
	if len(days) == 0 {
		days[int(from.Weekday())] = true
	}
	series := newSeriesID()
	var out []d.Slot
	for day := from; !day.After(until); day = day.AddDate(0, 0, 1) {
		if !days[int(day.Weekday())] {
			continue
		}
		end := time.Date(day.Year(), day.Month(), day.Day(), eh, em, 0, 0, s.loc)
		for t := time.Date(day.Year(), day.Month(), day.Day(), sh, sm, 0, 0, s.loc); !t.Add(time.Duration(minutes) * time.Minute).After(end); t = t.Add(time.Duration(minutes) * time.Minute) {
			if !t.After(s.now()) {
				continue
			}
			out = append(out, d.Slot{TeacherID: teacherID, StartsAt: t, EndsAt: t.Add(time.Duration(minutes) * time.Minute),
				Seats: seats, SeriesID: series, Status: d.SlotOpen})
		}
	}
	if len(out) == 0 {
		return nil, d.Invalid("these settings don't produce any future slots")
	}
	return out, nil
}

func newSeriesID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// planRun works out what creating a run would do, without writing anything.
func (s *Service) planRun(ctx context.Context, tx store.Store, teacherID int64, in SlotRunInput) (SlotRunResult, error) {
	var res SlotRunResult
	tp, err := tx.GetTeacherProfile(ctx, teacherID)
	if err != nil {
		return res, err
	}
	set, err := s.settings(ctx, tx)
	if err != nil {
		return res, err
	}
	lesson := tp.LessonMinutes
	if lesson == 0 {
		lesson = 45
	}
	cands, err := s.expandRun(teacherID, in, lesson, set.SeatsPerSlot)
	if err != nil {
		return res, err
	}
	existing, err := tx.ListSlots(ctx, store.SlotFilter{TeacherID: teacherID, From: cands[0].StartsAt.Add(-24 * time.Hour),
		To: cands[len(cands)-1].EndsAt, Status: d.SlotOpen})
	if err != nil {
		return res, err
	}
	booked := map[int64][]d.Booking{}
	for _, ex := range existing {
		bs, err := tx.ListBookings(ctx, store.BookingFilter{SlotID: ex.ID})
		if err != nil {
			return res, err
		}
		for _, b := range bs {
			if b.Status.HoldsSeat() {
				booked[ex.ID] = append(booked[ex.ID], b)
			}
		}
	}
	replaced := map[int64]bool{}
	for _, c := range cands {
		blocked := false
		for _, ex := range existing {
			if !ex.Overlaps(c.StartsAt, c.EndsAt) {
				continue
			}
			if bs := booked[ex.ID]; len(bs) > 0 {
				views, err := s.viewBookings(ctx, bs)
				if err != nil {
					return res, err
				}
				res.Clashes = append(res.Clashes, Clash{Existing: ex, Students: views, Proposed: c})
				blocked = true
			} else if !replaced[ex.ID] {
				replaced[ex.ID] = true
				res.Replaced = append(res.Replaced, ex)
			}
		}
		if !blocked {
			res.Slots = append(res.Slots, c)
		}
	}
	return res, nil
}

// PreviewSlots is F2-T-BlockPreview (and F2-T-Clash when Clashes is non-empty).
func (s *Service) PreviewSlots(ctx context.Context, teacherID int64, in SlotRunInput) (SlotRunResult, error) {
	var res SlotRunResult
	err := s.tx(ctx, func(tx store.Store) error {
		var err error
		res, err = s.planRun(ctx, tx, teacherID, in)
		return err
	})
	return res, err
}

// CreateSlots publishes the run. Empty slots in the way are replaced; booked ones are kept and those times skipped.
func (s *Service) CreateSlots(ctx context.Context, teacherID int64, in SlotRunInput) (SlotRunResult, error) {
	var res SlotRunResult
	err := s.tx(ctx, func(tx store.Store) error {
		u, err := tx.GetUser(ctx, teacherID)
		if err != nil {
			return err
		}
		if u.Status != d.StatusActive {
			return d.Invalid("your teacher account isn't approved yet")
		}
		if err := tx.Lock(ctx, fmt.Sprintf("teacher:%d", teacherID)); err != nil {
			return err
		}
		res, err = s.planRun(ctx, tx, teacherID, in)
		if err != nil {
			return err
		}
		for _, r := range res.Replaced {
			r.Status = d.SlotCancelled
			if err := tx.UpdateSlot(ctx, r); err != nil {
				return err
			}
		}
		for i := range res.Slots {
			if err := tx.CreateSlot(ctx, &res.Slots[i]); err != nil {
				return err
			}
		}
		return nil
	})
	return res, err
}

type SlotView struct {
	d.Slot
	Bookings  []BookingView `json:"bookings"`
	SeatsLeft int           `json:"seats_left"`
}

// Calendar is F2-T-Calendar: the teacher's slots with who is booked.
func (s *Service) Calendar(ctx context.Context, teacherID int64, from, to time.Time) ([]SlotView, error) {
	slots, err := s.st.ListSlots(ctx, store.SlotFilter{TeacherID: teacherID, From: from, To: to, Status: d.SlotOpen})
	if err != nil {
		return nil, err
	}
	return s.slotViews(ctx, slots)
}

func (s *Service) slotViews(ctx context.Context, slots []d.Slot) ([]SlotView, error) {
	out := make([]SlotView, 0, len(slots))
	for _, sl := range slots {
		bs, err := s.st.ListBookings(ctx, store.BookingFilter{SlotID: sl.ID})
		if err != nil {
			return nil, err
		}
		var holding []d.Booking
		for _, b := range bs {
			if b.Status.HoldsSeat() {
				holding = append(holding, b)
			}
		}
		views, err := s.viewBookings(ctx, holding)
		if err != nil {
			return nil, err
		}
		out = append(out, SlotView{Slot: sl, Bookings: views, SeatsLeft: max(0, sl.Seats-len(holding))})
	}
	return out, nil
}

// OpenSlots lists a teacher's future slots with free seats (for booking screens).
func (s *Service) OpenSlots(ctx context.Context, teacherID int64, from, to time.Time) ([]SlotView, error) {
	if from.Before(s.now()) {
		from = s.now()
	}
	all, err := s.Calendar(ctx, teacherID, from, to)
	if err != nil {
		return nil, err
	}
	out := []SlotView{}
	for _, v := range all {
		if v.SeatsLeft > 0 {
			v.Bookings = nil // students don't see each other
			out = append(out, v)
		}
	}
	return out, nil
}

// SlotEdit is F2-T-EditScope.
type SlotEdit struct {
	Scope  string `json:"scope"` // one | following
	Cancel bool   `json:"cancel"`
	Date   string `json:"date"`  // new date for the tapped slot (optional)
	Start  string `json:"start"` // new start time HH:MM (optional)
	End    string `json:"end"`   // new end time HH:MM (optional)
}

type Affected struct {
	Slot     d.Slot        `json:"slot"`
	NewStart *time.Time    `json:"new_start,omitempty"`
	Students []BookingView `json:"students"`
}

type SlotEditResult struct {
	Affected   []Affected      `json:"affected"`
	CountsAs   int             `json:"counts_as"` // changes used: 1 if any booked slot changes, else 0
	Allowance  ChangeAllowance `json:"allowance"`
	NeedsAdmin bool            `json:"needs_admin"`
	Applied    bool            `json:"applied"`
	Request    *d.Request      `json:"request,omitempty"`
}

func slotEditFromPayload(p map[string]any) (SlotEdit, error) {
	var e SlotEdit
	raw, err := json.Marshal(p["edit"])
	if err != nil {
		return e, err
	}
	return e, json.Unmarshal(raw, &e)
}

type plannedChange struct {
	slot       d.Slot
	start, end time.Time
	bookings   []d.Booking
}

// planEdit resolves the target slots and their new times.
func (s *Service) planEdit(ctx context.Context, tx store.Store, teacherID, slotID int64, e SlotEdit) ([]plannedChange, error) {
	sl, err := tx.GetSlot(ctx, slotID)
	if err != nil || sl.TeacherID != teacherID {
		return nil, d.ErrNotFound
	}
	if sl.Status != d.SlotOpen {
		return nil, d.Invalid("this slot is already cancelled")
	}
	if !sl.StartsAt.After(s.now()) {
		return nil, d.ErrSlotPast
	}
	local := sl.StartsAt.In(s.loc)
	targets := []d.Slot{sl}
	switch e.Scope {
	case "", "one":
	case "following":
		// "This and following" = later slots of the same run on the same weekday at the same time.
		if sl.SeriesID != "" {
			series, err := tx.ListSlots(ctx, store.SlotFilter{TeacherID: teacherID, SeriesID: sl.SeriesID, From: sl.StartsAt, Status: d.SlotOpen})
			if err != nil {
				return nil, err
			}
			targets = targets[:0]
			for _, x := range series {
				xl := x.StartsAt.In(s.loc)
				if xl.Weekday() == local.Weekday() && xl.Format("15:04") == local.Format("15:04") {
					targets = append(targets, x)
				}
			}
		}
	default:
		return nil, d.Invalid("scope must be one or following")
	}
	// New times for the tapped slot; every other target shifts by the same amount.
	newStart, newEnd := sl.StartsAt, sl.EndsAt
	if !e.Cancel {
		day := local
		if e.Date != "" {
			if day, err = s.parseDate(e.Date); err != nil {
				return nil, err
			}
		}
		sh, sm := local.Hour(), local.Minute()
		if e.Start != "" {
			if sh, sm, err = parseClock(e.Start); err != nil {
				return nil, err
			}
		}
		newStart = time.Date(day.Year(), day.Month(), day.Day(), sh, sm, 0, 0, s.loc)
		newEnd = newStart.Add(sl.EndsAt.Sub(sl.StartsAt))
		if e.End != "" {
			eh, em, err := parseClock(e.End)
			if err != nil {
				return nil, err
			}
			newEnd = time.Date(day.Year(), day.Month(), day.Day(), eh, em, 0, 0, s.loc)
		}
		if !newEnd.After(newStart) {
			return nil, d.Invalid("the end time must be after the start time")
		}
		if !newStart.After(s.now()) {
			return nil, d.Invalid("the new time is in the past")
		}
	}
	shift, length := newStart.Sub(sl.StartsAt), newEnd.Sub(newStart)
	var out []plannedChange
	for _, t := range targets {
		bs, err := tx.ListBookings(ctx, store.BookingFilter{SlotID: t.ID})
		if err != nil {
			return nil, err
		}
		pc := plannedChange{slot: t}
		for _, b := range bs {
			if b.Status == d.BookingPending || b.Status == d.BookingConfirmed {
				pc.bookings = append(pc.bookings, b)
			}
		}
		if !e.Cancel {
			pc.start = t.StartsAt.Add(shift)
			pc.end = pc.start.Add(length)
		}
		out = append(out, pc)
	}
	return out, nil
}

// EditSlot changes or cancels a slot (one, or this and following). Changes to empty slots are free.
// A change that touches booked students counts once against the teacher's monthly limit;
// past the limit it waits for the admin (F2-T-Pending). With dryRun nothing is written (F2-T-Review).
func (s *Service) EditSlot(ctx context.Context, teacherID, slotID int64, e SlotEdit, dryRun bool) (SlotEditResult, error) {
	var res SlotEditResult
	err := s.tx(ctx, func(tx store.Store) error {
		if err := tx.Lock(ctx, fmt.Sprintf("teacher:%d", teacherID)); err != nil {
			return err
		}
		plan, err := s.planEdit(ctx, tx, teacherID, slotID, e)
		if err != nil {
			return err
		}
		for _, pc := range plan {
			views, err := s.viewBookings(ctx, pc.bookings)
			if err != nil {
				return err
			}
			a := Affected{Slot: pc.slot, Students: views}
			if !e.Cancel {
				a.NewStart = ptr(pc.start)
			}
			if len(pc.bookings) > 0 {
				res.CountsAs = 1
			}
			res.Affected = append(res.Affected, a)
		}
		set, err := s.settings(ctx, tx)
		if err != nil {
			return err
		}
		res.Allowance.Limit = set.ChangeLimit
		if res.Allowance.Used, res.Allowance.Left, err = s.changesLeft(ctx, tx, teacherID); err != nil {
			return err
		}
		res.NeedsAdmin = res.CountsAs > 0 && res.Allowance.Left == 0
		if dryRun {
			return nil
		}
		if res.NeedsAdmin {
			kind := d.ReqSlotEdit
			if e.Cancel {
				kind = d.ReqSlotCancel
			}
			r := d.Request{Kind: kind, Status: d.ReqPending, RequesterID: teacherID, ApproverRole: d.RoleAdmin,
				SlotID: ptr(slotID), Payload: map[string]any{"edit": e}, CreatedAt: s.now()}
			if err := tx.CreateRequest(ctx, &r); err != nil {
				return err
			}
			res.Request = &r
			return s.notifyAdmins(ctx, tx, "over_limit", "Over-limit slot change", "A teacher asked to change booked slots past the monthly limit")
		}
		if res.CountsAs > 0 {
			if err := s.recordChange(ctx, tx, teacherID, "slot"); err != nil {
				return err
			}
			res.Allowance.Used++
			res.Allowance.Left--
		}
		if _, err := s.applyPlannedEdit(ctx, tx, teacherID, plan, e.Cancel); err != nil {
			return err
		}
		res.Applied = true
		return nil
	})
	return res, err
}

// applySlotEdit re-plans and applies an edit (used when the admin approves it later).
func (s *Service) applySlotEdit(ctx context.Context, tx store.Store, teacherID, slotID int64, e SlotEdit) (int, error) {
	plan, err := s.planEdit(ctx, tx, teacherID, slotID, e)
	if err != nil {
		return 0, err
	}
	return s.applyPlannedEdit(ctx, tx, teacherID, plan, e.Cancel)
}

func (s *Service) applyPlannedEdit(ctx context.Context, tx store.Store, teacherID int64, plan []plannedChange, cancel bool) (int, error) {
	moving := map[int64]bool{}
	for _, pc := range plan {
		moving[pc.slot.ID] = true
	}
	for _, pc := range plan {
		sl := pc.slot
		if cancel {
			sl.Status = d.SlotCancelled
			if err := tx.UpdateSlot(ctx, sl); err != nil {
				return 0, err
			}
			for _, b := range pc.bookings {
				b.Status, b.CountsToBudget = d.BookingCancelled, false
				if err := tx.UpdateBooking(ctx, b); err != nil {
					return 0, err
				}
				if err := s.notify(ctx, tx, b.StudentID, "slot_cancelled", "Your teacher cancelled a class",
					s.fmtWhen(b.StartsAt)+" is cancelled and won't count. Pick a new time from Make-up."); err != nil {
					return 0, err
				}
			}
			continue
		}
		// A moved slot can't land on another booked slot; empty ones in the way are replaced.
		others, err := tx.ListSlots(ctx, store.SlotFilter{TeacherID: teacherID, From: pc.start.Add(-24 * time.Hour), To: pc.end, Status: d.SlotOpen})
		if err != nil {
			return 0, err
		}
		for _, o := range others {
			if moving[o.ID] || !o.Overlaps(pc.start, pc.end) {
				continue
			}
			n, err := s.seatsTaken(ctx, tx, o.ID)
			if err != nil {
				return 0, err
			}
			if n > 0 {
				return 0, d.Invalid("the new time clashes with a booked slot at " + s.fmtWhen(o.StartsAt))
			}
			o.Status = d.SlotCancelled
			if err := tx.UpdateSlot(ctx, o); err != nil {
				return 0, err
			}
		}
		old := sl.StartsAt
		sl.StartsAt, sl.EndsAt = pc.start, pc.end
		if err := tx.UpdateSlot(ctx, sl); err != nil {
			return 0, err
		}
		for _, b := range pc.bookings {
			b.StartsAt, b.EndsAt = pc.start, pc.end
			if err := tx.UpdateBooking(ctx, b); err != nil {
				return 0, err
			}
			if err := s.notify(ctx, tx, b.StudentID, "slot_moved", "Your class moved",
				s.fmtWhen(old)+" → "+s.fmtWhen(pc.start)+". If that doesn't work, cancel it and book a make-up."); err != nil {
				return 0, err
			}
		}
	}
	return len(plan), nil
}

type MonthSummary struct {
	Month       string          `json:"month"`
	Slots       int             `json:"slots"`
	BookedSeats int             `json:"booked_seats"`
	OpenSeats   int             `json:"open_seats"`
	Allowance   ChangeAllowance `json:"allowance"`
}

// TeacherMonth is F2-T-Monthly.
func (s *Service) TeacherMonth(ctx context.Context, teacherID int64, month time.Time) (MonthSummary, error) {
	from, to := s.monthRange(month)
	views, err := s.Calendar(ctx, teacherID, from, to)
	if err != nil {
		return MonthSummary{}, err
	}
	m := MonthSummary{Month: from.Format("2006-01"), Slots: len(views)}
	for _, v := range views {
		m.BookedSeats += len(v.Bookings)
		m.OpenSeats += v.SeatsLeft
	}
	m.Allowance, err = s.Allowance(ctx, teacherID)
	return m, err
}
