package service

import (
	"context"
	"net/mail"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/bbarcesaj125/llm-automation-platform/services/newsletter-service/internal/domain"
)

const (
	maxTitleLength       = 200
	maxIntroLength       = 600
	maxPreheaderLength   = 200
	maxSections          = 100
	maxSectionTitle      = 300
	maxSummary           = 2000
	maxURLLength         = 2048
	maxRecipients        = 20
	maxDiscussionSummary = 300
	maxRelated           = 2
	maxRelatedTitle      = 200
	maxRelatedSource     = 120
	maxRelatedNote       = 120
)

type categoryStyle struct {
	label      string
	background string
	text       string
}

var categoryStyles = map[string]categoryStyle{
	"ai":          {label: "AI", background: "#FFF0E5", text: "#B54708"},
	"security":    {label: "Security", background: "#FDECEC", text: "#B42318"},
	"open-source": {label: "Open Source", background: "#EAF7EE", text: "#18794E"},
	"engineering": {label: "Engineering", background: "#EAF2FF", text: "#1D4ED8"},
	"science":     {label: "Science", background: "#F2ECFF", text: "#6D28D9"},
	"policy":      {label: "Policy", background: "#EEF2F6", text: "#475467"},
	"other":       {label: "General", background: "#F3EFE7", text: "#6B6257"},
}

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

type Sender interface {
	Send(ctx context.Context, message domain.EmailMessage) (int, error)
}

type Service struct {
	renderer Renderer
	sender   Sender
}

func New(renderer Renderer, sender Sender) *Service {
	return &Service{renderer: renderer, sender: sender}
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

func (s *Service) SendNewsletter(ctx context.Context, message domain.EmailMessage) (int, error) {
	normalized, err := validateEmailMessage(message)
	if err != nil {
		return 0, err
	}
	return s.sender.Send(ctx, normalized)
}

func validateEmailMessage(message domain.EmailMessage) (domain.EmailMessage, error) {
	subject := strings.TrimSpace(message.Subject)
	if subject == "" || utf8.RuneCountInString(subject) > maxTitleLength || strings.ContainsAny(subject, "\r\n") {
		return domain.EmailMessage{}, NewError("invalid_request", "subject must be 1-200 characters without newlines", false)
	}
	if strings.TrimSpace(message.HTML) == "" {
		return domain.EmailMessage{}, NewError("invalid_request", "html must not be empty", false)
	}
	if len(message.To) == 0 || len(message.To) > maxRecipients {
		return domain.EmailMessage{}, NewError("invalid_request", "to must contain 1-20 recipients", false)
	}
	recipients := make([]string, 0, len(message.To))
	for _, raw := range message.To {
		address := strings.TrimSpace(raw)
		parsed, err := mail.ParseAddress(address)
		if err != nil || parsed.Address != address || strings.ContainsAny(address, "\r\n") {
			return domain.EmailMessage{}, NewError("invalid_request", "invalid recipient email address", false)
		}
		recipients = append(recipients, parsed.Address)
	}
	return domain.EmailMessage{
		To:      recipients,
		Subject: subject,
		HTML:    message.HTML,
	}, nil
}

func validateAndNormalize(newsletter domain.Newsletter) (domain.Newsletter, error) {
	title := strings.TrimSpace(newsletter.Title)
	if title == "" || utf8.RuneCountInString(title) > maxTitleLength {
		return domain.Newsletter{}, NewError("invalid_request", "title must be 1-200 characters", false)
	}
	intro := strings.TrimSpace(newsletter.Intro)
	if utf8.RuneCountInString(intro) > maxIntroLength {
		return domain.Newsletter{}, NewError("invalid_request", "intro must be at most 600 characters", false)
	}
	preheader := strings.TrimSpace(newsletter.Preheader)
	if utf8.RuneCountInString(preheader) > maxPreheaderLength || strings.ContainsAny(preheader, "\r\n") {
		return domain.Newsletter{}, NewError("invalid_request", "preheader must be at most 200 characters without newlines", false)
	}
	if len(newsletter.Sections) == 0 || len(newsletter.Sections) > maxSections {
		return domain.Newsletter{}, NewError("invalid_request", "sections must contain 1-100 items", false)
	}

	sections := make([]domain.Section, 0, len(newsletter.Sections))
	for _, section := range newsletter.Sections {
		normalized := domain.Section{
			ArticleID:         strings.TrimSpace(section.ArticleID),
			Title:             strings.TrimSpace(section.Title),
			URL:               strings.TrimSpace(section.URL),
			PublishedAt:       section.PublishedAt,
			DiscussionURL:     strings.TrimSpace(section.DiscussionURL),
			Summary:           strings.TrimSpace(section.Summary),
			DiscussionSummary: strings.TrimSpace(section.DiscussionSummary),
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
		if utf8.RuneCountInString(normalized.DiscussionSummary) > maxDiscussionSummary {
			return domain.Newsletter{}, NewError("invalid_request", "section discussion summary must be at most 300 characters", false)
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
		if normalized.DiscussionURL != "" {
			if len(normalized.DiscussionURL) > maxURLLength {
				return domain.Newsletter{}, NewError("invalid_request", "section discussion_url is too long", false)
			}
			parsed, err := url.Parse(normalized.DiscussionURL)
			if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
				return domain.Newsletter{}, NewError("invalid_request", "section discussion_url must be an absolute http or https URL", false)
			}
			switch strings.ToLower(parsed.Hostname()) {
			case "news.ycombinator.com":
				normalized.DiscussionLabel = "HN discussion"
			case "lobste.rs":
				normalized.DiscussionLabel = "Lobsters discussion"
			default:
				normalized.DiscussionLabel = "Discussion"
			}
		}
		category := strings.ToLower(strings.TrimSpace(section.Category))
		if category == "" {
			category = "other"
		}
		style, ok := categoryStyles[category]
		if !ok {
			return domain.Newsletter{}, NewError("invalid_request", "section category must be ai, security, open-source, engineering, science, policy, or other", false)
		}
		normalized.Category = category
		normalized.CategoryLabel = style.label
		normalized.CategoryBackground = style.background
		normalized.CategoryText = style.text
		related, err := normalizeRelated(section.Related, normalized.ArticleID, normalized.URL)
		if err != nil {
			return domain.Newsletter{}, err
		}
		normalized.Related = related
		sections = append(sections, normalized)
	}
	return domain.Newsletter{Title: title, Intro: intro, Preheader: preheader, Sections: sections}, nil
}

func normalizeRelated(inputs []domain.RelatedArticle, primaryArticleID, primaryURL string) ([]domain.RelatedArticle, error) {
	if len(inputs) == 0 {
		return nil, nil
	}
	if len(inputs) > maxRelated {
		return nil, NewError("invalid_request", "section related must contain at most 2 items", false)
	}
	related := make([]domain.RelatedArticle, 0, len(inputs))
	seenIDs := make(map[string]struct{}, len(inputs))
	seenURLs := make(map[string]struct{}, len(inputs))
	for _, input := range inputs {
		item := domain.RelatedArticle{
			ArticleID: strings.TrimSpace(input.ArticleID),
			Title:     strings.TrimSpace(input.Title),
			URL:       strings.TrimSpace(input.URL),
			Source:    strings.TrimSpace(input.Source),
			Note:      strings.TrimSpace(input.Note),
		}
		if item.ArticleID == "" || len(item.ArticleID) > 128 {
			return nil, NewError("invalid_request", "related article_id is required", false)
		}
		if item.ArticleID == primaryArticleID {
			return nil, NewError("invalid_request", "related article must not duplicate the primary article", false)
		}
		if _, duplicate := seenIDs[item.ArticleID]; duplicate {
			return nil, NewError("invalid_request", "related article_id values must be unique", false)
		}
		seenIDs[item.ArticleID] = struct{}{}
		if item.Title == "" || utf8.RuneCountInString(item.Title) > maxRelatedTitle || strings.ContainsAny(item.Title, "\r\n") {
			return nil, NewError("invalid_request", "related title must be 1-200 characters without newlines", false)
		}
		if item.URL == "" || len(item.URL) > maxURLLength {
			return nil, NewError("invalid_request", "related url is required and must be at most 2048 characters", false)
		}
		parsed, err := url.Parse(item.URL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return nil, NewError("invalid_request", "related url must be an absolute http or https URL", false)
		}
		if primaryURL != "" && item.URL == primaryURL {
			return nil, NewError("invalid_request", "related article must not duplicate the primary article", false)
		}
		if _, duplicate := seenURLs[item.URL]; duplicate {
			return nil, NewError("invalid_request", "related url values must be unique", false)
		}
		seenURLs[item.URL] = struct{}{}
		if utf8.RuneCountInString(item.Source) > maxRelatedSource || strings.ContainsAny(item.Source, "\r\n") {
			return nil, NewError("invalid_request", "related source must be at most 120 characters without newlines", false)
		}
		if item.Note == "" || utf8.RuneCountInString(item.Note) > maxRelatedNote || strings.ContainsAny(item.Note, "\r\n") {
			return nil, NewError("invalid_request", "related note must be 1-120 characters without newlines", false)
		}
		related = append(related, item)
	}
	return related, nil
}
