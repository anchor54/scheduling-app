-- Music Class Scheduler: initial schema.
-- Dates that are calendar days (due dates, plan start) are stored as text YYYY-MM-DD in studio time.

CREATE TABLE IF NOT EXISTS users (
    id            BIGSERIAL PRIMARY KEY,
    role          TEXT NOT NULL CHECK (role IN ('student', 'teacher', 'admin')),
    name          TEXT NOT NULL,
    email         TEXT NOT NULL DEFAULT '',
    phone         TEXT NOT NULL DEFAULT '',
    password_hash TEXT NOT NULL,
    status        TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS users_email_key ON users (lower(email)) WHERE email <> '';
CREATE UNIQUE INDEX IF NOT EXISTS users_phone_key ON users (phone) WHERE phone <> '';

CREATE TABLE IF NOT EXISTS student_profiles (
    user_id        BIGINT PRIMARY KEY REFERENCES users (id),
    instrument     TEXT NOT NULL DEFAULT '',
    experience     TEXT NOT NULL DEFAULT '',
    address        TEXT NOT NULL DEFAULT '',
    guardian_name  TEXT NOT NULL DEFAULT '',
    guardian_phone TEXT NOT NULL DEFAULT '',
    guardian_email TEXT NOT NULL DEFAULT '',
    monthly_budget INT NOT NULL DEFAULT 8,
    teacher_id     BIGINT REFERENCES users (id)
);

CREATE TABLE IF NOT EXISTS teacher_profiles (
    user_id        BIGINT PRIMARY KEY REFERENCES users (id),
    instruments    JSONB NOT NULL DEFAULT '[]',
    styles         JSONB NOT NULL DEFAULT '[]',
    bio            TEXT NOT NULL DEFAULT '',
    years_teaching INT NOT NULL DEFAULT 0,
    lesson_minutes INT NOT NULL DEFAULT 45,
    qualifications TEXT NOT NULL DEFAULT '',
    availability   JSONB NOT NULL DEFAULT '{}'
);

CREATE TABLE IF NOT EXISTS settings (
    id   INT PRIMARY KEY CHECK (id = 1),
    data JSONB NOT NULL
);

CREATE TABLE IF NOT EXISTS slots (
    id         BIGSERIAL PRIMARY KEY,
    teacher_id BIGINT NOT NULL REFERENCES users (id),
    starts_at  TIMESTAMPTZ NOT NULL,
    ends_at    TIMESTAMPTZ NOT NULL CHECK (ends_at > starts_at),
    seats      INT NOT NULL CHECK (seats > 0),
    series_id  TEXT NOT NULL DEFAULT '',
    status     TEXT NOT NULL CHECK (status IN ('open', 'cancelled'))
);
CREATE INDEX IF NOT EXISTS slots_teacher_time ON slots (teacher_id, starts_at);
CREATE INDEX IF NOT EXISTS slots_series ON slots (series_id) WHERE series_id <> '';

CREATE TABLE IF NOT EXISTS weekly_plans (
    id         BIGSERIAL PRIMARY KEY,
    student_id BIGINT NOT NULL REFERENCES users (id),
    teacher_id BIGINT NOT NULL REFERENCES users (id),
    pattern    JSONB NOT NULL,
    suggested  JSONB NOT NULL DEFAULT '[]',
    start_date TEXT NOT NULL,
    status     TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS plans_student ON weekly_plans (student_id, status);
CREATE INDEX IF NOT EXISTS plans_teacher ON weekly_plans (teacher_id, status);

CREATE TABLE IF NOT EXISTS bookings (
    id               BIGSERIAL PRIMARY KEY,
    slot_id          BIGINT NOT NULL REFERENCES slots (id),
    student_id       BIGINT NOT NULL REFERENCES users (id),
    teacher_id       BIGINT NOT NULL REFERENCES users (id),
    starts_at        TIMESTAMPTZ NOT NULL,
    ends_at          TIMESTAMPTZ NOT NULL,
    kind             TEXT NOT NULL CHECK (kind IN ('weekly', 'makeup', 'demo', 'extra')),
    status           TEXT NOT NULL,
    counts_to_budget BOOLEAN NOT NULL DEFAULT false,
    paid_extra       BOOLEAN NOT NULL DEFAULT false,
    makeup_for       BIGINT REFERENCES bookings (id),
    plan_id          BIGINT REFERENCES weekly_plans (id),
    note             TEXT NOT NULL DEFAULT '',
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS bookings_student_time ON bookings (student_id, starts_at);
CREATE INDEX IF NOT EXISTS bookings_teacher_time ON bookings (teacher_id, starts_at);
CREATE INDEX IF NOT EXISTS bookings_slot ON bookings (slot_id);
CREATE INDEX IF NOT EXISTS bookings_plan ON bookings (plan_id) WHERE plan_id IS NOT NULL;
-- A student holds at most one seat in a slot.
CREATE UNIQUE INDEX IF NOT EXISTS bookings_one_seat ON bookings (slot_id, student_id)
    WHERE status IN ('pending', 'confirmed', 'attended', 'missed');

CREATE TABLE IF NOT EXISTS requests (
    id             BIGSERIAL PRIMARY KEY,
    kind           TEXT NOT NULL,
    status         TEXT NOT NULL,
    requester_id   BIGINT NOT NULL REFERENCES users (id),
    approver_role  TEXT NOT NULL,
    approver_id    BIGINT REFERENCES users (id),
    booking_id     BIGINT REFERENCES bookings (id),
    slot_id        BIGINT REFERENCES slots (id),
    target_slot_id BIGINT REFERENCES slots (id),
    payload        JSONB NOT NULL DEFAULT '{}',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    decided_at     TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS requests_approver ON requests (approver_role, approver_id, status);
CREATE INDEX IF NOT EXISTS requests_requester ON requests (requester_id);

CREATE TABLE IF NOT EXISTS applications (
    id           BIGSERIAL PRIMARY KEY,
    kind         TEXT NOT NULL,
    user_id      BIGINT NOT NULL REFERENCES users (id),
    status       TEXT NOT NULL,
    payload      JSONB NOT NULL DEFAULT '{}',
    info_request TEXT NOT NULL DEFAULT '',
    response     TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    decided_at   TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS applications_status ON applications (status);

CREATE TABLE IF NOT EXISTS change_log (
    id      BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users (id),
    kind    TEXT NOT NULL,
    at      TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS change_log_user_at ON change_log (user_id, at);

CREATE TABLE IF NOT EXISTS materials (
    id          BIGSERIAL PRIMARY KEY,
    teacher_id  BIGINT NOT NULL REFERENCES users (id),
    title       TEXT NOT NULL,
    kind        TEXT NOT NULL,
    url         TEXT NOT NULL,
    shared_with JSONB NOT NULL DEFAULT '[]',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS tasks (
    id          BIGSERIAL PRIMARY KEY,
    teacher_id  BIGINT NOT NULL REFERENCES users (id),
    student_id  BIGINT NOT NULL REFERENCES users (id),
    title       TEXT NOT NULL,
    details     TEXT NOT NULL DEFAULT '',
    due_date    TEXT NOT NULL DEFAULT '',
    material_id BIGINT REFERENCES materials (id),
    done        BOOLEAN NOT NULL DEFAULT false,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS tasks_student ON tasks (student_id);

CREATE TABLE IF NOT EXISTS notifications (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT NOT NULL REFERENCES users (id),
    kind       TEXT NOT NULL,
    title      TEXT NOT NULL,
    body       TEXT NOT NULL DEFAULT '',
    read_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS notifications_user ON notifications (user_id, id DESC);

CREATE TABLE IF NOT EXISTS invoices (
    id          BIGSERIAL PRIMARY KEY,
    student_id  BIGINT NOT NULL REFERENCES users (id),
    amount      INT NOT NULL CHECK (amount > 0),
    description TEXT NOT NULL DEFAULT '',
    due_date    TEXT NOT NULL,
    paid_at     TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS invoices_student ON invoices (student_id);
