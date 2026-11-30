package service

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"

	d "github.com/anchor54/scheduling-app/backend/internal/domain"
	"github.com/anchor54/scheduling-app/backend/internal/store"
)

type RegisterInput struct {
	Role     d.Role `json:"role"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Password string `json:"password"`
	// Student fields (N-Confirm)
	Instrument    string `json:"instrument"`
	Experience    string `json:"experience"`
	GuardianName  string `json:"guardian_name"`
	GuardianPhone string `json:"guardian_phone"`
	GuardianEmail string `json:"guardian_email"`
	// Teacher fields (T-Apply)
	Instruments    []string            `json:"instruments"`
	Styles         []string            `json:"styles"`
	YearsTeaching  int                 `json:"years_teaching"`
	Qualifications string              `json:"qualifications"`
	Bio            string              `json:"bio"`
	IDDocumentURL  string              `json:"id_document_url"`
	Availability   map[string][]string `json:"availability"`
}

type Session struct {
	Token string `json:"token"`
	Me    Me     `json:"me"`
}

type Me struct {
	User    d.User            `json:"user"`
	Student *d.StudentProfile `json:"student,omitempty"`
	Teacher *d.TeacherProfile `json:"teacher,omitempty"`
}

func (s *Service) Register(ctx context.Context, in RegisterInput) (Session, error) {
	in.Name, in.Email, in.Phone = strings.TrimSpace(in.Name), strings.TrimSpace(strings.ToLower(in.Email)), strings.TrimSpace(in.Phone)
	if in.Name == "" {
		return Session{}, d.Invalid("name is required")
	}
	if in.Email == "" && in.Phone == "" {
		return Session{}, d.Invalid("email or phone is required")
	}
	if in.Email != "" {
		if _, err := mail.ParseAddress(in.Email); err != nil {
			return Session{}, d.Invalid("email doesn't look right")
		}
	}
	if len(in.Password) < 8 {
		return Session{}, d.Invalid("password must be at least 8 characters")
	}
	if in.Role != d.RoleStudent && in.Role != d.RoleTeacher {
		return Session{}, d.Invalid("role must be student or teacher")
	}
	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return Session{}, err
	}
	var me Me
	err = s.tx(ctx, func(tx store.Store) error {
		set, err := s.settings(ctx, tx)
		if err != nil {
			return err
		}
		u := d.User{Role: in.Role, Name: in.Name, Email: in.Email, Phone: in.Phone, PasswordHash: hash, CreatedAt: s.now()}
		if in.Role == d.RoleStudent {
			u.Status = d.StatusProspect
		} else {
			u.Status = d.StatusPending
		}
		if err := tx.CreateUser(ctx, &u); err != nil {
			if errors.Is(err, d.ErrConflict) {
				return fmt.Errorf("%w: an account with this email or phone already exists", d.ErrConflict)
			}
			return err
		}
		me.User = u
		if in.Role == d.RoleStudent {
			p := d.StudentProfile{UserID: u.ID, Instrument: in.Instrument, Experience: in.Experience,
				GuardianName: in.GuardianName, GuardianPhone: in.GuardianPhone, GuardianEmail: in.GuardianEmail,
				MonthlyBudget: set.DefaultBudget}
			me.Student = &p
			return tx.PutStudentProfile(ctx, p)
		}
		p := d.TeacherProfile{UserID: u.ID, Instruments: in.Instruments, Styles: in.Styles, Bio: in.Bio,
			YearsTeaching: in.YearsTeaching, LessonMinutes: 45, Qualifications: in.Qualifications, Availability: in.Availability}
		me.Teacher = &p
		if err := tx.PutTeacherProfile(ctx, p); err != nil {
			return err
		}
		app := d.Application{Kind: d.AppTeacher, UserID: u.ID, Status: d.AppSubmitted, CreatedAt: s.now(),
			Payload: map[string]any{"id_document_url": in.IDDocumentURL, "stage": "submitted"}}
		if err := tx.CreateApplication(ctx, &app); err != nil {
			return err
		}
		return s.notifyAdmins(ctx, tx, "teacher_application", "New teacher application", in.Name+" applied to teach")
	})
	if err != nil {
		return Session{}, err
	}
	tok, err := s.tokens.Issue(me.User.ID, string(me.User.Role))
	return Session{Token: tok, Me: me}, err
}

func (s *Service) Login(ctx context.Context, login, password string) (Session, error) {
	u, err := s.st.GetUserByLogin(ctx, strings.TrimSpace(strings.ToLower(login)))
	if err != nil {
		if errors.Is(err, d.ErrNotFound) {
			// Phones are stored as typed; retry without lowercasing.
			u, err = s.st.GetUserByLogin(ctx, strings.TrimSpace(login))
		}
		if err != nil {
			return Session{}, d.ErrUnauthorized
		}
	}
	if !s.hasher.Verify(password, u.PasswordHash) || u.Status == d.StatusRejected {
		return Session{}, d.ErrUnauthorized
	}
	me, err := s.Me(ctx, u.ID)
	if err != nil {
		return Session{}, err
	}
	tok, err := s.tokens.Issue(u.ID, string(u.Role))
	return Session{Token: tok, Me: me}, err
}

// Authenticate turns a bearer token into an Actor, rejecting withdrawn accounts.
func (s *Service) Authenticate(ctx context.Context, token string) (Actor, error) {
	c, err := s.tokens.Parse(token)
	if err != nil {
		return Actor{}, d.ErrUnauthorized
	}
	u, err := s.st.GetUser(ctx, c.UserID)
	if err != nil || u.Status == d.StatusRejected || u.Status == d.StatusWithdrawn {
		return Actor{}, d.ErrUnauthorized
	}
	return Actor{ID: u.ID, Role: u.Role}, nil
}

func (s *Service) Me(ctx context.Context, id int64) (Me, error) {
	u, err := s.st.GetUser(ctx, id)
	if err != nil {
		return Me{}, err
	}
	me := Me{User: u}
	switch u.Role {
	case d.RoleStudent:
		p, err := s.st.GetStudentProfile(ctx, id)
		if err != nil {
			return Me{}, err
		}
		me.Student = &p
	case d.RoleTeacher:
		p, err := s.st.GetTeacherProfile(ctx, id)
		if err != nil {
			return Me{}, err
		}
		me.Teacher = &p
	}
	return me, nil
}

// ProfilePatch holds fields anyone may edit on their own profile without approval.
type ProfilePatch struct {
	Name          *string             `json:"name"`
	Phone         *string             `json:"phone"`
	Address       *string             `json:"address"`
	Experience    *string             `json:"experience"`
	GuardianName  *string             `json:"guardian_name"`
	GuardianPhone *string             `json:"guardian_phone"`
	GuardianEmail *string             `json:"guardian_email"`
	Bio           *string             `json:"bio"`
	Instruments   []string            `json:"instruments"`
	Styles        []string            `json:"styles"`
	Availability  map[string][]string `json:"availability"`
}

// UpdateProfile saves contact details instantly ("Profile edits need no approval").
// Plan, budget and teacher are not editable here.
func (s *Service) UpdateProfile(ctx context.Context, userID int64, p ProfilePatch) (Me, error) {
	err := s.tx(ctx, func(tx store.Store) error {
		u, err := tx.GetUser(ctx, userID)
		if err != nil {
			return err
		}
		set := func(dst *string, v *string) {
			if v != nil {
				*dst = strings.TrimSpace(*v)
			}
		}
		set(&u.Name, p.Name)
		set(&u.Phone, p.Phone)
		if u.Name == "" {
			return d.Invalid("name is required")
		}
		if err := tx.UpdateUser(ctx, u); err != nil {
			return err
		}
		switch u.Role {
		case d.RoleStudent:
			sp, err := tx.GetStudentProfile(ctx, userID)
			if err != nil {
				return err
			}
			set(&sp.Address, p.Address)
			set(&sp.Experience, p.Experience)
			set(&sp.GuardianName, p.GuardianName)
			set(&sp.GuardianPhone, p.GuardianPhone)
			set(&sp.GuardianEmail, p.GuardianEmail)
			return tx.PutStudentProfile(ctx, sp)
		case d.RoleTeacher:
			tp, err := tx.GetTeacherProfile(ctx, userID)
			if err != nil {
				return err
			}
			set(&tp.Bio, p.Bio)
			if p.Instruments != nil {
				tp.Instruments = p.Instruments
			}
			if p.Styles != nil {
				tp.Styles = p.Styles
			}
			if p.Availability != nil {
				tp.Availability = p.Availability
			}
			return tx.PutTeacherProfile(ctx, tp)
		}
		return nil
	})
	if err != nil {
		return Me{}, err
	}
	return s.Me(ctx, userID)
}

// --- Enrolment (N-Enroll, N-Pending, N-ActionNeeded) ---

type EnrollInput struct {
	TeacherID       int64        `json:"teacher_id"`
	Pattern         []d.PlanSlot `json:"pattern"`
	ClassesPerMonth int          `json:"classes_per_month"`
	StartDate       string       `json:"start_date"`
	AgreeFee        bool         `json:"agree_fee"`
	AgreePolicy     bool         `json:"agree_policy"`
}

func (s *Service) SubmitEnrollment(ctx context.Context, studentID int64, in EnrollInput) (d.Application, error) {
	if !in.AgreeFee || !in.AgreePolicy {
		return d.Application{}, d.Invalid("please agree to the fee and the 24-hour cancellation policy")
	}
	if in.ClassesPerMonth < 1 || in.ClassesPerMonth > 31 {
		return d.Application{}, d.Invalid("classes per month must be between 1 and 31")
	}
	if err := validatePattern(in.Pattern); err != nil {
		return d.Application{}, err
	}
	if in.StartDate == "" {
		in.StartDate = s.today()
	}
	if _, err := s.parseDate(in.StartDate); err != nil {
		return d.Application{}, err
	}
	var app d.Application
	err := s.tx(ctx, func(tx store.Store) error {
		u, err := tx.GetUser(ctx, studentID)
		if err != nil {
			return err
		}
		if u.Status != d.StatusProspect {
			return d.Invalid("you have already applied or are enrolled")
		}
		ok, err := s.hadDemo(ctx, tx, studentID, in.TeacherID)
		if err != nil {
			return err
		}
		if !ok {
			return d.ErrNoDemo
		}
		app = d.Application{Kind: d.AppEnrollment, UserID: studentID, Status: d.AppSubmitted, CreatedAt: s.now(),
			Payload: map[string]any{"teacher_id": in.TeacherID, "pattern": in.Pattern,
				"classes_per_month": in.ClassesPerMonth, "start_date": in.StartDate}}
		if err := tx.CreateApplication(ctx, &app); err != nil {
			return err
		}
		u.Status = d.StatusPending
		if err := tx.UpdateUser(ctx, u); err != nil {
			return err
		}
		return s.notifyAdmins(ctx, tx, "enrollment", "Enrolment to review", u.Name+" applied to enrol")
	})
	return app, err
}

func (s *Service) MyApplications(ctx context.Context, userID int64) ([]d.Application, error) {
	return s.st.ListApplications(ctx, store.ApplicationFilter{UserID: userID})
}

// RespondToInfoRequest answers N-ActionNeeded and puts the application back in review.
func (s *Service) RespondToInfoRequest(ctx context.Context, userID, appID int64, response string) (d.Application, error) {
	var app d.Application
	err := s.tx(ctx, func(tx store.Store) error {
		var err error
		app, err = tx.GetApplication(ctx, appID)
		if err != nil {
			return err
		}
		if app.UserID != userID {
			return d.ErrNotFound
		}
		if app.Status != d.AppActionNeeded {
			return d.Invalid("nothing is waiting on you for this application")
		}
		app.Status, app.Response = d.AppSubmitted, strings.TrimSpace(response)
		if err := tx.UpdateApplication(ctx, app); err != nil {
			return err
		}
		return s.notifyAdmins(ctx, tx, "application_response", "Applicant replied", app.Response)
	})
	return app, err
}

// RequestWithdrawal starts S-Withdraw; the admin must approve it.
func (s *Service) RequestWithdrawal(ctx context.Context, userID int64, lastClass, reason string) (d.Application, error) {
	var app d.Application
	err := s.tx(ctx, func(tx store.Store) error {
		u, err := tx.GetUser(ctx, userID)
		if err != nil {
			return err
		}
		if u.Status != d.StatusActive && u.Status != d.StatusPaused {
			return d.Invalid("only active accounts can leave the studio")
		}
		open, err := tx.ListApplications(ctx, store.ApplicationFilter{UserID: userID, Kind: d.AppWithdrawal,
			Statuses: []d.ApplicationStatus{d.AppSubmitted, d.AppActionNeeded}})
		if err != nil {
			return err
		}
		if len(open) > 0 {
			return fmt.Errorf("%w: a request to leave is already waiting", d.ErrConflict)
		}
		app = d.Application{Kind: d.AppWithdrawal, UserID: userID, Status: d.AppSubmitted, CreatedAt: s.now(),
			Payload: map[string]any{"last_class": lastClass, "reason": reason, "role": string(u.Role)}}
		if err := tx.CreateApplication(ctx, &app); err != nil {
			return err
		}
		return s.notifyAdmins(ctx, tx, "withdrawal", "Request to leave", u.Name+" asked to leave the studio")
	})
	return app, err
}

// JoinWaitlist is offered on N-Instrument for instruments with no teacher.
func (s *Service) JoinWaitlist(ctx context.Context, userID int64, instrument string) error {
	return s.tx(ctx, func(tx store.Store) error {
		app := d.Application{Kind: d.AppWaitlist, UserID: userID, Status: d.AppSubmitted, CreatedAt: s.now(),
			Payload: map[string]any{"instrument": instrument}}
		if err := tx.CreateApplication(ctx, &app); err != nil {
			return err
		}
		return s.notifyAdmins(ctx, tx, "waitlist", "Waitlist", "Someone is waiting for a "+instrument+" teacher")
	})
}

// hadDemo reports whether the student took a demo with the teacher (attended, or confirmed and over).
func (s *Service) hadDemo(ctx context.Context, tx store.Store, studentID, teacherID int64) (bool, error) {
	bs, err := tx.ListBookings(ctx, store.BookingFilter{StudentID: studentID, TeacherID: teacherID, Kinds: []d.BookingKind{d.KindDemo}})
	if err != nil {
		return false, err
	}
	for _, b := range bs {
		if b.Status == d.BookingAttended || (b.Status == d.BookingConfirmed && b.EndsAt.Before(s.now())) {
			return true, nil
		}
	}
	return false, nil
}

func validatePattern(p []d.PlanSlot) error {
	if len(p) == 0 {
		return d.Invalid("pick at least one weekly time")
	}
	seen := map[d.PlanSlot]bool{}
	for _, ps := range p {
		if ps.Weekday < 0 || ps.Weekday > 6 {
			return d.Invalid("weekday must be 0 (Sunday) to 6 (Saturday)")
		}
		if _, _, err := parseClock(ps.Time); err != nil {
			return err
		}
		if seen[ps] {
			return d.Invalid("the same weekly time is listed twice")
		}
		seen[ps] = true
	}
	return nil
}

// CreateAdmin adds an admin account (used by seeding; admins don't self-register).
func (s *Service) CreateAdmin(ctx context.Context, name, email, password string) (d.User, error) {
	if len(password) < 8 {
		return d.User{}, d.Invalid("password must be at least 8 characters")
	}
	hash, err := s.hasher.Hash(password)
	if err != nil {
		return d.User{}, err
	}
	u := d.User{Role: d.RoleAdmin, Name: name, Email: strings.ToLower(strings.TrimSpace(email)), PasswordHash: hash,
		Status: d.StatusActive, CreatedAt: s.now()}
	return u, s.st.CreateUser(ctx, &u)
}
