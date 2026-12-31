> **This branch adds Fermata**, a new version in Expo and Go. Start with [FERMATA.md](FERMATA.md). Everything below is about the earlier Flutter version.

# Studio — music class scheduler

One app for a single music studio: **students** book and change one-to-one classes within a monthly allowance, **teachers** publish their time and run their day, and the **admin** approves anything that changes a student's standing. Built from the *Music Class Scheduler — Design Doc* (Studio dark theme).

```
app/       Flutter app (Android, iOS, web) — one app, a different home per role
backend/   Go API (standard library + Postgres), all studio rules live here
```

## Quick start

```bash
# 1. API with demo data, no database (in-memory, resets on restart)
make api-mem                      # http://localhost:8080

# 2. App (first time: generates the android/ios/web folders and fetches packages)
make deps
make app                          # or: cd app && flutter run --dart-define=API_URL=http://10.0.2.2:8080  (Android emulator)
```

Demo accounts (password `password123`): `admin@studio.test`, `meera@studio.test` (Piano/Vocals), `arjun@studio.test` (Guitar), `aarav@studio.test` (enrolled, Mon+Wed with Meera), `neel@studio.test` (new student, no trial yet).

**With Postgres:** `docker compose up --build` runs Postgres 16 and the API with demo data. Or set `DATABASE_URL` and `TOKEN_SECRET` and run `make api`; migrations apply on start.

## Studio rules (enforced in `backend/internal/service`)

| Rule | Where |
| --- | --- |
| Admin approves joining and leaving (enrolment, teacher application, withdrawal); can ask for more info first | `accounts.go`, `admin.go` |
| Profile edits save instantly; plan, budget and teacher are the studio's | `UpdateProfile` |
| Unpaid fee past its due date pauses the account; nothing can be booked until paid. Paying unpauses and refills weekly classes | `billing.go` (`PauseOverdue` runs every 6 h) |
| Weekly classes only with a teacher the student took a demo with | `hadDemo` |
| Monthly class budget: weekly and make-up classes spend it, demos are free, beyond it a class is a paid extra | `budgetUsed`, `BookMakeup`, `materialize` |
| 3 moves/cancels a month; beyond that the request goes to the admin. The count is shown only when a change starts | `CancelBooking`, `MoveBooking`, `Allowance` |
| Cancel 24 h ahead or the class still counts | `applyCancel` |
| A move keeps the original booked until the teacher approves | `MoveBooking`, `DecideRequest` |
| Seats per slot are a studio default (2); changing it updates every future slot | `PutSettings` |
| New slots silently replace empty slots in the way; booked clashes are reported and skipped | `planRun`, `CreateSlots` |
| Teacher edits to booked slots: "this and following" counts as one change; over 3 a month go to the admin. Cancelled classes don't count and can be made up | `EditSlot`, `applyPlannedEdit` |
| One demo per teacher; enrolled students get demos instantly, new students wait for the teacher. The trial fee is billed only once confirmed | `BookDemo`, `DecideBooking` |
| Any missed class (or one the teacher cancelled) can be made up once, with any teacher | `BookMakeup`, `makeupEligible` |

Weekly plans are turned into bookings four weeks ahead, within each month's budget; a daily job tops them up. Dates a student cancelled are never rebooked.

## Backend

* `cmd/api` — entry point, config by environment (see the top of `main.go`): `DATABASE_URL`, `TOKEN_SECRET`, `STUDIO_TZ` (default `Asia/Kolkata`), `ADMIN_EMAIL`/`ADMIN_PASSWORD`, `CORS_ORIGINS`, `SEED_DEMO=1`.
* `internal/service` — the rules. Every write is one transaction; Postgres uses advisory locks per student/slot/teacher so two bookings can't take the last seat.
* `internal/store` — `memstore` (tests, quick runs) and `pgstore` (SQL in `pgstore.go`, schema in `migrations/`).
* `internal/api` — JSON over `net/http` (Go 1.22 routing). Errors are `{"error": "<code>", "message": "..."}`; codes include `paused`, `over_budget`, `no_demo`, `demo_taken`, `slot_full`, `not_enrolled`, `already_decided`.
* `internal/auth` — PBKDF2-SHA256 passwords and HMAC-signed bearer tokens (30 days).

Tests: `make test` (in-memory), `make test-pg` with `TEST_DATABASE_URL` (runs the same suite against Postgres). CI runs both plus `flutter analyze`/`flutter test`.

### API at a glance (`/api/v1`)

| Who | Endpoints |
| --- | --- |
| Anyone | `POST auth/register`, `POST auth/login`, `GET instruments`, `GET teachers?instrument=&style=`, `GET teachers/{id}`, `GET teachers/{id}/slots` |
| Signed in | `GET/PATCH me`, `GET me/allowance`, `GET me/applications`, `POST me/applications/{id}/respond`, `POST me/withdraw`, `GET notifications`, `GET bookings?from=&to=`, `GET bookings/{id}`, `GET plans`, `GET requests`, `GET tasks`, `GET materials` |
| Student | `GET student/home`, `GET student/history`, `GET student/demo-teachers`, `POST student/enrollment`, `POST student/bookings/{demo,makeup,extra}`, `POST student/bookings/{id}/{cancel,move}`, `POST student/plans/preview`, `POST student/plans`, `POST student/plans/{id}/suggestion`, `PATCH student/tasks/{id}`, `GET student/invoices`, `POST invoices/{id}/pay` |
| Teacher | `GET teacher/{today,inbox,students,slots,month}`, `POST teacher/slots/preview`, `POST teacher/slots`, `PATCH teacher/slots/{id}?dry_run=1`, `POST teacher/bookings/{id}/{decide,attendance,note}`, `POST teacher/plans/{id}/decide`, `POST teacher/tasks`, `POST teacher/materials`, `POST teacher/materials/{id}/share`, `POST requests/{id}/decide`, `GET students/{id}` |
| Admin | `GET admin/{overview,approvals,students,teachers,classes,settings}`, `POST admin/applications/{id}/decide`, `PUT admin/students/{id}/budget`, `POST admin/students/{id}/pause`, `POST admin/users/{id}/revoke`, `PATCH admin/users/{id}`, `POST admin/classes`, `POST admin/classes/{id}/cancel`, `PUT admin/settings`, `POST admin/invoices`, `POST requests/{id}/decide` |

## App

Flutter, Material 3, four packages (`http`, `shared_preferences`, `google_fonts`, `intl`). State is a single `Session` (`lib/state/session.dart`); each screen loads what it shows through `Loader` with pull-to-refresh.

| Area | Screens (`lib/screens/…`) |
| --- | --- |
| Onboarding | App-Welcome, N-Instrument → N-Teachers → N-Profile → N-Availability → N-Confirm → N-Booked, N-Enroll, N-Pending / N-ActionNeeded, T-Apply / T-ApplyPending |
| Student (Home · Schedule · Tasks · History) | S-Home / S-Paused, S-Schedule, S-Session, S-Reschedule, Flow 3 (F3-S-Book, Weekly, Make-up, Demo paths), S-Tasks, S-History, S-Requests, S-Profile, S-Withdraw, fees, notifications |
| Teacher (Today · Students · Requests · Calendar) | T-Today, T-Class, T-Students / T-Student, T-AssignTask, T-Requests (+ F1-T-Request/Suggest), F2-T-Calendar, F2-T-Block / BlockPreview / Clash, F2-T-EditScope / Review, F2-T-Monthly, T-Materials |
| Admin (Overview · Approvals · People · Settings) | Ad-Overview, Ad-CreateClass, Ad-Approvals, Ad-EnrollReview / TeacherReview / RequestInfo, F2-A-Review, Ad-Students / Ad-Student (Ad-Limit, pause, Ad-Revoke, fees), Ad-Teachers / Ad-Teacher, F1-T-Seats & studio settings |

`test/models_test.dart` parses JSON captured from the real API (`test/fixtures/`), so a change to the API shape fails the app's tests.

## Not built yet

* Payments: `POST invoices/{id}/pay` marks an invoice paid — put a gateway (e.g. Razorpay) in front of it.
* SMS mirroring of notifications, push notifications, and file uploads for materials/ID documents (materials and IDs are links today).
* Open questions from the design doc are left as the doc describes today: a bulk "this and following" edit counts as one change; make-ups have no time limit.
