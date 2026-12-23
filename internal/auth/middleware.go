package auth

import (
	"context"
	"time"

	"github.com/go-kit/log"

	"github.com/AbhishekSCCTech/Todo-app-using-go/internal/platform/authn"
)

// LoggingMiddleware logs every Service call with its duration and error.
// Emails and passwords are never logged.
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

func (m *loggingService) Register(ctx context.Context, email, password string) (u User, err error) {
	defer func(begin time.Time) { m.log("register", begin, err) }(time.Now())
	return m.next.Register(ctx, email, password)
}

func (m *loggingService) Login(ctx context.Context, email, password string) (t Tokens, err error) {
	defer func(begin time.Time) { m.log("login", begin, err) }(time.Now())
	return m.next.Login(ctx, email, password)
}

func (m *loggingService) Refresh(ctx context.Context, refreshToken string) (t Tokens, err error) {
	defer func(begin time.Time) { m.log("refresh", begin, err) }(time.Now())
	return m.next.Refresh(ctx, refreshToken)
}

func (m *loggingService) Logout(ctx context.Context, caller authn.Claims, refreshToken string) (err error) {
	defer func(begin time.Time) { m.log("logout", begin, err) }(time.Now())
	return m.next.Logout(ctx, caller, refreshToken)
}

func (m *loggingService) Me(ctx context.Context, userID string) (u User, err error) {
	defer func(begin time.Time) { m.log("me", begin, err) }(time.Now())
	return m.next.Me(ctx, userID)
}
