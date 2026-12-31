// Package api serves the school rules as JSON over HTTP, using the standard library.
package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/anchor54/scheduling-app/server/internal/school"
)

type Options struct {
	Origins    []string // browser origins allowed to call the API; "*" allows any
	TrustProxy bool     // read the caller's address from X-Forwarded-For
	Web        http.Handler
}

type server struct {
	svc *school.Service
	log *slog.Logger
	mux *http.ServeMux
	opt Options

	mu    sync.Mutex
	tries map[string][]time.Time
}

func New(svc *school.Service, log *slog.Logger, opt Options) http.Handler {
	s := &server{svc: svc, log: log, mux: http.NewServeMux(), opt: opt, tries: map[string][]time.Time{}}
	s.routes()
	return s.wrap(s.mux)
}

type call struct {
	*http.Request
	me school.User
}

func (c call) id() int64 {
	id, _ := strconv.ParseInt(c.PathValue("id"), 10, 64)
	return id
}
func (c call) get(k string) string { return c.URL.Query().Get(k) }
func (c call) num(k string) int64 {
	n, _ := strconv.ParseInt(c.get(k), 10, 64)
	return n
}

func body[T any](c call) (v T, err error) {
	if err = json.NewDecoder(http.MaxBytesReader(nil, c.Body, 1<<20)).Decode(&v); err != nil {
		err = &school.Err{Status: 400, Code: "invalid", Message: "The request wasn't valid JSON."}
	}
	return
}

type handler func(c call) (any, error)

// on registers a route for some roles; no roles means anyone, even signed out.
func (s *server) on(pattern string, h handler, roles ...string) {
	method, path, _ := strings.Cut(pattern, " ")
	s.mux.HandleFunc(method+" /api"+path, func(w http.ResponseWriter, r *http.Request) {
		c := call{Request: r}
		if len(roles) > 0 {
			tok, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			var err error
			if c.me, err = s.svc.Authenticate(r.Context(), tok); err != nil {
				s.fail(w, r, err)
				return
			}
			if !slices.Contains(roles, c.me.Role) {
				s.fail(w, r, school.ErrForbidden)
				return
			}
		}
		v, err := h(c)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if v == nil {
			v = map[string]bool{"ok": true}
		}
		write(w, 200, v)
	})
}

func write(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var e *school.Err
	if !errors.As(err, &e) {
		s.log.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
		e = &school.Err{Status: 500, Code: "internal", Message: "Something went wrong on our side. Please try again."}
	}
	write(w, e.Status, map[string]string{"code": e.Code, "message": e.Message})
}

// limit allows a few tries per address in 10 minutes, to slow down guessing.
func (s *server) limit(r *http.Request, what string, max int) error {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	if s.opt.TrustProxy {
		// The last entry is the one our own proxy added.
		if xs := strings.Split(r.Header.Get("X-Forwarded-For"), ","); xs[len(xs)-1] != "" {
			ip = strings.TrimSpace(xs[len(xs)-1])
		}
	}
	key, now := what+ip, time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.tries) > 10000 {
		s.tries = map[string][]time.Time{}
	}
	keep := slices.DeleteFunc(s.tries[key], func(t time.Time) bool { return now.Sub(t) > 10*time.Minute })
	if len(keep) >= max {
		s.tries[key] = keep
		return &school.Err{Status: 429, Code: "slow_down", Message: "Too many tries. Please wait 10 minutes and try again."}
	}
	s.tries[key] = append(keep, now)
	return nil
}

func (s *server) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); o != "" && (slices.Contains(s.opt.Origins, "*") || slices.Contains(s.opt.Origins, o)) {
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", o)
			h.Add("Vary", "Origin")
			h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE")
			h.Set("Access-Control-Max-Age", "600")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *server) routes() {
	const st, te, ad = school.Student, school.Teacher, school.Admin
	v := s.svc

	s.on("GET /health", func(c call) (any, error) { return nil, nil })

	// Accounts
	s.on("POST /login", func(c call) (any, error) {
		in, err := body[struct{ Email, Password string }](c)
		if err == nil {
			err = s.limit(c.Request, "login:"+strings.ToLower(in.Email)+":", 10)
		}
		if err != nil {
			return nil, err
		}
		return v.Login(c.Context(), in.Email, in.Password)
	})
	s.on("POST /schools", func(c call) (any, error) {
		in, err := body[school.NewSchool](c)
		if err == nil {
			err = s.limit(c.Request, "school:", 10)
		}
		if err != nil {
			return nil, err
		}
		return v.CreateSchool(c.Context(), in)
	})
	s.on("GET /invites/{code}", func(c call) (any, error) {
		if err := s.limit(c.Request, "invite:", 60); err != nil {
			return nil, err
		}
		return v.Invite(c.Context(), c.PathValue("code"))
	})
	s.on("POST /join", func(c call) (any, error) {
		in, err := body[school.Join](c)
		if err == nil {
			err = s.limit(c.Request, "join:", 60)
		}
		if err != nil {
			return nil, err
		}
		return v.Join(c.Context(), in)
	})
	s.on("GET /me", func(c call) (any, error) { return v.Me(c.Context(), c.me) }, st, te, ad)
	s.on("PATCH /me", func(c call) (any, error) {
		in, err := body[school.Edit](c)
		if err != nil {
			return nil, err
		}
		return v.EditMe(c.Context(), c.me, in)
	}, st, te, ad)
	s.on("DELETE /me", func(c call) (any, error) { return nil, v.DeleteMe(c.Context(), c.me) }, st, te, ad)
	s.on("POST /notices/{id}/read", func(c call) (any, error) { return nil, v.ReadNotice(c.Context(), c.me, c.id()) }, st, te, ad)

	// Students
	s.on("GET /home", func(c call) (any, error) { return v.Home(c.Context(), c.me) }, st)
	s.on("GET /month", func(c call) (any, error) { return v.Month(c.Context(), c.me, c.get("month")) }, st)
	s.on("GET /teachers", func(c call) (any, error) { return v.Teachers(c.Context(), c.me) }, st)
	s.on("GET /times", func(c call) (any, error) {
		return v.Times(c.Context(), c.me, c.num("booking"), c.num("teacher"))
	}, st)
	s.on("PUT /weekly", func(c call) (any, error) {
		in, err := body[struct {
			TeacherID int64
			school.WeekTime
		}](c)
		if err != nil {
			return nil, err
		}
		return v.SetWeekly(c.Context(), c.me, in.TeacherID, in.WeekTime)
	}, st)
	for kind, f := range map[string]func(call, school.Slot) (any, error){
		"makeup": func(c call, sl school.Slot) (any, error) { return v.Makeup(c.Context(), c.me, sl) },
		"extra":  func(c call, sl school.Slot) (any, error) { return v.Extra(c.Context(), c.me, sl) },
		"demo":   func(c call, sl school.Slot) (any, error) { return v.BookDemo(c.Context(), c.me, sl) },
	} {
		s.on("POST /bookings/"+kind, func(c call) (any, error) {
			in, err := body[school.Slot](c)
			if err != nil {
				return nil, err
			}
			return f(c, in)
		}, st)
	}
	s.on("GET /bookings/{id}", func(c call) (any, error) { return v.ClassOf(c.Context(), c.me, c.id()) }, st)
	s.on("POST /bookings/{id}/move", func(c call) (any, error) {
		in, err := body[school.Slot](c)
		if err != nil {
			return nil, err
		}
		return v.Reschedule(c.Context(), c.me, c.id(), in)
	}, st)
	s.on("POST /bookings/{id}/cancel", func(c call) (any, error) { return nil, v.Cancel(c.Context(), c.me, c.id()) }, st)

	// Teachers (admins can also open, move and cancel any class)
	s.on("GET /day", func(c call) (any, error) { return v.TeacherDay(c.Context(), c.me, c.get("day")) }, te)
	s.on("GET /days", func(c call) (any, error) { return v.ClassDays(c.Context(), c.me, c.get("month")) }, te)
	s.on("GET /classes/{id}", func(c call) (any, error) { return v.Class(c.Context(), c.me, c.id()) }, te, ad)
	s.on("PUT /classes/{id}/attendance", func(c call) (any, error) {
		in, err := body[[]school.Mark](c)
		if err != nil {
			return nil, err
		}
		return v.Attendance(c.Context(), c.me, c.id(), in)
	}, te, ad)
	s.on("PATCH /classes/{id}", func(c call) (any, error) {
		in, err := body[school.MoveInput](c)
		if err != nil {
			return nil, err
		}
		return v.MoveClass(c.Context(), c.me, c.id(), in)
	}, te, ad)
	s.on("POST /classes/{id}/cancel", func(c call) (any, error) { return v.CancelClass(c.Context(), c.me, c.id()) }, te, ad)
	s.on("GET /free", func(c call) (any, error) { return v.FreeTimes(c.Context(), c.me, c.num("teacher")) }, te, ad)
	s.on("GET /availability", func(c call) (any, error) { return v.Availability(c.Context(), c.me) }, te)
	s.on("PUT /availability", func(c call) (any, error) {
		in, err := body[school.SaveHours](c)
		if err != nil {
			return nil, err
		}
		return v.SaveAvailability(c.Context(), c.me, in)
	}, te)
	s.on("POST /time-off", func(c call) (any, error) {
		in, err := body[school.TimeOffInput](c)
		if err != nil {
			return nil, err
		}
		return v.AddTimeOff(c.Context(), c.me, in)
	}, te)
	s.on("DELETE /time-off/{id}", func(c call) (any, error) { return nil, v.RemoveTimeOff(c.Context(), c.me, c.id()) }, te)
	s.on("GET /taught", func(c call) (any, error) { return v.Taught(c.Context(), c.me, c.get("from"), c.get("to")) }, te)

	// Admins
	s.on("GET /admin/school", func(c call) (any, error) { return v.SchoolInfo(c.Context(), c.me) }, ad)
	s.on("GET /admin/day", func(c call) (any, error) { return v.SchoolDay(c.Context(), c.me, c.get("day")) }, ad)
	s.on("POST /admin/classes", func(c call) (any, error) {
		in, err := body[school.AddClass](c)
		if err != nil {
			return nil, err
		}
		return v.AddClass(c.Context(), c.me, in)
	}, ad)
	s.on("GET /admin/students", func(c call) (any, error) { return v.Students(c.Context(), c.me) }, ad)
	s.on("GET /admin/students/{id}", func(c call) (any, error) { return v.Student(c.Context(), c.me, c.id()) }, ad)
	s.on("GET /admin/teachers", func(c call) (any, error) { return v.TeacherList(c.Context(), c.me) }, ad)
	s.on("GET /admin/teachers/{id}", func(c call) (any, error) {
		return v.Teacher(c.Context(), c.me, c.id(), c.get("month"))
	}, ad)
	for path, role := range map[string]string{"students": st, "teachers": te} {
		s.on("PATCH /admin/"+path+"/{id}", func(c call) (any, error) {
			in, err := body[school.Edit](c)
			if err != nil {
				return nil, err
			}
			return nil, v.EditUser(c.Context(), c.me, c.id(), role, in)
		}, ad)
	}
	s.on("PUT /admin/invoices/{id}", func(c call) (any, error) {
		in, err := body[struct{ Paid bool }](c)
		if err != nil {
			return nil, err
		}
		return nil, v.SetPaid(c.Context(), c.me, c.id(), in.Paid)
	}, ad)

	if s.opt.Web != nil {
		s.mux.Handle("/", s.opt.Web)
	}
}
