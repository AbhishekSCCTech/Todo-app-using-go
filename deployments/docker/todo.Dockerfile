# syntax=docker/dockerfile:1
# Todo service image. Build context = repo root:
#   docker build -f deployments/docker/todo.Dockerfile -t todo-platform/todo:dev .

FROM golang:1.27-alpine AS build
WORKDIR /src
# modernc.org/sqlite is pure Go, so the binary is fully static.
ENV CGO_ENABLED=0 GOOS=linux
# Dependencies in their own layer: only re-downloaded when go.mod/go.sum change.
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags="-s -w" -o /out/todo ./services/todo/cmd/todo

FROM alpine:3.22
# Non-root user; /data holds the SQLite database (mounted as a volume / PVC).
RUN addgroup -S -g 10001 app && adduser -S -D -H -u 10001 -G app app \
    && mkdir /data && chown app:app /data
COPY --from=build /out/todo /usr/local/bin/todo
USER 10001:10001
ENV TODO_ADDR=:8082 \
    TODO_DB_PATH=/data/todo.db \
    VALKEY_ADDR=valkey:6379 \
    CACHE_TTL=5m \
    LOG_LEVEL=info
VOLUME ["/data"]
EXPOSE 8082
# JWT_SECRET has no default on purpose: the service refuses to start without it.
ENTRYPOINT ["/usr/local/bin/todo"]
