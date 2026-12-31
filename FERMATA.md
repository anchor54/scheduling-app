# Fermata

Scheduling for music schools: one app for students, teachers and admins, on iPhone, Android and the web.

```
client/   Expo and React Native app (TypeScript)
server/   Go API and every scheduling rule
```

`app/` and `backend/` are the earlier Flutter version. Nothing here depends on them.

## Run it

You need [Go](https://go.dev/dl/) 1.24+ and [Node](https://nodejs.org) 22+.

```bash
# 1. The server, with a demo school. Data is kept in server/fermata.db
cd server
DEMO=1 go run ./cmd/api

# 2. The app, in a second terminal
cd client
npm install
npx expo start
```

Press `w` for the web. For a phone, scan the QR code with Expo Go while on the same Wi-Fi. The app finds the server on your computer by itself.

The server's built-in database needs a C compiler: Xcode's command line tools on a Mac, `gcc` on Linux. On Windows, or to skip installing Go, use Docker instead:

```bash
docker compose -f server/compose.yml up --build    # then open http://localhost:8080
```

### Demo accounts

The password for all of them is `password123`.

| Account | Email |
| --- | --- |
| Admin | `admin@demo.test` |
| Teacher | `meera@demo.test` |
| Student with two make-up credits | `aarav@demo.test` |
| New student | `riya@demo.test` |

To join as someone new, use the code `NORTH1` (student) or `TEACH123` (teacher). Delete `server/fermata.db*` to start again.

## The rules

All of them are in `server/internal/school`, with tests in `school_test.go`.

| What happens | Result |
| --- | --- |
| Student misses or cancels a weekly or extra class | 1 credit, for one month from the class |
| Teacher cancels a class, or takes time off | 1 credit for each student, no end date |
| Teacher stops a weekly day | 1 credit for each class left this month, no end date. A new weekly time then starts next month |
| Student cancels a make-up | The same credit comes back, with its original end date |
| Student misses a make-up | No new credit |
| Demo class cancelled or missed | No credit |
| Booking a make-up | Uses the credit that ends first and still counts on that day |
| Moving a class | Up to one month after the original, with the same teacher or a substitute who teaches the instrument |
| Changing hours that have booked classes | Nothing is saved until the teacher moves or cancels each one |

Weekly classes are placed in the calendar nine weeks ahead, and an hourly job tops them up and adds the monthly fee. Bookings in one school are handled one at a time, so the last place in a class can't be given out twice.

## Going live

* **Server:** set `DATABASE_URL` to a Postgres address and `TOKEN_SECRET` to 32+ random characters. Leave `DEMO` unset. All settings are listed at the top of `server/cmd/api/main.go`.
* **Web:** the Docker image serves the web app and the API on one address, so there is nothing else to host.
* **Phones:** set `EXPO_PUBLIC_API_URL` to your server's `https://` address, change `com.fermata.app` in `client/app.json` to an ID you own, then run `npx eas-cli@latest build`.

## Colours

Every colour, font and size is in `client/src/lib/theme.ts`. The greys are the wireframe palette.

## Checks

```bash
cd server && go test ./...      # add TEST_DATABASE_URL to run on Postgres; that database is wiped
cd client && npm run check
```

## Not built yet

* Online payments. The admin marks fees as paid.
* Push notifications, email and reminders. Messages show inside the app.
* Resetting or changing a password.
* One parent managing several children.
* Screens for the school's prices, class length and currency. New schools start at ₹3,200 a month, ₹800 for an extra class and one-hour classes, stored in the `schools` table.
* Learning plans, which the Flutter version has as tasks and materials.
