package httpclient

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bbarcesaj125/llm-automation-platform/internal/platform/httpserver"
)

func TestPropagateCorrelation(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "http://example.test", nil)
	PropagateCorrelation(req, httpserver.Correlation{RunID: "run-1", StepID: "step-1"})

	if got := req.Header.Get(httpserver.RunIDHeader); got != "run-1" {
		t.Fatalf("run header = %q, want run-1", got)
	}
	if got := req.Header.Get(httpserver.StepIDHeader); got != "step-1" {
		t.Fatalf("step header = %q, want step-1", got)
	}
}
