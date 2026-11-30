package service

import (
	"context"
	"sort"
	"time"

	d "github.com/anchor54/scheduling-app/backend/internal/domain"
	"github.com/anchor54/scheduling-app/backend/internal/store"
)

// PlanHorizon is how far ahead weekly classes are placed on the calendar.
const PlanHorizon = 28 * 24 * time.Hour

type PlanInput struct {
	TeacherID int64        `json:"teacher_id"`
	Pattern   []d.PlanSlot `json:"pattern"`
	StartDate string       `json:"start_date"`
}

// PlanDate is one class a weekly pattern produces (F1-S-Review / F3-S-WReview).
type PlanDate struct {
	StartsAt time.Time `json:"starts_at"`
	SlotID   int64     `json:"slot_id,omitempty"`
	// ok | no_slot | full | over_budget
	Status string `json:"status"`
}

type PlanPreview struct {
	Dates       []PlanDate `json:"dates"`
	BudgetUsed  int        `json:"budget_used"`
	BudgetTotal int        `json:"budget_total"`
	Scheduled   int        `json:"scheduled"`
}

// slotIndex maps "YYYY-MM-DD HH:MM" (studio time) to the teacher's open slot at that time.
func (s *Service) slotIndex(ctx context.Context, tx store.Store, teacherID int64, from, to time.Time) (map[string]d.Slot, error) {
	slots, err := tx.ListSlots(ctx, store.SlotFilter{TeacherID: teacherID, From: from, To: to, Status: d.SlotOpen})
	if err != nil {
		return nil, err
	}
	idx := make(map[string]d.Slot, len(slots))
	for _, sl := range slots {
		idx[sl.StartsAt.In(s.loc).Format("2006-01-02 15:04")] = sl
	}
	return idx, nil
}

// patternDates lists every local datetime in [from, to) that matches the pattern.
func (s *Service) patternDates(pattern []d.PlanSlot, from, to time.Time) []time.Time {
	var out []time.Time
	day := time.Date(from.In(s.loc).Year(), from.In(s.loc).Month(), from.In(s.loc).Day(), 0, 0, 0, 0, s.loc)
	for ; day.Before(to); day = day.AddDate(0, 0, 1) {
		for _, p := range pattern {
			if int(day.Weekday()) != p.Weekday {
				continue
			}
			h, m, _ := parseClock(p.Time)
			t := time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, s.loc)
			if !t.Before(from) && t.Before(to) {
				out = append(out, t)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	return out
}

// PreviewPlan shows the rest of the start month: which dates get a class and which are skipped.
func (s *Service) PreviewPlan(ctx context.Context, studentID int64, in PlanInput) (PlanPreview, error) {
	if err := validatePattern(in.Pattern); err != nil {
		return PlanPreview{}, err
	}
	start, err := s.planStart(in.StartDate)
	if err != nil {
		return PlanPreview{}, err
	}
	_, monthEnd := s.monthRange(start)
	var pv PlanPreview
	err = s.tx(ctx, func(tx store.Store) error {
		used, err := s.budgetUsed(ctx, tx, studentID, start)
		if err != nil {
			return err
		}
		total, err := s.budgetTotal(ctx, tx, studentID)
		if err != nil {
			return err
		}
		// Classes from the student's current weekly plan after the start date will be replaced.
		replaced, err := s.futurePlanBookings(ctx, tx, studentID, start, monthEnd)
		if err != nil {
			return err
		}
		used -= replaced
		pv.BudgetTotal = total
		idx, err := s.slotIndex(ctx, tx, in.TeacherID, start, monthEnd)
		if err != nil {
			return err
		}
		for _, t := range s.patternDates(in.Pattern, start, monthEnd) {
			pd := PlanDate{StartsAt: t}
			sl, ok := idx[t.Format("2006-01-02 15:04")]
			switch {
			case !ok:
				pd.Status = "no_slot"
			default:
				pd.SlotID = sl.ID
				taken, err := s.seatsTaken(ctx, tx, sl.ID)
				if err != nil {
					return err
				}
				switch {
				case taken >= sl.Seats:
					pd.Status = "full"
				case used >= total:
					pd.Status = "over_budget"
				default:
					pd.Status = "ok"
					used++
					pv.Scheduled++
				}
			}
			pv.Dates = append(pv.Dates, pd)
		}
		pv.BudgetUsed = used
		return nil
	})
	return pv, err
}

func (s *Service) futurePlanBookings(ctx context.Context, tx store.Store, studentID int64, from, to time.Time) (int, error) {
	plans, err := tx.ListPlans(ctx, store.PlanFilter{StudentID: studentID, Statuses: []d.PlanStatus{d.PlanAccepted}})
	if err != nil {
		return 0, err
	}
	n := 0
	for _, p := range plans {
		bs, err := tx.ListBookings(ctx, store.BookingFilter{PlanID: p.ID, From: from, To: to, CountsOnly: true})
		if err != nil {
			return 0, err
		}
		n += len(bs)
	}
	return n, nil
}

func (s *Service) planStart(v string) (time.Time, error) {
	now := s.now()
	if v == "" {
		return now, nil
	}
	t, err := s.parseDate(v)
	if err != nil {
		return t, err
	}
	if t.Before(now) {
		return now, nil
	}
	return t, nil
}

// RequestPlan sends a weekly pattern to the teacher (F1-S-Confirm, F3-S-WSent).
// Current weekly classes stay booked until the teacher accepts.
func (s *Service) RequestPlan(ctx context.Context, studentID int64, in PlanInput) (d.WeeklyPlan, error) {
	if err := validatePattern(in.Pattern); err != nil {
		return d.WeeklyPlan{}, err
	}
	start, err := s.planStart(in.StartDate)
	if err != nil {
		return d.WeeklyPlan{}, err
	}
	var plan d.WeeklyPlan
	err = s.tx(ctx, func(tx store.Store) error {
		u, err := s.activeStudent(ctx, tx, studentID)
		if err != nil {
			return err
		}
		ok, err := s.hadDemo(ctx, tx, studentID, in.TeacherID)
		if err != nil {
			return err
		}
		if !ok {
			return d.ErrNoDemo
		}
		idx, err := s.slotIndex(ctx, tx, in.TeacherID, start, start.Add(PlanHorizon))
		if err != nil {
			return err
		}
		for _, p := range in.Pattern {
			found := false
			for _, t := range s.patternDates([]d.PlanSlot{p}, start, start.Add(PlanHorizon)) {
				if _, ok := idx[t.Format("2006-01-02 15:04")]; ok {
					found = true
					break
				}
			}
			if !found {
				return d.Invalid("the teacher has no open slot on " + time.Weekday(p.Weekday).String() + " at " + p.Time)
			}
		}
		// A new request replaces any earlier one still waiting.
		pending, err := tx.ListPlans(ctx, store.PlanFilter{StudentID: studentID, Statuses: []d.PlanStatus{d.PlanPending, d.PlanSuggested}})
		if err != nil {
			return err
		}
		for _, p := range pending {
			p.Status = d.PlanCancelled
			if err := tx.UpdatePlan(ctx, p); err != nil {
				return err
			}
		}
		plan = d.WeeklyPlan{StudentID: studentID, TeacherID: in.TeacherID, Pattern: in.Pattern,
			StartDate: start.In(s.loc).Format("2006-01-02"), Status: d.PlanPending, CreatedAt: s.now()}
		if err := tx.CreatePlan(ctx, &plan); err != nil {
			return err
		}
		return s.notify(ctx, tx, in.TeacherID, "plan_request", "Weekly class request", u.Name+" asked for regular weekly classes")
	})
	return plan, err
}

func (s *Service) ListPlans(ctx context.Context, a Actor) ([]d.WeeklyPlan, error) {
	f := store.PlanFilter{}
	switch a.Role {
	case d.RoleStudent:
		f.StudentID = a.ID
	case d.RoleTeacher:
		f.TeacherID = a.ID
	}
	return s.st.ListPlans(ctx, f)
}

// DecidePlan is the teacher's answer (F1-T-Request): accept, suggest another pattern, or decline.
func (s *Service) DecidePlan(ctx context.Context, teacherID, planID int64, decision string, suggested []d.PlanSlot) (d.WeeklyPlan, error) {
	var plan d.WeeklyPlan
	err := s.tx(ctx, func(tx store.Store) error {
		var err error
		plan, err = tx.GetPlan(ctx, planID)
		if err != nil {
			return err
		}
		if plan.TeacherID != teacherID {
			return d.ErrNotFound
		}
		if plan.Status != d.PlanPending {
			return d.ErrAlreadyDecided
		}
		switch decision {
		case "accept":
			if err := s.acceptPlan(ctx, tx, &plan); err != nil {
				return err
			}
			return s.notify(ctx, tx, plan.StudentID, "plan_accepted", "Weekly classes accepted", "Your weekly classes are on the schedule")
		case "suggest":
			if err := validatePattern(suggested); err != nil {
				return err
			}
			plan.Status, plan.Suggested = d.PlanSuggested, suggested
			if err := tx.UpdatePlan(ctx, plan); err != nil {
				return err
			}
			return s.notify(ctx, tx, plan.StudentID, "plan_suggested", "Your teacher suggested another time", "Open the request to accept or pick again")
		case "decline":
			plan.Status = d.PlanDeclined
			if err := tx.UpdatePlan(ctx, plan); err != nil {
				return err
			}
			return s.notify(ctx, tx, plan.StudentID, "plan_declined", "Weekly request declined", "Pick other times and try again")
		}
		return d.Invalid("decision must be accept, suggest or decline")
	})
	return plan, err
}

// RespondToSuggestion is F1-S-Suggested: the student accepts the teacher's times or drops them.
func (s *Service) RespondToSuggestion(ctx context.Context, studentID, planID int64, accept bool) (d.WeeklyPlan, error) {
	var plan d.WeeklyPlan
	err := s.tx(ctx, func(tx store.Store) error {
		var err error
		plan, err = tx.GetPlan(ctx, planID)
		if err != nil {
			return err
		}
		if plan.StudentID != studentID {
			return d.ErrNotFound
		}
		if plan.Status != d.PlanSuggested {
			return d.ErrAlreadyDecided
		}
		if !accept {
			plan.Status = d.PlanDeclined
			return tx.UpdatePlan(ctx, plan)
		}
		if _, err := s.activeStudent(ctx, tx, studentID); err != nil {
			return err
		}
		plan.Pattern, plan.Suggested = plan.Suggested, nil
		if err := s.acceptPlan(ctx, tx, &plan); err != nil {
			return err
		}
		return s.notify(ctx, tx, plan.TeacherID, "plan_accepted", "Suggestion accepted", "The student accepted your suggested weekly times")
	})
	return plan, err
}

// acceptPlan makes plan the student's weekly plan, retiring the previous one and its future classes.
func (s *Service) acceptPlan(ctx context.Context, tx store.Store, plan *d.WeeklyPlan) error {
	if err := s.lockStudent(ctx, tx, plan.StudentID); err != nil {
		return err
	}
	start, err := s.planStart(plan.StartDate)
	if err != nil {
		return err
	}
	old, err := tx.ListPlans(ctx, store.PlanFilter{StudentID: plan.StudentID, Statuses: []d.PlanStatus{d.PlanAccepted}})
	if err != nil {
		return err
	}
	for _, p := range old {
		if err := s.retirePlan(ctx, tx, p, d.PlanSuperseded, start); err != nil {
			return err
		}
	}
	plan.Status = d.PlanAccepted
	if err := tx.UpdatePlan(ctx, *plan); err != nil {
		return err
	}
	prof, err := tx.GetStudentProfile(ctx, plan.StudentID)
	if err != nil {
		return err
	}
	prof.TeacherID = ptr(plan.TeacherID)
	if err := tx.PutStudentProfile(ctx, prof); err != nil {
		return err
	}
	_, err = s.materialize(ctx, tx, *plan)
	return err
}

// retirePlan ends a plan and cancels its classes from `from` on, giving the classes back.
func (s *Service) retirePlan(ctx context.Context, tx store.Store, p d.WeeklyPlan, status d.PlanStatus, from time.Time) error {
	p.Status = status
	if err := tx.UpdatePlan(ctx, p); err != nil {
		return err
	}
	bs, err := tx.ListBookings(ctx, store.BookingFilter{PlanID: p.ID, From: from,
		Statuses: []d.BookingStatus{d.BookingPending, d.BookingConfirmed}})
	if err != nil {
		return err
	}
	for _, b := range bs {
		b.Status, b.CountsToBudget = d.BookingCancelled, false
		if err := tx.UpdateBooking(ctx, b); err != nil {
			return err
		}
	}
	return nil
}

// materialize books the plan's classes up to PlanHorizon ahead, within each month's budget.
// Dates already handled for this plan (booked or cancelled before) are never rebooked.
func (s *Service) materialize(ctx context.Context, tx store.Store, plan d.WeeklyPlan) (int, error) {
	u, err := tx.GetUser(ctx, plan.StudentID)
	if err != nil || u.Status != d.StatusActive {
		return 0, err
	}
	start, err := s.planStart(plan.StartDate)
	if err != nil {
		return 0, err
	}
	end := s.now().Add(PlanHorizon)
	if !start.Before(end) {
		return 0, nil
	}
	idx, err := s.slotIndex(ctx, tx, plan.TeacherID, start, end)
	if err != nil {
		return 0, err
	}
	existing, err := tx.ListBookings(ctx, store.BookingFilter{PlanID: plan.ID})
	if err != nil {
		return 0, err
	}
	done := map[int64]bool{}
	for _, b := range existing {
		done[b.SlotID] = true
	}
	total, err := s.budgetTotal(ctx, tx, plan.StudentID)
	if err != nil {
		return 0, err
	}
	created := 0
	for _, t := range s.patternDates(plan.Pattern, start, end) {
		sl, ok := idx[t.Format("2006-01-02 15:04")]
		if !ok || done[sl.ID] {
			continue
		}
		used, err := s.budgetUsed(ctx, tx, plan.StudentID, t)
		if err != nil {
			return created, err
		}
		if used >= total {
			continue
		}
		_, err = s.book(ctx, tx, newBooking{student: plan.StudentID, slotID: sl.ID, kind: d.KindWeekly,
			status: d.BookingConfirmed, counts: true, planID: ptr(plan.ID)})
		if err != nil {
			// A full slot or an existing booking just skips that date.
			if skippable(err) {
				continue
			}
			return created, err
		}
		created++
	}
	return created, nil
}

// MaterializeAll tops up every accepted plan; run it daily.
func (s *Service) MaterializeAll(ctx context.Context) (int, error) {
	plans, err := s.st.ListPlans(ctx, store.PlanFilter{Statuses: []d.PlanStatus{d.PlanAccepted}})
	if err != nil {
		return 0, err
	}
	total := 0
	for _, p := range plans {
		err := s.tx(ctx, func(tx store.Store) error {
			if err := s.lockStudent(ctx, tx, p.StudentID); err != nil {
				return err
			}
			n, err := s.materialize(ctx, tx, p)
			total += n
			return err
		})
		if err != nil {
			return total, err
		}
	}
	return total, nil
}
