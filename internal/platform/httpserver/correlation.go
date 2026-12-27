package httpserver

import (
	"context"
	"net/http"
	"strings"
)

const (
	RunIDHeader  = "X-Run-ID"
	StepIDHeader = "X-Step-ID"
)

// Correlation carries workflow identifiers through HTTP requests.
type Correlation struct {
	RunID  string
	StepID string
}

type correlationKey struct{}

// WithCorrelation stores correlation identifiers in ctx.
func WithCorrelation(ctx context.Context, correlation Correlation) context.Context {
	return context.WithValue(ctx, correlationKey{}, correlation)
}

// CorrelationFromContext returns correlation identifiers stored in ctx.
func CorrelationFromContext(ctx context.Context) Correlation {
	correlation, _ := ctx.Value(correlationKey{}).(Correlation)
	return correlation
}

// CorrelationMiddleware extracts correlation headers into request context.
func CorrelationMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		correlation := Correlation{
			RunID:  strings.TrimSpace(r.Header.Get(RunIDHeader)),
			StepID: strings.TrimSpace(r.Header.Get(StepIDHeader)),
		}
		next.ServeHTTP(w, r.WithContext(WithCorrelation(r.Context(), correlation)))
	})
}
