-- Fermata schema. Applied on every start; every statement is safe to repeat.
-- Moments are Unix seconds, calendar days are 'YYYY-MM-DD' in the school's time zone,
-- times of day are minutes after midnight, weekdays are 0 = Sunday ... 6 = Saturday.

CREATE TABLE IF NOT EXISTS schools (
    id           {{ID}},
    name         TEXT NOT NULL,
    timezone     TEXT NOT NULL,
    currency     TEXT NOT NULL,
    monthly_fee  BIGINT NOT NULL,
    extra_fee    BIGINT NOT NULL,
    class_min    BIGINT NOT NULL,
    student_code TEXT NOT NULL UNIQUE,
    teacher_code TEXT NOT NULL UNIQUE,
    created_at   BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS users (
    id            {{ID}},
    school_id     BIGINT NOT NULL REFERENCES schools (id),
    role          TEXT NOT NULL CHECK (role IN ('student', 'teacher', 'admin')),
    name          TEXT NOT NULL,
    email         TEXT NOT NULL,
    phone         TEXT NOT NULL DEFAULT '',
    instrument    TEXT NOT NULL DEFAULT '',
    password_hash TEXT NOT NULL,
    room          TEXT NOT NULL DEFAULT '',
    capacity      BIGINT NOT NULL DEFAULT 1,
    repeat_weeks  BIGINT NOT NULL DEFAULT 1,
    repeat_anchor TEXT NOT NULL DEFAULT '',
    repeat_until  TEXT NOT NULL DEFAULT '',
    created_at    BIGINT NOT NULL,
    deleted_at    BIGINT NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX IF NOT EXISTS users_email ON users (email) WHERE deleted_at = 0;
CREATE INDEX IF NOT EXISTS users_school ON users (school_id, role);

-- A teacher's weekly hours. Several rows on one weekday are split hours.
CREATE TABLE IF NOT EXISTS hours (
    id         {{ID}},
    teacher_id BIGINT NOT NULL REFERENCES users (id),
    weekday    BIGINT NOT NULL,
    start_min  BIGINT NOT NULL,
    end_min    BIGINT NOT NULL CHECK (end_min > start_min)
);
CREATE INDEX IF NOT EXISTS hours_teacher ON hours (teacher_id);

-- start_min = end_min = 0 means the whole day.
CREATE TABLE IF NOT EXISTS time_off (
    id         {{ID}},
    teacher_id BIGINT NOT NULL REFERENCES users (id),
    day        TEXT NOT NULL,
    start_min  BIGINT NOT NULL,
    end_min    BIGINT NOT NULL
);
CREATE INDEX IF NOT EXISTS time_off_teacher ON time_off (teacher_id, day);

-- A student's fixed weekly time. until_day = '' while it is running.
CREATE TABLE IF NOT EXISTS weekly (
    id               {{ID}},
    student_id       BIGINT NOT NULL REFERENCES users (id),
    teacher_id       BIGINT NOT NULL REFERENCES users (id),
    weekday          BIGINT NOT NULL,
    start_min        BIGINT NOT NULL,
    from_day         TEXT NOT NULL,
    until_day        TEXT NOT NULL DEFAULT '',
    ended_by_teacher BIGINT NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS weekly_teacher ON weekly (teacher_id, until_day);
CREATE UNIQUE INDEX IF NOT EXISTS weekly_one ON weekly (student_id) WHERE until_day = '';

CREATE TABLE IF NOT EXISTS classes (
    id         {{ID}},
    school_id  BIGINT NOT NULL REFERENCES schools (id),
    teacher_id BIGINT NOT NULL REFERENCES users (id),
    starts_at  BIGINT NOT NULL,
    ends_at    BIGINT NOT NULL,
    room       TEXT NOT NULL DEFAULT '',
    cancelled  BIGINT NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX IF NOT EXISTS classes_slot ON classes (teacher_id, starts_at) WHERE cancelled = 0;
CREATE INDEX IF NOT EXISTS classes_school ON classes (school_id, starts_at);

-- One student's place in one class.
-- status: booked -> attended | missed | cancelled | moved (replaced by another booking)
CREATE TABLE IF NOT EXISTS bookings (
    id         {{ID}},
    class_id   BIGINT NOT NULL REFERENCES classes (id),
    student_id BIGINT NOT NULL REFERENCES users (id),
    kind       TEXT NOT NULL CHECK (kind IN ('weekly', 'makeup', 'extra', 'demo')),
    status     TEXT NOT NULL,
    weekly_id  BIGINT NOT NULL DEFAULT 0,
    weekly_day TEXT NOT NULL DEFAULT '',
    created_at BIGINT NOT NULL
);
CREATE INDEX IF NOT EXISTS bookings_class ON bookings (class_id);
CREATE INDEX IF NOT EXISTS bookings_student ON bookings (student_id);
CREATE UNIQUE INDEX IF NOT EXISTS bookings_weekly ON bookings (weekly_id, weekly_day) WHERE weekly_id <> 0;
CREATE UNIQUE INDEX IF NOT EXISTS bookings_seat ON bookings (class_id, student_id) WHERE status IN ('booked', 'attended', 'missed');

-- expires_at = 0 never ends; used_by = 0 is still available.
CREATE TABLE IF NOT EXISTS credits (
    id         {{ID}},
    student_id BIGINT NOT NULL REFERENCES users (id),
    booking_id BIGINT NOT NULL REFERENCES bookings (id),
    reason     TEXT NOT NULL CHECK (reason IN ('missed', 'student_cancelled', 'teacher_cancelled')),
    class_at   BIGINT NOT NULL,
    expires_at BIGINT NOT NULL,
    used_by    BIGINT NOT NULL DEFAULT 0,
    created_at BIGINT NOT NULL
);
CREATE INDEX IF NOT EXISTS credits_student ON credits (student_id, used_by);
CREATE UNIQUE INDEX IF NOT EXISTS credits_booking ON credits (booking_id);

CREATE TABLE IF NOT EXISTS invoices (
    id          {{ID}},
    student_id  BIGINT NOT NULL REFERENCES users (id),
    month       TEXT NOT NULL,
    description TEXT NOT NULL,
    amount      BIGINT NOT NULL,
    due_day     TEXT NOT NULL,
    booking_id  BIGINT NOT NULL DEFAULT 0,
    paid_at     BIGINT NOT NULL DEFAULT 0,
    created_at  BIGINT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS invoices_month ON invoices (student_id, month) WHERE booking_id = 0;

CREATE TABLE IF NOT EXISTS notices (
    id         {{ID}},
    user_id    BIGINT NOT NULL REFERENCES users (id),
    title      TEXT NOT NULL,
    body       TEXT NOT NULL,
    read_at    BIGINT NOT NULL DEFAULT 0,
    created_at BIGINT NOT NULL
);
CREATE INDEX IF NOT EXISTS notices_user ON notices (user_id, read_at);
