package api

import (
	"net/http"
	"strings"

	d "github.com/anchor54/scheduling-app/backend/internal/domain"
	"github.com/anchor54/scheduling-app/backend/internal/service"
)

const (
	student = d.RoleStudent
	teacher = d.RoleTeacher
	admin   = d.RoleAdmin
)

func (s *Server) routes() {
	svc := s.svc

	s.public("GET /healthz", func(r *http.Request, _ service.Actor) (any, error) { return map[string]string{"status": "ok"}, nil })

	// --- auth & profile ---
	s.public("POST /api/v1/auth/register", func(r *http.Request, _ service.Actor) (any, error) {
		in, err := decode[service.RegisterInput](r)
		if err != nil {
			return nil, err
		}
		return svc.Register(r.Context(), in)
	})
	s.public("POST /api/v1/auth/login", func(r *http.Request, _ service.Actor) (any, error) {
		in, err := decode[struct{ Login, Password string }](r)
		if err != nil {
			return nil, err
		}
		return svc.Login(r.Context(), in.Login, in.Password)
	})
	s.auth("GET /api/v1/me", func(r *http.Request, a service.Actor) (any, error) { return svc.Me(r.Context(), a.ID) })
	s.auth("PATCH /api/v1/me", func(r *http.Request, a service.Actor) (any, error) {
		in, err := decode[service.ProfilePatch](r)
		if err != nil {
			return nil, err
		}
		return svc.UpdateProfile(r.Context(), a.ID, in)
	})
	s.auth("GET /api/v1/me/allowance", func(r *http.Request, a service.Actor) (any, error) { return svc.Allowance(r.Context(), a.ID) }, student, teacher)
	s.auth("GET /api/v1/me/applications", func(r *http.Request, a service.Actor) (any, error) {
		return svc.MyApplications(r.Context(), a.ID)
	})
	s.auth("POST /api/v1/me/applications/{id}/respond", func(r *http.Request, a service.Actor) (any, error) {
		id, err := pathID(r, "id")
		if err != nil {
			return nil, err
		}
		in, err := decode[struct{ Response string }](r)
		if err != nil {
			return nil, err
		}
		return svc.RespondToInfoRequest(r.Context(), a.ID, id, in.Response)
	})
	s.auth("POST /api/v1/me/withdraw", func(r *http.Request, a service.Actor) (any, error) {
		in, err := decode[struct {
			LastClass string `json:"last_class"`
			Reason    string `json:"reason"`
		}](r)
		if err != nil {
			return nil, err
		}
		return svc.RequestWithdrawal(r.Context(), a.ID, in.LastClass, in.Reason)
	}, student, teacher)
	s.auth("GET /api/v1/notifications", func(r *http.Request, a service.Actor) (any, error) { return svc.Notifications(r.Context(), a.ID) })
	s.auth("POST /api/v1/notifications/{id}/read", func(r *http.Request, a service.Actor) (any, error) {
		id, err := pathID(r, "id")
		if err != nil {
			return nil, err
		}
		return nil, svc.MarkRead(r.Context(), a.ID, id)
	})

	// --- catalog (public: new students browse before signing up) ---
	s.public("GET /api/v1/instruments", func(r *http.Request, _ service.Actor) (any, error) { return svc.Instruments(r.Context()) })
	s.public("GET /api/v1/teachers", func(r *http.Request, _ service.Actor) (any, error) {
		q := r.URL.Query()
		return svc.Teachers(r.Context(), q.Get("instrument"), q.Get("style"))
	})
	s.public("GET /api/v1/teachers/{id}", func(r *http.Request, _ service.Actor) (any, error) {
		id, err := pathID(r, "id")
		if err != nil {
			return nil, err
		}
		return svc.Teacher(r.Context(), id)
	})
	s.public("GET /api/v1/teachers/{id}/slots", func(r *http.Request, _ service.Actor) (any, error) {
		id, err := pathID(r, "id")
		if err != nil {
			return nil, err
		}
		from, to, err := s.timeRange(r, 28)
		if err != nil {
			return nil, err
		}
		return svc.OpenSlots(r.Context(), id, from, to)
	})
	s.auth("POST /api/v1/waitlist", func(r *http.Request, a service.Actor) (any, error) {
		in, err := decode[struct{ Instrument string }](r)
		if err != nil {
			return nil, err
		}
		return nil, svc.JoinWaitlist(r.Context(), a.ID, in.Instrument)
	}, student)

	// --- student ---
	s.auth("GET /api/v1/student/home", func(r *http.Request, a service.Actor) (any, error) { return svc.StudentHome(r.Context(), a.ID) }, student)
	s.auth("GET /api/v1/student/history", func(r *http.Request, a service.Actor) (any, error) { return svc.StudentHistory(r.Context(), a.ID) }, student)
	s.auth("GET /api/v1/student/demo-teachers", func(r *http.Request, a service.Actor) (any, error) { return svc.DemoTeachers(r.Context(), a.ID) }, student)
	s.auth("POST /api/v1/student/enrollment", func(r *http.Request, a service.Actor) (any, error) {
		in, err := decode[service.EnrollInput](r)
		if err != nil {
			return nil, err
		}
		return svc.SubmitEnrollment(r.Context(), a.ID, in)
	}, student)
	s.auth("POST /api/v1/student/bookings/demo", func(r *http.Request, a service.Actor) (any, error) {
		in, err := decode[struct {
			SlotID int64 `json:"slot_id"`
		}](r)
		if err != nil {
			return nil, err
		}
		return svc.BookDemo(r.Context(), a.ID, in.SlotID)
	}, student)
	s.auth("POST /api/v1/student/bookings/makeup", func(r *http.Request, a service.Actor) (any, error) {
		in, err := decode[service.MakeupInput](r)
		if err != nil {
			return nil, err
		}
		return svc.BookMakeup(r.Context(), a.ID, in)
	}, student)
	s.auth("POST /api/v1/student/bookings/extra", func(r *http.Request, a service.Actor) (any, error) {
		in, err := decode[struct {
			SlotID int64 `json:"slot_id"`
		}](r)
		if err != nil {
			return nil, err
		}
		return svc.BookExtra(r.Context(), a.ID, in.SlotID)
	}, student)
	s.auth("POST /api/v1/student/bookings/{id}/cancel", func(r *http.Request, a service.Actor) (any, error) {
		id, err := pathID(r, "id")
		if err != nil {
			return nil, err
		}
		return svc.CancelBooking(r.Context(), a.ID, id)
	}, student)
	s.auth("POST /api/v1/student/bookings/{id}/move", func(r *http.Request, a service.Actor) (any, error) {
		id, err := pathID(r, "id")
		if err != nil {
			return nil, err
		}
		in, err := decode[struct {
			SlotID int64 `json:"slot_id"`
		}](r)
		if err != nil {
			return nil, err
		}
		return svc.MoveBooking(r.Context(), a.ID, id, in.SlotID)
	}, student)
	s.auth("POST /api/v1/student/plans/preview", func(r *http.Request, a service.Actor) (any, error) {
		in, err := decode[service.PlanInput](r)
		if err != nil {
			return nil, err
		}
		return svc.PreviewPlan(r.Context(), a.ID, in)
	}, student)
	s.auth("POST /api/v1/student/plans", func(r *http.Request, a service.Actor) (any, error) {
		in, err := decode[service.PlanInput](r)
		if err != nil {
			return nil, err
		}
		return svc.RequestPlan(r.Context(), a.ID, in)
	}, student)
	s.auth("POST /api/v1/student/plans/{id}/suggestion", func(r *http.Request, a service.Actor) (any, error) {
		id, err := pathID(r, "id")
		if err != nil {
			return nil, err
		}
		in, err := decode[struct{ Accept bool }](r)
		if err != nil {
			return nil, err
		}
		return svc.RespondToSuggestion(r.Context(), a.ID, id, in.Accept)
	}, student)
	s.auth("PATCH /api/v1/student/tasks/{id}", func(r *http.Request, a service.Actor) (any, error) {
		id, err := pathID(r, "id")
		if err != nil {
			return nil, err
		}
		in, err := decode[struct{ Done bool }](r)
		if err != nil {
			return nil, err
		}
		return svc.SetTaskDone(r.Context(), a.ID, id, in.Done)
	}, student)
	s.auth("GET /api/v1/student/invoices", func(r *http.Request, a service.Actor) (any, error) { return svc.Invoices(r.Context(), a.ID) }, student)
	s.auth("POST /api/v1/invoices/{id}/pay", func(r *http.Request, a service.Actor) (any, error) {
		id, err := pathID(r, "id")
		if err != nil {
			return nil, err
		}
		return svc.PayInvoice(r.Context(), a, id)
	}, student, admin)

	// --- shared by role ---
	s.auth("GET /api/v1/bookings", func(r *http.Request, a service.Actor) (any, error) {
		from, to, err := s.timeRange(r, 31)
		if err != nil {
			return nil, err
		}
		var statuses []d.BookingStatus
		if v := r.URL.Query().Get("status"); v != "" {
			for _, st := range strings.Split(v, ",") {
				statuses = append(statuses, d.BookingStatus(st))
			}
		}
		return svc.ListBookings(r.Context(), a, from, to, statuses)
	}, student, teacher)
	s.auth("GET /api/v1/bookings/{id}", func(r *http.Request, a service.Actor) (any, error) {
		id, err := pathID(r, "id")
		if err != nil {
			return nil, err
		}
		return svc.GetBooking(r.Context(), a, id)
	})
	s.auth("GET /api/v1/plans", func(r *http.Request, a service.Actor) (any, error) { return svc.ListPlans(r.Context(), a) }, student, teacher)
	s.auth("GET /api/v1/requests", func(r *http.Request, a service.Actor) (any, error) {
		return svc.ListRequests(r.Context(), a, r.URL.Query().Get("pending") == "1")
	})
	s.auth("POST /api/v1/requests/{id}/decide", func(r *http.Request, a service.Actor) (any, error) {
		id, err := pathID(r, "id")
		if err != nil {
			return nil, err
		}
		in, err := decode[struct{ Approve bool }](r)
		if err != nil {
			return nil, err
		}
		return svc.DecideRequest(r.Context(), a, id, in.Approve)
	}, teacher, admin)
	s.auth("GET /api/v1/tasks", func(r *http.Request, a service.Actor) (any, error) {
		return svc.Tasks(r.Context(), a, queryID(r, "student_id"))
	})
	s.auth("GET /api/v1/materials", func(r *http.Request, a service.Actor) (any, error) { return svc.Materials(r.Context(), a) }, student, teacher)
	s.auth("GET /api/v1/students/{id}", func(r *http.Request, a service.Actor) (any, error) {
		id, err := pathID(r, "id")
		if err != nil {
			return nil, err
		}
		return svc.StudentDetail(r.Context(), a, id)
	}, teacher, admin)

	// --- teacher ---
	s.auth("GET /api/v1/teacher/today", func(r *http.Request, a service.Actor) (any, error) {
		from, _, err := s.timeRange(r, 1)
		if err != nil {
			return nil, err
		}
		return svc.TeacherToday(r.Context(), a.ID, from)
	}, teacher)
	s.auth("GET /api/v1/teacher/inbox", func(r *http.Request, a service.Actor) (any, error) { return svc.TeacherInbox(r.Context(), a.ID) }, teacher)
	s.auth("GET /api/v1/teacher/students", func(r *http.Request, a service.Actor) (any, error) { return svc.TeacherStudents(r.Context(), a.ID) }, teacher)
	s.auth("GET /api/v1/teacher/slots", func(r *http.Request, a service.Actor) (any, error) {
		from, to, err := s.timeRange(r, 7)
		if err != nil {
			return nil, err
		}
		return svc.Calendar(r.Context(), a.ID, from, to)
	}, teacher)
	s.auth("GET /api/v1/teacher/month", func(r *http.Request, a service.Actor) (any, error) {
		from, _, err := s.timeRange(r, 1)
		if err != nil {
			return nil, err
		}
		return svc.TeacherMonth(r.Context(), a.ID, from)
	}, teacher)
	s.auth("POST /api/v1/teacher/slots/preview", func(r *http.Request, a service.Actor) (any, error) {
		in, err := decode[service.SlotRunInput](r)
		if err != nil {
			return nil, err
		}
		return svc.PreviewSlots(r.Context(), a.ID, in)
	}, teacher)
	s.auth("POST /api/v1/teacher/slots", func(r *http.Request, a service.Actor) (any, error) {
		in, err := decode[service.SlotRunInput](r)
		if err != nil {
			return nil, err
		}
		return svc.CreateSlots(r.Context(), a.ID, in)
	}, teacher)
	s.auth("PATCH /api/v1/teacher/slots/{id}", func(r *http.Request, a service.Actor) (any, error) {
		id, err := pathID(r, "id")
		if err != nil {
			return nil, err
		}
		in, err := decode[service.SlotEdit](r)
		if err != nil {
			return nil, err
		}
		return svc.EditSlot(r.Context(), a.ID, id, in, r.URL.Query().Get("dry_run") == "1")
	}, teacher)
	s.auth("POST /api/v1/teacher/bookings/{id}/decide", func(r *http.Request, a service.Actor) (any, error) {
		id, err := pathID(r, "id")
		if err != nil {
			return nil, err
		}
		in, err := decode[struct {
			Accept        bool  `json:"accept"`
			SuggestSlotID int64 `json:"suggest_slot_id"`
		}](r)
		if err != nil {
			return nil, err
		}
		return svc.DecideBooking(r.Context(), a.ID, id, in.Accept, in.SuggestSlotID)
	}, teacher)
	s.auth("POST /api/v1/teacher/bookings/{id}/attendance", func(r *http.Request, a service.Actor) (any, error) {
		id, err := pathID(r, "id")
		if err != nil {
			return nil, err
		}
		in, err := decode[struct {
			Status d.BookingStatus `json:"status"`
			Note   string          `json:"note"`
		}](r)
		if err != nil {
			return nil, err
		}
		return svc.MarkAttendance(r.Context(), a.ID, id, in.Status, in.Note)
	}, teacher)
	s.auth("POST /api/v1/teacher/bookings/{id}/note", func(r *http.Request, a service.Actor) (any, error) {
		id, err := pathID(r, "id")
		if err != nil {
			return nil, err
		}
		in, err := decode[struct{ Note string }](r)
		if err != nil {
			return nil, err
		}
		return svc.AddNote(r.Context(), a.ID, id, in.Note)
	}, teacher)
	s.auth("POST /api/v1/teacher/plans/{id}/decide", func(r *http.Request, a service.Actor) (any, error) {
		id, err := pathID(r, "id")
		if err != nil {
			return nil, err
		}
		in, err := decode[struct {
			Decision  string       `json:"decision"`
			Suggested []d.PlanSlot `json:"suggested"`
		}](r)
		if err != nil {
			return nil, err
		}
		return svc.DecidePlan(r.Context(), a.ID, id, in.Decision, in.Suggested)
	}, teacher)
	s.auth("POST /api/v1/teacher/tasks", func(r *http.Request, a service.Actor) (any, error) {
		in, err := decode[[]service.TaskInput](r)
		if err != nil {
			return nil, err
		}
		return svc.AssignTasks(r.Context(), a.ID, in)
	}, teacher)
	s.auth("POST /api/v1/teacher/materials", func(r *http.Request, a service.Actor) (any, error) {
		in, err := decode[service.MaterialInput](r)
		if err != nil {
			return nil, err
		}
		return svc.AddMaterial(r.Context(), a.ID, in)
	}, teacher)
	s.auth("POST /api/v1/teacher/materials/{id}/share", func(r *http.Request, a service.Actor) (any, error) {
		id, err := pathID(r, "id")
		if err != nil {
			return nil, err
		}
		in, err := decode[struct {
			StudentIDs []int64 `json:"student_ids"`
		}](r)
		if err != nil {
			return nil, err
		}
		return svc.ShareMaterial(r.Context(), a.ID, id, in.StudentIDs)
	}, teacher)

	// --- admin ---
	s.auth("GET /api/v1/admin/overview", func(r *http.Request, _ service.Actor) (any, error) { return svc.Overview(r.Context()) }, admin)
	s.auth("GET /api/v1/admin/approvals", func(r *http.Request, _ service.Actor) (any, error) { return svc.Approvals(r.Context()) }, admin)
	s.auth("GET /api/v1/admin/applications/{id}", func(r *http.Request, _ service.Actor) (any, error) {
		id, err := pathID(r, "id")
		if err != nil {
			return nil, err
		}
		return svc.Application(r.Context(), id)
	}, admin)
	s.auth("POST /api/v1/admin/applications/{id}/decide", func(r *http.Request, _ service.Actor) (any, error) {
		id, err := pathID(r, "id")
		if err != nil {
			return nil, err
		}
		in, err := decode[struct{ Decision, Message string }](r)
		if err != nil {
			return nil, err
		}
		return svc.DecideApplication(r.Context(), id, in.Decision, in.Message)
	}, admin)
	s.auth("GET /api/v1/admin/students", func(r *http.Request, _ service.Actor) (any, error) {
		var st []d.UserStatus
		if v := r.URL.Query().Get("status"); v != "" {
			for _, x := range strings.Split(v, ",") {
				st = append(st, d.UserStatus(x))
			}
		}
		return svc.Students(r.Context(), st)
	}, admin)
	s.auth("PATCH /api/v1/admin/users/{id}", func(r *http.Request, _ service.Actor) (any, error) {
		id, err := pathID(r, "id")
		if err != nil {
			return nil, err
		}
		in, err := decode[service.ProfilePatch](r)
		if err != nil {
			return nil, err
		}
		return svc.AdminEditProfile(r.Context(), id, in)
	}, admin)
	s.auth("PUT /api/v1/admin/students/{id}/budget", func(r *http.Request, _ service.Actor) (any, error) {
		id, err := pathID(r, "id")
		if err != nil {
			return nil, err
		}
		in, err := decode[struct {
			ClassesPerMonth int `json:"classes_per_month"`
		}](r)
		if err != nil {
			return nil, err
		}
		return svc.SetBudget(r.Context(), id, in.ClassesPerMonth)
	}, admin)
	s.auth("POST /api/v1/admin/students/{id}/pause", func(r *http.Request, _ service.Actor) (any, error) {
		id, err := pathID(r, "id")
		if err != nil {
			return nil, err
		}
		in, err := decode[struct{ Paused bool }](r)
		if err != nil {
			return nil, err
		}
		return svc.SetPaused(r.Context(), id, in.Paused)
	}, admin)
	s.auth("POST /api/v1/admin/users/{id}/revoke", func(r *http.Request, _ service.Actor) (any, error) {
		id, err := pathID(r, "id")
		if err != nil {
			return nil, err
		}
		return nil, svc.Revoke(r.Context(), id)
	}, admin)
	s.auth("GET /api/v1/admin/teachers", func(r *http.Request, _ service.Actor) (any, error) { return svc.AdminTeachers(r.Context()) }, admin)
	s.auth("GET /api/v1/admin/teachers/{id}/slots", func(r *http.Request, _ service.Actor) (any, error) {
		id, err := pathID(r, "id")
		if err != nil {
			return nil, err
		}
		from, to, err := s.timeRange(r, 7)
		if err != nil {
			return nil, err
		}
		return svc.Calendar(r.Context(), id, from, to)
	}, admin)
	s.auth("GET /api/v1/admin/classes", func(r *http.Request, _ service.Actor) (any, error) {
		from, to, err := s.timeRange(r, 7)
		if err != nil {
			return nil, err
		}
		return svc.AdminClasses(r.Context(), from, to, queryID(r, "teacher_id"), queryID(r, "student_id"))
	}, admin)
	s.auth("POST /api/v1/admin/classes", func(r *http.Request, _ service.Actor) (any, error) {
		in, err := decode[service.CreateClassInput](r)
		if err != nil {
			return nil, err
		}
		return svc.CreateClass(r.Context(), in)
	}, admin)
	s.auth("POST /api/v1/admin/classes/{id}/cancel", func(r *http.Request, _ service.Actor) (any, error) {
		id, err := pathID(r, "id")
		if err != nil {
			return nil, err
		}
		return svc.AdminCancelClass(r.Context(), id)
	}, admin)
	s.auth("GET /api/v1/admin/settings", func(r *http.Request, _ service.Actor) (any, error) { return svc.GetSettings(r.Context()) }, admin)
	s.auth("PUT /api/v1/admin/settings", func(r *http.Request, _ service.Actor) (any, error) {
		in, err := decode[d.Settings](r)
		if err != nil {
			return nil, err
		}
		return svc.PutSettings(r.Context(), in)
	}, admin)
	s.auth("POST /api/v1/admin/invoices", func(r *http.Request, _ service.Actor) (any, error) {
		in, err := decode[service.InvoiceInput](r)
		if err != nil {
			return nil, err
		}
		return svc.CreateInvoice(r.Context(), in)
	}, admin)
}
