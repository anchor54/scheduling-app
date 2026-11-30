package api_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/anchor54/scheduling-app/backend/internal/api"
	"github.com/anchor54/scheduling-app/backend/internal/auth"
	"github.com/anchor54/scheduling-app/backend/internal/service"
	"github.com/anchor54/scheduling-app/backend/internal/store/memstore"
)

type client struct {
	t     *testing.T
	srv   *httptest.Server
	token string
}

func (c client) do(method, path string, body any, wantStatus int) map[string]any {
	c.t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.srv.URL+path, r)
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode != wantStatus {
		c.t.Fatalf("%s %s: want %d, got %d: %s", method, path, wantStatus, res.StatusCode, raw)
	}
	out := map[string]any{}
	if len(raw) > 0 && raw[0] == '{' {
		_ = json.Unmarshal(raw, &out)
	} else if len(raw) > 0 {
		var list []any
		_ = json.Unmarshal(raw, &list)
		out["list"] = list
	}
	return out
}

func TestHTTPFlow(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, loc)
	svc := service.New(memstore.New(), service.Options{Location: loc, Now: func() time.Time { return now },
		Hasher: auth.Hasher{Iterations: 1000}, Tokens: auth.Tokens{Secret: []byte("k")}})
	_, err := svc.CreateAdmin(t.Context(), "Admin", "admin@x.test", "password123")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(api.New(svc, slog.New(slog.DiscardHandler), []string{"*"}))
	defer srv.Close()
	anon := client{t: t, srv: srv}

	anon.do("GET", "/healthz", nil, 200)
	anon.do("GET", "/api/v1/me", nil, 401)
	bad := anon.do("POST", "/api/v1/auth/register", map[string]any{"role": "student", "name": "X", "email": "x@x.test", "password": "short"}, 400)
	if bad["error"] != "invalid" {
		t.Fatalf("error code: %v", bad)
	}

	login := func(email string) client {
		s := anon.do("POST", "/api/v1/auth/login", map[string]any{"login": email, "password": "password123"}, 200)
		return client{t: t, srv: srv, token: s["token"].(string)}
	}
	reg := anon.do("POST", "/api/v1/auth/register", map[string]any{"role": "teacher", "name": "Meera", "email": "meera@x.test",
		"password": "password123", "instruments": []string{"Piano"}}, 200)
	meera := client{t: t, srv: srv, token: reg["token"].(string)}
	// Not approved yet: can't publish.
	meera.do("POST", "/api/v1/teacher/slots", map[string]any{"weekdays": []int{3}, "start_time": "16:00", "end_time": "17:30", "from": "2026-12-02"}, 400)

	admin := login("admin@x.test")
	q := admin.do("GET", "/api/v1/admin/approvals", nil, 200)
	apps := q["applications"].([]any)
	appID := apps[0].(map[string]any)["id"].(float64)
	admin.do("POST", "/api/v1/admin/applications/"+itoa(appID)+"/decide", map[string]any{"decision": "approve"}, 200)

	created := meera.do("POST", "/api/v1/teacher/slots", map[string]any{"weekdays": []int{3}, "start_time": "16:00", "end_time": "17:30", "from": "2026-12-02"}, 200)
	slots := created["slots"].([]any)
	if len(slots) != 2 {
		t.Fatalf("want 2 slots, got %d", len(slots))
	}
	slotID := slots[0].(map[string]any)["id"].(float64)

	anon.do("POST", "/api/v1/auth/register", map[string]any{"role": "student", "name": "Neel", "email": "neel@x.test", "password": "password123"}, 200)
	neel := login("neel@x.test")
	neel.do("GET", "/api/v1/admin/overview", nil, 403)
	neel.do("GET", "/api/v1/teacher/today", nil, 403)

	teachers := neel.do("GET", "/api/v1/teachers?instrument=piano", nil, 200)["list"].([]any)
	if len(teachers) != 1 || teachers[0].(map[string]any)["next_free"] == nil {
		t.Fatalf("teacher list: %v", teachers)
	}
	b := neel.do("POST", "/api/v1/student/bookings/demo", map[string]any{"slot_id": slotID}, 200)
	if b["status"] != "pending" {
		t.Fatalf("trial: %v", b)
	}
	dup := neel.do("POST", "/api/v1/student/bookings/demo", map[string]any{"slot_id": slots[1].(map[string]any)["id"]}, 409)
	if dup["error"] != "demo_taken" {
		t.Fatalf("dup: %v", dup)
	}
	// Prospects can't book make-ups.
	nope := neel.do("POST", "/api/v1/student/bookings/makeup", map[string]any{"missed_booking_id": b["id"], "slot_id": slotID}, 422)
	if nope["error"] != "not_enrolled" {
		t.Fatalf("makeup: %v", nope)
	}

	inbox := meera.do("GET", "/api/v1/teacher/inbox", nil, 200)
	if len(inbox["bookings"].([]any)) != 1 {
		t.Fatalf("inbox: %v", inbox)
	}
	meera.do("POST", "/api/v1/teacher/bookings/"+itoa(b["id"].(float64))+"/decide", map[string]any{"accept": true}, 200)
	inv := neel.do("GET", "/api/v1/student/invoices", nil, 200)["list"].([]any)
	if len(inv) != 1 {
		t.Fatal("trial invoice expected")
	}
	notes := neel.do("GET", "/api/v1/notifications", nil, 200)["list"].([]any)
	if len(notes) == 0 {
		t.Fatal("student should be notified")
	}
	neel.do("GET", "/api/v1/bookings/999999", nil, 404)
}

func itoa(f float64) string { return json.Number(jsonNum(f)).String() }

func jsonNum(f float64) string { b, _ := json.Marshal(int64(f)); return string(b) }
