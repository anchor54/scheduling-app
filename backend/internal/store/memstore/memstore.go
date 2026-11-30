// Package memstore is an in-memory Store. It serialises transactions with a
// mutex, which makes it correct for tests and single-process local runs.
// Rollback is supported by snapshotting state at the start of a transaction.
package memstore

import (
	"context"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	d "github.com/anchor54/scheduling-app/backend/internal/domain"
	"github.com/anchor54/scheduling-app/backend/internal/store"
)

type state struct {
	seq           int64
	users         map[int64]d.User
	students      map[int64]d.StudentProfile
	teachers      map[int64]d.TeacherProfile
	settings      *d.Settings
	slots         map[int64]d.Slot
	bookings      map[int64]d.Booking
	plans         map[int64]d.WeeklyPlan
	requests      map[int64]d.Request
	apps          map[int64]d.Application
	changes       map[int64]d.ChangeEntry
	tasks         map[int64]d.Task
	materials     map[int64]d.Material
	notifications map[int64]d.Notification
	invoices      map[int64]d.Invoice
}

func newState() *state {
	return &state{
		users: map[int64]d.User{}, students: map[int64]d.StudentProfile{}, teachers: map[int64]d.TeacherProfile{},
		slots: map[int64]d.Slot{}, bookings: map[int64]d.Booking{}, plans: map[int64]d.WeeklyPlan{},
		requests: map[int64]d.Request{}, apps: map[int64]d.Application{}, changes: map[int64]d.ChangeEntry{},
		tasks: map[int64]d.Task{}, materials: map[int64]d.Material{}, notifications: map[int64]d.Notification{},
		invoices: map[int64]d.Invoice{},
	}
}

func (s *state) clone() *state {
	c := &state{seq: s.seq,
		users: cloneMap(s.users), students: cloneMap(s.students), teachers: cloneMap(s.teachers),
		slots: cloneMap(s.slots), bookings: cloneMap(s.bookings), plans: cloneMap(s.plans),
		requests: cloneMap(s.requests), apps: cloneMap(s.apps), changes: cloneMap(s.changes),
		tasks: cloneMap(s.tasks), materials: cloneMap(s.materials), notifications: cloneMap(s.notifications),
		invoices: cloneMap(s.invoices)}
	if s.settings != nil {
		st := *s.settings
		c.settings = &st
	}
	return c
}

func cloneMap[K comparable, V any](m map[K]V) map[K]V {
	out := make(map[K]V, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

type Store struct {
	txMu *sync.Mutex   // serialises transactions
	mu   *sync.RWMutex // guards st
	st   **state
	inTx bool
}

func New() *Store {
	st := newState()
	return &Store{txMu: &sync.Mutex{}, mu: &sync.RWMutex{}, st: &st}
}

var _ store.Store = (*Store)(nil)

func (s *Store) WithTx(ctx context.Context, fn func(tx store.Store) error) error {
	if s.inTx {
		return fn(s)
	}
	s.txMu.Lock()
	defer s.txMu.Unlock()
	s.mu.RLock()
	snapshot := (*s.st).clone()
	s.mu.RUnlock()
	tx := &Store{txMu: s.txMu, mu: s.mu, st: s.st, inTx: true}
	if err := fn(tx); err != nil {
		s.mu.Lock()
		*s.st = snapshot
		s.mu.Unlock()
		return err
	}
	return nil
}

func (s *Store) Lock(ctx context.Context, key string) error { return nil }

func (s *Store) read() (*state, func()) {
	s.mu.RLock()
	return *s.st, s.mu.RUnlock
}

func (s *Store) write() (*state, func()) {
	s.mu.Lock()
	return *s.st, s.mu.Unlock
}

func (st *state) next() int64 { st.seq++; return st.seq }

func get[V any](m map[int64]V, id int64) (V, error) {
	v, ok := m[id]
	if !ok {
		var zero V
		return zero, d.ErrNotFound
	}
	return v, nil
}

func sortedValues[V any](m map[int64]V, keep func(V) bool) []V {
	ids := make([]int64, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	out := []V{}
	for _, id := range ids {
		if keep(m[id]) {
			out = append(out, m[id])
		}
	}
	return out
}

func inRange(t, from, to time.Time) bool {
	if !from.IsZero() && t.Before(from) {
		return false
	}
	if !to.IsZero() && !t.Before(to) {
		return false
	}
	return true
}

func in[T comparable](list []T, v T) bool { return len(list) == 0 || slices.Contains(list, v) }

// --- users ---

func (s *Store) CreateUser(ctx context.Context, u *d.User) error {
	st, done := s.write()
	defer done()
	for _, x := range st.users {
		if (u.Email != "" && strings.EqualFold(x.Email, u.Email)) || (u.Phone != "" && x.Phone == u.Phone) {
			return d.ErrConflict
		}
	}
	u.ID = st.next()
	st.users[u.ID] = *u
	return nil
}

func (s *Store) GetUser(ctx context.Context, id int64) (d.User, error) {
	st, done := s.read()
	defer done()
	return get(st.users, id)
}

func (s *Store) GetUserByLogin(ctx context.Context, login string) (d.User, error) {
	st, done := s.read()
	defer done()
	for _, u := range st.users {
		if (u.Email != "" && strings.EqualFold(u.Email, login)) || (u.Phone != "" && u.Phone == login) {
			return u, nil
		}
	}
	return d.User{}, d.ErrNotFound
}

func (s *Store) UpdateUser(ctx context.Context, u d.User) error {
	st, done := s.write()
	defer done()
	if _, ok := st.users[u.ID]; !ok {
		return d.ErrNotFound
	}
	st.users[u.ID] = u
	return nil
}

func (s *Store) ListUsers(ctx context.Context, f store.UserFilter) ([]d.User, error) {
	st, done := s.read()
	defer done()
	return sortedValues(st.users, func(u d.User) bool {
		return (f.Role == "" || u.Role == f.Role) && in(f.Status, u.Status)
	}), nil
}

// --- profiles & settings ---

func (s *Store) GetStudentProfile(ctx context.Context, id int64) (d.StudentProfile, error) {
	st, done := s.read()
	defer done()
	return get(st.students, id)
}

func (s *Store) PutStudentProfile(ctx context.Context, p d.StudentProfile) error {
	st, done := s.write()
	defer done()
	st.students[p.UserID] = p
	return nil
}

func (s *Store) GetTeacherProfile(ctx context.Context, id int64) (d.TeacherProfile, error) {
	st, done := s.read()
	defer done()
	return get(st.teachers, id)
}

func (s *Store) PutTeacherProfile(ctx context.Context, p d.TeacherProfile) error {
	st, done := s.write()
	defer done()
	st.teachers[p.UserID] = p
	return nil
}

func (s *Store) GetSettings(ctx context.Context) (d.Settings, error) {
	st, done := s.read()
	defer done()
	if st.settings == nil {
		return d.DefaultSettings(), nil
	}
	return *st.settings, nil
}

func (s *Store) PutSettings(ctx context.Context, v d.Settings) error {
	st, done := s.write()
	defer done()
	st.settings = &v
	return nil
}

// --- slots ---

func (s *Store) CreateSlot(ctx context.Context, x *d.Slot) error {
	st, done := s.write()
	defer done()
	x.ID = st.next()
	st.slots[x.ID] = *x
	return nil
}

func (s *Store) GetSlot(ctx context.Context, id int64) (d.Slot, error) {
	st, done := s.read()
	defer done()
	return get(st.slots, id)
}

func (s *Store) UpdateSlot(ctx context.Context, x d.Slot) error {
	st, done := s.write()
	defer done()
	if _, ok := st.slots[x.ID]; !ok {
		return d.ErrNotFound
	}
	st.slots[x.ID] = x
	return nil
}

func (s *Store) DeleteSlot(ctx context.Context, id int64) error {
	st, done := s.write()
	defer done()
	delete(st.slots, id)
	return nil
}

func (s *Store) ListSlots(ctx context.Context, f store.SlotFilter) ([]d.Slot, error) {
	st, done := s.read()
	defer done()
	out := sortedValues(st.slots, func(x d.Slot) bool {
		return (f.TeacherID == 0 || x.TeacherID == f.TeacherID) && inRange(x.StartsAt, f.From, f.To) &&
			(f.SeriesID == "" || x.SeriesID == f.SeriesID) && (f.Status == "" || x.Status == f.Status)
	})
	sort.SliceStable(out, func(i, j int) bool { return out[i].StartsAt.Before(out[j].StartsAt) })
	return out, nil
}

// --- bookings ---

func (s *Store) CreateBooking(ctx context.Context, b *d.Booking) error {
	st, done := s.write()
	defer done()
	b.ID = st.next()
	st.bookings[b.ID] = *b
	return nil
}

func (s *Store) GetBooking(ctx context.Context, id int64) (d.Booking, error) {
	st, done := s.read()
	defer done()
	return get(st.bookings, id)
}

func (s *Store) UpdateBooking(ctx context.Context, b d.Booking) error {
	st, done := s.write()
	defer done()
	if _, ok := st.bookings[b.ID]; !ok {
		return d.ErrNotFound
	}
	st.bookings[b.ID] = b
	return nil
}

func (s *Store) ListBookings(ctx context.Context, f store.BookingFilter) ([]d.Booking, error) {
	st, done := s.read()
	defer done()
	out := sortedValues(st.bookings, func(b d.Booking) bool {
		return (f.StudentID == 0 || b.StudentID == f.StudentID) && (f.TeacherID == 0 || b.TeacherID == f.TeacherID) &&
			(f.SlotID == 0 || b.SlotID == f.SlotID) && (f.PlanID == 0 || (b.PlanID != nil && *b.PlanID == f.PlanID)) &&
			(f.MakeupFor == 0 || (b.MakeupFor != nil && *b.MakeupFor == f.MakeupFor)) &&
			in(f.Kinds, b.Kind) && in(f.Statuses, b.Status) && inRange(b.StartsAt, f.From, f.To) &&
			(!f.CountsOnly || b.CountsToBudget)
	})
	sort.SliceStable(out, func(i, j int) bool { return out[i].StartsAt.Before(out[j].StartsAt) })
	return out, nil
}

// --- plans ---

func (s *Store) CreatePlan(ctx context.Context, p *d.WeeklyPlan) error {
	st, done := s.write()
	defer done()
	p.ID = st.next()
	st.plans[p.ID] = *p
	return nil
}

func (s *Store) GetPlan(ctx context.Context, id int64) (d.WeeklyPlan, error) {
	st, done := s.read()
	defer done()
	return get(st.plans, id)
}

func (s *Store) UpdatePlan(ctx context.Context, p d.WeeklyPlan) error {
	st, done := s.write()
	defer done()
	if _, ok := st.plans[p.ID]; !ok {
		return d.ErrNotFound
	}
	st.plans[p.ID] = p
	return nil
}

func (s *Store) ListPlans(ctx context.Context, f store.PlanFilter) ([]d.WeeklyPlan, error) {
	st, done := s.read()
	defer done()
	return sortedValues(st.plans, func(p d.WeeklyPlan) bool {
		return (f.StudentID == 0 || p.StudentID == f.StudentID) && (f.TeacherID == 0 || p.TeacherID == f.TeacherID) && in(f.Statuses, p.Status)
	}), nil
}

// --- requests ---

func (s *Store) CreateRequest(ctx context.Context, r *d.Request) error {
	st, done := s.write()
	defer done()
	r.ID = st.next()
	st.requests[r.ID] = *r
	return nil
}

func (s *Store) GetRequest(ctx context.Context, id int64) (d.Request, error) {
	st, done := s.read()
	defer done()
	return get(st.requests, id)
}

func (s *Store) UpdateRequest(ctx context.Context, r d.Request) error {
	st, done := s.write()
	defer done()
	if _, ok := st.requests[r.ID]; !ok {
		return d.ErrNotFound
	}
	st.requests[r.ID] = r
	return nil
}

func (s *Store) ListRequests(ctx context.Context, f store.RequestFilter) ([]d.Request, error) {
	st, done := s.read()
	defer done()
	return sortedValues(st.requests, func(r d.Request) bool {
		return (f.RequesterID == 0 || r.RequesterID == f.RequesterID) && (f.ApproverRole == "" || r.ApproverRole == f.ApproverRole) &&
			(f.ApproverID == 0 || (r.ApproverID != nil && *r.ApproverID == f.ApproverID)) &&
			(f.BookingID == 0 || (r.BookingID != nil && *r.BookingID == f.BookingID)) && in(f.Statuses, r.Status)
	}), nil
}

// --- applications ---

func (s *Store) CreateApplication(ctx context.Context, a *d.Application) error {
	st, done := s.write()
	defer done()
	a.ID = st.next()
	st.apps[a.ID] = *a
	return nil
}

func (s *Store) GetApplication(ctx context.Context, id int64) (d.Application, error) {
	st, done := s.read()
	defer done()
	return get(st.apps, id)
}

func (s *Store) UpdateApplication(ctx context.Context, a d.Application) error {
	st, done := s.write()
	defer done()
	if _, ok := st.apps[a.ID]; !ok {
		return d.ErrNotFound
	}
	st.apps[a.ID] = a
	return nil
}

func (s *Store) ListApplications(ctx context.Context, f store.ApplicationFilter) ([]d.Application, error) {
	st, done := s.read()
	defer done()
	return sortedValues(st.apps, func(a d.Application) bool {
		return (f.UserID == 0 || a.UserID == f.UserID) && (f.Kind == "" || a.Kind == f.Kind) && in(f.Statuses, a.Status)
	}), nil
}

// --- change log ---

func (s *Store) AddChange(ctx context.Context, c *d.ChangeEntry) error {
	st, done := s.write()
	defer done()
	c.ID = st.next()
	st.changes[c.ID] = *c
	return nil
}

func (s *Store) CountChanges(ctx context.Context, userID int64, from, to time.Time) (int, error) {
	st, done := s.read()
	defer done()
	n := 0
	for _, c := range st.changes {
		if c.UserID == userID && inRange(c.At, from, to) {
			n++
		}
	}
	return n, nil
}

// --- tasks & materials ---

func (s *Store) CreateTask(ctx context.Context, t *d.Task) error {
	st, done := s.write()
	defer done()
	t.ID = st.next()
	st.tasks[t.ID] = *t
	return nil
}

func (s *Store) GetTask(ctx context.Context, id int64) (d.Task, error) {
	st, done := s.read()
	defer done()
	return get(st.tasks, id)
}

func (s *Store) UpdateTask(ctx context.Context, t d.Task) error {
	st, done := s.write()
	defer done()
	if _, ok := st.tasks[t.ID]; !ok {
		return d.ErrNotFound
	}
	st.tasks[t.ID] = t
	return nil
}

func (s *Store) ListTasks(ctx context.Context, f store.TaskFilter) ([]d.Task, error) {
	st, done := s.read()
	defer done()
	return sortedValues(st.tasks, func(t d.Task) bool {
		return (f.StudentID == 0 || t.StudentID == f.StudentID) && (f.TeacherID == 0 || t.TeacherID == f.TeacherID)
	}), nil
}

func (s *Store) CreateMaterial(ctx context.Context, m *d.Material) error {
	st, done := s.write()
	defer done()
	m.ID = st.next()
	st.materials[m.ID] = *m
	return nil
}

func (s *Store) GetMaterial(ctx context.Context, id int64) (d.Material, error) {
	st, done := s.read()
	defer done()
	return get(st.materials, id)
}

func (s *Store) UpdateMaterial(ctx context.Context, m d.Material) error {
	st, done := s.write()
	defer done()
	if _, ok := st.materials[m.ID]; !ok {
		return d.ErrNotFound
	}
	st.materials[m.ID] = m
	return nil
}

func (s *Store) ListMaterials(ctx context.Context, f store.MaterialFilter) ([]d.Material, error) {
	st, done := s.read()
	defer done()
	return sortedValues(st.materials, func(m d.Material) bool {
		return (f.TeacherID == 0 || m.TeacherID == f.TeacherID) && (f.SharedWith == 0 || slices.Contains(m.SharedWith, f.SharedWith))
	}), nil
}

// --- notifications & invoices ---

func (s *Store) CreateNotification(ctx context.Context, n *d.Notification) error {
	st, done := s.write()
	defer done()
	n.ID = st.next()
	st.notifications[n.ID] = *n
	return nil
}

func (s *Store) ListNotifications(ctx context.Context, userID int64, limit int) ([]d.Notification, error) {
	st, done := s.read()
	defer done()
	out := sortedValues(st.notifications, func(n d.Notification) bool { return n.UserID == userID })
	slices.Reverse(out)
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (s *Store) MarkNotificationRead(ctx context.Context, userID, id int64, at time.Time) error {
	st, done := s.write()
	defer done()
	n, ok := st.notifications[id]
	if !ok || n.UserID != userID {
		return d.ErrNotFound
	}
	n.ReadAt = &at
	st.notifications[id] = n
	return nil
}

func (s *Store) CreateInvoice(ctx context.Context, i *d.Invoice) error {
	st, done := s.write()
	defer done()
	i.ID = st.next()
	st.invoices[i.ID] = *i
	return nil
}

func (s *Store) GetInvoice(ctx context.Context, id int64) (d.Invoice, error) {
	st, done := s.read()
	defer done()
	return get(st.invoices, id)
}

func (s *Store) UpdateInvoice(ctx context.Context, i d.Invoice) error {
	st, done := s.write()
	defer done()
	if _, ok := st.invoices[i.ID]; !ok {
		return d.ErrNotFound
	}
	st.invoices[i.ID] = i
	return nil
}

func (s *Store) ListInvoices(ctx context.Context, f store.InvoiceFilter) ([]d.Invoice, error) {
	st, done := s.read()
	defer done()
	return sortedValues(st.invoices, func(i d.Invoice) bool {
		return (f.StudentID == 0 || i.StudentID == f.StudentID) && (!f.Unpaid || i.PaidAt == nil) &&
			(f.DueBefore == "" || i.DueDate < f.DueBefore)
	}), nil
}
