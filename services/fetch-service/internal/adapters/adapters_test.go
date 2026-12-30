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
	fetcher := NewFetcher(time.Second, 1024)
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

	fetcher := NewFetcher(time.Second, 0)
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

	fetcher := NewFetcher(time.Second, 1024)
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

func TestFetchHN(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("tags") != "story" {
			t.Errorf("tags = %q", r.URL.Query().Get("tags"))
		}
		if !strings.Contains(r.URL.Query().Get("numericFilters"), "points>=100") {
			t.Errorf("numericFilters = %q", r.URL.Query().Get("numericFilters"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"hits":[
			{"objectID":"111","title":"HN Link Story","url":"https://example.com/story?utm_source=hn","points":250,"num_comments":80,"created_at":"2026-12-27T10:00:00Z"},
			{"objectID":"222","title":"Ask HN: Something","url":"","points":120,"num_comments":40,"created_at":"2026-12-27T11:00:00Z"}
		]}`))
	}))
	defer server.Close()

	fetcher := NewFetcher(time.Second, 0)
	fetcher.allowPrivate = true
	fetcher.hnSearchURL = server.URL + "/search"
	articles, err := fetcher.FetchHN(context.Background(), 7, 100, 10)
	if err != nil {
		t.Fatalf("FetchHN returned error: %v", err)
	}
	if len(articles) != 2 {
		t.Fatalf("articles = %d, want 2", len(articles))
	}
	first := articles[0]
	if first.Title != "HN Link Story" || first.URL != "https://example.com/story" || first.Source != "Hacker News" {
		t.Fatalf("unexpected first article: %+v", first)
	}
	if first.Points != 250 || first.Comments != 80 || first.DiscussionURL != "https://news.ycombinator.com/item?id=111" {
		t.Fatalf("unexpected HN metadata: %+v", first)
	}
	if articles[1].URL != "https://news.ycombinator.com/item?id=222" {
		t.Fatalf("Ask HN URL = %q", articles[1].URL)
	}
}

func TestFetchLobsters(t *testing.T) {
	now := time.Now().UTC()
	fresh := now.Add(-24 * time.Hour).Format(time.RFC3339)
	old := now.Add(-10 * 24 * time.Hour).Format(time.RFC3339)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/hottest.json":
			_, _ = w.Write([]byte(`[
				{"short_id":"abc","created_at":"` + fresh + `","title":"Lobsters Hot","url":"https://example.com/hot","score":80,"comment_count":20,"description_plain":"Hot description","tags":["go","systems"],"comments_url":"https://lobste.rs/s/abc"},
				{"short_id":"old","created_at":"` + old + `","title":"Old Story","url":"https://example.com/old","score":500,"comment_count":100,"tags":[]}
			]`))
		case "/newest.json":
			_, _ = w.Write([]byte(`[
				{"short_id":"def","created_at":"` + fresh + `","title":"Lobsters New","url":"https://example.com/new","score":30,"comment_count":5,"description":"<p>New description</p>","tags":["rust"],"comments_url":"https://lobste.rs/s/def"}
			]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	fetcher := NewFetcher(time.Second, 0)
	fetcher.allowPrivate = true
	fetcher.lobstersHottest = server.URL + "/hottest.json"
	fetcher.lobstersNewest = server.URL + "/newest.json"
	articles, err := fetcher.FetchLobsters(context.Background(), 7, 10)
	if err != nil {
		t.Fatalf("FetchLobsters returned error: %v", err)
	}
	if len(articles) != 2 {
		t.Fatalf("articles = %d, want 2", len(articles))
	}
	if articles[0].Title != "Lobsters Hot" || articles[0].Points != 80 || articles[0].Comments != 20 || articles[0].Content != "Hot description" {
		t.Fatalf("unexpected first article: %+v", articles[0])
	}
	if len(articles[0].Tags) != 2 || articles[1].Content != "New description" {
		t.Fatalf("unexpected metadata: %+v", articles)
	}
}

func TestArticleIDNormalizesSchemeAndTracking(t *testing.T) {
	a, err := canonicalizeURL("http://www.Example.com/post/?utm_source=hn&x=1#frag", nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := canonicalizeURL("https://example.com/post?x=1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if articleID(a) != articleID(b) {
		t.Fatalf("IDs differ for equivalent URLs: %s vs %s", articleID(a), articleID(b))
	}
}

func TestExtractArticleText(t *testing.T) {
	page := `<html><body><nav>Navigation</nav><article><h1>Title</h1><p>First paragraph of the article.</p><script>bad()</script><p>Second paragraph with more detail.</p></article><footer>Footer</footer></body></html>`
	text, err := ExtractArticleText([]byte(page))
	if err != nil {
		t.Fatalf("ExtractArticleText returned error: %v", err)
	}
	if !strings.Contains(text, "First paragraph of the article.") || !strings.Contains(text, "Second paragraph with more detail.") {
		t.Fatalf("text = %q", text)
	}
	if strings.Contains(text, "Navigation") || strings.Contains(text, "Footer") || strings.Contains(text, "bad()") {
		t.Fatalf("noisy content leaked: %q", text)
	}
}

func TestExtractReadableText(t *testing.T) {
	paragraph := strings.Repeat("Readable article content explains a substantial technical topic clearly. ", 6)
	page := `<html><head><title>Readable Title</title></head><body><nav>Home Subscribe</nav><article><h1>Readable Title</h1><p>` + paragraph + `</p><p>Second paragraph adds more detail.</p></article><footer>Copyright footer</footer></body></html>`
	pageURL, _ := url.Parse("https://example.com/article")
	text, ok := ExtractReadableText([]byte(page), pageURL)
	if !ok {
		t.Fatal("ExtractReadableText returned no content")
	}
	if !strings.Contains(text, "Readable article content") || !strings.Contains(text, "Second paragraph") {
		t.Fatalf("unexpected readable text: %q", text)
	}
	if strings.Contains(text, "Home Subscribe") || strings.Contains(text, "Copyright footer") {
		t.Fatalf("boilerplate leaked: %q", text)
	}
}

func TestFetchPageTextUsesReadableExtraction(t *testing.T) {
	paragraph := strings.Repeat("Readable article content explains a substantial technical topic clearly. ", 6)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><body><nav>Navigation</nav><main><article><h1>Title</h1><p>` + paragraph + `</p></article></main><footer>Footer</footer></body></html>`))
	}))
	defer server.Close()

	fetcher := NewFetcher(time.Second, 0)
	fetcher.allowPrivate = true
	text, err := fetcher.FetchPageText(context.Background(), server.URL+"/article")
	if err != nil {
		t.Fatalf("FetchPageText returned error: %v", err)
	}
	if !strings.Contains(text, "Readable article content") || strings.Contains(text, "Navigation") {
		t.Fatalf("unexpected page text: %q", text)
	}
}

func TestFetchHNDiscussion(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":123,"children":[
			{"id":1,"text":"<p>First top comment</p>","children":[{"id":2,"text":"A reply comment","children":[]}]},
			{"id":3,"text":"Second top comment","children":[]}
		]}`))
	}))
	defer server.Close()

	fetcher := NewFetcher(time.Second, 0)
	fetcher.allowPrivate = true
	fetcher.hnItemURLPrefix = server.URL + "/items/"
	excerpt, err := fetcher.FetchHNDiscussion(context.Background(), "123")
	if err != nil {
		t.Fatalf("FetchHNDiscussion returned error: %v", err)
	}
	if !strings.Contains(excerpt, "First top comment") || !strings.Contains(excerpt, "A reply comment") || !strings.Contains(excerpt, "Second top comment") {
		t.Fatalf("excerpt = %q", excerpt)
	}
	if strings.Index(excerpt, "Second top comment") > strings.Index(excerpt, "A reply comment") {
		t.Fatalf("top-level comments should be collected breadth-first: %q", excerpt)
	}
}

func TestFetchLobstersDiscussion(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/s/abc.json" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"comments":[
			{"comment_plain":"Substantive argument","comment":"<p>Substantive argument</p>","score":10},
			{"comment_plain":"Deleted comment","is_deleted":true},
			{"comment_plain":"Second view","comment":"<p>Second view</p>","score":4}
		]}`))
	}))
	defer server.Close()

	fetcher := NewFetcher(time.Second, 0)
	fetcher.allowPrivate = true
	fetcher.lobstersStoryURL = server.URL + "/s/"
	excerpt, err := fetcher.FetchLobstersDiscussion(context.Background(), "abc")
	if err != nil {
		t.Fatalf("FetchLobstersDiscussion returned error: %v", err)
	}
	if !strings.Contains(excerpt, "Substantive argument") || !strings.Contains(excerpt, "Second view") {
		t.Fatalf("excerpt = %q", excerpt)
	}
	if strings.Contains(excerpt, "Deleted comment") {
		t.Fatalf("deleted comment leaked: %q", excerpt)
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
