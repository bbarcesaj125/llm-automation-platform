package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/bbarcesaj125/llm-automation-platform/internal/platform/httpclient"
	"github.com/bbarcesaj125/llm-automation-platform/services/llm-service/internal/service"
)

const (
	openRouterProvider       = "openrouter"
	maxProviderResponseBytes = 4 << 20
)

type OpenRouter struct {
	apiKey  string
	baseURL string
	model   string
	client  *http.Client
}

func NewOpenRouter(apiKey, baseURL, model string, timeout time.Duration) *OpenRouter {
	return &OpenRouter{
		apiKey:  apiKey,
		baseURL: strings.TrimRight(baseURL, "/"),
		model:   model,
		client:  httpclient.New(timeout),
	}
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model          string            `json:"model"`
	Messages       []chatMessage     `json:"messages"`
	ResponseFormat map[string]string `json:"response_format,omitempty"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

func (p *OpenRouter) Generate(ctx context.Context, request service.GenerateRequest) (service.GenerateResponse, error) {
	body := chatRequest{
		Model: p.model,
		Messages: []chatMessage{
			{Role: "system", Content: request.SystemPrompt},
			{Role: "user", Content: request.UserPrompt},
		},
		ResponseFormat: map[string]string{"type": "json_object"},
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return service.GenerateResponse{}, service.NewError("llm_invalid_request", "failed to encode LLM request", false)
	}

	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/chat/completions", bytes.NewReader(encoded))
	if err != nil {
		return service.GenerateResponse{}, service.NewError("llm_invalid_request", "failed to build LLM request", false)
	}
	httpRequest.Header.Set("Authorization", "Bearer "+p.apiKey)
	httpRequest.Header.Set("Content-Type", "application/json")

	response, err := p.client.Do(httpRequest)
	if err != nil {
		return service.GenerateResponse{}, classifyTransportError(ctx, err)
	}
	defer response.Body.Close()

	payload, err := io.ReadAll(io.LimitReader(response.Body, maxProviderResponseBytes+1))
	if err != nil {
		return service.GenerateResponse{}, service.NewError("llm_provider_unavailable", "failed to read LLM provider response", true)
	}
	if len(payload) > maxProviderResponseBytes {
		return service.GenerateResponse{}, service.NewError("llm_invalid_response", "LLM provider response is too large", true)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return service.GenerateResponse{}, providerStatusError(response.StatusCode)
	}

	var parsed chatResponse
	if err := json.Unmarshal(payload, &parsed); err != nil {
		return service.GenerateResponse{}, service.NewError("llm_invalid_response", "LLM provider returned invalid JSON", true)
	}
	if len(parsed.Choices) == 0 || strings.TrimSpace(parsed.Choices[0].Message.Content) == "" {
		return service.GenerateResponse{}, service.NewError("llm_invalid_response", "LLM provider returned empty content", true)
	}
	return service.GenerateResponse{
		Content:  parsed.Choices[0].Message.Content,
		Provider: openRouterProvider,
		Model:    p.model,
	}, nil
}

func classifyTransportError(ctx context.Context, err error) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return service.NewError("llm_provider_timeout", "LLM provider request timed out", true)
	}
	if errors.Is(ctx.Err(), context.Canceled) || errors.Is(err, context.Canceled) {
		return service.NewError("request_canceled", "request was canceled", false)
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return service.NewError("llm_provider_timeout", "LLM provider request timed out", true)
	}
	return service.NewError("llm_provider_unavailable", "LLM provider request failed", true)
}

func providerStatusError(status int) error {
	switch {
	case status == http.StatusTooManyRequests:
		return service.NewError("llm_rate_limited", "LLM provider rate limit exceeded", true)
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return service.NewError("llm_auth_error", "LLM provider authentication failed", false)
	case status >= http.StatusInternalServerError:
		return service.NewError("llm_provider_unavailable", fmt.Sprintf("LLM provider returned status %d", status), true)
	default:
		return service.NewError("llm_provider_error", fmt.Sprintf("LLM provider returned status %d", status), false)
	}
}
