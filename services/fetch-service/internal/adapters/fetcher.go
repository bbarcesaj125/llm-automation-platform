package adapters

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/bbarcesaj125/llm-automation-platform/services/fetch-service/internal/domain"
	"github.com/bbarcesaj125/llm-automation-platform/services/fetch-service/internal/service"
)

const (
	defaultMaxResponseBytes = 5 << 20
	maxRedirects            = 3
	userAgent               = "llm-automation-platform/fetch-service"
	hnDiscussionURL         = "https://news.ycombinator.com/item?id="
)

// Fetcher fetches RSS/Atom, Hacker News Algolia results, and Lobsters JSON
// with shared network limits and SSRF protections.
type Fetcher struct {
	client           *http.Client
	maxResponseBytes int64
	allowPrivate     bool // test-only override
	hnSearchURL      string
	hnItemURLPrefix  string
	lobstersHottest  string
	lobstersNewest   string
	lobstersStoryURL string
}

func NewFetcher(timeout time.Duration, maxResponseBytes int64) *Fetcher {
	if maxResponseBytes <= 0 {
		maxResponseBytes = defaultMaxResponseBytes
	}
	fetcher := &Fetcher{
		maxResponseBytes: maxResponseBytes,
		hnSearchURL:      "https://hn.algolia.com/api/v1/search",
		hnItemURLPrefix:  "https://hn.algolia.com/api/v1/items/",
		lobstersHottest:  "https://lobste.rs/hottest.json",
		lobstersNewest:   "https://lobste.rs/newest.json",
		lobstersStoryURL: "https://lobste.rs/s/",
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, fmt.Errorf("split address: %w", err)
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, fmt.Errorf("resolve host: %w", err)
			}
			var lastErr error
			for _, resolved := range ips {
				if !fetcher.allowPrivate && blockedIP(resolved.IP) {
					return nil, fmt.Errorf("address %s is not allowed", resolved.IP)
				}
				conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(resolved.IP.String(), port))
				if err == nil {
					return conn, nil
				}
				lastErr = err
			}
			if lastErr != nil {
				return nil, lastErr
			}
			return nil, fmt.Errorf("host %s resolved to no addresses", host)
		},
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
		IdleConnTimeout:       30 * time.Second,
	}
	fetcher.client = &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > maxRedirects {
				return fmt.Errorf("too many redirects")
			}
			return fetcher.validateURL(req.URL)
		},
	}
	return fetcher
}

func (f *Fetcher) FetchRSS(ctx context.Context, feedURL string) ([]domain.Article, error) {
	parsedURL, err := url.Parse(strings.TrimSpace(feedURL))
	if err != nil {
		return nil, service.NewError("invalid_request", "invalid feed url", false)
	}
	if err := f.validateURL(parsedURL); err != nil {
		return nil, service.NewError("invalid_feed_url", "feed url is not allowed", false)
	}

	payload, err := f.get(ctx, parsedURL.String(), "application/rss+xml, application/atom+xml, application/xml, text/xml;q=0.9, */*;q=0.1")
	if err != nil {
		return nil, err
	}
	articles, err := ParseFeed(payload, parsedURL)
	if err != nil {
		var appErr *service.Error
		if errors.As(err, &appErr) {
			return nil, appErr
		}
		return nil, service.NewError("fetch_invalid_feed", "feed could not be parsed", false)
	}
	return articles, nil
}

type hnHit struct {
	ObjectID    string `json:"objectID"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	Points      int    `json:"points"`
	NumComments int    `json:"num_comments"`
	CreatedAt   string `json:"created_at"`
}

func (f *Fetcher) FetchHN(ctx context.Context, days, minPoints, limit int) ([]domain.Article, error) {
	endpoint, err := url.Parse(f.hnSearchURL)
	if err != nil {
		return nil, service.NewError("fetch_invalid_response", "invalid Hacker News API URL", false)
	}
	query := endpoint.Query()
	query.Set("tags", "story")
	query.Set("numericFilters", fmt.Sprintf("created_at_i>%d,points>=%d", time.Now().AddDate(0, 0, -days).Unix(), minPoints))
	query.Set("hitsPerPage", strconv.Itoa(limit))
	endpoint.RawQuery = query.Encode()

	payload, err := f.get(ctx, endpoint.String(), "application/json")
	if err != nil {
		return nil, err
	}
	var response struct {
		Hits []hnHit `json:"hits"`
	}
	if err := json.Unmarshal(payload, &response); err != nil {
		return nil, service.NewError("fetch_invalid_response", "Hacker News response could not be parsed", false)
	}

	articles := make([]domain.Article, 0, len(response.Hits))
	for _, hit := range response.Hits {
		if strings.TrimSpace(hit.Title) == "" {
			continue
		}
		link := strings.TrimSpace(hit.URL)
		if link == "" {
			link = hnDiscussionURL + hit.ObjectID
		}
		canonicalURL, err := canonicalizeURL(link, nil)
		if err != nil {
			continue
		}
		article := domain.Article{
			ID:            articleID(canonicalURL),
			Title:         cleanText(hit.Title),
			URL:           canonicalURL,
			Source:        "Hacker News",
			DiscussionURL: hnDiscussionURL + hit.ObjectID,
			Points:        hit.Points,
			Comments:      hit.NumComments,
		}
		if published := parseFeedTime(hit.CreatedAt); published != nil {
			article.PublishedAt = published
		}
		articles = append(articles, article)
		if len(articles) >= limit {
			break
		}
	}
	return articles, nil
}

type lobstersStory struct {
	ShortID          string   `json:"short_id"`
	CreatedAt        string   `json:"created_at"`
	Title            string   `json:"title"`
	URL              string   `json:"url"`
	Score            int      `json:"score"`
	CommentCount     int      `json:"comment_count"`
	Description      string   `json:"description"`
	DescriptionPlain string   `json:"description_plain"`
	Tags             []string `json:"tags"`
	ShortIDURL       string   `json:"short_id_url"`
	CommentsURL      string   `json:"comments_url"`
}

func (f *Fetcher) FetchLobsters(ctx context.Context, days, limit int) ([]domain.Article, error) {
	stories := make(map[string]lobstersStory)
	for _, endpoint := range []string{f.lobstersHottest, f.lobstersNewest} {
		payload, err := f.get(ctx, endpoint, "application/json")
		if err != nil {
			return nil, err
		}
		var page []lobstersStory
		if err := json.Unmarshal(payload, &page); err != nil {
			return nil, service.NewError("fetch_invalid_response", "Lobsters response could not be parsed", false)
		}
		for _, story := range page {
			if story.ShortID != "" {
				stories[story.ShortID] = story
			}
		}
	}

	cutoff := time.Now().AddDate(0, 0, -days)
	ordered := make([]lobstersStory, 0, len(stories))
	for _, story := range stories {
		published := parseFeedTime(story.CreatedAt)
		if published != nil && published.Before(cutoff) {
			continue
		}
		ordered = append(ordered, story)
	}
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].Score != ordered[j].Score {
			return ordered[i].Score > ordered[j].Score
		}
		if ordered[i].CommentCount != ordered[j].CommentCount {
			return ordered[i].CommentCount > ordered[j].CommentCount
		}
		return ordered[i].CreatedAt > ordered[j].CreatedAt
	})

	articles := make([]domain.Article, 0, len(ordered))
	for _, story := range ordered {
		if len(articles) >= limit {
			break
		}
		if strings.TrimSpace(story.Title) == "" {
			continue
		}
		link := strings.TrimSpace(story.URL)
		if link == "" {
			link = strings.TrimSpace(story.ShortIDURL)
		}
		if link != "" && strings.HasPrefix(link, "/") {
			link = "https://lobste.rs" + link
		}
		canonicalURL, err := canonicalizeURL(link, nil)
		if err != nil {
			continue
		}
		content := story.DescriptionPlain
		if strings.TrimSpace(content) == "" {
			content = story.Description
		}
		article := domain.Article{
			ID:            articleID(canonicalURL),
			Title:         cleanText(story.Title),
			URL:           canonicalURL,
			Source:        "Lobsters",
			DiscussionURL: story.CommentsURL,
			Content:       truncateRunes(cleanText(content), maxArticleContentRunes),
			Points:        story.Score,
			Comments:      story.CommentCount,
			Tags:          append([]string(nil), story.Tags...),
		}
		if published := parseFeedTime(story.CreatedAt); published != nil {
			article.PublishedAt = published
		}
		articles = append(articles, article)
	}
	return articles, nil
}

func (f *Fetcher) get(ctx context.Context, rawURL, accept string) ([]byte, error) {
	parsedURL, err := url.Parse(rawURL)
	if err != nil {
		return nil, service.NewError("invalid_feed_url", "invalid request URL", false)
	}
	if err := f.validateURL(parsedURL); err != nil {
		return nil, service.NewError("invalid_feed_url", "request URL is not allowed", false)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, parsedURL.String(), nil)
	if err != nil {
		return nil, service.NewError("invalid_feed_url", "failed to build request", false)
	}
	request.Header.Set("User-Agent", userAgent)
	request.Header.Set("Accept", accept)

	response, err := f.client.Do(request)
	if err != nil {
		return nil, classifyFetchError(ctx, err)
	}
	defer response.Body.Close()

	payload, err := io.ReadAll(io.LimitReader(response.Body, f.maxResponseBytes+1))
	if err != nil {
		return nil, service.NewError("fetch_failed", "failed to read response", true)
	}
	if int64(len(payload)) > f.maxResponseBytes {
		return nil, service.NewError("fetch_response_too_large", "response is too large", false)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		retryable := response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= http.StatusInternalServerError
		return nil, service.NewError("fetch_upstream_error", fmt.Sprintf("upstream returned status %d", response.StatusCode), retryable)
	}
	return payload, nil
}

func (f *Fetcher) validateURL(parsed *url.URL) error {
	if parsed == nil || parsed.Host == "" {
		return fmt.Errorf("missing host")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("unsupported scheme")
	}
	if parsed.User != nil {
		return fmt.Errorf("userinfo is not allowed")
	}
	host := parsed.Hostname()
	if host == "" {
		return fmt.Errorf("missing host")
	}
	if ip := net.ParseIP(host); ip != nil && !f.allowPrivate && blockedIP(ip) {
		return fmt.Errorf("blocked address")
	}
	lowerHost := strings.ToLower(host)
	if !f.allowPrivate && (lowerHost == "localhost" || strings.HasSuffix(lowerHost, ".localhost")) {
		return fmt.Errorf("blocked host")
	}
	return nil
}

func blockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsMulticast() {
		return true
	}
	if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil {
		if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
			return true
		}
		if ip4[0] == 198 && (ip4[1] == 18 || ip4[1] == 19) {
			return true
		}
	}
	return false
}

func classifyFetchError(ctx context.Context, err error) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return service.NewError("fetch_timeout", "request timed out", true)
	}
	if errors.Is(ctx.Err(), context.Canceled) || errors.Is(err, context.Canceled) {
		return service.NewError("request_canceled", "request was canceled", false)
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return service.NewError("fetch_timeout", "request timed out", true)
	}
	return service.NewError("fetch_failed", "request failed", true)
}
