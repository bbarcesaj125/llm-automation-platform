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
	"github.com/bbarcesaj125/llm-automation-platform/services/llm-service/internal/service"
)

const testRunID = "01937b9e-7a2b-7c3d-8e4f-5a6b7c8d9e0f"

type stubProvider struct {
	response service.GenerateResponse
	err      error
}

func (s *stubProvider) Generate(context.Context, service.GenerateRequest) (service.GenerateResponse, error) {
	if s.err != nil {
		return service.GenerateResponse{}, s.err
	}
	return s.response, nil
}

type stubPromptLoader struct {
	prompt string
	err    error
}

func (s *stubPromptLoader) Load(string, string) (string, error) {
	if s.err != nil {
		return "", s.err
	}
	return s.prompt, nil
}

func newTestHandler(provider service.Provider, prompts service.PromptLoader) http.Handler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := service.New(provider, prompts)
	handler := NewHandler(svc, logger)
	return httpserver.NewHandlerWithRoutes("llm-service", logger, nil, handler.Register)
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

func TestRankArticlesRequiresCorrelation(t *testing.T) {
	handler := newTestHandler(&stubProvider{}, &stubPromptLoader{prompt: "prompt"})
	req := httptest.NewRequest(http.MethodPost, "/v1/rank-articles", strings.NewReader(`{"articles":[{"id":"a1"}]}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if got := decodeError(t, rec.Body.Bytes()); got.Code != "missing_correlation_header" {
		t.Fatalf("error code = %q", got.Code)
	}
}

func TestRankArticlesSuccess(t *testing.T) {
	provider := &stubProvider{response: service.GenerateResponse{
		Content:  `{"rankings":[{"article_id":"a1","score":85,"reason":"Relevant","category":"engineering"}]}`,
		Provider: "openrouter",
		Model:    "test-model",
	}}
	handler := newTestHandler(provider, &stubPromptLoader{prompt: "prompt"})

	req := httptest.NewRequest(http.MethodPost, "/v1/rank-articles", strings.NewReader(`{"articles":[{"id":"a1","title":"First","content":"Text"}]}`))
	req.Header.Set(httpserver.RunIDHeader, testRunID)
	req.Header.Set(httpserver.StepIDHeader, "rank-1")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body=%s)", rec.Code, rec.Body.Bytes())
	}
	var body rankArticlesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body.Rankings) != 1 || body.Rankings[0].ArticleID != "a1" || body.Rankings[0].Category != "engineering" || body.Metadata.Provider != "openrouter" {
		t.Fatalf("unexpected response: %+v", body)
	}
	if body.Metadata.PromptVersion != "v3" {
		t.Fatalf("prompt version = %q, want v3", body.Metadata.PromptVersion)
	}
}

func TestRankArticlesMapsProviderErrors(t *testing.T) {
	provider := &stubProvider{err: service.NewError("llm_rate_limited", "rate limited", true)}
	handler := newTestHandler(provider, &stubPromptLoader{prompt: "prompt"})

	req := httptest.NewRequest(http.MethodPost, "/v1/rank-articles", strings.NewReader(`{"articles":[{"id":"a1"}]}`))
	req.Header.Set(httpserver.RunIDHeader, testRunID)
	req.Header.Set(httpserver.StepIDHeader, "rank-1")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", rec.Code)
	}
	body := decodeError(t, rec.Body.Bytes())
	if body.Code != "llm_rate_limited" || !body.Retryable {
		t.Fatalf("error = %+v", body)
	}
}

func TestRankArticlesRejectsInvalidPromptVersion(t *testing.T) {
	handler := newTestHandler(&stubProvider{}, &stubPromptLoader{prompt: "prompt"})
	req := httptest.NewRequest(http.MethodPost, "/v1/rank-articles", strings.NewReader(`{"articles":[{"id":"a1"}],"prompt_version":"bad"}`))
	req.Header.Set(httpserver.RunIDHeader, testRunID)
	req.Header.Set(httpserver.StepIDHeader, "rank-1")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if got := decodeError(t, rec.Body.Bytes()); got.Code != "invalid_request" {
		t.Fatalf("error code = %q", got.Code)
	}
}

func TestClusterStoriesSuccess(t *testing.T) {
	provider := &stubProvider{response: service.GenerateResponse{
		Content:  `{"clusters":[{"topic":"Model release","articles":[{"article_id":"a1","role":"primary"},{"article_id":"a2","role":"supporting","distinct_value":"Adds benchmark data"}]}]}`,
		Provider: "openrouter",
		Model:    "test-model",
	}}
	handler := newTestHandler(provider, &stubPromptLoader{prompt: "prompt"})

	req := httptest.NewRequest(http.MethodPost, "/v1/cluster-stories", strings.NewReader(`{"articles":[{"id":"a1","title":"Original","content":"Text","rank_score":90,"rank_category":"ai","rank_reason":"Important"},{"id":"a2","title":"Bench","content":"Text","rank_score":80,"rank_category":"ai"}]}`))
	req.Header.Set(httpserver.RunIDHeader, testRunID)
	req.Header.Set(httpserver.StepIDHeader, "cluster-1")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body=%s)", rec.Code, rec.Body.Bytes())
	}
	var body clusterStoriesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body.Clusters) != 1 || body.Clusters[0].Topic != "Model release" || len(body.Clusters[0].Articles) != 2 || body.Clusters[0].Articles[1].DistinctValue != "Adds benchmark data" {
		t.Fatalf("unexpected response: %+v", body)
	}
	if body.Metadata.PromptVersion != "v1" {
		t.Fatalf("prompt version = %q, want v1", body.Metadata.PromptVersion)
	}
}

func TestSummarizeArticlesSuccess(t *testing.T) {
	provider := &stubProvider{response: service.GenerateResponse{
		Content:  `{"editorial_intro":"A brief introduction to the week.","email_subject":"Short engineering hook","preheader":"Preview of this week's engineering stories.","summaries":[{"article_id":"a1","summary":"Short summary","category":"engineering"}]}`,
		Provider: "openrouter",
		Model:    "test-model",
	}}
	handler := newTestHandler(provider, &stubPromptLoader{prompt: "prompt"})

	req := httptest.NewRequest(http.MethodPost, "/v1/summarize-articles", strings.NewReader(`{"articles":[{"id":"a1","title":"First","content":"Text"}]}`))
	req.Header.Set(httpserver.RunIDHeader, testRunID)
	req.Header.Set(httpserver.StepIDHeader, "summarize-1")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body=%s)", rec.Code, rec.Body.Bytes())
	}
	var body summarizeArticlesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body.Summaries) != 1 || body.Summaries[0].Summary != "Short summary" || body.Summaries[0].Category != "engineering" {
		t.Fatalf("unexpected response: %+v", body)
	}
	if body.EditorialIntro != "A brief introduction to the week." || body.EmailSubject != "Short engineering hook" || body.Preheader != "Preview of this week's engineering stories." {
		t.Fatalf("unexpected response metadata: %+v", body)
	}
}

func TestRankArticlesInvalidJSON(t *testing.T) {
	handler := newTestHandler(&stubProvider{}, &stubPromptLoader{prompt: "prompt"})
	req := httptest.NewRequest(http.MethodPost, "/v1/rank-articles", strings.NewReader(`{"articles":`))
	req.Header.Set(httpserver.RunIDHeader, testRunID)
	req.Header.Set(httpserver.StepIDHeader, "rank-1")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if got := decodeError(t, rec.Body.Bytes()); got.Code != "invalid_request" {
		t.Fatalf("error code = %q", got.Code)
	}
}
