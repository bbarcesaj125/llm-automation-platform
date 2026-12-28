package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/bbarcesaj125/llm-automation-platform/internal/platform/httpserver"
	"github.com/bbarcesaj125/llm-automation-platform/services/workflow-service/internal/domain"
	"github.com/bbarcesaj125/llm-automation-platform/services/workflow-service/internal/service"
)

const defaultMaxRequestBodyBytes = 10 << 20

type Handler struct {
	service             *service.Service
	logger              *slog.Logger
	maxRequestBodyBytes int64
}

func NewHandler(svc *service.Service, logger *slog.Logger, maxRequestBodyBytes int64) *Handler {
	if maxRequestBodyBytes <= 0 {
		maxRequestBodyBytes = defaultMaxRequestBodyBytes
	}
	return &Handler{
		service:             svc,
		logger:              logger,
		maxRequestBodyBytes: maxRequestBodyBytes,
	}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/runs", h.createRun)
	mux.HandleFunc("GET /v1/runs/{run_id}", h.getRun)
	mux.HandleFunc("PATCH /v1/runs/{run_id}/state", h.updateState)
	mux.HandleFunc("PATCH /v1/runs/{run_id}/status", h.transitionStatus)
	mux.HandleFunc("GET /v1/newsletter/latest", h.getLatestNewsletter)
}

type createRunRequest struct {
	WorkflowID string `json:"workflow_id"`
}

type transitionStatusRequest struct {
	Status string `json:"status"`
}

type runResponse struct {
	RunID      string          `json:"run_id"`
	WorkflowID string          `json:"workflow_id"`
	Status     string          `json:"status"`
	State      json.RawMessage `json:"state"`
	CreatedAt  time.Time       `json:"created_at"`
	UpdatedAt  time.Time       `json:"updated_at"`
}

func toRunResponse(run domain.Run) runResponse {
	state := run.State
	if len(state) == 0 {
		state = json.RawMessage(`{}`)
	}
	return runResponse{
		RunID:      run.ID.String(),
		WorkflowID: run.WorkflowID,
		Status:     string(run.Status),
		State:      state,
		CreatedAt:  run.CreatedAt,
		UpdatedAt:  run.UpdatedAt,
	}
}

func (h *Handler) createRun(w http.ResponseWriter, r *http.Request) {
	const operation = "create_run"

	if _, ok := h.requireCorrelation(w, r, operation, false); !ok {
		return
	}

	idempotencyKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if idempotencyKey == "" {
		h.writeError(w, r, operation, http.StatusBadRequest, "missing_idempotency_key", "Idempotency-Key header is required", false)
		return
	}
	if len(idempotencyKey) > 255 {
		h.writeError(w, r, operation, http.StatusBadRequest, "invalid_idempotency_key", "Idempotency-Key must be at most 255 characters", false)
		return
	}

	var request createRunRequest
	if err := decodeJSON(w, r, h.maxRequestBodyBytes, &request); err != nil {
		h.writeDecodeError(w, r, operation, err)
		return
	}

	run, err := h.service.CreateRun(r.Context(), request.WorkflowID, idempotencyKey)
	if err != nil {
		h.writeServiceError(w, r, operation, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusCreated, toRunResponse(run))
}

func (h *Handler) getRun(w http.ResponseWriter, r *http.Request) {
	const operation = "get_run"

	runID, ok := h.requireRunTarget(w, r, operation)
	if !ok {
		return
	}
	run, err := h.service.GetRun(r.Context(), runID)
	if err != nil {
		h.writeServiceError(w, r, operation, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, toRunResponse(run))
}

func (h *Handler) updateState(w http.ResponseWriter, r *http.Request) {
	const operation = "update_run_state"

	runID, ok := h.requireRunTarget(w, r, operation)
	if !ok {
		return
	}

	var patch map[string]json.RawMessage
	if err := decodeJSON(w, r, h.maxRequestBodyBytes, &patch); err != nil {
		h.writeDecodeError(w, r, operation, err)
		return
	}
	run, err := h.service.UpdateState(r.Context(), runID, patch)
	if err != nil {
		h.writeServiceError(w, r, operation, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, toRunResponse(run))
}

func (h *Handler) transitionStatus(w http.ResponseWriter, r *http.Request) {
	const operation = "transition_run_status"

	runID, ok := h.requireRunTarget(w, r, operation)
	if !ok {
		return
	}

	var request transitionStatusRequest
	if err := decodeJSON(w, r, h.maxRequestBodyBytes, &request); err != nil {
		h.writeDecodeError(w, r, operation, err)
		return
	}
	run, err := h.service.TransitionStatus(r.Context(), runID, request.Status)
	if err != nil {
		h.writeServiceError(w, r, operation, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, toRunResponse(run))
}

func (h *Handler) getLatestNewsletter(w http.ResponseWriter, r *http.Request) {
	const operation = "get_latest_newsletter"

	html, err := h.service.LatestNewsletter(r.Context())
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			h.writeError(w, r, operation, http.StatusNotFound, "newsletter_not_found", "newsletter not found", false)
			return
		}
		h.logger.Error("request failed",
			"operation", operation,
			"error_code", "internal_error",
			"error", err,
		)
		httpserver.WriteError(w, http.StatusInternalServerError, "internal_error", "internal server error", true)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(html))
}

func (h *Handler) requireCorrelation(w http.ResponseWriter, r *http.Request, operation string, requireRunID bool) (httpserver.Correlation, bool) {
	correlation := httpserver.CorrelationFromContext(r.Context())
	if validationErr := httpserver.ValidateCorrelation(correlation, requireRunID); validationErr != nil {
		h.writeError(w, r, operation, http.StatusBadRequest, validationErr.Code, validationErr.Message, false)
		return httpserver.Correlation{}, false
	}
	return correlation, true
}

func (h *Handler) requireRunTarget(w http.ResponseWriter, r *http.Request, operation string) (uuid.UUID, bool) {
	pathID, err := uuid.Parse(r.PathValue("run_id"))
	if err != nil {
		h.writeError(w, r, operation, http.StatusBadRequest, "invalid_run_id", "run_id must be a UUID", false)
		return uuid.Nil, false
	}
	correlation, ok := h.requireCorrelation(w, r, operation, true)
	if !ok {
		return uuid.Nil, false
	}
	headerID, err := uuid.Parse(correlation.RunID)
	if err != nil {
		h.writeError(w, r, operation, http.StatusBadRequest, "invalid_correlation_header", "X-Run-ID must be a UUID", false)
		return uuid.Nil, false
	}
	if headerID != pathID {
		h.writeError(w, r, operation, http.StatusBadRequest, "invalid_correlation_header", "X-Run-ID must match run_id in path", false)
		return uuid.Nil, false
	}
	return pathID, true
}

func (h *Handler) writeServiceError(w http.ResponseWriter, r *http.Request, operation string, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidWorkflowID), errors.Is(err, domain.ErrInvalidStatus):
		h.writeError(w, r, operation, http.StatusBadRequest, "invalid_request", err.Error(), false)
	case errors.Is(err, service.ErrInvalidIdempotencyKey):
		h.writeError(w, r, operation, http.StatusBadRequest, "invalid_idempotency_key", err.Error(), false)
	case errors.Is(err, domain.ErrEmptyStatePatch), errors.Is(err, domain.ErrInvalidStatePatchKey):
		h.writeError(w, r, operation, http.StatusBadRequest, "invalid_state_update", err.Error(), false)
	case errors.Is(err, domain.ErrNotFound):
		h.writeError(w, r, operation, http.StatusNotFound, "run_not_found", "run not found", false)
	case errors.Is(err, domain.ErrInvalidTransition):
		h.writeError(w, r, operation, http.StatusConflict, "invalid_lifecycle_transition", "invalid lifecycle transition", false)
	case errors.Is(err, domain.ErrIdempotencyConflict):
		h.writeError(w, r, operation, http.StatusConflict, "idempotency_conflict", "idempotency key was already used with a different request", false)
	default:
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

func decodeJSON(w http.ResponseWriter, r *http.Request, maxRequestBodyBytes int64, dst any) error {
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
