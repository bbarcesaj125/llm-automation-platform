package service

import (
	"context"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/bbarcesaj125/llm-automation-platform/services/fetch-service/internal/domain"
)

const (
	maxSourcesPerRequest = 20
	maxSourceLimit       = 100

	defaultWindowDays    = 7
	defaultHNMinPoints   = 100
	defaultHNLimit       = 25
	defaultLobstersLimit = 25
	defaultRSSLimit      = 20

	maxEnrichArticles        = 20
	enrichMinContentRunes    = 500
	enrichMinComments        = 10
	enrichMaxContentRunes    = 6000
	enrichMaxDiscussionRunes = 4000
	enrichWorkers            = 4
)

type Error struct {
	Code      string
	Message   string
	Retryable bool
}

func (e *Error) Error() string {
	return e.Message
}

func NewError(code, message string, retryable bool) *Error {
	return &Error{Code: code, Message: message, Retryable: retryable}
}

type Fetcher interface {
	FetchRSS(ctx context.Context, feedURL string) ([]domain.Article, error)
	FetchHN(ctx context.Context, days, minPoints, limit int) ([]domain.Article, error)
	FetchLobsters(ctx context.Context, days, limit int) ([]domain.Article, error)
	FetchPageText(ctx context.Context, pageURL string) (string, error)
	FetchHNDiscussion(ctx context.Context, itemID string) (string, error)
	FetchLobstersDiscussion(ctx context.Context, storyID string) (string, error)
}

type Service struct {
	fetcher Fetcher
}

func New(fetcher Fetcher) *Service {
	return &Service{fetcher: fetcher}
}

func (s *Service) Fetch(ctx context.Context, sources []domain.Source) ([]domain.Article, error) {
	if len(sources) == 0 {
		return nil, NewError("invalid_request", "sources must contain at least one source", false)
	}
	if len(sources) > maxSourcesPerRequest {
		return nil, NewError("invalid_request", "sources must contain at most 20 sources", false)
	}

	articles := make([]domain.Article, 0)
	byID := make(map[string]int)
	for _, source := range sources {
		priority, err := resolvePriority(source.Priority)
		if err != nil {
			return nil, err
		}
		fetched, err := s.fetchSource(ctx, source)
		if err != nil {
			return nil, err
		}
		for i := range fetched {
			fetched[i].SourcePriority = priority
			article := fetched[i]
			if index, duplicate := byID[article.ID]; duplicate {
				mergeArticle(&articles[index], article)
				continue
			}
			byID[article.ID] = len(articles)
			articles = append(articles, article)
		}
	}
	return articles, nil
}

func resolvePriority(value int) (int, error) {
	if value == 0 {
		return 1, nil
	}
	if value < 0 || value > 5 {
		return 0, NewError("invalid_request", "source priority must be between 1 and 5", false)
	}
	return value, nil
}

// Enrich enriches selected articles with extracted page content and HN
// discussion excerpts. Enrichment failures are best-effort per article.
func (s *Service) Enrich(ctx context.Context, articles []domain.Article) ([]domain.Article, error) {
	if len(articles) == 0 {
		return nil, NewError("invalid_request", "articles must contain at least one article", false)
	}
	if len(articles) > maxEnrichArticles {
		return nil, NewError("invalid_request", "articles must contain at most 20 articles", false)
	}

	results := make([]domain.Article, len(articles))
	var waitGroup sync.WaitGroup
	semaphore := make(chan struct{}, enrichWorkers)
	for i := range articles {
		waitGroup.Add(1)
		go func(index int) {
			defer waitGroup.Done()
			select {
			case semaphore <- struct{}{}:
				defer func() { <-semaphore }()
			case <-ctx.Done():
				results[index] = articles[index]
				return
			}
			results[index] = s.enrichArticle(ctx, articles[index])
		}(i)
	}
	waitGroup.Wait()
	return results, nil
}

func (s *Service) enrichArticle(ctx context.Context, article domain.Article) domain.Article {
	enriched := article
	enriched.DiscussionExcerpt = ""

	content := strings.TrimSpace(article.Content)
	if article.URL != "" && needsPageContent(content) {
		if text, err := s.fetcher.FetchPageText(ctx, article.URL); err == nil {
			text = strings.TrimSpace(text)
			if len([]rune(text)) >= 200 && len(text) > len(content) {
				enriched.Content = truncateRunes(text, enrichMaxContentRunes)
			}
		}
	}

	if itemID, ok := hnItemID(article.DiscussionURL); ok && article.Comments >= enrichMinComments {
		if excerpt, err := s.fetcher.FetchHNDiscussion(ctx, itemID); err == nil {
			excerpt = strings.TrimSpace(excerpt)
			if excerpt != "" {
				enriched.DiscussionExcerpt = truncateRunes(excerpt, enrichMaxDiscussionRunes)
			}
		}
	} else if storyID, ok := lobstersStoryID(article.DiscussionURL); ok && article.Comments >= enrichMinComments {
		if excerpt, err := s.fetcher.FetchLobstersDiscussion(ctx, storyID); err == nil {
			excerpt = strings.TrimSpace(excerpt)
			if excerpt != "" {
				enriched.DiscussionExcerpt = truncateRunes(excerpt, enrichMaxDiscussionRunes)
			}
		}
	}
	return enriched
}

func needsPageContent(content string) bool {
	if content == "" {
		return true
	}
	lower := strings.ToLower(strings.TrimSpace(content))
	if lower == "comments" {
		return true
	}
	return len([]rune(content)) < enrichMinContentRunes
}

func hnItemID(discussionURL string) (string, bool) {
	parsed, err := url.Parse(strings.TrimSpace(discussionURL))
	if err != nil {
		return "", false
	}
	host := strings.ToLower(parsed.Hostname())
	if host != "news.ycombinator.com" || parsed.Path != "/item" {
		return "", false
	}
	id := strings.TrimSpace(parsed.Query().Get("id"))
	if id == "" {
		return "", false
	}
	for _, r := range id {
		if r < '0' || r > '9' {
			return "", false
		}
	}
	return id, true
}

func lobstersStoryID(discussionURL string) (string, bool) {
	parsed, err := url.Parse(strings.TrimSpace(discussionURL))
	if err != nil {
		return "", false
	}
	if strings.ToLower(parsed.Hostname()) != "lobste.rs" {
		return "", false
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) < 2 || parts[0] != "s" {
		return "", false
	}
	id := strings.TrimSpace(parts[1])
	if id == "" {
		return "", false
	}
	for _, r := range id {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return "", false
		}
	}
	return id, true
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

func (s *Service) fetchSource(ctx context.Context, source domain.Source) ([]domain.Article, error) {
	sourceType := strings.ToLower(strings.TrimSpace(source.Type))
	switch sourceType {
	case "rss":
		if strings.TrimSpace(source.URL) == "" {
			return nil, NewError("invalid_request", "source url is required", false)
		}
		limit, err := resolveLimit(source.Limit, defaultRSSLimit)
		if err != nil {
			return nil, err
		}
		days := source.Days
		if days == 0 {
			days = defaultWindowDays
		}
		if days < 1 || days > 30 {
			return nil, NewError("invalid_request", "source days must be between 1 and 30", false)
		}
		fetched, err := s.fetcher.FetchRSS(ctx, source.URL)
		if err != nil {
			return nil, err
		}
		cutoff := time.Now().UTC().AddDate(0, 0, -days)
		filtered := make([]domain.Article, 0, len(fetched))
		for _, article := range fetched {
			if article.PublishedAt != nil && article.PublishedAt.Before(cutoff) {
				continue
			}
			filtered = append(filtered, article)
		}
		if len(filtered) > limit {
			filtered = filtered[:limit]
		}
		return filtered, nil

	case "hn":
		days, minPoints, limit, err := resolveHN(source)
		if err != nil {
			return nil, err
		}
		return s.fetcher.FetchHN(ctx, days, minPoints, limit)

	case "lobsters":
		days, limit, err := resolveLobsters(source)
		if err != nil {
			return nil, err
		}
		return s.fetcher.FetchLobsters(ctx, days, limit)

	default:
		return nil, NewError("invalid_request", "source type must be rss, hn, or lobsters", false)
	}
}

func resolveHN(source domain.Source) (int, int, int, error) {
	days := source.Days
	if days == 0 {
		days = defaultWindowDays
	}
	if days < 1 || days > 30 {
		return 0, 0, 0, NewError("invalid_request", "source days must be between 1 and 30", false)
	}
	minPoints := source.MinPoints
	if minPoints == 0 {
		minPoints = defaultHNMinPoints
	}
	if minPoints < 1 {
		return 0, 0, 0, NewError("invalid_request", "source min_points must be positive", false)
	}
	limit, err := resolveLimit(source.Limit, defaultHNLimit)
	if err != nil {
		return 0, 0, 0, err
	}
	return days, minPoints, limit, nil
}

func resolveLobsters(source domain.Source) (int, int, error) {
	days := source.Days
	if days == 0 {
		days = defaultWindowDays
	}
	if days < 1 || days > 30 {
		return 0, 0, NewError("invalid_request", "source days must be between 1 and 30", false)
	}
	limit, err := resolveLimit(source.Limit, defaultLobstersLimit)
	if err != nil {
		return 0, 0, err
	}
	return days, limit, nil
}

func resolveLimit(value, fallback int) (int, error) {
	limit := value
	if limit == 0 {
		limit = fallback
	}
	if limit < 1 || limit > maxSourceLimit {
		return 0, NewError("invalid_request", "source limit must be between 1 and 100", false)
	}
	return limit, nil
}

func mergeArticle(existing *domain.Article, incoming domain.Article) {
	if existing.URL == "" || (strings.HasPrefix(existing.URL, "http://") && strings.HasPrefix(incoming.URL, "https://")) {
		existing.URL = incoming.URL
	}
	if len(incoming.Content) > len(existing.Content) {
		existing.Content = incoming.Content
	}
	if incoming.Points > existing.Points {
		existing.Points = incoming.Points
	}
	if incoming.Comments > existing.Comments {
		existing.Comments = incoming.Comments
	}
	if incoming.SourcePriority > existing.SourcePriority {
		existing.SourcePriority = incoming.SourcePriority
	}
	if existing.DiscussionURL == "" {
		existing.DiscussionURL = incoming.DiscussionURL
	}
	seenTags := make(map[string]struct{}, len(existing.Tags)+len(incoming.Tags))
	for _, tag := range existing.Tags {
		seenTags[tag] = struct{}{}
	}
	for _, tag := range incoming.Tags {
		if _, ok := seenTags[tag]; ok {
			continue
		}
		seenTags[tag] = struct{}{}
		existing.Tags = append(existing.Tags, tag)
	}
}
