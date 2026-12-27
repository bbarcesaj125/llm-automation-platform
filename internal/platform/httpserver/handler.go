package httpserver

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

type healthResponse struct {
	Status string `json:"status"`
}

// NewHandler builds the standard service HTTP handler with health endpoints,
// correlation extraction, and request logging.
func NewHandler(service string, logger *slog.Logger, ready func(context.Context) error) http.Handler {
	return NewHandlerWithRoutes(service, logger, ready, nil)
}

// NewHandlerWithRoutes builds the standard handler and registers additional
// service routes on its mux before applying middleware.
func NewHandlerWithRoutes(service string, logger *slog.Logger, ready func(context.Context) error, register func(*http.ServeMux)) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, http.StatusOK, healthResponse{Status: "ok"})
	})

	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if ready != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			if err := ready(ctx); err != nil {
				logger.Warn("readiness check failed", "service", service, "error", err)
				WriteJSON(w, http.StatusServiceUnavailable, healthResponse{Status: "unavailable"})
				return
			}
		}
		WriteJSON(w, http.StatusOK, healthResponse{Status: "ok"})
	})

	if register != nil {
		register(mux)
	}

	return CorrelationMiddleware(RequestLogger(logger, mux))
}

// RequestLogger logs request metadata and correlation identifiers.
func RequestLogger(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)

		attrs := []any{
			"method", r.Method,
			"path", r.URL.Path,
			"status", recorder.status,
			"duration_ms", time.Since(start).Milliseconds(),
		}
		correlation := CorrelationFromContext(r.Context())
		if correlation.RunID != "" {
			attrs = append(attrs, "run_id", correlation.RunID)
		}
		if correlation.StepID != "" {
			attrs = append(attrs, "step_id", correlation.StepID)
		}
		logger.Info("request completed", attrs...)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (r *statusRecorder) WriteHeader(status int) {
	if r.wroteHeader {
		return
	}
	r.status = status
	r.wroteHeader = true
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(data []byte) (int, error) {
	if !r.wroteHeader {
		r.WriteHeader(http.StatusOK)
	}
	return r.ResponseWriter.Write(data)
}
