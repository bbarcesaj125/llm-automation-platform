package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bbarcesaj125/llm-automation-platform/internal/platform/httpserver"
	"github.com/bbarcesaj125/llm-automation-platform/services/newsletter-service/internal/domain"
	"github.com/bbarcesaj125/llm-automation-platform/services/newsletter-service/internal/service"
)

const testRunID = "01937b9e-7a2b-7c3d-8e4f-5a6b7c8d9e0f"

type stubRenderer struct {
	html string
	err  error
}

func (s *stubRenderer) Render(context.Context, domain.Newsletter) (string, error) {
	if s.err != nil {
		return "", s.err
	}
	return s.html, nil
}

type stubSender struct{}

func (stubSender) Send(_ context.Context, message domain.EmailMessage) (int, error) {
	return len(message.To), nil
}

func newTestHandler(renderer service.Renderer) http.Handler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := service.New(renderer, stubSender{})
	handler := NewHandler(svc, logger)
	return httpserver.NewHandlerWithRoutes("newsletter-service", logger, nil, handler.Register)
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

func TestBuildNewsletterRequiresCorrelation(t *testing.T) {
	handler := newTestHandler(&stubRenderer{html: "<html></html>"})
	req := httptest.NewRequest(http.MethodPost, "/v1/build-newsletter", strings.NewReader(`{"title":"T","sections":[{"article_id":"a1","title":"A","summary":"S"}]}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if got := decodeError(t, rec.Body.Bytes()); got.Code != "missing_correlation_header" {
		t.Fatalf("error code = %q", got.Code)
	}
}

func TestBuildNewsletterSuccess(t *testing.T) {
	handler := newTestHandler(&stubRenderer{html: "<html>newsletter</html>"})
	req := httptest.NewRequest(http.MethodPost, "/v1/build-newsletter", strings.NewReader(`{"title":"Weekly","sections":[{"article_id":"a1","title":"First","url":"https://example.com/a1","summary":"Summary","related":[{"article_id":"a2","title":"Related","url":"https://example.com/a2","source":"Example","note":"Adds data"}]}]}`))
	req.Header.Set(httpserver.RunIDHeader, testRunID)
	req.Header.Set(httpserver.StepIDHeader, "build-1")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body=%s)", rec.Code, rec.Body.Bytes())
	}
	var body buildResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.HTML != "<html>newsletter</html>" {
		t.Fatalf("html = %q", body.HTML)
	}
}

func TestSendNewsletterSuccess(t *testing.T) {
	handler := newTestHandler(&stubRenderer{html: "<html></html>"})
	req := httptest.NewRequest(http.MethodPost, "/v1/send-newsletter", strings.NewReader(`{"to":["a@example.com","b@example.com"],"subject":"Weekly","html":"<html>hi</html>"}`))
	req.Header.Set(httpserver.RunIDHeader, testRunID)
	req.Header.Set(httpserver.StepIDHeader, "send-1")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body=%s)", rec.Code, rec.Body.Bytes())
	}
	var body sendNewsletterResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Status != "sent" || body.RecipientCount != 2 {
		t.Fatalf("unexpected response: %+v", body)
	}
}

func TestSendNewsletterRequiresCorrelation(t *testing.T) {
	handler := newTestHandler(&stubRenderer{html: "<html></html>"})
	req := httptest.NewRequest(http.MethodPost, "/v1/send-newsletter", strings.NewReader(`{"to":["a@example.com"],"subject":"Weekly","html":"<html>hi</html>"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if got := decodeError(t, rec.Body.Bytes()); got.Code != "missing_correlation_header" {
		t.Fatalf("error code = %q", got.Code)
	}
}

func TestBuildNewsletterRejectsInvalidURL(t *testing.T) {
	handler := newTestHandler(&stubRenderer{html: "<html></html>"})
	req := httptest.NewRequest(http.MethodPost, "/v1/build-newsletter", strings.NewReader(`{"title":"Weekly","sections":[{"article_id":"a1","title":"First","url":"javascript:alert(1)","summary":"Summary"}]}`))
	req.Header.Set(httpserver.RunIDHeader, testRunID)
	req.Header.Set(httpserver.StepIDHeader, "build-1")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if got := decodeError(t, rec.Body.Bytes()); got.Code != "invalid_request" {
		t.Fatalf("error code = %q", got.Code)
	}
}
