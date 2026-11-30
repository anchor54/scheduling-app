.PHONY: deps api api-mem test test-pg app app-test

# One-time: fetch the Postgres driver (the only third-party Go dependency).
deps:
	cd backend && go get github.com/jackc/pgx/v5@v5.7.2 && go mod tidy
	cd app && flutter create . --platforms=android,ios,web --project-name studio_scheduler && flutter pub get

# API on Postgres (needs DATABASE_URL and TOKEN_SECRET).
api:
	cd backend && go run ./cmd/api

# API with the in-memory store and demo data — no database needed.
api-mem:
	cd backend && SEED_DEMO=1 go run -tags nopgx ./cmd/api

test:
	cd backend && go vet -tags nopgx ./... && go test -tags nopgx ./...

# Same service tests against a real database. The schema in TEST_DATABASE_URL is wiped.
test-pg:
	cd backend && go test -tags pgintegration -count=1 ./internal/service/

app:
	cd app && flutter run --dart-define=API_URL=$${API_URL:-http://localhost:8080}

app-test:
	cd app && flutter analyze && flutter test
