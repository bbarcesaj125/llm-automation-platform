package httpclient

import (
	"net/http"
	"time"

	"github.com/bbarcesaj125/llm-automation-platform/internal/platform/httpserver"
)

// New returns an HTTP client with an explicit timeout.
func New(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout}
}

// PropagateCorrelation copies workflow correlation headers onto req.
func PropagateCorrelation(req *http.Request, correlation httpserver.Correlation) {
	if correlation.RunID != "" {
		req.Header.Set(httpserver.RunIDHeader, correlation.RunID)
	}
	if correlation.StepID != "" {
		req.Header.Set(httpserver.StepIDHeader, correlation.StepID)
	}
}
