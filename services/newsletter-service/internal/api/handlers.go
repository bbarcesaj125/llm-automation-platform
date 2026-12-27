package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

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
}

type sectionInput struct {
	ArticleID string `json:"article_id"`
	Title     string `json:"title"`
	URL       string `json:"url,omitempty"`
	Summary   string `json:"summary"`
}

type buildRequest struct {
	Title    string         `json:"title"`
	Sections []sectionInput `json:"sections"`
}

type buildResponse struct {
	HTML string `json:"html"`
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
		sections = append(sections, domain.Section{
			ArticleID: section.ArticleID,
			Title:     section.Title,
			URL:       section.URL,
			Summary:   section.Summary,
		})
	}
	html, err := h.service.Build(r.Context(), domain.Newsletter{Title: request.Title, Sections: sections})
	if err != nil {
		h.writeServiceError(w, r, operation, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, buildResponse{HTML: html})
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
		status := http.StatusInternalServerError
		if appErr.Code == "invalid_request" {
			status = http.StatusBadRequest
		}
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
