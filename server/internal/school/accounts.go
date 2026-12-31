package school

import (
	"context"
	"crypto/rand"
	"net/mail"
	"strings"
	"time"

	"github.com/anchor54/scheduling-app/server/internal/db"
)

type Session struct {
	Token string `json:"token"`
	Me    Me     `json:"me"`
}

type Me struct {
	User
	School School `json:"school"`
	Today  string `json:"today"`
}

func cleanEmail(v string) (string, error) {
	v = strings.ToLower(strings.TrimSpace(v))
	if a, err := mail.ParseAddress(v); err != nil || a.Address != v {
		return "", bad("Please enter a valid email address.")
	}
	return v, nil
}

func checkPassword(v string) error {
	if len(v) < 8 {
		return bad("Passwords need at least 8 characters.")
	}
	if len(v) > 200 {
		return bad("That password is too long.")
	}
	return nil
}

func (e *env) freeEmail(email string, except int64) error { return freeEmail(e.q, email, except) }

func freeEmail(q *db.Q, email string, except int64) error {
	n, err := q.Int("SELECT COUNT(*) FROM users WHERE email = ? AND id <> ? AND deleted_at = 0", email, except)
	if err == nil && n > 0 {
		err = conflict("There is already an account with that email.")
	}
	return err
}

func code(n int) string {
	const letters = "ABCDEFGHJKMNPQRSTUVWXYZ23456789" // no 0/O, 1/I/L
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	for i := range b {
		b[i] = letters[int(b[i])%len(letters)]
	}
	return string(b)
}

type NewSchool struct {
	School   string `json:"school"`
	Timezone string `json:"timezone"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

// CreateSchool opens a school with its first admin.
func (s *Service) CreateSchool(ctx context.Context, in NewSchool) (Session, error) {
	in.School, in.Name = strings.TrimSpace(in.School), strings.TrimSpace(in.Name)
	if in.School == "" || in.Name == "" {
		return Session{}, bad("Please enter the school's name and your name.")
	}
	if _, err := time.LoadLocation(in.Timezone); err != nil || in.Timezone == "" || in.Timezone == "Local" {
		return Session{}, bad("Please choose a time zone.")
	}
	var id, schoolID int64
	email, hash, err := s.credentials(in.Email, in.Password)
	if err != nil {
		return Session{}, err
	}
	err = s.DB.Tx(ctx, 0, func(q *db.Q) (err error) {
		if err = freeEmail(q, email, 0); err != nil {
			return
		}
		schoolID, err = q.Insert("INSERT INTO schools (name, timezone, currency, monthly_fee, extra_fee, class_min, student_code, teacher_code, created_at) VALUES (?, ?, 'INR', 320000, 80000, 60, ?, ?, ?)",
			in.School, in.Timezone, code(6), code(8), s.Now().Unix())
		if err != nil {
			return
		}
		id, err = q.Insert("INSERT INTO users (school_id, role, name, email, password_hash, created_at) VALUES (?, 'admin', ?, ?, ?, ?)",
			schoolID, in.Name, email, hash, s.Now().Unix())
		return
	})
	if err != nil {
		return Session{}, err
	}
	return s.session(ctx, id)
}

func (s *Service) credentials(email, password string) (string, string, error) {
	email, err := cleanEmail(email)
	if err != nil {
		return "", "", err
	}
	if err := checkPassword(password); err != nil {
		return "", "", err
	}
	hash, err := s.Hasher.Hash(password)
	return email, hash, err
}

type Invite struct {
	School      string   `json:"school"`
	Role        string   `json:"role"`
	Instruments []string `json:"instruments"`
}

func (s *Service) Invite(ctx context.Context, code string) (v Invite, err error) {
	err = s.DB.Tx(ctx, 0, func(q *db.Q) error {
		c, role, err := byCode(q, code)
		if err != nil {
			return err
		}
		v = Invite{c.Name, role, []string{}}
		seen := map[string]bool{}
		names, err := db.All(q, func(sc db.Scan) (x string, err error) { err = sc(&x); return },
			"SELECT DISTINCT instrument FROM users WHERE school_id = ? AND role = 'teacher' AND deleted_at = 0 ORDER BY instrument", c.ID)
		for _, n := range names {
			for _, x := range strings.Split(n, ",") {
				if x = strings.TrimSpace(x); x != "" && !seen[strings.ToLower(x)] {
					seen[strings.ToLower(x)] = true
					v.Instruments = append(v.Instruments, x)
				}
			}
		}
		return err
	})
	return
}

func byCode(q *db.Q, code string) (School, string, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	c, err := db.One(q, scanSchool, "SELECT "+schoolCols+" FROM schools WHERE student_code = ? OR teacher_code = ?", code, code)
	if notFound(err) == ErrNotFound {
		return c, "", bad("We don't recognise that code. Please check it with your school.")
	}
	role := Student
	if c.TeacherCode == code {
		role = Teacher
	}
	return c, role, err
}

type Join struct {
	Code       string `json:"code"`
	Name       string `json:"name"`
	Email      string `json:"email"`
	Phone      string `json:"phone"`
	Password   string `json:"password"`
	Instrument string `json:"instrument"`
}

// Join creates a student or teacher account from a school's code.
func (s *Service) Join(ctx context.Context, in Join) (Session, error) {
	in.Name, in.Instrument = strings.TrimSpace(in.Name), strings.TrimSpace(in.Instrument)
	if in.Name == "" || in.Instrument == "" {
		return Session{}, bad("Please enter your name and instrument.")
	}
	email, hash, err := s.credentials(in.Email, in.Password)
	if err != nil {
		return Session{}, err
	}
	var id int64
	err = s.DB.Tx(ctx, 0, func(q *db.Q) error {
		c, role, err := byCode(q, in.Code)
		if err != nil {
			return err
		}
		if err := freeEmail(q, email, 0); err != nil {
			return err
		}
		id, err = q.Insert("INSERT INTO users (school_id, role, name, email, phone, instrument, password_hash, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
			c.ID, role, in.Name, email, strings.TrimSpace(in.Phone), in.Instrument, hash, s.Now().Unix())
		return err
	})
	if err != nil {
		return Session{}, err
	}
	return s.session(ctx, id)
}

func (s *Service) Login(ctx context.Context, email, password string) (Session, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	wrong := &Err{401, "wrong_login", "That email and password don't match."}
	var u User
	err := s.DB.Tx(ctx, 0, func(q *db.Q) (err error) {
		u, err = db.One(q, scanUser, "SELECT "+userCols+" FROM users WHERE email = ? AND deleted_at = 0", email)
		return
	})
	if notFound(err) == ErrNotFound {
		_, _ = s.Hasher.Hash(password) // same work, so timing doesn't reveal which emails exist
		return Session{}, wrong
	}
	if err != nil {
		return Session{}, err
	}
	if !s.Hasher.Verify(password, u.hash) {
		return Session{}, wrong
	}
	return s.session(ctx, u.ID)
}

func (s *Service) session(ctx context.Context, id int64) (Session, error) {
	u, err := s.byID(ctx, id)
	if err != nil {
		return Session{}, err
	}
	tok, err := s.Tokens.Issue(u.ID, u.Role)
	if err != nil {
		return Session{}, err
	}
	me, err := s.Me(ctx, u)
	return Session{tok, me}, err
}

func (s *Service) byID(ctx context.Context, id int64) (u User, err error) {
	err = s.DB.Tx(ctx, 0, func(q *db.Q) (err error) {
		u, err = db.One(q, scanUser, "SELECT "+userCols+" FROM users WHERE id = ? AND deleted_at = 0", id)
		return
	})
	return u, notFound(err)
}

func (s *Service) Authenticate(ctx context.Context, token string) (User, error) {
	c, err := s.Tokens.Parse(token)
	if err != nil {
		return User{}, ErrUnauthorized
	}
	u, err := s.byID(ctx, c.UserID)
	if err == ErrNotFound {
		err = ErrUnauthorized
	}
	return u, err
}

func (s *Service) Me(ctx context.Context, a User) (m Me, err error) {
	err = s.in(ctx, a.SchoolID, false, func(e *env) error {
		m = Me{a, e.school, e.today()}
		if a.Role != Admin {
			m.School.StudentCode, m.School.TeacherCode = "", ""
		}
		return nil
	})
	return
}

func (s *Service) EditMe(ctx context.Context, a User, in Edit) (Me, error) {
	if err := s.in(ctx, a.SchoolID, true, func(e *env) error { return e.edit(a, in, false) }); err != nil {
		return Me{}, err
	}
	u, err := s.byID(ctx, a.ID)
	if err != nil {
		return Me{}, err
	}
	return s.Me(ctx, u)
}

// DeleteMe removes the person's details and keeps the school's class history.
// Teachers first need to move or cancel their booked classes.
func (s *Service) DeleteMe(ctx context.Context, a User) error {
	return s.in(ctx, a.SchoolID, true, func(e *env) error {
		switch a.Role {
		case Admin:
			as, err := e.users(Admin)
			if err != nil {
				return err
			}
			if len(as) == 1 {
				return conflict("You are the only admin, so the school needs your account.")
			}
		case Teacher:
			n, err := e.q.Int("SELECT COUNT(*) FROM classes c WHERE c.teacher_id = ? AND c.cancelled = 0 AND c.starts_at > ?", a.ID, e.now.Unix())
			if err != nil {
				return err
			}
			if n > 0 {
				return conflict("You still have booked classes. Turn off your days in Availability first, so each student gets a new time or a credit.")
			}
		case Student:
			ws, err := e.weeklies("student_id = ?", a.ID)
			if err != nil {
				return err
			}
			for _, w := range ws {
				if err := e.endWeekly(w, "cancelled", false); err != nil {
					return err
				}
			}
			bs, err := e.bookings("b.student_id = ? AND b.status = 'booked' AND c.starts_at > ?", a.ID, e.now.Unix())
			if err != nil {
				return err
			}
			for _, b := range bs {
				if err := e.setStatus(b.id, "cancelled"); err != nil {
					return err
				}
				if err := e.tidy(b.class.id); err != nil {
					return err
				}
			}
		}
		if err := e.q.Exec("DELETE FROM notices WHERE user_id = ?", a.ID); err != nil {
			return err
		}
		return e.q.Exec("UPDATE users SET name = 'Deleted account', email = '', phone = '', password_hash = '', deleted_at = ? WHERE id = ?", e.now.Unix(), a.ID)
	})
}
