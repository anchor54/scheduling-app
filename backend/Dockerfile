FROM golang:1.24 AS build
WORKDIR /src
COPY . .
RUN go get github.com/jackc/pgx/v5@v5.7.2 && go mod tidy && CGO_ENABLED=0 go build -o /api ./cmd/api

FROM gcr.io/distroless/static-debian12
COPY --from=build /usr/share/zoneinfo /usr/share/zoneinfo
COPY --from=build /api /api
EXPOSE 8080
ENTRYPOINT ["/api"]
