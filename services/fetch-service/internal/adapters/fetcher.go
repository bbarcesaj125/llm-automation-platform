package adapters

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/bbarcesaj125/llm-automation-platform/services/fetch-service/internal/domain"
	"github.com/bbarcesaj125/llm-automation-platform/services/fetch-service/internal/service"
)

const (
	defaultMaxResponseBytes = 5 << 20
	maxRedirects            = 3
	userAgent               = "llm-automation-platform/fetch-service"
)

// RSSFetcher fetches and parses RSS/Atom feeds with SSRF protections.
type RSSFetcher struct {
	client           *http.Client
	maxResponseBytes int64
	allowPrivate     bool // test-only override
}

func NewRSSFetcher(timeout time.Duration, maxResponseBytes int64) *RSSFetcher {
	if maxResponseBytes <= 0 {
		maxResponseBytes = defaultMaxResponseBytes
	}
	fetcher := &RSSFetcher{maxResponseBytes: maxResponseBytes}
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

func (f *RSSFetcher) FetchRSS(ctx context.Context, feedURL string) ([]domain.Article, error) {
	parsedURL, err := url.Parse(strings.TrimSpace(feedURL))
	if err != nil {
		return nil, service.NewError("invalid_request", "invalid feed url", false)
	}
	if err := f.validateURL(parsedURL); err != nil {
		return nil, service.NewError("invalid_feed_url", "feed url is not allowed", false)
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, parsedURL.String(), nil)
	if err != nil {
		return nil, service.NewError("invalid_feed_url", "failed to build feed request", false)
	}
	request.Header.Set("User-Agent", userAgent)
	request.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/xml, text/xml;q=0.9, */*;q=0.1")

	response, err := f.client.Do(request)
	if err != nil {
		return nil, classifyFetchError(ctx, err)
	}
	defer response.Body.Close()

	payload, err := io.ReadAll(io.LimitReader(response.Body, f.maxResponseBytes+1))
	if err != nil {
		return nil, service.NewError("fetch_failed", "failed to read feed response", true)
	}
	if int64(len(payload)) > f.maxResponseBytes {
		return nil, service.NewError("fetch_response_too_large", "feed response is too large", false)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		retryable := response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= http.StatusInternalServerError
		return nil, service.NewError("fetch_upstream_error", fmt.Sprintf("feed returned status %d", response.StatusCode), retryable)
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

func (f *RSSFetcher) validateURL(parsed *url.URL) error {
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
	// Block carrier-grade NAT range and IPv4 benchmark range.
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
		return service.NewError("fetch_timeout", "feed request timed out", true)
	}
	if errors.Is(ctx.Err(), context.Canceled) || errors.Is(err, context.Canceled) {
		return service.NewError("request_canceled", "request was canceled", false)
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return service.NewError("fetch_timeout", "feed request timed out", true)
	}
	return service.NewError("fetch_failed", "feed request failed", true)
}
