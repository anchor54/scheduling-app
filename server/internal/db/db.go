// Package db opens the database and hides the few differences between
// SQLite (zero setup, one file) and Postgres (production).
//
// Queries are written with ? placeholders. Every number, flag and moment is a
// BIGINT (moments are Unix seconds, flags 0/1), so both databases behave alike.
package db

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	_ "github.com/lib/pq"
	_ "github.com/mattn/go-sqlite3"
)

//go:embed schema.sql
var schema string

type DB struct {
	sql *sql.DB
	pg  bool
}

// Open connects to a postgres:// URL, or to a SQLite file path (":memory:" works too).
func Open(ctx context.Context, url string) (*DB, error) {
	pg := strings.HasPrefix(url, "postgres://") || strings.HasPrefix(url, "postgresql://")
	driver, dsn := "sqlite3", "file:"+url+"?_foreign_keys=on&_busy_timeout=5000&_journal_mode=WAL"
	if url == ":memory:" {
		dsn = "file::memory:?_foreign_keys=on"
	}
	if pg {
		driver, dsn = "postgres", url
	}
	conn, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, err
	}
	if pg {
		conn.SetMaxOpenConns(20)
	} else {
		conn.SetMaxOpenConns(1) // SQLite allows one writer; one connection keeps every transaction serial
	}
	d := &DB{sql: conn, pg: pg}
	id := "INTEGER PRIMARY KEY AUTOINCREMENT"
	if pg {
		id = "BIGSERIAL PRIMARY KEY"
	}
	if _, err := conn.ExecContext(ctx, strings.ReplaceAll(schema, "{{ID}}", id)); err != nil {
		conn.Close()
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	return d, nil
}

func (d *DB) Close() error     { return d.sql.Close() }
func (d *DB) IsPostgres() bool { return d.pg }

// Tx runs fn in a transaction. Writers in the same school run one at a time
// (lockKey), so two bookings can never take the last seat. 0 takes no lock.
func (d *DB) Tx(ctx context.Context, lockKey int64, fn func(q *Q) error) error {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if d.pg && lockKey != 0 {
		if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", lockKey); err != nil {
			return err
		}
	}
	if err := fn(&Q{ctx: ctx, tx: tx, pg: d.pg}); err != nil {
		return err
	}
	return tx.Commit()
}

// Q runs queries inside one transaction.
type Q struct {
	ctx context.Context
	tx  *sql.Tx
	pg  bool
}

func (q *Q) bind(s string) string {
	if !q.pg {
		return s
	}
	var b strings.Builder
	n := 0
	for _, r := range s {
		if r == '?' {
			n++
			b.WriteString("$" + strconv.Itoa(n))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (q *Q) Exec(s string, args ...any) error {
	_, err := q.tx.ExecContext(q.ctx, q.bind(s), args...)
	return err
}

// Insert runs an INSERT and returns the new row's id.
func (q *Q) Insert(s string, args ...any) (int64, error) {
	var id int64
	err := q.tx.QueryRowContext(q.ctx, q.bind(s+" RETURNING id"), args...).Scan(&id)
	return id, err
}

func (q *Q) Int(s string, args ...any) (int, error) {
	var n int
	err := q.tx.QueryRowContext(q.ctx, q.bind(s), args...).Scan(&n)
	return n, err
}

type Scan func(dest ...any) error

// All reads every row before returning, so callers may query again inside loops.
func All[T any](q *Q, scan func(Scan) (T, error), s string, args ...any) ([]T, error) {
	rows, err := q.tx.QueryContext(q.ctx, q.bind(s), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		v, err := scan(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// One returns sql.ErrNoRows when nothing matches.
func One[T any](q *Q, scan func(Scan) (T, error), s string, args ...any) (T, error) {
	return scan(q.tx.QueryRowContext(q.ctx, q.bind(s), args...).Scan)
}
