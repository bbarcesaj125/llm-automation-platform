package service

import (
	"context"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/bbarcesaj125/llm-automation-platform/services/newsletter-service/internal/domain"
)

const (
	maxTitleLength  = 200
	maxSections     = 100
	maxSectionTitle = 300
	maxSummary      = 2000
	maxURLLength    = 2048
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

type Renderer interface {
	Render(ctx context.Context, newsletter domain.Newsletter) (string, error)
}

type Service struct {
	renderer Renderer
}

func New(renderer Renderer) *Service {
	return &Service{renderer: renderer}
}

func (s *Service) Build(ctx context.Context, newsletter domain.Newsletter) (string, error) {
	normalized, err := validateAndNormalize(newsletter)
	if err != nil {
		return "", err
	}
	html, err := s.renderer.Render(ctx, normalized)
	if err != nil {
		return "", NewError("render_failed", "failed to render newsletter", false)
	}
	return html, nil
}

func validateAndNormalize(newsletter domain.Newsletter) (domain.Newsletter, error) {
	title := strings.TrimSpace(newsletter.Title)
	if title == "" || utf8.RuneCountInString(title) > maxTitleLength {
		return domain.Newsletter{}, NewError("invalid_request", "title must be 1-200 characters", false)
	}
	if len(newsletter.Sections) == 0 || len(newsletter.Sections) > maxSections {
		return domain.Newsletter{}, NewError("invalid_request", "sections must contain 1-100 items", false)
	}

	sections := make([]domain.Section, 0, len(newsletter.Sections))
	for _, section := range newsletter.Sections {
		normalized := domain.Section{
			ArticleID: strings.TrimSpace(section.ArticleID),
			Title:     strings.TrimSpace(section.Title),
			URL:       strings.TrimSpace(section.URL),
			Summary:   strings.TrimSpace(section.Summary),
		}
		if normalized.ArticleID == "" || len(normalized.ArticleID) > 128 {
			return domain.Newsletter{}, NewError("invalid_request", "section article_id is required", false)
		}
		if normalized.Title == "" || utf8.RuneCountInString(normalized.Title) > maxSectionTitle {
			return domain.Newsletter{}, NewError("invalid_request", "section title must be 1-300 characters", false)
		}
		if normalized.Summary == "" || utf8.RuneCountInString(normalized.Summary) > maxSummary {
			return domain.Newsletter{}, NewError("invalid_request", "section summary must be 1-2000 characters", false)
		}
		if normalized.URL != "" {
			if len(normalized.URL) > maxURLLength {
				return domain.Newsletter{}, NewError("invalid_request", "section url is too long", false)
			}
			parsed, err := url.Parse(normalized.URL)
			if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
				return domain.Newsletter{}, NewError("invalid_request", "section url must be an absolute http or https URL", false)
			}
		}
		sections = append(sections, normalized)
	}
	return domain.Newsletter{Title: title, Sections: sections}, nil
}
