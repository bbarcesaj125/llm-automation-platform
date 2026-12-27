package adapters

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bbarcesaj125/llm-automation-platform/services/llm-service/internal/service"
)

func TestOpenRouterGenerateSuccess(t *testing.T) {
	var gotAuth string
	var gotPath string
	var gotBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"rankings\":[]}"}}]}`))
	}))
	defer server.Close()

	client := NewOpenRouter("test-key", server.URL, "test-model", time.Second)
	response, err := client.Generate(context.Background(), service.GenerateRequest{
		SystemPrompt: "system",
		UserPrompt:   "user",
	})
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	if gotAuth != "Bearer test-key" {
		t.Fatalf("Authorization = %q", gotAuth)
	}
	if gotPath != "/chat/completions" {
		t.Fatalf("path = %q, want /chat/completions", gotPath)
	}
	if gotBody["model"] != "test-model" {
		t.Fatalf("model = %v", gotBody["model"])
	}
	format, _ := gotBody["response_format"].(map[string]any)
	if format["type"] != "json_object" {
		t.Fatalf("response_format = %#v", gotBody["response_format"])
	}
	if response.Content != `{"rankings":[]}` || response.Provider != "openrouter" || response.Model != "test-model" {
		t.Fatalf("unexpected response: %+v", response)
	}
}

func TestOpenRouterStatusErrors(t *testing.T) {
	tests := []struct {
		status    int
		code      string
		retryable bool
	}{
		{http.StatusTooManyRequests, "llm_rate_limited", true},
		{http.StatusUnauthorized, "llm_auth_error", false},
		{http.StatusBadGateway, "llm_provider_unavailable", true},
		{http.StatusBadRequest, "llm_provider_error", false},
	}
	for _, test := range tests {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(test.status)
		}))
		client := NewOpenRouter("key", server.URL, "model", time.Second)
		_, err := client.Generate(context.Background(), service.GenerateRequest{})
		server.Close()

		var appErr *service.Error
		if !errors.As(err, &appErr) || appErr.Code != test.code || appErr.Retryable != test.retryable {
			t.Fatalf("status %d: error = %#v, want code=%s retryable=%v", test.status, err, test.code, test.retryable)
		}
	}
}

func TestOpenRouterInvalidResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[]}`))
	}))
	defer server.Close()
	client := NewOpenRouter("key", server.URL, "model", time.Second)
	_, err := client.Generate(context.Background(), service.GenerateRequest{})
	var appErr *service.Error
	if !errors.As(err, &appErr) || appErr.Code != "llm_invalid_response" {
		t.Fatalf("error = %#v, want llm_invalid_response", err)
	}
}

func TestOpenRouterTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(200 * time.Millisecond)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{}"}}]}`))
	}))
	defer server.Close()
	client := NewOpenRouter("key", server.URL, "model", 20*time.Millisecond)
	_, err := client.Generate(context.Background(), service.GenerateRequest{})
	var appErr *service.Error
	if !errors.As(err, &appErr) || appErr.Code != "llm_provider_timeout" || !appErr.Retryable {
		t.Fatalf("error = %#v, want retryable llm_provider_timeout", err)
	}
}

func TestFilePromptLoader(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "rank_articles"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rank_articles", "v1.md"), []byte("rank prompt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	loader := NewFilePromptLoader(dir)

	prompt, err := loader.Load("rank_articles", "v1")
	if err != nil || prompt != "rank prompt" {
		t.Fatalf("Load = %q, %v", prompt, err)
	}
	if _, err := loader.Load("rank_articles", "v2"); !hasServiceCode(err, "prompt_not_found") {
		t.Fatalf("missing prompt error = %#v", err)
	}
	if _, err := loader.Load("../rank_articles", "v1"); !hasServiceCode(err, "invalid_request") {
		t.Fatalf("traversal error = %#v", err)
	}
	if _, err := loader.Load("rank_articles", "latest"); !hasServiceCode(err, "invalid_request") {
		t.Fatalf("invalid version error = %#v", err)
	}
}

func hasServiceCode(err error, code string) bool {
	var appErr *service.Error
	return errors.As(err, &appErr) && appErr.Code == code
}
