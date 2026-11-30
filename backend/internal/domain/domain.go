// Package domain holds the core types of the music class scheduler.
// It has no dependencies on storage or transport.
package domain

import (
	"errors"
	"time"
)

type Role string

const (
	RoleStudent Role = "student"
	RoleTeacher Role = "teacher"
	RoleAdmin   Role = "admin"
)

// UserStatus tracks where an account stands with the studio.
//
//	student: prospect -> pending (enrolment submitted) -> active <-> paused -> withdrawn
//	teacher: pending (application submitted) -> active -> withdrawn
type UserStatus string

const (
	StatusProspect  UserStatus = "prospect"
	StatusPending   UserStatus = "pending"
	StatusActive    UserStatus = "active"
	StatusPaused    UserStatus = "paused"
	StatusWithdrawn UserStatus = "withdrawn"
	StatusRejected  UserStatus = "rejected"
)

type User struct {
	ID           int64      `json:"id"`
	Role         Role       `json:"role"`
	Name         string     `json:"name"`
	Email        string     `json:"email"`
	Phone        string     `json:"phone"`
	PasswordHash string     `json:"-"`
	Status       UserStatus `json:"status"`
	CreatedAt    time.Time  `json:"created_at"`
}

type StudentProfile struct {
	UserID        int64  `json:"user_id"`
	Instrument    string `json:"instrument"`
	Experience    string `json:"experience"`
	Address       string `json:"address"`
	GuardianName  string `json:"guardian_name"`
	GuardianPhone string `json:"guardian_phone"`
	GuardianEmail string `json:"guardian_email"`
	MonthlyBudget int    `json:"monthly_budget"`
	TeacherID     *int64 `json:"teacher_id"`
}

type TeacherProfile struct {
	UserID         int64    `json:"user_id"`
	Instruments    []string `json:"instruments"`
	Styles         []string `json:"styles"`
	Bio            string   `json:"bio"`
	YearsTeaching  int      `json:"years_teaching"`
	LessonMinutes  int      `json:"lesson_minutes"`
	Qualifications string   `json:"qualifications"`
	// Availability is the weekly grid shown on T-Profile, e.g. {"1": ["16:00-20:00"]}.
	Availability map[string][]string `json:"availability"`
}

// Settings are studio-wide defaults set by the admin.
type Settings struct {
	SeatsPerSlot      int `json:"seats_per_slot"`
	ChangeLimit       int `json:"change_limit"`
	DefaultBudget     int `json:"default_budget"`
	CancelNoticeHours int `json:"cancel_notice_hours"`
	TrialMinutes      int `json:"trial_minutes"`
	TrialFee          int `json:"trial_fee"` // in minor units (paise)
	ExtraClassFee     int `json:"extra_class_fee"`
}

func DefaultSettings() Settings {
	return Settings{SeatsPerSlot: 2, ChangeLimit: 3, DefaultBudget: 8, CancelNoticeHours: 24, TrialMinutes: 45, TrialFee: 50000, ExtraClassFee: 80000}
}

type SlotStatus string

const (
	SlotOpen      SlotStatus = "open"
	SlotCancelled SlotStatus = "cancelled"
)

type Slot struct {
	ID        int64      `json:"id"`
	TeacherID int64      `json:"teacher_id"`
	StartsAt  time.Time  `json:"starts_at"`
	EndsAt    time.Time  `json:"ends_at"`
	Seats     int        `json:"seats"`
	SeriesID  string     `json:"series_id"`
	Status    SlotStatus `json:"status"`
}

func (s Slot) Overlaps(start, end time.Time) bool {
	return s.StartsAt.Before(end) && start.Before(s.EndsAt)
}

type BookingKind string

const (
	KindWeekly BookingKind = "weekly"
	KindMakeup BookingKind = "makeup"
	KindDemo   BookingKind = "demo"
	KindExtra  BookingKind = "extra" // a paid class beyond the monthly budget
)

type BookingStatus string

const (
	BookingPending   BookingStatus = "pending"
	BookingConfirmed BookingStatus = "confirmed"
	BookingDeclined  BookingStatus = "declined"
	BookingCancelled BookingStatus = "cancelled"
	BookingAttended  BookingStatus = "attended"
	BookingMissed    BookingStatus = "missed"
)

// Holds a seat: the booking occupies capacity in its slot.
func (s BookingStatus) HoldsSeat() bool {
	return s == BookingPending || s == BookingConfirmed || s == BookingAttended || s == BookingMissed
}

type Booking struct {
	ID        int64         `json:"id"`
	SlotID    int64         `json:"slot_id"`
	StudentID int64         `json:"student_id"`
	TeacherID int64         `json:"teacher_id"`
	StartsAt  time.Time     `json:"starts_at"`
	EndsAt    time.Time     `json:"ends_at"`
	Kind      BookingKind   `json:"kind"`
	Status    BookingStatus `json:"status"`
	// CountsToBudget is true while the booking spends one of the student's monthly classes.
	CountsToBudget bool      `json:"counts_to_budget"`
	PaidExtra      bool      `json:"paid_extra"`
	MakeupFor      *int64    `json:"makeup_for"`
	PlanID         *int64    `json:"plan_id"`
	Note           string    `json:"note"`
	CreatedAt      time.Time `json:"created_at"`
}

// PlanSlot is one recurring weekly time, in the studio's local time.
type PlanSlot struct {
	Weekday int    `json:"weekday"` // 0 = Sunday ... 6 = Saturday
	Time    string `json:"time"`    // "HH:MM"
}

type PlanStatus string

const (
	PlanPending    PlanStatus = "pending"
	PlanSuggested  PlanStatus = "suggested"
	PlanAccepted   PlanStatus = "accepted"
	PlanDeclined   PlanStatus = "declined"
	PlanSuperseded PlanStatus = "superseded"
	PlanCancelled  PlanStatus = "cancelled"
)

// WeeklyPlan is a student's request for fixed weekly times with one teacher (Flow 1).
type WeeklyPlan struct {
	ID        int64      `json:"id"`
	StudentID int64      `json:"student_id"`
	TeacherID int64      `json:"teacher_id"`
	Pattern   []PlanSlot `json:"pattern"`
	Suggested []PlanSlot `json:"suggested"`
	StartDate string     `json:"start_date"` // YYYY-MM-DD
	Status    PlanStatus `json:"status"`
	CreatedAt time.Time  `json:"created_at"`
}

type RequestKind string

const (
	ReqMove       RequestKind = "move"        // student moves a booked class
	ReqCancel     RequestKind = "cancel"      // student cancels over the monthly limit
	ReqSlotEdit   RequestKind = "slot_edit"   // teacher edits a booked slot over the limit
	ReqSlotCancel RequestKind = "slot_cancel" // teacher cancels a booked slot over the limit
)

type RequestStatus string

const (
	ReqPending  RequestStatus = "pending"
	ReqApproved RequestStatus = "approved"
	ReqDeclined RequestStatus = "declined"
)

// Request is a change that waits for someone's approval.
type Request struct {
	ID           int64          `json:"id"`
	Kind         RequestKind    `json:"kind"`
	Status       RequestStatus  `json:"status"`
	RequesterID  int64          `json:"requester_id"`
	ApproverRole Role           `json:"approver_role"`
	ApproverID   *int64         `json:"approver_id"`
	BookingID    *int64         `json:"booking_id"`
	SlotID       *int64         `json:"slot_id"`
	TargetSlotID *int64         `json:"target_slot_id"`
	Payload      map[string]any `json:"payload"`
	CreatedAt    time.Time      `json:"created_at"`
	DecidedAt    *time.Time     `json:"decided_at"`
}

type ApplicationKind string

const (
	AppEnrollment ApplicationKind = "enrollment"
	AppTeacher    ApplicationKind = "teacher"
	AppWithdrawal ApplicationKind = "withdrawal"
	AppWaitlist   ApplicationKind = "waitlist"
)

type ApplicationStatus string

const (
	AppSubmitted    ApplicationStatus = "submitted"
	AppActionNeeded ApplicationStatus = "action_needed"
	AppApproved     ApplicationStatus = "approved"
	AppDeclined     ApplicationStatus = "declined"
)

// Application is anything that waits for the admin: joining, teaching or leaving.
type Application struct {
	ID          int64             `json:"id"`
	Kind        ApplicationKind   `json:"kind"`
	UserID      int64             `json:"user_id"`
	Status      ApplicationStatus `json:"status"`
	Payload     map[string]any    `json:"payload"`
	InfoRequest string            `json:"info_request"`
	Response    string            `json:"response"`
	CreatedAt   time.Time         `json:"created_at"`
	DecidedAt   *time.Time        `json:"decided_at"`
}

// ChangeEntry records one move or cancel that counts toward the monthly change limit.
type ChangeEntry struct {
	ID     int64     `json:"id"`
	UserID int64     `json:"user_id"`
	Kind   string    `json:"kind"`
	At     time.Time `json:"at"`
}

type Task struct {
	ID         int64     `json:"id"`
	TeacherID  int64     `json:"teacher_id"`
	StudentID  int64     `json:"student_id"`
	Title      string    `json:"title"`
	Details    string    `json:"details"`
	DueDate    string    `json:"due_date"`
	MaterialID *int64    `json:"material_id"`
	Done       bool      `json:"done"`
	CreatedAt  time.Time `json:"created_at"`
}

type Material struct {
	ID         int64     `json:"id"`
	TeacherID  int64     `json:"teacher_id"`
	Title      string    `json:"title"`
	Kind       string    `json:"kind"` // score | exercise | assignment | link
	URL        string    `json:"url"`
	SharedWith []int64   `json:"shared_with"`
	CreatedAt  time.Time `json:"created_at"`
}

type Notification struct {
	ID        int64      `json:"id"`
	UserID    int64      `json:"user_id"`
	Kind      string     `json:"kind"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	ReadAt    *time.Time `json:"read_at"`
	CreatedAt time.Time  `json:"created_at"`
}

type Invoice struct {
	ID          int64      `json:"id"`
	StudentID   int64      `json:"student_id"`
	Amount      int        `json:"amount"`
	Description string     `json:"description"`
	DueDate     string     `json:"due_date"`
	PaidAt      *time.Time `json:"paid_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

// Errors returned by the service layer. The HTTP layer maps them to status codes.
var (
	ErrNotFound       = errors.New("not found")
	ErrForbidden      = errors.New("forbidden")
	ErrUnauthorized   = errors.New("unauthorized")
	ErrConflict       = errors.New("conflict")
	ErrPaused         = errors.New("account is paused until the fee is paid")
	ErrNotEnrolled    = errors.New("only enrolled students can do this")
	ErrNoDemo         = errors.New("weekly classes are only offered with teachers you took a demo with")
	ErrDemoTaken      = errors.New("you already have a demo with this teacher")
	ErrSlotFull       = errors.New("slot is full")
	ErrSlotPast       = errors.New("slot has already started")
	ErrOverBudget     = errors.New("this would go over your monthly classes; book it as a paid extra")
	ErrInvalid        = errors.New("invalid input")
	ErrAlreadyDecided = errors.New("already decided")
)

// ValidationError carries a human-readable reason and maps to 400.
type ValidationError struct{ Msg string }

func (e ValidationError) Error() string { return e.Msg }
func (e ValidationError) Unwrap() error { return ErrInvalid }

func Invalid(msg string) error { return ValidationError{Msg: msg} }
