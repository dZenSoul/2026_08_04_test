// Package observability contains safe, transport-independent observability contracts.
package observability

import (
	"context"
	"log/slog"
)

type requestIDKey struct{}

// WithRequestID attaches the public request correlation identifier to a context.
func WithRequestID(ctx context.Context, requestID string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, requestID)
}

// RequestID returns the request correlation identifier, if one is present.
func RequestID(ctx context.Context) string {
	requestID, _ := ctx.Value(requestIDKey{}).(string)
	return requestID
}

// DependencyFailure contains only bounded, non-sensitive fields. In particular,
// it deliberately has no error field: wrapped dependency errors may contain a
// DSN, URL, query, request body, or another secret.
type DependencyFailure struct {
	Dependency string
	Operation  string
	Category   string
}

type DependencyObserver interface {
	ObserveDependencyFailure(context.Context, DependencyFailure)
}

type DependencyObserverFunc func(context.Context, DependencyFailure)

func (f DependencyObserverFunc) ObserveDependencyFailure(ctx context.Context, failure DependencyFailure) {
	f(ctx, failure)
}

// NewLoggerDependencyObserver returns an observer that emits one sanitized
// structured record for each reported dependency failure.
func NewLoggerDependencyObserver(logger *slog.Logger) DependencyObserver {
	return DependencyObserverFunc(func(ctx context.Context, failure DependencyFailure) {
		logger.Warn("dependency operation failed",
			"request_id", RequestID(ctx),
			"dependency", failure.Dependency,
			"operation", failure.Operation,
			"category", failure.Category,
		)
	})
}
