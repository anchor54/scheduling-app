// Command api runs the Fermata server.
//
//	DATABASE_URL  postgres://... for production; empty uses a SQLite file, fermata.db
//	TOKEN_SECRET  signs sign-ins; required with Postgres (32+ random characters)
//	PORT          default 8080
//	WEB_ORIGINS   web app addresses allowed to call the API, comma-separated; "*" for any (default with SQLite)
//	WEB_DIR       serve an exported web app from this folder, on the same address as the API
//	TRUST_PROXY   "1" behind a proxy that sets X-Forwarded-For
//	DEMO          "1" fills an empty database with a demo school
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/anchor54/scheduling-app/server/internal/api"
	"github.com/anchor54/scheduling-app/server/internal/auth"
	"github.com/anchor54/scheduling-app/server/internal/db"
	"github.com/anchor54/scheduling-app/server/internal/school"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("stopped", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	url, origins := env("DATABASE_URL", "fermata.db"), env("WEB_ORIGINS", "")
	database, err := db.Open(ctx, url)
	if err != nil {
		return err
	}
	defer database.Close()

	secret := os.Getenv("TOKEN_SECRET")
	if database.IsPostgres() {
		if len(secret) < 32 {
			return errors.New("set TOKEN_SECRET to at least 32 random characters")
		}
	} else {
		if secret == "" {
			if secret, err = localSecret(url + ".secret"); err != nil {
				return err
			}
		}
		if origins == "" {
			origins = "*"
		}
	}

	svc := &school.Service{DB: database, Now: time.Now, Tokens: auth.Tokens{Secret: []byte(secret)}}
	if os.Getenv("DEMO") == "1" {
		if err := svc.SeedDemo(ctx); err != nil {
			return err
		}
		log.Info("demo school ready", "password", school.DemoPassword, "accounts", "admin, meera, aarav, riya @demo.test")
	}
	go daily(ctx, log, svc)

	opt := api.Options{TrustProxy: os.Getenv("TRUST_PROXY") == "1"}
	if origins != "" {
		opt.Origins = strings.Split(origins, ",")
	}
	if dir := os.Getenv("WEB_DIR"); dir != "" {
		opt.Web = web(os.DirFS(dir))
	}
	srv := &http.Server{
		Addr: ":" + env("PORT", "8080"), Handler: api.New(svc, log, opt),
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 2 * time.Minute,
	}
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(c)
	}()
	log.Info("listening", "address", "http://localhost"+srv.Addr, "postgres", database.IsPostgres())
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// daily keeps the calendar filled ahead and adds monthly fees.
func daily(ctx context.Context, log *slog.Logger, svc *school.Service) {
	for {
		if err := svc.Daily(ctx); err != nil && ctx.Err() == nil {
			log.Error("daily job", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Hour):
		}
	}
}

// web serves a single-page app: real files as they are, anything else as index.html.
func web(files fs.FS) http.Handler {
	server := http.FileServerFS(files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if info, err := fs.Stat(files, name); err != nil || info.IsDir() {
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFileFS(w, r, files, "index.html")
			return
		}
		server.ServeHTTP(w, r)
	})
}

// localSecret keeps people signed in between local restarts.
func localSecret(file string) (string, error) {
	if b, err := os.ReadFile(file); err == nil && len(b) >= 32 {
		return string(b), nil
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	s := hex.EncodeToString(b)
	return s, os.WriteFile(file, []byte(s), 0o600)
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
