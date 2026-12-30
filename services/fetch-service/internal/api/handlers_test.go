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
	"time"

	"github.com/bbarcesaj125/llm-automation-platform/internal/platform/httpserver"
	"github.com/bbarcesaj125/llm-automation-platform/services/fetch-service/internal/domain"
	"github.com/bbarcesaj125/llm-automation-platform/services/fetch-service/internal/service"
)

const testRunID = "01937b9e-7a2b-7c3d-8e4f-5a6b7c8d9e0f"

type stubFetcher struct {
	articles []domain.Article
	err      error
}

func (s *stubFetcher) FetchRSS(context.Context, string) ([]domain.Article, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.articles, nil
}

func (s *stubFetcher) FetchHN(context.Context, int, int, int) ([]domain.Article, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.articles, nil
}

func (s *stubFetcher) FetchLobsters(context.Context, int, int) ([]domain.Article, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.articles, nil
}

func (s *stubFetcher) FetchPageText(context.Context, string) (string, error) {
	return "", nil
}

func (s *stubFetcher) FetchHNDiscussion(context.Context, string) (string, error) {
	return "", nil
}

func (s *stubFetcher) FetchLobstersDiscussion(context.Context, string) (string, error) {
	return "", nil
}

func newTestHandler(fetcher service.Fetcher) http.Handler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := service.New(fetcher)
	handler := NewHandler(svc, logger)
	return httpserver.NewHandlerWithRoutes("fetch-service", logger, nil, handler.Register)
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

func TestFetchRequiresCorrelation(t *testing.T) {
	handler := newTestHandler(&stubFetcher{})
	req := httptest.NewRequest(http.MethodPost, "/v1/fetch", strings.NewReader(`{"sources":[{"type":"rss","url":"https://example.com/feed"}]}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if got := decodeError(t, rec.Body.Bytes()); got.Code != "missing_correlation_header" {
		t.Fatalf("error code = %q", got.Code)
	}
}

func TestFetchSuccess(t *testing.T) {
	published := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	fetcher := &stubFetcher{articles: []domain.Article{{
		ID: "a1", Title: "First", URL: "https://example.com/a1", Source: "Example", PublishedAt: &published, Content: "Body",
	}}}
	fetcher.articles[0].SourcePriority = 3
	handler := newTestHandler(fetcher)

	req := httptest.NewRequest(http.MethodPost, "/v1/fetch", strings.NewReader(`{"sources":[{"type":"rss","url":"https://example.com/feed","priority":3}]}`))
	req.Header.Set(httpserver.RunIDHeader, testRunID)
	req.Header.Set(httpserver.StepIDHeader, "fetch-1")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body=%s)", rec.Code, rec.Body.Bytes())
	}
	var body fetchResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body.Articles) != 1 || body.Articles[0].ID != "a1" || body.Articles[0].Title != "First" || body.Articles[0].SourcePriority != 3 {
		t.Fatalf("unexpected response: %+v", body)
	}
}

func TestFetchMapsErrors(t *testing.T) {
	fetcher := &stubFetcher{err: service.NewError("fetch_timeout", "timed out", true)}
	handler := newTestHandler(fetcher)

	req := httptest.NewRequest(http.MethodPost, "/v1/fetch", strings.NewReader(`{"sources":[{"type":"rss","url":"https://example.com/feed"}]}`))
	req.Header.Set(httpserver.RunIDHeader, testRunID)
	req.Header.Set(httpserver.StepIDHeader, "fetch-1")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("status = %d, want 504", rec.Code)
	}
	body := decodeError(t, rec.Body.Bytes())
	if body.Code != "fetch_timeout" || !body.Retryable {
		t.Fatalf("error = %+v", body)
	}
}

func TestFetchRejectsInvalidRequest(t *testing.T) {
	handler := newTestHandler(&stubFetcher{})
	req := httptest.NewRequest(http.MethodPost, "/v1/fetch", strings.NewReader(`{"sources":[]}`))
	req.Header.Set(httpserver.RunIDHeader, testRunID)
	req.Header.Set(httpserver.StepIDHeader, "fetch-1")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if got := decodeError(t, rec.Body.Bytes()); got.Code != "invalid_request" {
		t.Fatalf("error code = %q", got.Code)
	}
}
