// Command api runs the Music Class Scheduler HTTP API.
//
// Environment:
//
//	DATABASE_URL     Postgres URL; if empty, an in-memory store is used (data is lost on exit)
//	PORT             default 8080
//	TOKEN_SECRET     HMAC secret for bearer tokens (required with DATABASE_URL)
//	STUDIO_TZ        IANA zone for months, days and weekly times; default Asia/Kolkata
//	ADMIN_EMAIL      with ADMIN_PASSWORD, creates the first admin if none exists
//	ADMIN_PASSWORD
//	CORS_ORIGINS     comma-separated, e.g. http://localhost:5000 or *
//	SEED_DEMO        "1" to load demo teachers, students and slots on an empty database
package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // studio time zone works on minimal images

	"github.com/anchor54/scheduling-app/backend/internal/api"
	"github.com/anchor54/scheduling-app/backend/internal/auth"
	"github.com/anchor54/scheduling-app/backend/internal/seed"
	"github.com/anchor54/scheduling-app/backend/internal/service"
	"github.com/anchor54/scheduling-app/backend/internal/store"
	"github.com/anchor54/scheduling-app/backend/internal/store/memstore"
	"github.com/anchor54/scheduling-app/backend/internal/store/pgstore"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	loc, err := time.LoadLocation(env("STUDIO_TZ", "Asia/Kolkata"))
	if err != nil {
		return err
	}
	secret := os.Getenv("TOKEN_SECRET")

	var st store.Store
	if url := os.Getenv("DATABASE_URL"); url != "" {
		if secret == "" {
			return errors.New("TOKEN_SECRET is required when DATABASE_URL is set")
		}
		db, err := sql.Open(driverName, url)
		if err != nil {
			return err
		}
		defer db.Close()
		db.SetMaxOpenConns(20)
		if err := db.PingContext(ctx); err != nil {
			return err
		}
		if err := pgstore.Migrate(ctx, db); err != nil {
			return err
		}
		st = pgstore.New(db)
		log.Info("using postgres")
	} else {
		st = memstore.New()
		log.Warn("DATABASE_URL not set: using the in-memory store; data is lost on exit")
	}
	if secret == "" {
		b := make([]byte, 32)
		_, _ = rand.Read(b)
		secret = hex.EncodeToString(b)
	}

	svc := service.New(st, service.Options{Location: loc, Tokens: auth.Tokens{Secret: []byte(secret)}})

	if email, pw := os.Getenv("ADMIN_EMAIL"), os.Getenv("ADMIN_PASSWORD"); email != "" && pw != "" {
		if err := seed.EnsureAdmin(ctx, st, svc, email, pw); err != nil {
			return err
		}
	}
	if os.Getenv("SEED_DEMO") == "1" {
		if err := seed.Demo(ctx, st, svc); err != nil {
			return err
		}
	}

	go daily(ctx, log, svc)

	var origins []string
	if v := os.Getenv("CORS_ORIGINS"); v != "" {
		origins = strings.Split(v, ",")
	}
	srv := &http.Server{
		Addr:              ":" + env("PORT", "8080"),
		Handler:           api.New(svc, log, origins),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	log.Info("listening", "addr", srv.Addr, "tz", loc.String())
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// daily pauses overdue accounts and books the next weeks of every weekly plan.
func daily(ctx context.Context, log *slog.Logger, svc *service.Service) {
	runOnce := func() {
		if n, err := svc.PauseOverdue(ctx); err != nil {
			log.Error("pause overdue", "err", err)
		} else if n > 0 {
			log.Info("paused overdue accounts", "count", n)
		}
		if n, err := svc.MaterializeAll(ctx); err != nil {
			log.Error("materialize plans", "err", err)
		} else if n > 0 {
			log.Info("booked weekly classes", "count", n)
		}
	}
	runOnce()
	t := time.NewTicker(6 * time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			runOnce()
		}
	}
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
