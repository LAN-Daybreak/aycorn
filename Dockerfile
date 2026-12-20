# syntax=docker/dockerfile:1

# 1. Build the React frontend. Vite writes it to server/ui/dist, which the Go
#    binary embeds (see server/ui/ui.go).
FROM node:22-alpine AS web
WORKDIR /src/app
COPY app/package.json app/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm \
    npm ci --no-audit --no-fund
COPY app/ ./
RUN --mount=type=cache,target=/src/app/node_modules/.tmp \
    npm run build

# 2. Build the single Go binary with the frontend embedded.
FROM golang:1.26-alpine AS server
ARG VERSION=docker
WORKDIR /src/server
COPY server/go.mod server/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download
COPY server/ ./
COPY --from=web /src/server/ui/dist ./ui/dist
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -ldflags="-s -w -X main.version=${VERSION}" -o /out/aycorn ./cmd/web

# 3. Minimal runtime. Alpine keeps busybox wget around for the health check.
FROM alpine:3.21
# Restore checks the DB and WAL with lsof -t. BusyBox ignores the path
# filter and reports unrelated processes even when the server is stopped.
RUN apk add --no-cache lsof \
 && adduser -D -H -u 10001 aycorn \
 && mkdir -p /data \
 && chown aycorn:aycorn /data
COPY --from=server /out/aycorn /usr/local/bin/aycorn
USER aycorn
# SQLite DB lives in /data/app.db; pre-migration snapshots go to /data/backups.
# Container deployments normally sit behind a TLS-terminating reverse proxy
# (e.g. Deply / Cloudflare tunnel on loopback or private bridge networks);
# narrow AYCORN_TRUSTED_PROXIES to your proxy IP or set it to "" if exposed directly.
ENV AYCORN_DB=/data/app.db \
    AYCORN_HOST=0.0.0.0 \
    PORT=8000 \
    AYCORN_TRUSTED_PROXIES=127.0.0.1/32,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16
EXPOSE 8000
VOLUME /data
HEALTHCHECK --interval=30s --timeout=3s --start-period=20s --retries=3 \
  CMD wget -qO- "http://127.0.0.1:${PORT}/healthz" >/dev/null || exit 1
CMD ["aycorn"]
