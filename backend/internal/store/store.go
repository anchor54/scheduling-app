// Package store defines persistence for the scheduler. Implementations:
// memstore (in-memory, for tests and quick local runs) and pgstore (Postgres).
package store

import (
	"context"
	"time"

	d "github.com/anchor54/scheduling-app/backend/internal/domain"
)

type UserFilter struct {
	Role   d.Role
	Status []d.UserStatus
}

type SlotFilter struct {
	TeacherID int64
	From, To  time.Time // StartsAt in [From, To)
	SeriesID  string
	Status    d.SlotStatus
}

type BookingFilter struct {
	StudentID  int64
	TeacherID  int64
	SlotID     int64
	PlanID     int64
	MakeupFor  int64
	Kinds      []d.BookingKind
	Statuses   []d.BookingStatus
	From, To   time.Time // StartsAt in [From, To)
	CountsOnly bool
}

type PlanFilter struct {
	StudentID int64
	TeacherID int64
	Statuses  []d.PlanStatus
}

type RequestFilter struct {
	RequesterID  int64
	ApproverRole d.Role
	ApproverID   int64
	BookingID    int64
	Statuses     []d.RequestStatus
}

type ApplicationFilter struct {
	UserID   int64
	Kind     d.ApplicationKind
	Statuses []d.ApplicationStatus
}

type TaskFilter struct {
	StudentID int64
	TeacherID int64
}

type MaterialFilter struct {
	TeacherID  int64
	SharedWith int64
}

type InvoiceFilter struct {
	StudentID int64
	Unpaid    bool
	DueBefore string // YYYY-MM-DD, exclusive
}

// Store is implemented by every backend. Methods return domain.ErrNotFound for missing rows.
type Store interface {
	// WithTx runs fn in a transaction. Nested calls reuse the outer transaction.
	WithTx(ctx context.Context, fn func(tx Store) error) error
	// Lock takes an exclusive lock on key for the rest of the transaction.
	Lock(ctx context.Context, key string) error

	CreateUser(ctx context.Context, u *d.User) error
	GetUser(ctx context.Context, id int64) (d.User, error)
	GetUserByLogin(ctx context.Context, emailOrPhone string) (d.User, error)
	UpdateUser(ctx context.Context, u d.User) error
	ListUsers(ctx context.Context, f UserFilter) ([]d.User, error)

	GetStudentProfile(ctx context.Context, userID int64) (d.StudentProfile, error)
	PutStudentProfile(ctx context.Context, p d.StudentProfile) error
	GetTeacherProfile(ctx context.Context, userID int64) (d.TeacherProfile, error)
	PutTeacherProfile(ctx context.Context, p d.TeacherProfile) error

	GetSettings(ctx context.Context) (d.Settings, error)
	PutSettings(ctx context.Context, s d.Settings) error

	CreateSlot(ctx context.Context, s *d.Slot) error
	GetSlot(ctx context.Context, id int64) (d.Slot, error)
	UpdateSlot(ctx context.Context, s d.Slot) error
	DeleteSlot(ctx context.Context, id int64) error
	ListSlots(ctx context.Context, f SlotFilter) ([]d.Slot, error)

	CreateBooking(ctx context.Context, b *d.Booking) error
	GetBooking(ctx context.Context, id int64) (d.Booking, error)
	UpdateBooking(ctx context.Context, b d.Booking) error
	ListBookings(ctx context.Context, f BookingFilter) ([]d.Booking, error)

	CreatePlan(ctx context.Context, p *d.WeeklyPlan) error
	GetPlan(ctx context.Context, id int64) (d.WeeklyPlan, error)
	UpdatePlan(ctx context.Context, p d.WeeklyPlan) error
	ListPlans(ctx context.Context, f PlanFilter) ([]d.WeeklyPlan, error)

	CreateRequest(ctx context.Context, r *d.Request) error
	GetRequest(ctx context.Context, id int64) (d.Request, error)
	UpdateRequest(ctx context.Context, r d.Request) error
	ListRequests(ctx context.Context, f RequestFilter) ([]d.Request, error)

	CreateApplication(ctx context.Context, a *d.Application) error
	GetApplication(ctx context.Context, id int64) (d.Application, error)
	UpdateApplication(ctx context.Context, a d.Application) error
	ListApplications(ctx context.Context, f ApplicationFilter) ([]d.Application, error)

	AddChange(ctx context.Context, c *d.ChangeEntry) error
	CountChanges(ctx context.Context, userID int64, from, to time.Time) (int, error)

	CreateTask(ctx context.Context, t *d.Task) error
	GetTask(ctx context.Context, id int64) (d.Task, error)
	UpdateTask(ctx context.Context, t d.Task) error
	ListTasks(ctx context.Context, f TaskFilter) ([]d.Task, error)

	CreateMaterial(ctx context.Context, m *d.Material) error
	GetMaterial(ctx context.Context, id int64) (d.Material, error)
	UpdateMaterial(ctx context.Context, m d.Material) error
	ListMaterials(ctx context.Context, f MaterialFilter) ([]d.Material, error)

	CreateNotification(ctx context.Context, n *d.Notification) error
	ListNotifications(ctx context.Context, userID int64, limit int) ([]d.Notification, error)
	MarkNotificationRead(ctx context.Context, userID, id int64, at time.Time) error

	CreateInvoice(ctx context.Context, i *d.Invoice) error
	GetInvoice(ctx context.Context, id int64) (d.Invoice, error)
	UpdateInvoice(ctx context.Context, i d.Invoice) error
	ListInvoices(ctx context.Context, f InvoiceFilter) ([]d.Invoice, error)
}
