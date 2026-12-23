package todo

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-kit/kit/transport"
	httptransport "github.com/go-kit/kit/transport/http"
	"github.com/go-kit/log"

	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/apperr"
	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/authn"
	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/httpx"
)

// RegisterRoutes mounts the todo API on mux.
func RegisterRoutes(mux *http.ServeMux, e Endpoints, logger log.Logger) {
	opts := []httptransport.ServerOption{
		httptransport.ServerBefore(authn.TokenToContext()),
		httptransport.ServerErrorEncoder(httpx.EncodeError),
		httptransport.ServerErrorHandler(transport.NewLogErrorHandler(logger)),
	}
	enc := httptransport.EncodeJSONResponse

	mux.Handle("POST /v1/todos", httptransport.NewServer(e.Create, decodeCreate, enc, opts...))
	mux.Handle("GET /v1/todos", httptransport.NewServer(e.List, decodeList, enc, opts...))
	mux.Handle("GET /v1/todos/{id}", httptransport.NewServer(e.Get, decodeID, enc, opts...))
	mux.Handle("PATCH /v1/todos/{id}", httptransport.NewServer(e.Update, decodeUpdate, enc, opts...))
	mux.Handle("DELETE /v1/todos/{id}", httptransport.NewServer(e.Delete, decodeID, enc, opts...))
	mux.Handle("POST /v1/todos/{id}/complete", httptransport.NewServer(e.Complete, decodeID, enc, opts...))
	mux.Handle("POST /v1/todos/{id}/reopen", httptransport.NewServer(e.Reopen, decodeID, enc, opts...))
	mux.Handle("GET /v1/tags", httptransport.NewServer(e.Tags, decodeNothing, enc, opts...))
}

type createBody struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Priority    string   `json:"priority"`
	DueDate     *string  `json:"due_date"`
	Tags        []string `json:"tags"`
}

func decodeCreate(_ context.Context, r *http.Request) (any, error) {
	var b createBody
	if err := httpx.DecodeJSON(r, &b, false); err != nil {
		return nil, err
	}
	return CreateInput{Title: b.Title, Description: b.Description, Priority: b.Priority, DueDate: b.DueDate, Tags: b.Tags}, nil
}

func decodeList(_ context.Context, r *http.Request) (any, error) {
	q := r.URL.Query()
	return ListParams{
		Status: q.Get("status"), Priority: q.Get("priority"), Tag: q.Get("tag"),
		DueBefore: q.Get("due_before"), DueAfter: q.Get("due_after"), Q: q.Get("q"),
		Sort: q.Get("sort"), Order: q.Get("order"), Page: q.Get("page"), PageSize: q.Get("page_size"),
	}, nil
}

func decodeID(_ context.Context, r *http.Request) (any, error) {
	return idRequest{ID: r.PathValue("id")}, nil
}

func decodeNothing(context.Context, *http.Request) (any, error) { return nil, nil }

// decodeUpdate keeps the difference between an absent field (unchanged) and null (cleared).
func decodeUpdate(_ context.Context, r *http.Request) (any, error) {
	var raw map[string]json.RawMessage
	if err := httpx.DecodeJSON(r, &raw, false); err != nil {
		return nil, err
	}
	var in UpdateInput
	field := func(name string, dst any) error {
		if err := json.Unmarshal(raw[name], dst); err != nil {
			return apperr.Wrap(apperr.BadRequest, name+" has the wrong type", err)
		}
		return nil
	}
	if _, ok := raw["title"]; ok {
		in.Title = new(string)
		if err := field("title", in.Title); err != nil {
			return nil, err
		}
	}
	if _, ok := raw["description"]; ok {
		in.Description = new(string)
		if err := field("description", in.Description); err != nil {
			return nil, err
		}
	}
	if _, ok := raw["priority"]; ok {
		in.Priority = new(string)
		if err := field("priority", in.Priority); err != nil {
			return nil, err
		}
	}
	if _, ok := raw["due_date"]; ok {
		in.DueDateSet = true
		if err := field("due_date", &in.DueDate); err != nil {
			return nil, err
		}
	}
	if _, ok := raw["tags"]; ok {
		tags := []string{}
		if err := field("tags", &tags); err != nil {
			return nil, err
		}
		in.Tags = &tags
	}
	_, in.StatusSent = raw["status"]
	return updateRequest{ID: r.PathValue("id"), Input: in}, nil
}
