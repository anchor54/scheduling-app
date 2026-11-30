//go:build !nopgx

package main

// The pgx driver. Fetch it once with:  go get github.com/jackc/pgx/v5@v5.7.2 && go mod tidy
import _ "github.com/jackc/pgx/v5/stdlib"

const driverName = "pgx"
