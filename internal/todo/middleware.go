package todo

import (
	"context"
	"time"

	"github.com/go-kit/log"
)

// LoggingMiddleware logs every Service call with its duration and error. Todo content is never logged.
func LoggingMiddleware(logger log.Logger) func(Service) Service {
	return func(next Service) Service { return &loggingService{next: next, logger: logger} }
}

type loggingService struct {
	next   Service
	logger log.Logger
}

func (m *loggingService) log(method string, begin time.Time, err error) {
	_ = m.logger.Log("method", method, "took", time.Since(begin), "err", err)
}

func (m *loggingService) Create(ctx context.Context, userID string, in CreateInput) (t Todo, err error) {
	defer func(begin time.Time) { m.log("create", begin, err) }(time.Now())
	return m.next.Create(ctx, userID, in)
}

func (m *loggingService) Get(ctx context.Context, userID, id string) (t Todo, err error) {
	defer func(begin time.Time) { m.log("get", begin, err) }(time.Now())
	return m.next.Get(ctx, userID, id)
}

func (m *loggingService) Update(ctx context.Context, userID, id string, in UpdateInput) (t Todo, err error) {
	defer func(begin time.Time) { m.log("update", begin, err) }(time.Now())
	return m.next.Update(ctx, userID, id, in)
}

func (m *loggingService) Delete(ctx context.Context, userID, id string) (err error) {
	defer func(begin time.Time) { m.log("delete", begin, err) }(time.Now())
	return m.next.Delete(ctx, userID, id)
}

func (m *loggingService) Complete(ctx context.Context, userID, id string) (t Todo, err error) {
	defer func(begin time.Time) { m.log("complete", begin, err) }(time.Now())
	return m.next.Complete(ctx, userID, id)
}

func (m *loggingService) Reopen(ctx context.Context, userID, id string) (t Todo, err error) {
	defer func(begin time.Time) { m.log("reopen", begin, err) }(time.Now())
	return m.next.Reopen(ctx, userID, id)
}

func (m *loggingService) List(ctx context.Context, userID string, p ListParams) (r ListResult, err error) {
	defer func(begin time.Time) { m.log("list", begin, err) }(time.Now())
	return m.next.List(ctx, userID, p)
}

func (m *loggingService) Tags(ctx context.Context, userID string) (tc []TagCount, err error) {
	defer func(begin time.Time) { m.log("tags", begin, err) }(time.Now())
	return m.next.Tags(ctx, userID)
}
