package service

import (
	"context"
	"strings"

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
		fetched, err := s.fetchSource(ctx, source)
		if err != nil {
			return nil, err
		}
		for _, article := range fetched {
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
		fetched, err := s.fetcher.FetchRSS(ctx, source.URL)
		if err != nil {
			return nil, err
		}
		if len(fetched) > limit {
			fetched = fetched[:limit]
		}
		return fetched, nil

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
