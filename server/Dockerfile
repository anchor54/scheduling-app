# Builds the web app and the server into one small image. Build from the repository root:
#   docker build -f server/Dockerfile -t fermata .
FROM node:22-slim AS web
WORKDIR /client
COPY client/package.json client/package-lock.json ./
RUN npm ci
COPY client .
RUN npx expo export --platform web --output-dir /web

FROM golang:1.24 AS server
WORKDIR /src
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server .
RUN CGO_ENABLED=0 go build -o /fermata ./cmd/api

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=web /web /web
COPY --from=server /fermata /fermata
ENV WEB_DIR=/web
EXPOSE 8080
ENTRYPOINT ["/fermata"]
