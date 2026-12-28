package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/bbarcesaj125/llm-automation-platform/internal/platform/httpserver"
	"github.com/bbarcesaj125/llm-automation-platform/services/workflow-service/internal/domain"
	"github.com/bbarcesaj125/llm-automation-platform/services/workflow-service/internal/service"
)

type stubStore struct {
	createRunFunc      func(context.Context, domain.Run, string) (domain.Run, error)
	getRunFunc         func(context.Context, uuid.UUID) (domain.Run, error)
	updateStateFunc    func(context.Context, uuid.UUID, map[string]json.RawMessage) (domain.Run, error)
	transitionFunc     func(context.Context, uuid.UUID, domain.Status) (domain.Run, error)
	latestNewsletterFn func(context.Context) (string, error)
}

func (s *stubStore) CreateRun(ctx context.Context, run domain.Run, key string) (domain.Run, error) {
	if s.createRunFunc == nil {
		return domain.Run{}, errors.New("unexpected CreateRun call")
	}
	return s.createRunFunc(ctx, run, key)
}

func (s *stubStore) GetRun(ctx context.Context, id uuid.UUID) (domain.Run, error) {
	if s.getRunFunc == nil {
		return domain.Run{}, errors.New("unexpected GetRun call")
	}
	return s.getRunFunc(ctx, id)
}

func (s *stubStore) UpdateState(ctx context.Context, id uuid.UUID, patch map[string]json.RawMessage) (domain.Run, error) {
	if s.updateStateFunc == nil {
		return domain.Run{}, errors.New("unexpected UpdateState call")
	}
	return s.updateStateFunc(ctx, id, patch)
}

func (s *stubStore) TransitionStatus(ctx context.Context, id uuid.UUID, next domain.Status) (domain.Run, error) {
	if s.transitionFunc == nil {
		return domain.Run{}, errors.New("unexpected TransitionStatus call")
	}
	return s.transitionFunc(ctx, id, next)
}

func (s *stubStore) LatestNewsletter(ctx context.Context) (string, error) {
	if s.latestNewsletterFn == nil {
		return "", errors.New("unexpected LatestNewsletter call")
	}
	return s.latestNewsletterFn(ctx)
}

const testMaxRequestBodyBytes = 1 << 20

func newTestHandler(store service.Store) http.Handler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := service.New(store)
	handler := NewHandler(svc, logger, testMaxRequestBodyBytes)
	return httpserver.NewHandlerWithRoutes("workflow-service", logger, nil, handler.Register)
}

func decodeError(t *testing.T, body []byte) httpserver.ErrorBody {
	t.Helper()
	var envelope struct {
		Error httpserver.ErrorBody `json:"error"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("decode error envelope: %v (body=%s)", err, body)
	}
	return envelope.Error
}

func TestCreateRunHeaderValidation(t *testing.T) {
	handler := newTestHandler(&stubStore{})

	req := httptest.NewRequest(http.MethodPost, "/v1/runs", strings.NewReader(`{"workflow_id":"newsletter"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if got := decodeError(t, rec.Body.Bytes()); got.Code != "missing_correlation_header" {
		t.Fatalf("error code = %q, want missing_correlation_header", got.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/v1/runs", strings.NewReader(`{"workflow_id":"newsletter"}`))
	req.Header.Set(httpserver.StepIDHeader, "create-1")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if got := decodeError(t, rec.Body.Bytes()); got.Code != "missing_idempotency_key" {
		t.Fatalf("error code = %q, want missing_idempotency_key", got.Code)
	}
}

func TestCreateRunSuccess(t *testing.T) {
	var capturedKey string
	store := &stubStore{
		createRunFunc: func(_ context.Context, run domain.Run, key string) (domain.Run, error) {
			capturedKey = key
			run.CreatedAt = time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
			run.UpdatedAt = run.CreatedAt
			return run, nil
		},
	}
	handler := newTestHandler(store)

	req := httptest.NewRequest(http.MethodPost, "/v1/runs", strings.NewReader(`{"workflow_id":"newsletter"}`))
	req.Header.Set(httpserver.StepIDHeader, "create-1")
	req.Header.Set("Idempotency-Key", "newsletter-2026-12-27")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body=%s)", rec.Code, rec.Body.Bytes())
	}
	if capturedKey != "newsletter-2026-12-27" {
		t.Fatalf("idempotency key = %q", capturedKey)
	}
	var body runResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	id, err := uuid.Parse(body.RunID)
	if err != nil || id.Version() != 7 {
		t.Fatalf("run_id = %q, want UUIDv7", body.RunID)
	}
	if body.Status != "PENDING" || body.WorkflowID != "newsletter" {
		t.Fatalf("unexpected response: %+v", body)
	}
}

func TestCreateRunConflict(t *testing.T) {
	store := &stubStore{
		createRunFunc: func(context.Context, domain.Run, string) (domain.Run, error) {
			return domain.Run{}, domain.ErrIdempotencyConflict
		},
	}
	handler := newTestHandler(store)

	req := httptest.NewRequest(http.MethodPost, "/v1/runs", strings.NewReader(`{"workflow_id":"newsletter"}`))
	req.Header.Set(httpserver.StepIDHeader, "create-1")
	req.Header.Set("Idempotency-Key", "idem-1")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409", rec.Code)
	}
	if got := decodeError(t, rec.Body.Bytes()); got.Code != "idempotency_conflict" {
		t.Fatalf("error code = %q, want idempotency_conflict", got.Code)
	}
}

func TestGetRunRequiresMatchingCorrelation(t *testing.T) {
	runID := uuid.New()
	handler := newTestHandler(&stubStore{})

	req := httptest.NewRequest(http.MethodGet, "/v1/runs/"+runID.String(), nil)
	req.Header.Set(httpserver.RunIDHeader, uuid.New().String())
	req.Header.Set(httpserver.StepIDHeader, "get-1")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if got := decodeError(t, rec.Body.Bytes()); got.Code != "invalid_correlation_header" {
		t.Fatalf("error code = %q, want invalid_correlation_header", got.Code)
	}
}

func TestGetRunNotFound(t *testing.T) {
	runID := uuid.New()
	store := &stubStore{
		getRunFunc: func(context.Context, uuid.UUID) (domain.Run, error) {
			return domain.Run{}, domain.ErrNotFound
		},
	}
	handler := newTestHandler(store)

	req := httptest.NewRequest(http.MethodGet, "/v1/runs/"+runID.String(), nil)
	req.Header.Set(httpserver.RunIDHeader, runID.String())
	req.Header.Set(httpserver.StepIDHeader, "get-1")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if got := decodeError(t, rec.Body.Bytes()); got.Code != "run_not_found" {
		t.Fatalf("error code = %q, want run_not_found", got.Code)
	}
}

func TestUpdateStateSuccess(t *testing.T) {
	runID := uuid.New()
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	store := &stubStore{
		updateStateFunc: func(_ context.Context, id uuid.UUID, patch map[string]json.RawMessage) (domain.Run, error) {
			if id != runID {
				t.Fatalf("id = %s, want %s", id, runID)
			}
			if string(patch["articles"]) != `[{"id":"a1"}]` {
				t.Fatalf("patch = %s", patch["articles"])
			}
			return domain.Run{
				ID:         id,
				WorkflowID: "newsletter",
				Status:     domain.StatusRunning,
				State:      json.RawMessage(`{"articles":[{"id":"a1"}]}`),
				CreatedAt:  now,
				UpdatedAt:  now,
			}, nil
		},
	}
	handler := newTestHandler(store)

	req := httptest.NewRequest(http.MethodPatch, "/v1/runs/"+runID.String()+"/state", strings.NewReader(`{"articles":[{"id":"a1"}]}`))
	req.Header.Set(httpserver.RunIDHeader, runID.String())
	req.Header.Set(httpserver.StepIDHeader, "persist-articles")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body=%s)", rec.Code, rec.Body.Bytes())
	}
}

func TestUpdateStateRejectsEmptyPatch(t *testing.T) {
	runID := uuid.New()
	handler := newTestHandler(&stubStore{})

	req := httptest.NewRequest(http.MethodPatch, "/v1/runs/"+runID.String()+"/state", strings.NewReader(`{}`))
	req.Header.Set(httpserver.RunIDHeader, runID.String())
	req.Header.Set(httpserver.StepIDHeader, "persist-articles")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if got := decodeError(t, rec.Body.Bytes()); got.Code != "invalid_state_update" {
		t.Fatalf("error code = %q, want invalid_state_update", got.Code)
	}
}

func TestUpdateStateTooLarge(t *testing.T) {
	runID := uuid.New()
	handler := newTestHandler(&stubStore{})

	largeBody := `{"articles":"` + strings.Repeat("a", testMaxRequestBodyBytes) + `"}`
	req := httptest.NewRequest(http.MethodPatch, "/v1/runs/"+runID.String()+"/state", strings.NewReader(largeBody))
	req.Header.Set(httpserver.RunIDHeader, runID.String())
	req.Header.Set(httpserver.StepIDHeader, "persist-articles")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", rec.Code)
	}
	if got := decodeError(t, rec.Body.Bytes()); got.Code != "request_too_large" {
		t.Fatalf("error code = %q, want request_too_large", got.Code)
	}
}

func TestGetLatestNewsletter(t *testing.T) {
	store := &stubStore{
		latestNewsletterFn: func(context.Context) (string, error) {
			return "<html><body>hello</body></html>", nil
		},
	}
	handler := newTestHandler(store)

	req := httptest.NewRequest(http.MethodGet, "/v1/newsletter/latest", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Fatalf("Content-Type = %q", got)
	}
	if rec.Body.String() != "<html><body>hello</body></html>" {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

func TestGetLatestNewsletterNotFound(t *testing.T) {
	store := &stubStore{
		latestNewsletterFn: func(context.Context) (string, error) {
			return "", domain.ErrNotFound
		},
	}
	handler := newTestHandler(store)

	req := httptest.NewRequest(http.MethodGet, "/v1/newsletter/latest", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if got := decodeError(t, rec.Body.Bytes()); got.Code != "newsletter_not_found" {
		t.Fatalf("error code = %q, want newsletter_not_found", got.Code)
	}
}

func TestTransitionStatusInvalid(t *testing.T) {
	runID := uuid.New()
	store := &stubStore{
		transitionFunc: func(context.Context, uuid.UUID, domain.Status) (domain.Run, error) {
			return domain.Run{}, domain.ErrInvalidTransition
		},
	}
	handler := newTestHandler(store)

	req := httptest.NewRequest(http.MethodPatch, "/v1/runs/"+runID.String()+"/status", strings.NewReader(`{"status":"COMPLETED"}`))
	req.Header.Set(httpserver.RunIDHeader, runID.String())
	req.Header.Set(httpserver.StepIDHeader, "complete-run")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409", rec.Code)
	}
	if got := decodeError(t, rec.Body.Bytes()); got.Code != "invalid_lifecycle_transition" {
		t.Fatalf("error code = %q, want invalid_lifecycle_transition", got.Code)
	}
}
