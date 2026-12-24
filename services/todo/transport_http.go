package todo

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	kithttp "github.com/go-kit/kit/transport/http"

	"github.com/AbhishekSCCTech/Todo-app-using-go/pkg/authjwt"
	"github.com/AbhishekSCCTech/Todo-app-using-go/pkg/httpx"
)

const maxBodyBytes = 1 << 20

// NewHTTPHandler routes the todo API, /healthz and /readyz. checks are the
// readiness checks; "sqlite" is required, any other (e.g. "valkey") is only
// reported. It returns the mux so main can mount more routes (e.g. /docs).
func NewHTTPHandler(eps Endpoints, checks map[string]func(context.Context) error, log *slog.Logger) *http.ServeMux {
	opts := []kithttp.ServerOption{
		kithttp.ServerErrorEncoder(httpx.EncodeError),
		kithttp.ServerErrorHandler(errorLogger{log}),
		kithttp.ServerBefore(authjwt.HTTPToContext()),
	}
	mux := http.NewServeMux()
	mux.Handle("POST /v1/todos", kithttp.NewServer(eps.Create, decodeCreate, httpx.EncodeJSON, opts...))
	mux.Handle("GET /v1/todos", kithttp.NewServer(eps.List, decodeList, httpx.EncodeJSON, opts...))
	mux.Handle("GET /v1/todos/{id}", kithttp.NewServer(eps.Get, decodeID, httpx.EncodeJSON, opts...))
	mux.Handle("PATCH /v1/todos/{id}", kithttp.NewServer(eps.Update, decodeUpdate, httpx.EncodeJSON, opts...))
	mux.Handle("DELETE /v1/todos/{id}", kithttp.NewServer(eps.Delete, decodeID, httpx.EncodeJSON, opts...))
	mux.Handle("GET /healthz", httpx.Health())
	mux.Handle("GET /readyz", httpx.Ready(checks, "sqlite"))
	return mux
}

// Decoders never fail: invalid input becomes an invalidRequest, which the
// endpoint rejects with 400 only after the token was checked (401 first).

func invalid(msg string) (any, error) {
	return invalidRequest{httpx.Validation(msg)}, nil
}

func decodeJSON(r *http.Request, dst any) bool {
	return json.NewDecoder(http.MaxBytesReader(nil, r.Body, maxBodyBytes)).Decode(dst) == nil
}

func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil
}

func decodeCreate(_ context.Context, r *http.Request) (any, error) {
	var req createRequest
	if !decodeJSON(r, &req) {
		return invalid("malformed JSON body")
	}
	return req, nil
}

func decodeID(_ context.Context, r *http.Request) (any, error) {
	id, ok := pathID(r)
	if !ok {
		return invalid("id must be an integer")
	}
	return idRequest{ID: id}, nil
}

func decodeUpdate(_ context.Context, r *http.Request) (any, error) {
	id, ok := pathID(r)
	if !ok {
		return invalid("id must be an integer")
	}
	req := updateRequest{ID: id}
	if !decodeJSON(r, &req.Patch) {
		return invalid("malformed JSON body")
	}
	return req, nil
}

// decodeList parses the list query. Absent or empty parameters take their
// defaults; ranges and the sort whitelist are checked by the service.
func decodeList(_ context.Context, r *http.Request) (any, error) {
	v := r.URL.Query()
	q := ListQuery{Page: DefaultPage, PageSize: DefaultPageSize, Sort: DefaultSort, Q: v.Get("q")}
	if s := v.Get("page"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil {
			return invalid("page must be an integer")
		}
		q.Page = n
	}
	if s := v.Get("page_size"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil {
			return invalid("page_size must be an integer")
		}
		q.PageSize = n
	}
	switch v.Get("completed") {
	case "":
	case "true":
		q.Completed = new(true)
	case "false":
		q.Completed = new(false)
	default:
		return invalid("completed must be true or false")
	}
	if s := v.Get("sort"); s != "" {
		q.Sort = s
	}
	return q, nil
}

// errorLogger logs errors that are not API errors (they become 500s).
type errorLogger struct{ log *slog.Logger }

func (l errorLogger) Handle(ctx context.Context, err error) {
	if _, ok := err.(*httpx.Error); !ok {
		l.log.ErrorContext(ctx, "request failed", "err", err)
	}
}

// LogRequests logs method, path, status and duration of every request.
func LogRequests(log *slog.Logger, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		h.ServeHTTP(sw, r)
		log.Info("http request", "method", r.Method, "path", r.URL.Path,
			"status", sw.status, "duration_ms", time.Since(start).Milliseconds())
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}
