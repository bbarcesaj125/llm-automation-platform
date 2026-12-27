package config

import (
	"time"

	platformconfig "github.com/bbarcesaj125/llm-automation-platform/internal/platform/config"
)

type Config struct {
	HTTPAddr          string
	LogLevel          string
	PromptsDir        string
	OpenRouterAPIKey  string
	OpenRouterBaseURL string
	LLMModel          string
	LLMTimeout        time.Duration
}

func Load() (Config, error) {
	apiKey, err := platformconfig.Required("OPENROUTER_API_KEY")
	if err != nil {
		return Config{}, err
	}
	model, err := platformconfig.Required("LLM_MODEL")
	if err != nil {
		return Config{}, err
	}
	timeout, err := platformconfig.Duration("LLM_TIMEOUT", 60*time.Second)
	if err != nil {
		return Config{}, err
	}
	return Config{
		HTTPAddr:          platformconfig.String("HTTP_ADDR", ":8082"),
		LogLevel:          platformconfig.String("LOG_LEVEL", "info"),
		PromptsDir:        platformconfig.String("PROMPTS_DIR", "prompts"),
		OpenRouterAPIKey:  apiKey,
		OpenRouterBaseURL: platformconfig.String("OPENROUTER_BASE_URL", "https://openrouter.ai/api/v1"),
		LLMModel:          model,
		LLMTimeout:        timeout,
	}, nil
}
