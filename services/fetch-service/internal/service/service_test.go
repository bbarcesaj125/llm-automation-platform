package service

import (
	"context"
	"errors"
	"testing"

	"github.com/bbarcesaj125/llm-automation-platform/services/fetch-service/internal/domain"
)

type fakeFetcher struct {
	articlesByURL map[string][]domain.Article
	hnArticles    []domain.Article
	lobsters      []domain.Article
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

func (f *fakeFetcher) FetchHN(_ context.Context, days, minPoints, limit int) ([]domain.Article, error) {
	f.calls = append(f.calls, "hn")
	if f.err != nil {
		return nil, f.err
	}
	return f.hnArticles, nil
}

func (f *fakeFetcher) FetchLobsters(_ context.Context, days, limit int) ([]domain.Article, error) {
	f.calls = append(f.calls, "lobsters")
	if f.err != nil {
		return nil, f.err
	}
	return f.lobsters, nil
}

func TestFetchValidatesSourcesAndDeduplicates(t *testing.T) {
	article := domain.Article{ID: "a1", Title: "First", URL: "https://example.com/a1", Points: 10}
	duplicate := domain.Article{ID: "a1", Title: "First duplicate", URL: "https://example.com/a1", Points: 200, Comments: 40, Tags: []string{"go"}}
	fetcher := &fakeFetcher{
		articlesByURL: map[string][]domain.Article{
			"https://example.com/feed1": {article},
			"https://example.com/feed2": {duplicate, {ID: "a2", Title: "Second", URL: "https://example.com/a2"}},
		},
		hnArticles: []domain.Article{{ID: "h1", Title: "HN Story", URL: "https://example.com/h1", Points: 300, Comments: 50}},
		lobsters:   []domain.Article{{ID: "l1", Title: "Lobsters Story", URL: "https://example.com/l1", Points: 30, Tags: []string{"rust"}}},
	}
	svc := New(fetcher)

	articles, err := svc.Fetch(context.Background(), []domain.Source{
		{Type: "rss", URL: "https://example.com/feed1"},
		{Type: "hn", Days: 7, MinPoints: 100, Limit: 10},
		{Type: "lobsters", Days: 7, Limit: 10},
		{Type: "rss", URL: "https://example.com/feed2"},
	})
	if err != nil {
		t.Fatalf("Fetch returned error: %v", err)
	}
	if len(articles) != 4 || articles[0].ID != "a1" || articles[1].ID != "h1" || articles[2].ID != "l1" || articles[3].ID != "a2" {
		t.Fatalf("articles = %+v", articles)
	}
	if articles[0].Points != 200 || articles[0].Comments != 40 || len(articles[0].Tags) != 1 {
		t.Fatalf("duplicate article metadata was not merged: %+v", articles[0])
	}
}

func TestSourceLimitValidation(t *testing.T) {
	svc := New(&fakeFetcher{})
	if _, err := svc.Fetch(context.Background(), []domain.Source{{Type: "hn", Limit: 101}}); !hasServiceCode(err, "invalid_request") {
		t.Fatalf("limit error = %v", err)
	}
	if _, err := svc.Fetch(context.Background(), []domain.Source{{Type: "hn", Days: 31}}); !hasServiceCode(err, "invalid_request") {
		t.Fatalf("days error = %v", err)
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
