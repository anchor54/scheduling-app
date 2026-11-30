// Package api exposes the service over JSON/HTTP using the standard library router.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	d "github.com/anchor54/scheduling-app/backend/internal/domain"
	"github.com/anchor54/scheduling-app/backend/internal/service"
)

type ctxKey struct{}

type Server struct {
	svc         *service.Service
	log         *slog.Logger
	corsOrigins []string
	mux         *http.ServeMux
}

func New(svc *service.Service, log *slog.Logger, corsOrigins []string) http.Handler {
	s := &Server{svc: svc, log: log, corsOrigins: corsOrigins, mux: http.NewServeMux()}
	s.routes()
	return s.withCORS(s.withLogging(s.mux))
}

// handler is a JSON endpoint: it returns a value to encode or an error to map.
type handler func(r *http.Request, a service.Actor) (any, error)

func (s *Server) public(pattern string, h handler) {
	s.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		s.respond(w, r, h, service.Actor{})
	})
}

// auth registers an endpoint for the given roles (none = any signed-in user).
func (s *Server) auth(pattern string, h handler, roles ...d.Role) {
	s.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok {
			writeErr(w, d.ErrUnauthorized)
			return
		}
		a, err := s.svc.Authenticate(r.Context(), tok)
		if err != nil {
			writeErr(w, err)
			return
		}
		if len(roles) > 0 && !contains(roles, a.Role) {
			writeErr(w, d.ErrForbidden)
			return
		}
		r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, a))
		s.respond(w, r, h, a)
	})
}

func contains(roles []d.Role, r d.Role) bool {
	for _, x := range roles {
		if x == r {
			return true
		}
	}
	return false
}

func (s *Server) respond(w http.ResponseWriter, r *http.Request, h handler, a service.Actor) {
	v, err := h(r, a)
	if err != nil {
		if status(err) == http.StatusInternalServerError {
			s.log.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
		}
		writeErr(w, err)
		return
	}
	if v == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func status(err error) int {
	switch {
	case errors.Is(err, d.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, d.ErrUnauthorized):
		return http.StatusUnauthorized
	case errors.Is(err, d.ErrForbidden):
		return http.StatusForbidden
	case errors.Is(err, d.ErrConflict), errors.Is(err, d.ErrAlreadyDecided), errors.Is(err, d.ErrSlotFull), errors.Is(err, d.ErrDemoTaken):
		return http.StatusConflict
	case errors.Is(err, d.ErrPaused), errors.Is(err, d.ErrNotEnrolled), errors.Is(err, d.ErrNoDemo), errors.Is(err, d.ErrOverBudget), errors.Is(err, d.ErrSlotPast):
		return http.StatusUnprocessableEntity
	case errors.Is(err, d.ErrInvalid):
		return http.StatusBadRequest
	}
	return http.StatusInternalServerError
}

// errCode is a stable machine-readable code the app can branch on.
func errCode(err error) string {
	for code, e := range map[string]error{
		"not_found": d.ErrNotFound, "unauthorized": d.ErrUnauthorized, "forbidden": d.ErrForbidden,
		"paused": d.ErrPaused, "not_enrolled": d.ErrNotEnrolled, "no_demo": d.ErrNoDemo, "demo_taken": d.ErrDemoTaken,
		"slot_full": d.ErrSlotFull, "slot_past": d.ErrSlotPast, "over_budget": d.ErrOverBudget,
		"already_decided": d.ErrAlreadyDecided, "conflict": d.ErrConflict, "invalid": d.ErrInvalid,
	} {
		if errors.Is(err, e) {
			return code
		}
	}
	return "internal"
}

func writeErr(w http.ResponseWriter, err error) {
	code := status(err)
	msg := err.Error()
	if code == http.StatusInternalServerError {
		msg = "something went wrong"
	}
	writeJSON(w, code, map[string]string{"error": errCode(err), "message": msg})
}

func decode[T any](r *http.Request) (T, error) {
	var v T
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	if err := dec.Decode(&v); err != nil {
		return v, d.Invalid("request body isn't valid JSON: " + err.Error())
	}
	return v, nil
}

func pathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil {
		return 0, d.ErrNotFound
	}
	return id, nil
}

func queryID(r *http.Request, name string) int64 {
	id, _ := strconv.ParseInt(r.URL.Query().Get(name), 10, 64)
	return id
}

// timeRange reads ?from=&to= as dates (YYYY-MM-DD, studio time) or RFC3339; defaults to the next `days` days.
func (s *Server) timeRange(r *http.Request, days int) (time.Time, time.Time, error) {
	loc := s.svc.Location()
	parse := func(v string) (time.Time, error) {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			return t, nil
		}
		t, err := time.ParseInLocation("2006-01-02", v, loc)
		if err != nil {
			return t, d.Invalid("from/to must be YYYY-MM-DD or RFC3339")
		}
		return t, nil
	}
	now := s.svc.Now().In(loc)
	from := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	to := from.AddDate(0, 0, days)
	var err error
	if v := r.URL.Query().Get("from"); v != "" {
		if from, err = parse(v); err != nil {
			return from, to, err
		}
		to = from.AddDate(0, 0, days)
	}
	if v := r.URL.Query().Get("to"); v != "" {
		if to, err = parse(v); err != nil {
			return from, to, err
		}
	}
	if to.Sub(from) > 400*24*time.Hour {
		return from, to, d.Invalid("range can be at most 400 days")
	}
	return from, to, nil
}

func (s *Server) withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, code: 200}
		next.ServeHTTP(rec, r)
		s.log.Info("http", "method", r.Method, "path", r.URL.Path, "status", rec.code, "ms", time.Since(start).Milliseconds())
	})
}

type statusRecorder struct {
	http.ResponseWriter
	code int
}

func (r *statusRecorder) WriteHeader(code int) { r.code = code; r.ResponseWriter.WriteHeader(code) }

func (s *Server) withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		for _, o := range s.corsOrigins {
			if o == "*" || o == origin {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				break
			}
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
