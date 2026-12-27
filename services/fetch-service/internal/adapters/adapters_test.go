package adapters

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/bbarcesaj125/llm-automation-platform/services/fetch-service/internal/service"
)

const sampleRSS = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0">
  <channel>
    <title>Example Feed</title>
    <item>
      <title>First &amp; Best</title>
      <link>https://example.com/a?x=1#frag</link>
      <pubDate>Sun, 27 Dec 2026 10:00:00 GMT</pubDate>
      <description>&lt;p&gt;Hello &lt;b&gt;world&lt;/b&gt;&lt;/p&gt;</description>
    </item>
    <item>
      <title>Duplicate</title>
      <link>https://example.com/a?x=1</link>
      <description>duplicate</description>
    </item>
    <item>
      <title>Second</title>
      <link>/relative</link>
      <description>Second body</description>
    </item>
  </channel>
</rss>`

func TestParseFeedRSS(t *testing.T) {
	feedURL, _ := url.Parse("https://example.com/feed.xml")
	articles, err := ParseFeed([]byte(sampleRSS), feedURL)
	if err != nil {
		t.Fatalf("ParseFeed returned error: %v", err)
	}
	if len(articles) != 2 {
		t.Fatalf("articles = %d, want 2", len(articles))
	}
	first := articles[0]
	if first.Title != "First & Best" || first.Source != "Example Feed" || first.Content != "Hello world" {
		t.Fatalf("unexpected first article: %+v", first)
	}
	if first.URL != "https://example.com/a?x=1" {
		t.Fatalf("canonical url = %q", first.URL)
	}
	if len(first.ID) != 64 {
		t.Fatalf("id = %q, want sha256 hex", first.ID)
	}
	if first.PublishedAt == nil || first.PublishedAt.Format(time.RFC3339) != "2026-12-27T10:00:00Z" {
		t.Fatalf("published_at = %v", first.PublishedAt)
	}
	if articles[1].URL != "https://example.com/relative" {
		t.Fatalf("relative url = %q", articles[1].URL)
	}
}

const sampleAtom = `<?xml version="1.0" encoding="utf-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <title>Atom Feed</title>
  <entry>
    <title>Atom Entry</title>
    <link rel="alternate" href="https://example.org/post"/>
    <published>2026-12-27T11:00:00Z</published>
    <summary>Atom summary</summary>
  </entry>
</feed>`

func TestParseFeedAtom(t *testing.T) {
	feedURL, _ := url.Parse("https://example.org/atom.xml")
	articles, err := ParseFeed([]byte(sampleAtom), feedURL)
	if err != nil {
		t.Fatalf("ParseFeed returned error: %v", err)
	}
	if len(articles) != 1 {
		t.Fatalf("articles = %d, want 1", len(articles))
	}
	if articles[0].Title != "Atom Entry" || articles[0].URL != "https://example.org/post" || articles[0].Source != "Atom Feed" {
		t.Fatalf("unexpected article: %+v", articles[0])
	}
}

func TestParseFeedInvalid(t *testing.T) {
	feedURL, _ := url.Parse("https://example.com/feed.xml")
	if _, err := ParseFeed([]byte("<html></html>"), feedURL); !hasCode(err, "fetch_invalid_feed") {
		t.Fatalf("error = %v, want fetch_invalid_feed", err)
	}
	if _, err := ParseFeed([]byte("not xml"), feedURL); !hasCode(err, "fetch_invalid_feed") {
		t.Fatalf("error = %v, want fetch_invalid_feed", err)
	}
}

func TestFetchRSSBlockedURLs(t *testing.T) {
	fetcher := NewRSSFetcher(time.Second, 1024)
	blocked := []string{
		"file:///etc/passwd",
		"http://localhost:8080/feed",
		"http://127.0.0.1/feed",
		"http://10.0.0.1/feed",
		"http://169.254.169.254/latest/meta-data",
		"http://[::1]/feed",
		"http://user:pass@example.com/feed",
	}
	for _, raw := range blocked {
		if _, err := fetcher.FetchRSS(context.Background(), raw); !hasCode(err, "invalid_feed_url") {
			t.Errorf("%s: error = %v, want invalid_feed_url", raw, err)
		}
	}
}

func TestFetchRSSSuccess(t *testing.T) {
	var gotUserAgent string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUserAgent = r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(sampleRSS))
	}))
	defer server.Close()

	fetcher := NewRSSFetcher(time.Second, 0)
	fetcher.allowPrivate = true
	articles, err := fetcher.FetchRSS(context.Background(), server.URL+"/feed.xml")
	if err != nil {
		t.Fatalf("FetchRSS returned error: %v", err)
	}
	if len(articles) != 2 {
		t.Fatalf("articles = %d, want 2", len(articles))
	}
	if gotUserAgent != userAgent {
		t.Fatalf("User-Agent = %q", gotUserAgent)
	}
}

func TestFetchRSSStatusAndSizeErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/not-found":
			w.WriteHeader(http.StatusNotFound)
		case "/unavailable":
			w.WriteHeader(http.StatusServiceUnavailable)
		case "/large":
			_, _ = w.Write([]byte(strings.Repeat("a", 2048)))
		}
	}))
	defer server.Close()

	fetcher := NewRSSFetcher(time.Second, 1024)
	fetcher.allowPrivate = true

	_, err := fetcher.FetchRSS(context.Background(), server.URL+"/not-found")
	if appErr := asError(err); appErr == nil || appErr.Code != "fetch_upstream_error" || appErr.Retryable {
		t.Fatalf("404 error = %#v", err)
	}
	_, err = fetcher.FetchRSS(context.Background(), server.URL+"/unavailable")
	if appErr := asError(err); appErr == nil || appErr.Code != "fetch_upstream_error" || !appErr.Retryable {
		t.Fatalf("503 error = %#v", err)
	}
	_, err = fetcher.FetchRSS(context.Background(), server.URL+"/large")
	if !hasCode(err, "fetch_response_too_large") {
		t.Fatalf("large error = %#v", err)
	}
}

func hasCode(err error, code string) bool {
	appErr := asError(err)
	return appErr != nil && appErr.Code == code
}

func asError(err error) *service.Error {
	var appErr *service.Error
	if errors.As(err, &appErr) {
		return appErr
	}
	return nil
}
