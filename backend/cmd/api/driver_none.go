//go:build nopgx

package main

// Built with -tags nopgx: no Postgres driver is linked, so only the in-memory store works.
const driverName = "unavailable-build-without-tags-nopgx"
