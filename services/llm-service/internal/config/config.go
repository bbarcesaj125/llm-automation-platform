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
	timeout, err := platformconfig.Duration("LLM_TIMEOUT", 60*time.Second)
	if err != nil {
		return Config{}, err
	}
	return Config{
		HTTPAddr:          platformconfig.String("HTTP_ADDR", ":8082"),
		LogLevel:          platformconfig.String("LOG_LEVEL", "info"),
		PromptsDir:        platformconfig.String("PROMPTS_DIR", "prompts"),
		OpenRouterAPIKey:  platformconfig.String("OPENROUTER_API_KEY", ""),
		OpenRouterBaseURL: platformconfig.String("OPENROUTER_BASE_URL", "https://openrouter.ai/api/v1"),
		LLMModel:          platformconfig.String("LLM_MODEL", ""),
		LLMTimeout:        timeout,
	}, nil
}
