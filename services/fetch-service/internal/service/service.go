package service

import (
	"context"
	"strings"

	"github.com/bbarcesaj125/llm-automation-platform/services/fetch-service/internal/domain"
)

const maxSourcesPerRequest = 20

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
	seen := make(map[string]struct{})
	for _, source := range sources {
		sourceType := strings.ToLower(strings.TrimSpace(source.Type))
		if sourceType != "rss" {
			return nil, NewError("invalid_request", "only rss sources are supported", false)
		}
		if strings.TrimSpace(source.URL) == "" {
			return nil, NewError("invalid_request", "source url is required", false)
		}
		fetched, err := s.fetcher.FetchRSS(ctx, source.URL)
		if err != nil {
			return nil, err
		}
		for _, article := range fetched {
			if _, duplicate := seen[article.ID]; duplicate {
				continue
			}
			seen[article.ID] = struct{}{}
			articles = append(articles, article)
		}
	}
	return articles, nil
}
