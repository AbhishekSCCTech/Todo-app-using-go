# syntax=docker/dockerfile:1
# check=skip=SecretsUsedInArgOrEnv
# Auth service image. Build context = repo root:
#   docker build -f deployments/docker/auth.Dockerfile -t todo-platform/auth:dev .

FROM golang:1.27-alpine AS build
WORKDIR /src
# modernc.org/sqlite is pure Go, so the binary is fully static.
ENV CGO_ENABLED=0 GOOS=linux
# Dependencies in their own layer: only re-downloaded when go.mod/go.sum change.
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags="-s -w" -o /out/auth ./services/auth/cmd/auth

FROM alpine:3.22
# Non-root user; /data holds the SQLite database (mounted as a volume / PVC).
RUN addgroup -S -g 10001 app && adduser -S -D -H -u 10001 -G app app \
    && mkdir /data && chown app:app /data
COPY --from=build /out/auth /usr/local/bin/auth
USER 10001:10001
ENV AUTH_ADDR=:8081 \
    AUTH_DB_PATH=/data/auth.db \
    JWT_TTL=1h \
    LOG_LEVEL=info
VOLUME ["/data"]
EXPOSE 8081
# JWT_SECRET has no default on purpose: the service refuses to start without it.
# (check=skip above: the linter flags AUTH_* names as secrets; they are not.)
ENTRYPOINT ["/usr/local/bin/auth"]
