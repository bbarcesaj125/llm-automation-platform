package httpserver

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"
)

const (
	RunIDHeader     = "X-Run-ID"
	StepIDHeader    = "X-Step-ID"
	MaxStepIDLength = 128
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

// CorrelationError describes a missing or invalid correlation header.
type CorrelationError struct {
	Code    string
	Message string
}

func (e *CorrelationError) Error() string {
	return e.Message
}

// ValidateCorrelation validates correlation headers for workflow-related calls.
func ValidateCorrelation(correlation Correlation, requireRunID bool) *CorrelationError {
	if correlation.StepID == "" {
		return &CorrelationError{Code: "missing_correlation_header", Message: "X-Step-ID header is required"}
	}
	if len(correlation.StepID) > MaxStepIDLength {
		return &CorrelationError{Code: "invalid_correlation_header", Message: "X-Step-ID must be at most 128 characters"}
	}
	if !requireRunID {
		return nil
	}
	if correlation.RunID == "" {
		return &CorrelationError{Code: "missing_correlation_header", Message: "X-Run-ID header is required"}
	}
	if _, err := uuid.Parse(correlation.RunID); err != nil {
		return &CorrelationError{Code: "invalid_correlation_header", Message: "X-Run-ID must be a UUID"}
	}
	return nil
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
