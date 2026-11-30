// Package pgstore is the Postgres Store. It uses database/sql, so any Postgres
// driver works; cmd/api registers pgx ("pgx").
package pgstore

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"

	d "github.com/anchor54/scheduling-app/backend/internal/domain"
	"github.com/anchor54/scheduling-app/backend/internal/store"
)

//go:embed migrations/*.sql
var migrations embed.FS

type querier interface {
	ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
}

type Store struct {
	db *sql.DB
	q  querier
	tx bool
}

var _ store.Store = (*Store)(nil)

func New(db *sql.DB) *Store { return &Store{db: db, q: db} }

// Migrate applies migrations/*.sql in name order, once each.
func Migrate(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (name TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT now())`); err != nil {
		return err
	}
	names, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(names)
	for _, name := range names {
		var done bool
		if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE name = $1)`, name).Scan(&done); err != nil {
			return err
		}
		if done {
			continue
		}
		body, err := migrations.ReadFile(name)
		if err != nil {
			return err
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, string(body)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migration %s: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (name) VALUES ($1)`, name); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) WithTx(ctx context.Context, fn func(tx store.Store) error) error {
	if s.tx {
		return fn(s)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(&Store{db: s.db, q: tx, tx: true}); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (s *Store) Lock(ctx context.Context, key string) error {
	if !s.tx {
		return nil
	}
	_, err := s.q.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, key)
	return err
}

// --- helpers ---

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return d.ErrNotFound
	}
	return err
}

func uniqueViolation(err error) bool {
	return err != nil && (strings.Contains(err.Error(), "SQLSTATE 23505") || strings.Contains(err.Error(), "duplicate key"))
}

func nullTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

func nullID(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}

func idPtr(n sql.NullInt64) *int64 {
	if !n.Valid {
		return nil
	}
	v := n.Int64
	return &v
}

func timePtr(n sql.NullTime) *time.Time {
	if !n.Valid {
		return nil
	}
	v := n.Time
	return &v
}

func toJSON(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}

func strs[T ~string](v []T) []string {
	out := make([]string, len(v))
	for i, x := range v {
		out[i] = string(x)
	}
	return out
}

func collect[T any](rows *sql.Rows, err error, scan func(*sql.Rows) (T, error)) ([]T, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

type scanner interface{ Scan(dest ...any) error }

// --- users ---

const userCols = `id, role, name, email, phone, password_hash, status, created_at`

func scanUser(r scanner) (d.User, error) {
	var u d.User
	err := r.Scan(&u.ID, &u.Role, &u.Name, &u.Email, &u.Phone, &u.PasswordHash, &u.Status, &u.CreatedAt)
	return u, err
}

func (s *Store) CreateUser(ctx context.Context, u *d.User) error {
	err := s.q.QueryRowContext(ctx, `INSERT INTO users (role, name, email, phone, password_hash, status, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		u.Role, u.Name, u.Email, u.Phone, u.PasswordHash, u.Status, u.CreatedAt).Scan(&u.ID)
	if uniqueViolation(err) {
		return d.ErrConflict
	}
	return err
}

func (s *Store) GetUser(ctx context.Context, id int64) (d.User, error) {
	u, err := scanUser(s.q.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE id = $1`, id))
	return u, notFound(err)
}

func (s *Store) GetUserByLogin(ctx context.Context, login string) (d.User, error) {
	u, err := scanUser(s.q.QueryRowContext(ctx, `SELECT `+userCols+` FROM users
		WHERE (email <> '' AND lower(email) = lower($1)) OR (phone <> '' AND phone = $1) LIMIT 1`, login))
	return u, notFound(err)
}

func (s *Store) UpdateUser(ctx context.Context, u d.User) error {
	_, err := s.q.ExecContext(ctx, `UPDATE users SET name = $2, email = $3, phone = $4, password_hash = $5, status = $6 WHERE id = $1`,
		u.ID, u.Name, u.Email, u.Phone, u.PasswordHash, u.Status)
	if uniqueViolation(err) {
		return d.ErrConflict
	}
	return err
}

func (s *Store) ListUsers(ctx context.Context, f store.UserFilter) ([]d.User, error) {
	rows, err := s.q.QueryContext(ctx, `SELECT `+userCols+` FROM users
		WHERE ($1 = '' OR role = $1) AND (cardinality($2::text[]) = 0 OR status = ANY($2::text[])) ORDER BY id`,
		string(f.Role), strs(f.Status))
	return collect(rows, err, func(r *sql.Rows) (d.User, error) { return scanUser(r) })
}

// --- profiles & settings ---

func (s *Store) GetStudentProfile(ctx context.Context, id int64) (d.StudentProfile, error) {
	var p d.StudentProfile
	var teacher sql.NullInt64
	err := s.q.QueryRowContext(ctx, `SELECT user_id, instrument, experience, address, guardian_name, guardian_phone,
		guardian_email, monthly_budget, teacher_id FROM student_profiles WHERE user_id = $1`, id).
		Scan(&p.UserID, &p.Instrument, &p.Experience, &p.Address, &p.GuardianName, &p.GuardianPhone, &p.GuardianEmail, &p.MonthlyBudget, &teacher)
	p.TeacherID = idPtr(teacher)
	return p, notFound(err)
}

func (s *Store) PutStudentProfile(ctx context.Context, p d.StudentProfile) error {
	_, err := s.q.ExecContext(ctx, `INSERT INTO student_profiles (user_id, instrument, experience, address, guardian_name,
		guardian_phone, guardian_email, monthly_budget, teacher_id) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (user_id) DO UPDATE SET instrument = $2, experience = $3, address = $4, guardian_name = $5,
		guardian_phone = $6, guardian_email = $7, monthly_budget = $8, teacher_id = $9`,
		p.UserID, p.Instrument, p.Experience, p.Address, p.GuardianName, p.GuardianPhone, p.GuardianEmail, p.MonthlyBudget, nullID(p.TeacherID))
	return err
}

func (s *Store) GetTeacherProfile(ctx context.Context, id int64) (d.TeacherProfile, error) {
	var p d.TeacherProfile
	var inst, styles, avail []byte
	err := s.q.QueryRowContext(ctx, `SELECT user_id, instruments, styles, bio, years_teaching, lesson_minutes, qualifications,
		availability FROM teacher_profiles WHERE user_id = $1`, id).
		Scan(&p.UserID, &inst, &styles, &p.Bio, &p.YearsTeaching, &p.LessonMinutes, &p.Qualifications, &avail)
	if err != nil {
		return p, notFound(err)
	}
	if err := errors.Join(json.Unmarshal(inst, &p.Instruments), json.Unmarshal(styles, &p.Styles), json.Unmarshal(avail, &p.Availability)); err != nil {
		return p, err
	}
	return p, nil
}

func (s *Store) PutTeacherProfile(ctx context.Context, p d.TeacherProfile) error {
	if p.Instruments == nil {
		p.Instruments = []string{}
	}
	if p.Styles == nil {
		p.Styles = []string{}
	}
	if p.Availability == nil {
		p.Availability = map[string][]string{}
	}
	inst, _ := toJSON(p.Instruments)
	styles, _ := toJSON(p.Styles)
	avail, _ := toJSON(p.Availability)
	_, err := s.q.ExecContext(ctx, `INSERT INTO teacher_profiles (user_id, instruments, styles, bio, years_teaching, lesson_minutes,
		qualifications, availability) VALUES ($1, $2::jsonb, $3::jsonb, $4, $5, $6, $7, $8::jsonb)
		ON CONFLICT (user_id) DO UPDATE SET instruments = $2::jsonb, styles = $3::jsonb, bio = $4, years_teaching = $5,
		lesson_minutes = $6, qualifications = $7, availability = $8::jsonb`,
		p.UserID, inst, styles, p.Bio, p.YearsTeaching, p.LessonMinutes, p.Qualifications, avail)
	return err
}

func (s *Store) GetSettings(ctx context.Context) (d.Settings, error) {
	var raw []byte
	err := s.q.QueryRowContext(ctx, `SELECT data FROM settings WHERE id = 1`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return d.DefaultSettings(), nil
	}
	if err != nil {
		return d.Settings{}, err
	}
	v := d.DefaultSettings()
	return v, json.Unmarshal(raw, &v)
}

func (s *Store) PutSettings(ctx context.Context, v d.Settings) error {
	data, _ := toJSON(v)
	_, err := s.q.ExecContext(ctx, `INSERT INTO settings (id, data) VALUES (1, $1::jsonb) ON CONFLICT (id) DO UPDATE SET data = $1::jsonb`, data)
	return err
}

// --- slots ---

const slotCols = `id, teacher_id, starts_at, ends_at, seats, series_id, status`

func scanSlot(r scanner) (d.Slot, error) {
	var x d.Slot
	err := r.Scan(&x.ID, &x.TeacherID, &x.StartsAt, &x.EndsAt, &x.Seats, &x.SeriesID, &x.Status)
	return x, err
}

func (s *Store) CreateSlot(ctx context.Context, x *d.Slot) error {
	return s.q.QueryRowContext(ctx, `INSERT INTO slots (teacher_id, starts_at, ends_at, seats, series_id, status)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`, x.TeacherID, x.StartsAt, x.EndsAt, x.Seats, x.SeriesID, x.Status).Scan(&x.ID)
}

func (s *Store) GetSlot(ctx context.Context, id int64) (d.Slot, error) {
	x, err := scanSlot(s.q.QueryRowContext(ctx, `SELECT `+slotCols+` FROM slots WHERE id = $1`, id))
	return x, notFound(err)
}

func (s *Store) UpdateSlot(ctx context.Context, x d.Slot) error {
	_, err := s.q.ExecContext(ctx, `UPDATE slots SET starts_at = $2, ends_at = $3, seats = $4, series_id = $5, status = $6 WHERE id = $1`,
		x.ID, x.StartsAt, x.EndsAt, x.Seats, x.SeriesID, x.Status)
	return err
}

func (s *Store) DeleteSlot(ctx context.Context, id int64) error {
	_, err := s.q.ExecContext(ctx, `DELETE FROM slots WHERE id = $1`, id)
	return err
}

func (s *Store) ListSlots(ctx context.Context, f store.SlotFilter) ([]d.Slot, error) {
	rows, err := s.q.QueryContext(ctx, `SELECT `+slotCols+` FROM slots
		WHERE ($1::bigint = 0 OR teacher_id = $1) AND ($2::timestamptz IS NULL OR starts_at >= $2)
		AND ($3::timestamptz IS NULL OR starts_at < $3) AND ($4 = '' OR series_id = $4) AND ($5 = '' OR status = $5)
		ORDER BY starts_at, id`, f.TeacherID, nullTime(f.From), nullTime(f.To), f.SeriesID, string(f.Status))
	return collect(rows, err, func(r *sql.Rows) (d.Slot, error) { return scanSlot(r) })
}

// --- bookings ---

const bookingCols = `id, slot_id, student_id, teacher_id, starts_at, ends_at, kind, status, counts_to_budget, paid_extra,
	makeup_for, plan_id, note, created_at`

func scanBooking(r scanner) (d.Booking, error) {
	var b d.Booking
	var makeup, plan sql.NullInt64
	err := r.Scan(&b.ID, &b.SlotID, &b.StudentID, &b.TeacherID, &b.StartsAt, &b.EndsAt, &b.Kind, &b.Status, &b.CountsToBudget,
		&b.PaidExtra, &makeup, &plan, &b.Note, &b.CreatedAt)
	b.MakeupFor, b.PlanID = idPtr(makeup), idPtr(plan)
	return b, err
}

func (s *Store) CreateBooking(ctx context.Context, b *d.Booking) error {
	err := s.q.QueryRowContext(ctx, `INSERT INTO bookings (slot_id, student_id, teacher_id, starts_at, ends_at, kind, status,
		counts_to_budget, paid_extra, makeup_for, plan_id, note, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13) RETURNING id`,
		b.SlotID, b.StudentID, b.TeacherID, b.StartsAt, b.EndsAt, b.Kind, b.Status, b.CountsToBudget, b.PaidExtra,
		nullID(b.MakeupFor), nullID(b.PlanID), b.Note, b.CreatedAt).Scan(&b.ID)
	if uniqueViolation(err) {
		return fmt.Errorf("%w: already booked in this slot", d.ErrConflict)
	}
	return err
}

func (s *Store) GetBooking(ctx context.Context, id int64) (d.Booking, error) {
	b, err := scanBooking(s.q.QueryRowContext(ctx, `SELECT `+bookingCols+` FROM bookings WHERE id = $1`, id))
	return b, notFound(err)
}

func (s *Store) UpdateBooking(ctx context.Context, b d.Booking) error {
	_, err := s.q.ExecContext(ctx, `UPDATE bookings SET slot_id = $2, starts_at = $3, ends_at = $4, kind = $5, status = $6,
		counts_to_budget = $7, paid_extra = $8, makeup_for = $9, plan_id = $10, note = $11 WHERE id = $1`,
		b.ID, b.SlotID, b.StartsAt, b.EndsAt, b.Kind, b.Status, b.CountsToBudget, b.PaidExtra, nullID(b.MakeupFor), nullID(b.PlanID), b.Note)
	if uniqueViolation(err) {
		return fmt.Errorf("%w: already booked in this slot", d.ErrConflict)
	}
	return err
}

func (s *Store) ListBookings(ctx context.Context, f store.BookingFilter) ([]d.Booking, error) {
	rows, err := s.q.QueryContext(ctx, `SELECT `+bookingCols+` FROM bookings
		WHERE ($1::bigint = 0 OR student_id = $1) AND ($2::bigint = 0 OR teacher_id = $2) AND ($3::bigint = 0 OR slot_id = $3)
		AND ($4::bigint = 0 OR plan_id = $4) AND ($5::bigint = 0 OR makeup_for = $5)
		AND (cardinality($6::text[]) = 0 OR kind = ANY($6::text[])) AND (cardinality($7::text[]) = 0 OR status = ANY($7::text[]))
		AND ($8::timestamptz IS NULL OR starts_at >= $8) AND ($9::timestamptz IS NULL OR starts_at < $9)
		AND (NOT $10::boolean OR counts_to_budget)
		ORDER BY starts_at, id`,
		f.StudentID, f.TeacherID, f.SlotID, f.PlanID, f.MakeupFor, strs(f.Kinds), strs(f.Statuses), nullTime(f.From), nullTime(f.To), f.CountsOnly)
	return collect(rows, err, func(r *sql.Rows) (d.Booking, error) { return scanBooking(r) })
}

// --- plans ---

const planCols = `id, student_id, teacher_id, pattern, suggested, start_date, status, created_at`

func scanPlan(r scanner) (d.WeeklyPlan, error) {
	var p d.WeeklyPlan
	var pattern, suggested []byte
	if err := r.Scan(&p.ID, &p.StudentID, &p.TeacherID, &pattern, &suggested, &p.StartDate, &p.Status, &p.CreatedAt); err != nil {
		return p, err
	}
	return p, errors.Join(json.Unmarshal(pattern, &p.Pattern), json.Unmarshal(suggested, &p.Suggested))
}

func planJSON(p d.WeeklyPlan) (string, string) {
	if p.Pattern == nil {
		p.Pattern = []d.PlanSlot{}
	}
	if p.Suggested == nil {
		p.Suggested = []d.PlanSlot{}
	}
	a, _ := toJSON(p.Pattern)
	b, _ := toJSON(p.Suggested)
	return a, b
}

func (s *Store) CreatePlan(ctx context.Context, p *d.WeeklyPlan) error {
	pattern, suggested := planJSON(*p)
	return s.q.QueryRowContext(ctx, `INSERT INTO weekly_plans (student_id, teacher_id, pattern, suggested, start_date, status, created_at)
		VALUES ($1, $2, $3::jsonb, $4::jsonb, $5, $6, $7) RETURNING id`,
		p.StudentID, p.TeacherID, pattern, suggested, p.StartDate, p.Status, p.CreatedAt).Scan(&p.ID)
}

func (s *Store) GetPlan(ctx context.Context, id int64) (d.WeeklyPlan, error) {
	p, err := scanPlan(s.q.QueryRowContext(ctx, `SELECT `+planCols+` FROM weekly_plans WHERE id = $1`, id))
	return p, notFound(err)
}

func (s *Store) UpdatePlan(ctx context.Context, p d.WeeklyPlan) error {
	pattern, suggested := planJSON(p)
	_, err := s.q.ExecContext(ctx, `UPDATE weekly_plans SET pattern = $2::jsonb, suggested = $3::jsonb, start_date = $4, status = $5 WHERE id = $1`,
		p.ID, pattern, suggested, p.StartDate, p.Status)
	return err
}

func (s *Store) ListPlans(ctx context.Context, f store.PlanFilter) ([]d.WeeklyPlan, error) {
	rows, err := s.q.QueryContext(ctx, `SELECT `+planCols+` FROM weekly_plans
		WHERE ($1::bigint = 0 OR student_id = $1) AND ($2::bigint = 0 OR teacher_id = $2)
		AND (cardinality($3::text[]) = 0 OR status = ANY($3::text[])) ORDER BY id`,
		f.StudentID, f.TeacherID, strs(f.Statuses))
	return collect(rows, err, func(r *sql.Rows) (d.WeeklyPlan, error) { return scanPlan(r) })
}

// --- requests ---

const requestCols = `id, kind, status, requester_id, approver_role, approver_id, booking_id, slot_id, target_slot_id, payload, created_at, decided_at`

func scanRequest(r scanner) (d.Request, error) {
	var x d.Request
	var approver, booking, slot, target sql.NullInt64
	var decided sql.NullTime
	var payload []byte
	if err := r.Scan(&x.ID, &x.Kind, &x.Status, &x.RequesterID, &x.ApproverRole, &approver, &booking, &slot, &target, &payload, &x.CreatedAt, &decided); err != nil {
		return x, err
	}
	x.ApproverID, x.BookingID, x.SlotID, x.TargetSlotID, x.DecidedAt = idPtr(approver), idPtr(booking), idPtr(slot), idPtr(target), timePtr(decided)
	return x, json.Unmarshal(payload, &x.Payload)
}

func payloadJSON(p map[string]any) string {
	if p == nil {
		p = map[string]any{}
	}
	s, _ := toJSON(p)
	return s
}

func (s *Store) CreateRequest(ctx context.Context, x *d.Request) error {
	return s.q.QueryRowContext(ctx, `INSERT INTO requests (kind, status, requester_id, approver_role, approver_id, booking_id, slot_id,
		target_slot_id, payload, created_at, decided_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10, $11) RETURNING id`,
		x.Kind, x.Status, x.RequesterID, x.ApproverRole, nullID(x.ApproverID), nullID(x.BookingID), nullID(x.SlotID), nullID(x.TargetSlotID),
		payloadJSON(x.Payload), x.CreatedAt, x.DecidedAt).Scan(&x.ID)
}

func (s *Store) GetRequest(ctx context.Context, id int64) (d.Request, error) {
	x, err := scanRequest(s.q.QueryRowContext(ctx, `SELECT `+requestCols+` FROM requests WHERE id = $1`, id))
	return x, notFound(err)
}

func (s *Store) UpdateRequest(ctx context.Context, x d.Request) error {
	_, err := s.q.ExecContext(ctx, `UPDATE requests SET status = $2, approver_id = $3, payload = $4::jsonb, decided_at = $5 WHERE id = $1`,
		x.ID, x.Status, nullID(x.ApproverID), payloadJSON(x.Payload), x.DecidedAt)
	return err
}

func (s *Store) ListRequests(ctx context.Context, f store.RequestFilter) ([]d.Request, error) {
	rows, err := s.q.QueryContext(ctx, `SELECT `+requestCols+` FROM requests
		WHERE ($1::bigint = 0 OR requester_id = $1) AND ($2 = '' OR approver_role = $2) AND ($3::bigint = 0 OR approver_id = $3)
		AND ($4::bigint = 0 OR booking_id = $4) AND (cardinality($5::text[]) = 0 OR status = ANY($5::text[])) ORDER BY id`,
		f.RequesterID, string(f.ApproverRole), f.ApproverID, f.BookingID, strs(f.Statuses))
	return collect(rows, err, func(r *sql.Rows) (d.Request, error) { return scanRequest(r) })
}

// --- applications ---

const appCols = `id, kind, user_id, status, payload, info_request, response, created_at, decided_at`

func scanApp(r scanner) (d.Application, error) {
	var a d.Application
	var payload []byte
	var decided sql.NullTime
	if err := r.Scan(&a.ID, &a.Kind, &a.UserID, &a.Status, &payload, &a.InfoRequest, &a.Response, &a.CreatedAt, &decided); err != nil {
		return a, err
	}
	a.DecidedAt = timePtr(decided)
	return a, json.Unmarshal(payload, &a.Payload)
}

func (s *Store) CreateApplication(ctx context.Context, a *d.Application) error {
	return s.q.QueryRowContext(ctx, `INSERT INTO applications (kind, user_id, status, payload, info_request, response, created_at, decided_at)
		VALUES ($1, $2, $3, $4::jsonb, $5, $6, $7, $8) RETURNING id`,
		a.Kind, a.UserID, a.Status, payloadJSON(a.Payload), a.InfoRequest, a.Response, a.CreatedAt, a.DecidedAt).Scan(&a.ID)
}

func (s *Store) GetApplication(ctx context.Context, id int64) (d.Application, error) {
	a, err := scanApp(s.q.QueryRowContext(ctx, `SELECT `+appCols+` FROM applications WHERE id = $1`, id))
	return a, notFound(err)
}

func (s *Store) UpdateApplication(ctx context.Context, a d.Application) error {
	_, err := s.q.ExecContext(ctx, `UPDATE applications SET status = $2, payload = $3::jsonb, info_request = $4, response = $5, decided_at = $6 WHERE id = $1`,
		a.ID, a.Status, payloadJSON(a.Payload), a.InfoRequest, a.Response, a.DecidedAt)
	return err
}

func (s *Store) ListApplications(ctx context.Context, f store.ApplicationFilter) ([]d.Application, error) {
	rows, err := s.q.QueryContext(ctx, `SELECT `+appCols+` FROM applications
		WHERE ($1::bigint = 0 OR user_id = $1) AND ($2 = '' OR kind = $2) AND (cardinality($3::text[]) = 0 OR status = ANY($3::text[])) ORDER BY id`,
		f.UserID, string(f.Kind), strs(f.Statuses))
	return collect(rows, err, func(r *sql.Rows) (d.Application, error) { return scanApp(r) })
}

// --- change log ---

func (s *Store) AddChange(ctx context.Context, c *d.ChangeEntry) error {
	return s.q.QueryRowContext(ctx, `INSERT INTO change_log (user_id, kind, at) VALUES ($1, $2, $3) RETURNING id`, c.UserID, c.Kind, c.At).Scan(&c.ID)
}

func (s *Store) CountChanges(ctx context.Context, userID int64, from, to time.Time) (int, error) {
	var n int
	err := s.q.QueryRowContext(ctx, `SELECT count(*) FROM change_log WHERE user_id = $1
		AND ($2::timestamptz IS NULL OR at >= $2) AND ($3::timestamptz IS NULL OR at < $3)`, userID, nullTime(from), nullTime(to)).Scan(&n)
	return n, err
}

// --- tasks ---

const taskCols = `id, teacher_id, student_id, title, details, due_date, material_id, done, created_at`

func scanTask(r scanner) (d.Task, error) {
	var t d.Task
	var mat sql.NullInt64
	err := r.Scan(&t.ID, &t.TeacherID, &t.StudentID, &t.Title, &t.Details, &t.DueDate, &mat, &t.Done, &t.CreatedAt)
	t.MaterialID = idPtr(mat)
	return t, err
}

func (s *Store) CreateTask(ctx context.Context, t *d.Task) error {
	return s.q.QueryRowContext(ctx, `INSERT INTO tasks (teacher_id, student_id, title, details, due_date, material_id, done, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
		t.TeacherID, t.StudentID, t.Title, t.Details, t.DueDate, nullID(t.MaterialID), t.Done, t.CreatedAt).Scan(&t.ID)
}

func (s *Store) GetTask(ctx context.Context, id int64) (d.Task, error) {
	t, err := scanTask(s.q.QueryRowContext(ctx, `SELECT `+taskCols+` FROM tasks WHERE id = $1`, id))
	return t, notFound(err)
}

func (s *Store) UpdateTask(ctx context.Context, t d.Task) error {
	_, err := s.q.ExecContext(ctx, `UPDATE tasks SET title = $2, details = $3, due_date = $4, material_id = $5, done = $6 WHERE id = $1`,
		t.ID, t.Title, t.Details, t.DueDate, nullID(t.MaterialID), t.Done)
	return err
}

func (s *Store) ListTasks(ctx context.Context, f store.TaskFilter) ([]d.Task, error) {
	rows, err := s.q.QueryContext(ctx, `SELECT `+taskCols+` FROM tasks
		WHERE ($1::bigint = 0 OR student_id = $1) AND ($2::bigint = 0 OR teacher_id = $2) ORDER BY id`, f.StudentID, f.TeacherID)
	return collect(rows, err, func(r *sql.Rows) (d.Task, error) { return scanTask(r) })
}

// --- materials ---

const materialCols = `id, teacher_id, title, kind, url, shared_with, created_at`

func scanMaterial(r scanner) (d.Material, error) {
	var m d.Material
	var shared []byte
	if err := r.Scan(&m.ID, &m.TeacherID, &m.Title, &m.Kind, &m.URL, &shared, &m.CreatedAt); err != nil {
		return m, err
	}
	return m, json.Unmarshal(shared, &m.SharedWith)
}

func sharedJSON(ids []int64) string {
	if ids == nil {
		ids = []int64{}
	}
	s, _ := toJSON(ids)
	return s
}

func (s *Store) CreateMaterial(ctx context.Context, m *d.Material) error {
	return s.q.QueryRowContext(ctx, `INSERT INTO materials (teacher_id, title, kind, url, shared_with, created_at)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6) RETURNING id`, m.TeacherID, m.Title, m.Kind, m.URL, sharedJSON(m.SharedWith), m.CreatedAt).Scan(&m.ID)
}

func (s *Store) GetMaterial(ctx context.Context, id int64) (d.Material, error) {
	m, err := scanMaterial(s.q.QueryRowContext(ctx, `SELECT `+materialCols+` FROM materials WHERE id = $1`, id))
	return m, notFound(err)
}

func (s *Store) UpdateMaterial(ctx context.Context, m d.Material) error {
	_, err := s.q.ExecContext(ctx, `UPDATE materials SET title = $2, kind = $3, url = $4, shared_with = $5::jsonb WHERE id = $1`,
		m.ID, m.Title, m.Kind, m.URL, sharedJSON(m.SharedWith))
	return err
}

func (s *Store) ListMaterials(ctx context.Context, f store.MaterialFilter) ([]d.Material, error) {
	rows, err := s.q.QueryContext(ctx, `SELECT `+materialCols+` FROM materials
		WHERE ($1::bigint = 0 OR teacher_id = $1) AND ($2::bigint = 0 OR shared_with @> jsonb_build_array($2::bigint)) ORDER BY id`,
		f.TeacherID, f.SharedWith)
	return collect(rows, err, func(r *sql.Rows) (d.Material, error) { return scanMaterial(r) })
}

// --- notifications ---

func scanNotification(r scanner) (d.Notification, error) {
	var n d.Notification
	var read sql.NullTime
	err := r.Scan(&n.ID, &n.UserID, &n.Kind, &n.Title, &n.Body, &read, &n.CreatedAt)
	n.ReadAt = timePtr(read)
	return n, err
}

func (s *Store) CreateNotification(ctx context.Context, n *d.Notification) error {
	return s.q.QueryRowContext(ctx, `INSERT INTO notifications (user_id, kind, title, body, created_at) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		n.UserID, n.Kind, n.Title, n.Body, n.CreatedAt).Scan(&n.ID)
}

func (s *Store) ListNotifications(ctx context.Context, userID int64, limit int) ([]d.Notification, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.q.QueryContext(ctx, `SELECT id, user_id, kind, title, body, read_at, created_at FROM notifications
		WHERE user_id = $1 ORDER BY id DESC LIMIT $2`, userID, limit)
	return collect(rows, err, func(r *sql.Rows) (d.Notification, error) { return scanNotification(r) })
}

func (s *Store) MarkNotificationRead(ctx context.Context, userID, id int64, at time.Time) error {
	res, err := s.q.ExecContext(ctx, `UPDATE notifications SET read_at = $3 WHERE id = $1 AND user_id = $2`, id, userID, at)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return d.ErrNotFound
	}
	return nil
}

// --- invoices ---

const invoiceCols = `id, student_id, amount, description, due_date, paid_at, created_at`

func scanInvoice(r scanner) (d.Invoice, error) {
	var i d.Invoice
	var paid sql.NullTime
	err := r.Scan(&i.ID, &i.StudentID, &i.Amount, &i.Description, &i.DueDate, &paid, &i.CreatedAt)
	i.PaidAt = timePtr(paid)
	return i, err
}

func (s *Store) CreateInvoice(ctx context.Context, i *d.Invoice) error {
	return s.q.QueryRowContext(ctx, `INSERT INTO invoices (student_id, amount, description, due_date, paid_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`, i.StudentID, i.Amount, i.Description, i.DueDate, i.PaidAt, i.CreatedAt).Scan(&i.ID)
}

func (s *Store) GetInvoice(ctx context.Context, id int64) (d.Invoice, error) {
	i, err := scanInvoice(s.q.QueryRowContext(ctx, `SELECT `+invoiceCols+` FROM invoices WHERE id = $1`, id))
	return i, notFound(err)
}

func (s *Store) UpdateInvoice(ctx context.Context, i d.Invoice) error {
	_, err := s.q.ExecContext(ctx, `UPDATE invoices SET amount = $2, description = $3, due_date = $4, paid_at = $5 WHERE id = $1`,
		i.ID, i.Amount, i.Description, i.DueDate, i.PaidAt)
	return err
}

func (s *Store) ListInvoices(ctx context.Context, f store.InvoiceFilter) ([]d.Invoice, error) {
	rows, err := s.q.QueryContext(ctx, `SELECT `+invoiceCols+` FROM invoices
		WHERE ($1::bigint = 0 OR student_id = $1) AND (NOT $2::boolean OR paid_at IS NULL) AND ($3 = '' OR due_date < $3) ORDER BY id`,
		f.StudentID, f.Unpaid, f.DueBefore)
	return collect(rows, err, func(r *sql.Rows) (d.Invoice, error) { return scanInvoice(r) })
}
