package service

import (
	"context"
	"slices"
	"strings"
	"time"

	d "github.com/anchor54/scheduling-app/backend/internal/domain"
	"github.com/anchor54/scheduling-app/backend/internal/store"
)

type Budget struct {
	Used  int `json:"used"`
	Total int `json:"total"`
}

type StudentHome struct {
	Name           string        `json:"name"`
	Status         d.UserStatus  `json:"status"`
	Paused         bool          `json:"paused"`
	Budget         Budget        `json:"budget"`
	NextClass      *BookingView  `json:"next_class"`
	Upcoming       []BookingView `json:"upcoming"`
	Tasks          []d.Task      `json:"tasks"`
	UnpaidInvoices []d.Invoice   `json:"unpaid_invoices"`
	Unread         int           `json:"unread_notifications"`
}

// StudentHome is S-Home (or S-Paused when the fee is overdue).
func (s *Service) StudentHome(ctx context.Context, studentID int64) (StudentHome, error) {
	var h StudentHome
	u, err := s.st.GetUser(ctx, studentID)
	if err != nil {
		return h, err
	}
	h.Name, h.Status, h.Paused = u.Name, u.Status, u.Status == d.StatusPaused
	err = s.tx(ctx, func(tx store.Store) error {
		var err error
		if h.Budget.Used, err = s.budgetUsed(ctx, tx, studentID, s.now()); err != nil {
			return err
		}
		h.Budget.Total, err = s.budgetTotal(ctx, tx, studentID)
		return err
	})
	if err != nil {
		return h, err
	}
	now := s.now()
	bs, err := s.st.ListBookings(ctx, store.BookingFilter{StudentID: studentID, From: now, To: now.AddDate(0, 0, 14),
		Statuses: []d.BookingStatus{d.BookingPending, d.BookingConfirmed}})
	if err != nil {
		return h, err
	}
	if h.Upcoming, err = s.viewBookings(ctx, bs); err != nil {
		return h, err
	}
	for i := range h.Upcoming {
		if h.Upcoming[i].Status == d.BookingConfirmed {
			h.NextClass = &h.Upcoming[i]
			break
		}
	}
	tasks, err := s.st.ListTasks(ctx, store.TaskFilter{StudentID: studentID})
	if err != nil {
		return h, err
	}
	h.Tasks = []d.Task{}
	for _, t := range tasks {
		if !t.Done {
			h.Tasks = append(h.Tasks, t)
		}
	}
	if h.UnpaidInvoices, err = s.st.ListInvoices(ctx, store.InvoiceFilter{StudentID: studentID, Unpaid: true}); err != nil {
		return h, err
	}
	ns, err := s.st.ListNotifications(ctx, studentID, 100)
	for _, n := range ns {
		if n.ReadAt == nil {
			h.Unread++
		}
	}
	return h, err
}

type HistoryView struct {
	Sessions  []BookingView `json:"sessions"`
	Attended  int           `json:"attended"`
	Missed    int           `json:"missed"`
	Cancelled int           `json:"cancelled"`
	// Makeupable lists classes that can still be made up: missed, or cancelled by the teacher, with no make-up yet.
	Makeupable []int64 `json:"makeupable"`
}

// StudentHistory is S-History; a missed class links to "Book make-up".
func (s *Service) StudentHistory(ctx context.Context, studentID int64) (HistoryView, error) {
	var h HistoryView
	bs, err := s.st.ListBookings(ctx, store.BookingFilter{StudentID: studentID, To: s.now(),
		Statuses: []d.BookingStatus{d.BookingAttended, d.BookingMissed, d.BookingCancelled, d.BookingConfirmed}})
	if err != nil {
		return h, err
	}
	slices.Reverse(bs)
	for _, b := range bs {
		switch b.Status {
		case d.BookingAttended:
			h.Attended++
		case d.BookingMissed:
			h.Missed++
		case d.BookingCancelled:
			h.Cancelled++
		}
	}
	h.Makeupable = []int64{}
	for _, b := range bs {
		if b.Status != d.BookingMissed && b.Status != d.BookingCancelled {
			continue
		}
		ok, err := s.makeupEligible(ctx, s.st, b)
		if err != nil {
			return h, err
		}
		if !ok {
			continue
		}
		prior, err := s.st.ListBookings(ctx, store.BookingFilter{MakeupFor: b.ID})
		if err != nil {
			return h, err
		}
		taken := false
		for _, p := range prior {
			taken = taken || (p.Status != d.BookingDeclined && p.Status != d.BookingCancelled)
		}
		if !taken {
			h.Makeupable = append(h.Makeupable, b.ID)
		}
	}
	h.Sessions, err = s.viewBookings(ctx, bs)
	return h, err
}

type TeacherToday struct {
	Date            string       `json:"date"`
	NextClass       *BookingView `json:"next_class"`
	PendingRequests int          `json:"pending_requests"`
	OpenSeats       int          `json:"open_seats"`
	Timeline        []SlotView   `json:"timeline"`
}

// TeacherToday is T-Today.
func (s *Service) TeacherToday(ctx context.Context, teacherID int64, day time.Time) (TeacherToday, error) {
	from, to := s.dayRange(day)
	t := TeacherToday{Date: from.Format("2006-01-02")}
	views, err := s.Calendar(ctx, teacherID, from, to)
	if err != nil {
		return t, err
	}
	t.Timeline = views
	now := s.now()
	for _, v := range views {
		if v.StartsAt.After(now) {
			t.OpenSeats += v.SeatsLeft
		}
	}
	upcoming, err := s.st.ListBookings(ctx, store.BookingFilter{TeacherID: teacherID, From: now, To: now.AddDate(0, 0, 30),
		Statuses: []d.BookingStatus{d.BookingConfirmed}})
	if err != nil {
		return t, err
	}
	if len(upcoming) > 0 {
		v, err := s.viewBookings(ctx, upcoming[:1])
		if err != nil {
			return t, err
		}
		t.NextClass = &v[0]
	}
	inbox, err := s.TeacherInbox(ctx, teacherID)
	if err != nil {
		return t, err
	}
	t.PendingRequests = len(inbox.Bookings) + len(inbox.Plans) + len(inbox.Requests)
	return t, nil
}

type TeacherInbox struct {
	Bookings []BookingView  `json:"bookings"` // trials, make-ups, paid extras
	Plans    []d.WeeklyPlan `json:"plans"`
	Requests []d.Request    `json:"requests"` // reschedules
}

// TeacherInbox is T-Requests.
func (s *Service) TeacherInbox(ctx context.Context, teacherID int64) (TeacherInbox, error) {
	var in TeacherInbox
	bs, err := s.st.ListBookings(ctx, store.BookingFilter{TeacherID: teacherID, From: s.now(), Statuses: []d.BookingStatus{d.BookingPending}})
	if err != nil {
		return in, err
	}
	if in.Bookings, err = s.viewBookings(ctx, bs); err != nil {
		return in, err
	}
	if in.Plans, err = s.st.ListPlans(ctx, store.PlanFilter{TeacherID: teacherID, Statuses: []d.PlanStatus{d.PlanPending}}); err != nil {
		return in, err
	}
	in.Requests, err = s.st.ListRequests(ctx, store.RequestFilter{ApproverRole: d.RoleTeacher, ApproverID: teacherID, Statuses: []d.RequestStatus{d.ReqPending}})
	return in, err
}

type StudentSummary struct {
	User      d.User           `json:"user"`
	Profile   d.StudentProfile `json:"profile"`
	NextClass *time.Time       `json:"next_class"`
	Budget    Budget           `json:"budget"`
	Missed    int              `json:"missed"`
}

func (s *Service) summarise(ctx context.Context, u d.User, teacherID int64) (StudentSummary, error) {
	sum := StudentSummary{User: u}
	err := s.tx(ctx, func(tx store.Store) error {
		var err error
		if sum.Profile, err = tx.GetStudentProfile(ctx, u.ID); err != nil {
			return err
		}
		sum.Budget.Total = sum.Profile.MonthlyBudget
		sum.Budget.Used, err = s.budgetUsed(ctx, tx, u.ID, s.now())
		return err
	})
	if err != nil {
		return sum, err
	}
	f := store.BookingFilter{StudentID: u.ID, TeacherID: teacherID}
	bs, err := s.st.ListBookings(ctx, f)
	if err != nil {
		return sum, err
	}
	for _, b := range bs {
		if b.Status == d.BookingMissed {
			sum.Missed++
		}
		if sum.NextClass == nil && b.Status == d.BookingConfirmed && b.StartsAt.After(s.now()) {
			sum.NextClass = ptr(b.StartsAt)
		}
	}
	return sum, nil
}

// TeacherStudents is T-Students: everyone with a booking with this teacher.
func (s *Service) TeacherStudents(ctx context.Context, teacherID int64) ([]StudentSummary, error) {
	bs, err := s.st.ListBookings(ctx, store.BookingFilter{TeacherID: teacherID})
	if err != nil {
		return nil, err
	}
	seen := map[int64]bool{}
	out := []StudentSummary{}
	for _, b := range bs {
		if seen[b.StudentID] || b.Status == d.BookingDeclined {
			continue
		}
		seen[b.StudentID] = true
		u, err := s.st.GetUser(ctx, b.StudentID)
		if err != nil {
			return nil, err
		}
		sum, err := s.summarise(ctx, u, teacherID)
		if err != nil {
			return nil, err
		}
		out = append(out, sum)
	}
	slices.SortFunc(out, func(a, b StudentSummary) int { return strings.Compare(a.User.Name, b.User.Name) })
	return out, nil
}

type StudentDetail struct {
	StudentSummary
	Upcoming []BookingView  `json:"upcoming"`
	Tasks    []d.Task       `json:"tasks"`
	Plans    []d.WeeklyPlan `json:"plans"`
	Invoices []d.Invoice    `json:"invoices,omitempty"`
}

// StudentDetail is T-Student (teacher view, scoped to that teacher) and Ad-Student (teacherID = 0).
func (s *Service) StudentDetail(ctx context.Context, a Actor, studentID int64) (StudentDetail, error) {
	var out StudentDetail
	u, err := s.st.GetUser(ctx, studentID)
	if err != nil || u.Role != d.RoleStudent {
		return out, d.ErrNotFound
	}
	scope := int64(0)
	if a.Role == d.RoleTeacher {
		scope = a.ID
		bs, err := s.st.ListBookings(ctx, store.BookingFilter{StudentID: studentID, TeacherID: a.ID})
		if err != nil {
			return out, err
		}
		if len(bs) == 0 {
			return out, d.ErrNotFound
		}
	}
	if out.StudentSummary, err = s.summarise(ctx, u, scope); err != nil {
		return out, err
	}
	bs, err := s.st.ListBookings(ctx, store.BookingFilter{StudentID: studentID, TeacherID: scope, From: s.now(),
		Statuses: []d.BookingStatus{d.BookingPending, d.BookingConfirmed}})
	if err != nil {
		return out, err
	}
	if out.Upcoming, err = s.viewBookings(ctx, bs); err != nil {
		return out, err
	}
	if out.Tasks, err = s.st.ListTasks(ctx, store.TaskFilter{StudentID: studentID, TeacherID: scope}); err != nil {
		return out, err
	}
	if out.Plans, err = s.st.ListPlans(ctx, store.PlanFilter{StudentID: studentID, TeacherID: scope}); err != nil {
		return out, err
	}
	if a.Role == d.RoleAdmin {
		out.Invoices, err = s.st.ListInvoices(ctx, store.InvoiceFilter{StudentID: studentID})
	}
	return out, err
}

// --- catalog for new students (N-Instrument, N-Teachers, N-Profile) ---

type InstrumentInfo struct {
	Name     string `json:"name"`
	Teachers int    `json:"teachers"`
}

var StudioInstruments = []string{"Piano", "Guitar", "Violin", "Vocals", "Drums"}

func (s *Service) Instruments(ctx context.Context) ([]InstrumentInfo, error) {
	teachers, err := s.Teachers(ctx, "", "")
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	names := slices.Clone(StudioInstruments)
	for _, t := range teachers {
		for _, i := range t.Profile.Instruments {
			if !slices.Contains(names, i) {
				names = append(names, i)
			}
			counts[i]++
		}
	}
	out := make([]InstrumentInfo, 0, len(names))
	for _, n := range names {
		out = append(out, InstrumentInfo{Name: n, Teachers: counts[n]})
	}
	return out, nil
}

type TeacherCard struct {
	ID       int64            `json:"id"`
	Name     string           `json:"name"`
	Profile  d.TeacherProfile `json:"profile"`
	NextFree *time.Time       `json:"next_free"`
}

// Teachers lists active teachers, optionally by instrument and style, with their next free slot.
func (s *Service) Teachers(ctx context.Context, instrument, style string) ([]TeacherCard, error) {
	us, err := s.st.ListUsers(ctx, store.UserFilter{Role: d.RoleTeacher, Status: []d.UserStatus{d.StatusActive}})
	if err != nil {
		return nil, err
	}
	out := []TeacherCard{}
	for _, u := range us {
		p, err := s.st.GetTeacherProfile(ctx, u.ID)
		if err != nil {
			return nil, err
		}
		if instrument != "" && !containsFold(p.Instruments, instrument) {
			continue
		}
		if style != "" && !containsFold(p.Styles, style) {
			continue
		}
		card := TeacherCard{ID: u.ID, Name: u.Name, Profile: p}
		open, err := s.OpenSlots(ctx, u.ID, s.now(), s.now().AddDate(0, 0, 30))
		if err != nil {
			return nil, err
		}
		if len(open) > 0 {
			card.NextFree = ptr(open[0].StartsAt)
		}
		out = append(out, card)
	}
	return out, nil
}

func (s *Service) Teacher(ctx context.Context, id int64) (TeacherCard, error) {
	u, err := s.st.GetUser(ctx, id)
	if err != nil || u.Role != d.RoleTeacher || u.Status != d.StatusActive {
		return TeacherCard{}, d.ErrNotFound
	}
	p, err := s.st.GetTeacherProfile(ctx, id)
	if err != nil {
		return TeacherCard{}, err
	}
	card := TeacherCard{ID: u.ID, Name: u.Name, Profile: p}
	open, err := s.OpenSlots(ctx, u.ID, s.now(), s.now().AddDate(0, 0, 30))
	if err == nil && len(open) > 0 {
		card.NextFree = ptr(open[0].StartsAt)
	}
	return card, err
}

// DemoTeachers lists teachers the student has taken a demo with (the only ones offered for weekly classes).
func (s *Service) DemoTeachers(ctx context.Context, studentID int64) ([]TeacherCard, error) {
	all, err := s.Teachers(ctx, "", "")
	if err != nil {
		return nil, err
	}
	out := []TeacherCard{}
	for _, t := range all {
		ok, err := s.hadDemo(ctx, s.st, studentID, t.ID)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, t)
		}
	}
	return out, nil
}

func containsFold(list []string, v string) bool {
	for _, x := range list {
		if strings.EqualFold(x, v) {
			return true
		}
	}
	return false
}

func (s *Service) Notifications(ctx context.Context, userID int64) ([]d.Notification, error) {
	return s.st.ListNotifications(ctx, userID, 100)
}

func (s *Service) MarkRead(ctx context.Context, userID, id int64) error {
	return s.st.MarkNotificationRead(ctx, userID, id, s.now())
}
