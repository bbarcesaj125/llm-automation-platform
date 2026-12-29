package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/bbarcesaj125/llm-automation-platform/internal/platform/httpserver"
	"github.com/bbarcesaj125/llm-automation-platform/services/fetch-service/internal/domain"
	"github.com/bbarcesaj125/llm-automation-platform/services/fetch-service/internal/service"
)

const maxRequestBodyBytes = 1 << 20

type Handler struct {
	service *service.Service
	logger  *slog.Logger
}

func NewHandler(svc *service.Service, logger *slog.Logger) *Handler {
	return &Handler{service: svc, logger: logger}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/fetch", h.fetch)
	mux.HandleFunc("POST /v1/enrich-articles", h.enrichArticles)
}

type sourceInput struct {
	Type      string `json:"type"`
	URL       string `json:"url,omitempty"`
	Days      int    `json:"days,omitempty"`
	MinPoints int    `json:"min_points,omitempty"`
	Limit     int    `json:"limit,omitempty"`
	Priority  int    `json:"priority,omitempty"`
}

type fetchRequest struct {
	Sources []sourceInput `json:"sources"`
}

type articleResponse struct {
	ID             string     `json:"id"`
	Title          string     `json:"title"`
	URL            string     `json:"url"`
	Source         string     `json:"source"`
	DiscussionURL  string     `json:"discussion_url,omitempty"`
	PublishedAt    *time.Time `json:"published_at,omitempty"`
	Content        string     `json:"content"`
	Points         int        `json:"points,omitempty"`
	Comments       int        `json:"comments,omitempty"`
	Tags           []string   `json:"tags,omitempty"`
	SourcePriority int        `json:"source_priority,omitempty"`
}

type fetchResponse struct {
	Articles []articleResponse `json:"articles"`
}

type enrichRequest struct {
	Articles []articleResponse `json:"articles"`
}

type enrichedArticleResponse struct {
	ID                 string `json:"id"`
	Content            string `json:"content"`
	DiscussionExcerpt  string `json:"discussion_excerpt,omitempty"`
	ContentEnriched    bool   `json:"content_enriched"`
	DiscussionEnriched bool   `json:"discussion_enriched"`
}

type enrichResponse struct {
	Articles []enrichedArticleResponse `json:"articles"`
}

func (h *Handler) fetch(w http.ResponseWriter, r *http.Request) {
	const operation = "fetch_articles"

	if _, ok := h.requireCorrelation(w, r, operation); !ok {
		return
	}
	var request fetchRequest
	if err := decodeJSON(w, r, &request); err != nil {
		h.writeDecodeError(w, r, operation, err)
		return
	}

	sources := make([]domain.Source, 0, len(request.Sources))
	for _, source := range request.Sources {
		sources = append(sources, domain.Source{
			Type:      source.Type,
			URL:       source.URL,
			Days:      source.Days,
			MinPoints: source.MinPoints,
			Limit:     source.Limit,
			Priority:  source.Priority,
		})
	}
	articles, err := h.service.Fetch(r.Context(), sources)
	if err != nil {
		h.writeServiceError(w, r, operation, err)
		return
	}

	response := make([]articleResponse, 0, len(articles))
	for _, article := range articles {
		response = append(response, articleResponse{
			ID:             article.ID,
			Title:          article.Title,
			URL:            article.URL,
			Source:         article.Source,
			DiscussionURL:  article.DiscussionURL,
			PublishedAt:    article.PublishedAt,
			Content:        article.Content,
			Points:         article.Points,
			Comments:       article.Comments,
			Tags:           article.Tags,
			SourcePriority: article.SourcePriority,
		})
	}
	httpserver.WriteJSON(w, http.StatusOK, fetchResponse{Articles: response})
}

func (h *Handler) enrichArticles(w http.ResponseWriter, r *http.Request) {
	const operation = "enrich_articles"

	if _, ok := h.requireCorrelation(w, r, operation); !ok {
		return
	}
	var request enrichRequest
	if err := decodeJSON(w, r, &request); err != nil {
		h.writeDecodeError(w, r, operation, err)
		return
	}
	articles := make([]domain.Article, 0, len(request.Articles))
	for _, article := range request.Articles {
		articles = append(articles, domain.Article{
			ID:             article.ID,
			Title:          article.Title,
			URL:            article.URL,
			Source:         article.Source,
			DiscussionURL:  article.DiscussionURL,
			PublishedAt:    article.PublishedAt,
			Content:        article.Content,
			Points:         article.Points,
			Comments:       article.Comments,
			Tags:           article.Tags,
			SourcePriority: article.SourcePriority,
		})
	}
	enriched, err := h.service.Enrich(r.Context(), articles)
	if err != nil {
		h.writeServiceError(w, r, operation, err)
		return
	}
	response := make([]enrichedArticleResponse, 0, len(enriched))
	for _, article := range enriched {
		response = append(response, enrichedArticleResponse{
			ID:                 article.ID,
			Content:            article.Content,
			DiscussionExcerpt:  article.DiscussionExcerpt,
			ContentEnriched:    article.Content != "" && article.Content != originalContent(articles, article.ID),
			DiscussionEnriched: article.DiscussionExcerpt != "",
		})
	}
	httpserver.WriteJSON(w, http.StatusOK, enrichResponse{Articles: response})
}

func originalContent(articles []domain.Article, id string) string {
	for _, article := range articles {
		if article.ID == id {
			return article.Content
		}
	}
	return ""
}

func (h *Handler) requireCorrelation(w http.ResponseWriter, r *http.Request, operation string) (httpserver.Correlation, bool) {
	correlation := httpserver.CorrelationFromContext(r.Context())
	if validationErr := httpserver.ValidateCorrelation(correlation, true); validationErr != nil {
		h.writeError(w, r, operation, http.StatusBadRequest, validationErr.Code, validationErr.Message, false)
		return httpserver.Correlation{}, false
	}
	return correlation, true
}

func (h *Handler) writeServiceError(w http.ResponseWriter, r *http.Request, operation string, err error) {
	var appErr *service.Error
	if errors.As(err, &appErr) {
		h.writeError(w, r, operation, statusForErrorCode(appErr.Code), appErr.Code, appErr.Message, appErr.Retryable)
		return
	}
	correlation := httpserver.CorrelationFromContext(r.Context())
	h.logger.Error("request failed",
		"operation", operation,
		"run_id", correlation.RunID,
		"step_id", correlation.StepID,
		"error_code", "internal_error",
		"error", err,
	)
	httpserver.WriteError(w, http.StatusInternalServerError, "internal_error", "internal server error", true)
}

func statusForErrorCode(code string) int {
	switch code {
	case "invalid_request", "invalid_feed_url":
		return http.StatusBadRequest
	case "fetch_timeout":
		return http.StatusGatewayTimeout
	case "fetch_invalid_feed", "fetch_invalid_response", "fetch_upstream_error", "fetch_failed", "fetch_response_too_large", "fetch_network_error", "enrich_failed":
		return http.StatusBadGateway
	default:
		return http.StatusInternalServerError
	}
}

func (h *Handler) writeDecodeError(w http.ResponseWriter, r *http.Request, operation string, err error) {
	var maxBytesErr *http.MaxBytesError
	if errors.As(err, &maxBytesErr) {
		h.writeError(w, r, operation, http.StatusRequestEntityTooLarge, "request_too_large", "request body is too large", false)
		return
	}
	h.writeError(w, r, operation, http.StatusBadRequest, "invalid_request", "invalid JSON request body", false)
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, operation string, status int, code, message string, retryable bool) {
	correlation := httpserver.CorrelationFromContext(r.Context())
	h.logger.Warn("request failed",
		"operation", operation,
		"status", status,
		"error_code", code,
		"run_id", correlation.RunID,
		"step_id", correlation.StepID,
	)
	httpserver.WriteError(w, status, code, message, retryable)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain a single JSON value")
	}
	return nil
}
