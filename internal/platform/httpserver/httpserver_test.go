package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewHandlerHealthEndpoints(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := NewHandler("test-service", logger, nil)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("healthz status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}

	req = httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("readyz status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestNewHandlerReadyFailure(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ready := func(context.Context) error { return errors.New("database unavailable") }
	handler := NewHandler("test-service", logger, ready)

	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("readyz status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
}

func TestValidateCorrelation(t *testing.T) {
	if got := ValidateCorrelation(Correlation{StepID: "step-1"}, false); got != nil {
		t.Fatalf("unexpected error: %+v", got)
	}
	if got := ValidateCorrelation(Correlation{StepID: "step-1"}, true); got == nil || got.Code != "missing_correlation_header" {
		t.Fatalf("missing run header = %+v", got)
	}
	if got := ValidateCorrelation(Correlation{RunID: "run-1", StepID: "step-1"}, true); got == nil || got.Code != "invalid_correlation_header" {
		t.Fatalf("invalid run header = %+v", got)
	}
	if got := ValidateCorrelation(Correlation{RunID: "01937b9e-7a2b-7c3d-8e4f-5a6b7c8d9e0f", StepID: "step-1"}, true); got != nil {
		t.Fatalf("unexpected error: %+v", got)
	}
}

func TestCorrelationMiddleware(t *testing.T) {
	var got Correlation
	handler := CorrelationMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = CorrelationFromContext(r.Context())
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(RunIDHeader, "run-123")
	req.Header.Set(StepIDHeader, "fetch-1")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if got.RunID != "run-123" || got.StepID != "fetch-1" {
		t.Fatalf("correlation = %+v, want run-123/fetch-1", got)
	}
}

func TestWriteErrorShape(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteError(rec, http.StatusBadRequest, "invalid_input", "invalid request", false)

	var body struct {
		Error ErrorBody `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if body.Error.Code != "invalid_input" || body.Error.Retryable {
		t.Fatalf("error body = %+v", body.Error)
	}
}
