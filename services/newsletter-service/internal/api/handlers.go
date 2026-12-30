package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/bbarcesaj125/llm-automation-platform/internal/platform/httpserver"
	"github.com/bbarcesaj125/llm-automation-platform/services/newsletter-service/internal/domain"
	"github.com/bbarcesaj125/llm-automation-platform/services/newsletter-service/internal/service"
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
	mux.HandleFunc("POST /v1/build-newsletter", h.buildNewsletter)
	mux.HandleFunc("POST /v1/send-newsletter", h.sendNewsletter)
}

type relatedInput struct {
	ArticleID string `json:"article_id"`
	Title     string `json:"title"`
	URL       string `json:"url"`
	Source    string `json:"source,omitempty"`
	Note      string `json:"note"`
}

type sectionInput struct {
	ArticleID         string         `json:"article_id"`
	Title             string         `json:"title"`
	URL               string         `json:"url,omitempty"`
	PublishedAt       *time.Time     `json:"published_at,omitempty"`
	DiscussionURL     string         `json:"discussion_url,omitempty"`
	Category          string         `json:"category,omitempty"`
	Summary           string         `json:"summary"`
	DiscussionSummary string         `json:"discussion_summary,omitempty"`
	Related           []relatedInput `json:"related,omitempty"`
}

type buildRequest struct {
	Title     string         `json:"title"`
	Intro     string         `json:"intro,omitempty"`
	Preheader string         `json:"preheader,omitempty"`
	Sections  []sectionInput `json:"sections"`
}

type buildResponse struct {
	HTML string `json:"html"`
}

type sendNewsletterRequest struct {
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	HTML    string   `json:"html"`
}

type sendNewsletterResponse struct {
	Status         string `json:"status"`
	RecipientCount int    `json:"recipient_count"`
}

func (h *Handler) buildNewsletter(w http.ResponseWriter, r *http.Request) {
	const operation = "build_newsletter"

	if _, ok := h.requireCorrelation(w, r, operation); !ok {
		return
	}
	var request buildRequest
	if err := decodeJSON(w, r, &request); err != nil {
		h.writeDecodeError(w, r, operation, err)
		return
	}

	sections := make([]domain.Section, 0, len(request.Sections))
	for _, section := range request.Sections {
		related := make([]domain.RelatedArticle, 0, len(section.Related))
		for _, item := range section.Related {
			related = append(related, domain.RelatedArticle{
				ArticleID: item.ArticleID,
				Title:     item.Title,
				URL:       item.URL,
				Source:    item.Source,
				Note:      item.Note,
			})
		}
		sections = append(sections, domain.Section{
			ArticleID:         section.ArticleID,
			Title:             section.Title,
			URL:               section.URL,
			PublishedAt:       section.PublishedAt,
			DiscussionURL:     section.DiscussionURL,
			Category:          section.Category,
			Summary:           section.Summary,
			DiscussionSummary: section.DiscussionSummary,
			Related:           related,
		})
	}
	html, err := h.service.Build(r.Context(), domain.Newsletter{Title: request.Title, Intro: request.Intro, Preheader: request.Preheader, Sections: sections})
	if err != nil {
		h.writeServiceError(w, r, operation, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, buildResponse{HTML: html})
}

func (h *Handler) sendNewsletter(w http.ResponseWriter, r *http.Request) {
	const operation = "send_newsletter"

	if _, ok := h.requireCorrelation(w, r, operation); !ok {
		return
	}
	var request sendNewsletterRequest
	if err := decodeJSON(w, r, &request); err != nil {
		h.writeDecodeError(w, r, operation, err)
		return
	}
	count, err := h.service.SendNewsletter(r.Context(), domain.EmailMessage{
		To:      request.To,
		Subject: request.Subject,
		HTML:    request.HTML,
	})
	if err != nil {
		h.writeServiceError(w, r, operation, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, sendNewsletterResponse{
		Status:         "sent",
		RecipientCount: count,
	})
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
		status := statusForErrorCode(appErr.Code)
		h.writeError(w, r, operation, status, appErr.Code, appErr.Message, appErr.Retryable)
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
	case "invalid_request":
		return http.StatusBadRequest
	case "email_timeout":
		return http.StatusGatewayTimeout
	case "email_unavailable", "email_rejected", "email_auth_failed", "email_tls_failed", "email_tls_unavailable", "email_send_uncertain":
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
