package service

import (
	"context"
	"errors"
	"testing"

	"github.com/bbarcesaj125/llm-automation-platform/services/fetch-service/internal/domain"
)

type fakeFetcher struct {
	articlesByURL map[string][]domain.Article
	err           error
	calls         []string
}

func (f *fakeFetcher) FetchRSS(_ context.Context, feedURL string) ([]domain.Article, error) {
	f.calls = append(f.calls, feedURL)
	if f.err != nil {
		return nil, f.err
	}
	return f.articlesByURL[feedURL], nil
}

func TestFetchValidatesSourcesAndDeduplicates(t *testing.T) {
	article := domain.Article{ID: "a1", Title: "First", URL: "https://example.com/a1"}
	fetcher := &fakeFetcher{articlesByURL: map[string][]domain.Article{
		"https://example.com/feed1": {article},
		"https://example.com/feed2": {article, {ID: "a2", Title: "Second", URL: "https://example.com/a2"}},
	}}
	svc := New(fetcher)

	articles, err := svc.Fetch(context.Background(), []domain.Source{
		{Type: "rss", URL: "https://example.com/feed1"},
		{Type: "rss", URL: "https://example.com/feed2"},
	})
	if err != nil {
		t.Fatalf("Fetch returned error: %v", err)
	}
	if len(articles) != 2 || articles[0].ID != "a1" || articles[1].ID != "a2" {
		t.Fatalf("articles = %+v", articles)
	}
}

func TestFetchValidationErrors(t *testing.T) {
	svc := New(&fakeFetcher{})
	if _, err := svc.Fetch(context.Background(), nil); !hasServiceCode(err, "invalid_request") {
		t.Fatalf("empty sources error = %v", err)
	}
	if _, err := svc.Fetch(context.Background(), []domain.Source{{Type: "http", URL: "https://example.com"}}); !hasServiceCode(err, "invalid_request") {
		t.Fatalf("type error = %v", err)
	}
	if _, err := svc.Fetch(context.Background(), []domain.Source{{Type: "rss", URL: " "}}); !hasServiceCode(err, "invalid_request") {
		t.Fatalf("url error = %v", err)
	}
}

func TestFetchPropagatesFetcherError(t *testing.T) {
	fetcherErr := NewError("fetch_timeout", "timed out", true)
	svc := New(&fakeFetcher{err: fetcherErr})
	_, err := svc.Fetch(context.Background(), []domain.Source{{Type: "rss", URL: "https://example.com/feed"}})
	if !hasServiceCode(err, "fetch_timeout") {
		t.Fatalf("error = %v, want fetch_timeout", err)
	}
}

func hasServiceCode(err error, code string) bool {
	var appErr *Error
	return errors.As(err, &appErr) && appErr.Code == code
}
