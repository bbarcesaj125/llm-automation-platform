package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/bbarcesaj125/llm-automation-platform/services/fetch-service/internal/domain"
)

type fakeFetcher struct {
	articlesByURL        map[string][]domain.Article
	hnArticles           []domain.Article
	lobsters             []domain.Article
	pageTextByURL        map[string]string
	hnDiscussionByID     map[string]string
	lobstersDiscussionBy map[string]string
	err                  error
	calls                []string
	pageCalls            []string
	discussionCalls      []string
	lobstersCalls        []string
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

func (f *fakeFetcher) FetchPageText(_ context.Context, pageURL string) (string, error) {
	f.pageCalls = append(f.pageCalls, pageURL)
	if f.err != nil {
		return "", f.err
	}
	text, ok := f.pageTextByURL[pageURL]
	if !ok {
		return "", NewError("fetch_failed", "page fetch failed", true)
	}
	return text, nil
}

func (f *fakeFetcher) FetchHNDiscussion(_ context.Context, itemID string) (string, error) {
	f.discussionCalls = append(f.discussionCalls, itemID)
	if f.err != nil {
		return "", f.err
	}
	return f.hnDiscussionByID[itemID], nil
}

func (f *fakeFetcher) FetchLobstersDiscussion(_ context.Context, storyID string) (string, error) {
	f.lobstersCalls = append(f.lobstersCalls, storyID)
	if f.err != nil {
		return "", f.err
	}
	return f.lobstersDiscussionBy[storyID], nil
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

func TestFetchRSSFiltersByPublicationWindow(t *testing.T) {
	fresh := time.Now().UTC().Add(-24 * time.Hour)
	stale := time.Now().UTC().Add(-10 * 24 * time.Hour)
	fetcher := &fakeFetcher{
		articlesByURL: map[string][]domain.Article{
			"https://example.com/feed": {
				{ID: "old", Title: "Old", URL: "https://example.com/old", PublishedAt: &stale},
				{ID: "undated", Title: "Undated", URL: "https://example.com/undated"},
				{ID: "new", Title: "New", URL: "https://example.com/new", PublishedAt: &fresh},
			},
		},
	}
	svc := New(fetcher)

	articles, err := svc.Fetch(context.Background(), []domain.Source{{Type: "rss", URL: "https://example.com/feed", Days: 7}})
	if err != nil {
		t.Fatalf("Fetch returned error: %v", err)
	}
	if len(articles) != 2 || articles[0].ID != "undated" || articles[1].ID != "new" {
		t.Fatalf("articles = %+v", articles)
	}
	limited, err := svc.Fetch(context.Background(), []domain.Source{{Type: "rss", URL: "https://example.com/feed", Days: 7, Limit: 1}})
	if err != nil {
		t.Fatalf("Fetch returned error: %v", err)
	}
	if len(limited) != 1 || limited[0].ID != "undated" {
		t.Fatalf("limited articles = %+v", limited)
	}
}

func TestFetchPropagatesAndMergesSourcePriority(t *testing.T) {
	fetcher := &fakeFetcher{
		articlesByURL: map[string][]domain.Article{
			"https://example.com/secondary": {{ID: "a1", Title: "Secondary", URL: "https://example.com/a1"}},
			"https://example.com/primary":   {{ID: "a1", Title: "Primary", URL: "https://example.com/a1"}},
		},
	}
	svc := New(fetcher)

	articles, err := svc.Fetch(context.Background(), []domain.Source{
		{Type: "rss", URL: "https://example.com/secondary", Priority: 2},
		{Type: "rss", URL: "https://example.com/primary", Priority: 3},
	})
	if err != nil {
		t.Fatalf("Fetch returned error: %v", err)
	}
	if len(articles) != 1 || articles[0].SourcePriority != 3 {
		t.Fatalf("articles = %+v", articles)
	}
}

func TestEnrichArticlesBestEffort(t *testing.T) {
	pageText := "A detailed extracted article body. " + strings.Repeat("content ", 40)
	fetcher := &fakeFetcher{
		pageTextByURL: map[string]string{
			"https://example.com/sparse": pageText,
		},
		hnDiscussionByID: map[string]string{
			"123": "Comment one\n\nComment two",
		},
		lobstersDiscussionBy: map[string]string{
			"abc": "Lobsters argument one\n\nLobsters counterpoint",
		},
	}
	svc := New(fetcher)
	articles := []domain.Article{
		{ID: "a1", URL: "https://example.com/sparse", Content: "Comments"},
		{ID: "a2", URL: "https://example.com/rich", Content: strings.Repeat("rich content ", 60)},
		{ID: "a3", URL: "https://example.com/hn", DiscussionURL: "https://news.ycombinator.com/item?id=123", Comments: 25, Content: strings.Repeat("rich content ", 60)},
		{ID: "a4", URL: "https://example.com/low", DiscussionURL: "https://news.ycombinator.com/item?id=456", Comments: 2, Content: strings.Repeat("rich content ", 60)},
		{ID: "a5", URL: "https://example.com/lob", DiscussionURL: "https://lobste.rs/s/abc/story_title", Comments: 20, Content: strings.Repeat("rich content ", 60)},
		{ID: "a6", URL: "https://example.com/lob-low", DiscussionURL: "https://lobste.rs/s/def/story_title", Comments: 2, Content: strings.Repeat("rich content ", 60)},
	}
	enriched, err := svc.Enrich(context.Background(), articles)
	if err != nil {
		t.Fatalf("Enrich returned error: %v", err)
	}
	if !strings.Contains(enriched[0].Content, "detailed extracted article body") {
		t.Fatalf("sparse content not enriched: %q", enriched[0].Content)
	}
	if len(fetcher.pageCalls) != 1 || fetcher.pageCalls[0] != "https://example.com/sparse" {
		t.Fatalf("page calls = %v", fetcher.pageCalls)
	}
	if enriched[2].DiscussionExcerpt != "Comment one\n\nComment two" {
		t.Fatalf("discussion excerpt = %q", enriched[2].DiscussionExcerpt)
	}
	if enriched[3].DiscussionExcerpt != "" {
		t.Fatalf("low-comment discussion should be skipped: %q", enriched[3].DiscussionExcerpt)
	}
	if len(fetcher.discussionCalls) != 1 || fetcher.discussionCalls[0] != "123" {
		t.Fatalf("discussion calls = %v", fetcher.discussionCalls)
	}
	if enriched[4].DiscussionExcerpt != "Lobsters argument one\n\nLobsters counterpoint" {
		t.Fatalf("lobsters discussion excerpt = %q", enriched[4].DiscussionExcerpt)
	}
	if enriched[5].DiscussionExcerpt != "" {
		t.Fatalf("low-comment lobsters discussion should be skipped: %q", enriched[5].DiscussionExcerpt)
	}
	if len(fetcher.lobstersCalls) != 1 || fetcher.lobstersCalls[0] != "abc" {
		t.Fatalf("lobsters calls = %v", fetcher.lobstersCalls)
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
	if _, err := svc.Fetch(context.Background(), []domain.Source{{Type: "hn", Priority: 6}}); !hasServiceCode(err, "invalid_request") {
		t.Fatalf("priority error = %v", err)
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
