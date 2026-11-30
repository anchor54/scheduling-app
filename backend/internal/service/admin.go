package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	d "github.com/anchor54/scheduling-app/backend/internal/domain"
	"github.com/anchor54/scheduling-app/backend/internal/store"
)

type Overview struct {
	PendingApprovals int `json:"pending_approvals"`
	Students         int `json:"students"`
	Teachers         int `json:"teachers"`
	Paused           int `json:"paused"`
	ClassesToday     int `json:"classes_today"`
}

// Overview is Ad-Overview.
func (s *Service) Overview(ctx context.Context) (Overview, error) {
	var o Overview
	q, err := s.Approvals(ctx)
	if err != nil {
		return o, err
	}
	o.PendingApprovals = len(q.Applications) + len(q.Requests)
	students, err := s.st.ListUsers(ctx, store.UserFilter{Role: d.RoleStudent, Status: []d.UserStatus{d.StatusActive, d.StatusPaused}})
	if err != nil {
		return o, err
	}
	o.Students = len(students)
	for _, u := range students {
		if u.Status == d.StatusPaused {
			o.Paused++
		}
	}
	teachers, err := s.st.ListUsers(ctx, store.UserFilter{Role: d.RoleTeacher, Status: []d.UserStatus{d.StatusActive}})
	if err != nil {
		return o, err
	}
	o.Teachers = len(teachers)
	from, to := s.dayRange(s.now())
	today, err := s.st.ListBookings(ctx, store.BookingFilter{From: from, To: to,
		Statuses: []d.BookingStatus{d.BookingConfirmed, d.BookingAttended, d.BookingMissed}})
	o.ClassesToday = len(today)
	return o, err
}

type ApplicationView struct {
	d.Application
	User d.User `json:"user"`
}

type ApprovalQueue struct {
	Applications []ApplicationView `json:"applications"`
	Requests     []d.Request       `json:"requests"`
}

// Approvals is Ad-Approvals: enrolments, teacher applications, withdrawals and over-limit changes.
func (s *Service) Approvals(ctx context.Context) (ApprovalQueue, error) {
	var q ApprovalQueue
	apps, err := s.st.ListApplications(ctx, store.ApplicationFilter{Statuses: []d.ApplicationStatus{d.AppSubmitted, d.AppActionNeeded}})
	if err != nil {
		return q, err
	}
	q.Applications = []ApplicationView{}
	for _, a := range apps {
		if a.Kind == d.AppWaitlist {
			continue
		}
		u, err := s.st.GetUser(ctx, a.UserID)
		if err != nil {
			return q, err
		}
		q.Applications = append(q.Applications, ApplicationView{Application: a, User: u})
	}
	q.Requests, err = s.st.ListRequests(ctx, store.RequestFilter{ApproverRole: d.RoleAdmin, Statuses: []d.RequestStatus{d.ReqPending}})
	return q, err
}

func (s *Service) Application(ctx context.Context, id int64) (ApplicationView, error) {
	a, err := s.st.GetApplication(ctx, id)
	if err != nil {
		return ApplicationView{}, err
	}
	u, err := s.st.GetUser(ctx, a.UserID)
	return ApplicationView{Application: a, User: u}, err
}

// DecideApplication is Ad-EnrollReview / Ad-TeacherReview / withdrawals: approve, request_info or decline.
func (s *Service) DecideApplication(ctx context.Context, id int64, decision, message string) (d.Application, error) {
	var app d.Application
	err := s.tx(ctx, func(tx store.Store) error {
		var err error
		app, err = tx.GetApplication(ctx, id)
		if err != nil {
			return err
		}
		if app.Status != d.AppSubmitted && app.Status != d.AppActionNeeded {
			return d.ErrAlreadyDecided
		}
		u, err := tx.GetUser(ctx, app.UserID)
		if err != nil {
			return err
		}
		switch decision {
		case "request_info":
			if strings.TrimSpace(message) == "" {
				return d.Invalid("say what the applicant needs to send")
			}
			app.Status, app.InfoRequest = d.AppActionNeeded, message
			if err := tx.UpdateApplication(ctx, app); err != nil {
				return err
			}
			return s.notify(ctx, tx, u.ID, "action_needed", "The studio needs something from you", message)
		case "decline":
			app.Status, app.DecidedAt = d.AppDeclined, ptr(s.now())
			if err := tx.UpdateApplication(ctx, app); err != nil {
				return err
			}
			switch app.Kind {
			case d.AppEnrollment:
				u.Status = d.StatusProspect
			case d.AppTeacher:
				u.Status = d.StatusRejected
			}
			if err := tx.UpdateUser(ctx, u); err != nil {
				return err
			}
			body := "Your application was declined."
			if message != "" {
				body += " " + message
			}
			return s.notify(ctx, tx, u.ID, "declined", "Application declined", body)
		case "approve":
			app.Status, app.DecidedAt = d.AppApproved, ptr(s.now())
			if err := tx.UpdateApplication(ctx, app); err != nil {
				return err
			}
			return s.approve(ctx, tx, app, u)
		}
		return d.Invalid("decision must be approve, request_info or decline")
	})
	return app, err
}

func (s *Service) approve(ctx context.Context, tx store.Store, app d.Application, u d.User) error {
	switch app.Kind {
	case d.AppEnrollment:
		var in EnrollInput
		raw, _ := json.Marshal(app.Payload)
		if err := json.Unmarshal(raw, &in); err != nil {
			return err
		}
		u.Status = d.StatusActive
		if err := tx.UpdateUser(ctx, u); err != nil {
			return err
		}
		prof, err := tx.GetStudentProfile(ctx, u.ID)
		if err != nil {
			return err
		}
		prof.MonthlyBudget, prof.TeacherID = in.ClassesPerMonth, ptr(in.TeacherID)
		if err := tx.PutStudentProfile(ctx, prof); err != nil {
			return err
		}
		plan := d.WeeklyPlan{StudentID: u.ID, TeacherID: in.TeacherID, Pattern: in.Pattern, StartDate: in.StartDate,
			Status: d.PlanPending, CreatedAt: s.now()}
		if err := tx.CreatePlan(ctx, &plan); err != nil {
			return err
		}
		if err := s.acceptPlan(ctx, tx, &plan); err != nil {
			return err
		}
		if err := s.notify(ctx, tx, in.TeacherID, "new_student", "New student", u.Name+" joined your weekly schedule"); err != nil {
			return err
		}
		return s.notify(ctx, tx, u.ID, "welcome", "Welcome to the studio", "Your enrolment is approved and your first classes are on the schedule")
	case d.AppTeacher:
		u.Status = d.StatusActive
		if err := tx.UpdateUser(ctx, u); err != nil {
			return err
		}
		return s.notify(ctx, tx, u.ID, "welcome", "You're approved", "Publish your slots to start taking students")
	case d.AppWithdrawal:
		return s.withdraw(ctx, tx, u)
	}
	return nil
}

// withdraw ends an account: future classes are cancelled (students) or slots cancelled (teachers).
func (s *Service) withdraw(ctx context.Context, tx store.Store, u d.User) error {
	now := s.now()
	switch u.Role {
	case d.RoleStudent:
		plans, err := tx.ListPlans(ctx, store.PlanFilter{StudentID: u.ID, Statuses: []d.PlanStatus{d.PlanAccepted, d.PlanPending, d.PlanSuggested}})
		if err != nil {
			return err
		}
		for _, p := range plans {
			if err := s.retirePlan(ctx, tx, p, d.PlanCancelled, now); err != nil {
				return err
			}
		}
		bs, err := tx.ListBookings(ctx, store.BookingFilter{StudentID: u.ID, From: now, Statuses: []d.BookingStatus{d.BookingPending, d.BookingConfirmed}})
		if err != nil {
			return err
		}
		for _, b := range bs {
			b.Status, b.CountsToBudget = d.BookingCancelled, false
			if err := tx.UpdateBooking(ctx, b); err != nil {
				return err
			}
		}
	case d.RoleTeacher:
		slots, err := tx.ListSlots(ctx, store.SlotFilter{TeacherID: u.ID, From: now, Status: d.SlotOpen})
		if err != nil {
			return err
		}
		for _, sl := range slots {
			plan, err := s.planEdit(ctx, tx, u.ID, sl.ID, SlotEdit{Cancel: true})
			if err != nil {
				return err
			}
			if _, err := s.applyPlannedEdit(ctx, tx, u.ID, plan, true); err != nil {
				return err
			}
		}
	}
	u.Status = d.StatusWithdrawn
	return tx.UpdateUser(ctx, u)
}

// --- people (Ad-Students, Ad-Teachers, Ad-Limit, Ad-Paused, Ad-Revoke, Ad-EditProfile) ---

func (s *Service) Students(ctx context.Context, status []d.UserStatus) ([]StudentSummary, error) {
	us, err := s.st.ListUsers(ctx, store.UserFilter{Role: d.RoleStudent, Status: status})
	if err != nil {
		return nil, err
	}
	out := make([]StudentSummary, 0, len(us))
	for _, u := range us {
		sum, err := s.summarise(ctx, u, 0)
		if err != nil {
			return nil, err
		}
		out = append(out, sum)
	}
	return out, nil
}

type TeacherAdminView struct {
	TeacherCard
	Status   d.UserStatus `json:"status"`
	Students int          `json:"students"`
}

func (s *Service) AdminTeachers(ctx context.Context) ([]TeacherAdminView, error) {
	us, err := s.st.ListUsers(ctx, store.UserFilter{Role: d.RoleTeacher})
	if err != nil {
		return nil, err
	}
	out := []TeacherAdminView{}
	for _, u := range us {
		p, err := s.st.GetTeacherProfile(ctx, u.ID)
		if err != nil {
			return nil, err
		}
		st, err := s.TeacherStudents(ctx, u.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, TeacherAdminView{TeacherCard: TeacherCard{ID: u.ID, Name: u.Name, Profile: p}, Status: u.Status, Students: len(st)})
	}
	return out, nil
}

// SetBudget is Ad-Limit. Future weekly classes are topped up if the budget grew.
func (s *Service) SetBudget(ctx context.Context, studentID int64, perMonth int) (d.StudentProfile, error) {
	if perMonth < 0 || perMonth > 31 {
		return d.StudentProfile{}, d.Invalid("classes per month must be 0–31")
	}
	var p d.StudentProfile
	err := s.tx(ctx, func(tx store.Store) error {
		var err error
		if p, err = tx.GetStudentProfile(ctx, studentID); err != nil {
			return err
		}
		p.MonthlyBudget = perMonth
		if err := tx.PutStudentProfile(ctx, p); err != nil {
			return err
		}
		plans, err := tx.ListPlans(ctx, store.PlanFilter{StudentID: studentID, Statuses: []d.PlanStatus{d.PlanAccepted}})
		if err != nil {
			return err
		}
		for _, pl := range plans {
			if _, err := s.materialize(ctx, tx, pl); err != nil {
				return err
			}
		}
		return s.notify(ctx, tx, studentID, "budget", "Your plan changed", fmt.Sprintf("You now have %d classes a month", perMonth))
	})
	return p, err
}

// SetPaused pauses or unpauses a student by hand (Ad-Paused).
func (s *Service) SetPaused(ctx context.Context, studentID int64, paused bool) (d.User, error) {
	var u d.User
	err := s.tx(ctx, func(tx store.Store) error {
		var err error
		if u, err = tx.GetUser(ctx, studentID); err != nil {
			return err
		}
		if u.Role != d.RoleStudent {
			return d.Invalid("only students can be paused")
		}
		switch {
		case paused && u.Status == d.StatusActive:
			u.Status = d.StatusPaused
		case !paused && u.Status == d.StatusPaused:
			u.Status = d.StatusActive
		default:
			return nil
		}
		if err := tx.UpdateUser(ctx, u); err != nil {
			return err
		}
		if !paused {
			return s.resumePlans(ctx, tx, studentID)
		}
		return s.notify(ctx, tx, studentID, "paused", "Account paused", "Booking is blocked until your fee is paid")
	})
	return u, err
}

func (s *Service) resumePlans(ctx context.Context, tx store.Store, studentID int64) error {
	plans, err := tx.ListPlans(ctx, store.PlanFilter{StudentID: studentID, Statuses: []d.PlanStatus{d.PlanAccepted}})
	if err != nil {
		return err
	}
	for _, p := range plans {
		if _, err := s.materialize(ctx, tx, p); err != nil {
			return err
		}
	}
	return nil
}

// Revoke removes access immediately (Ad-Revoke), cancelling future classes.
func (s *Service) Revoke(ctx context.Context, userID int64) error {
	return s.tx(ctx, func(tx store.Store) error {
		u, err := tx.GetUser(ctx, userID)
		if err != nil {
			return err
		}
		if u.Role == d.RoleAdmin {
			return d.Invalid("admins can't be revoked here")
		}
		return s.withdraw(ctx, tx, u)
	})
}

// AdminEditProfile is Ad-EditProfile.
func (s *Service) AdminEditProfile(ctx context.Context, userID int64, p ProfilePatch) (Me, error) {
	return s.UpdateProfile(ctx, userID, p)
}

func (s *Service) GetSettings(ctx context.Context) (d.Settings, error) { return s.st.GetSettings(ctx) }

// PutSettings saves studio defaults; a new seat count applies to every future slot.
func (s *Service) PutSettings(ctx context.Context, v d.Settings) (d.Settings, error) {
	if v.SeatsPerSlot < 1 || v.SeatsPerSlot > 20 || v.ChangeLimit < 0 || v.DefaultBudget < 0 || v.CancelNoticeHours < 0 {
		return v, d.Invalid("seats must be 1–20 and limits can't be negative")
	}
	err := s.tx(ctx, func(tx store.Store) error {
		old, err := tx.GetSettings(ctx)
		if err != nil {
			return err
		}
		if err := tx.PutSettings(ctx, v); err != nil {
			return err
		}
		if old.SeatsPerSlot == v.SeatsPerSlot {
			return nil
		}
		slots, err := tx.ListSlots(ctx, store.SlotFilter{From: s.now(), Status: d.SlotOpen})
		if err != nil {
			return err
		}
		for _, sl := range slots {
			taken, err := s.seatsTaken(ctx, tx, sl.ID)
			if err != nil {
				return err
			}
			sl.Seats = max(v.SeatsPerSlot, taken)
			if err := tx.UpdateSlot(ctx, sl); err != nil {
				return err
			}
		}
		return nil
	})
	return v, err
}

// AdminClasses is Ad-Classes / F1-A-Schedules: every class in a range.
func (s *Service) AdminClasses(ctx context.Context, from, to time.Time, teacherID, studentID int64) ([]BookingView, error) {
	bs, err := s.st.ListBookings(ctx, store.BookingFilter{From: from, To: to, TeacherID: teacherID, StudentID: studentID})
	if err != nil {
		return nil, err
	}
	return s.viewBookings(ctx, bs)
}

type CreateClassInput struct {
	StudentID int64         `json:"student_id"`
	SlotID    int64         `json:"slot_id"`
	Kind      d.BookingKind `json:"kind"`
	Counts    *bool         `json:"counts_to_budget"`
}

// CreateClass is Ad-CreateClass: the admin books a student directly, skipping approvals.
func (s *Service) CreateClass(ctx context.Context, in CreateClassInput) (d.Booking, error) {
	if in.Kind == "" {
		in.Kind = d.KindWeekly
	}
	counts := in.Kind != d.KindDemo
	if in.Counts != nil {
		counts = *in.Counts
	}
	var b d.Booking
	err := s.tx(ctx, func(tx store.Store) error {
		if _, err := s.activeStudent(ctx, tx, in.StudentID); err != nil {
			return err
		}
		var err error
		b, err = s.book(ctx, tx, newBooking{student: in.StudentID, slotID: in.SlotID, kind: in.Kind, status: d.BookingConfirmed, counts: counts})
		if err != nil {
			return err
		}
		if err := s.notify(ctx, tx, b.TeacherID, "class_added", "Class added by the studio", s.fmtWhen(b.StartsAt)); err != nil {
			return err
		}
		return s.notify(ctx, tx, b.StudentID, "class_added", "Class added by the studio", s.fmtWhen(b.StartsAt))
	})
	return b, err
}

// AdminCancelClass cancels any class without touching anyone's change limit.
func (s *Service) AdminCancelClass(ctx context.Context, bookingID int64) (d.Booking, error) {
	var b d.Booking
	err := s.tx(ctx, func(tx store.Store) error {
		var err error
		if b, err = tx.GetBooking(ctx, bookingID); err != nil {
			return err
		}
		if b.Status != d.BookingPending && b.Status != d.BookingConfirmed {
			return d.Invalid("this class can't be cancelled")
		}
		b.Status, b.CountsToBudget = d.BookingCancelled, false
		if err := tx.UpdateBooking(ctx, b); err != nil {
			return err
		}
		return s.notify(ctx, tx, b.StudentID, "cancelled", "Class cancelled by the studio", s.fmtWhen(b.StartsAt))
	})
	return b, err
}
