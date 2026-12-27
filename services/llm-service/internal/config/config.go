package config

import platformconfig "github.com/bbarcesaj125/llm-automation-platform/internal/platform/config"

type Config struct {
	HTTPAddr   string
	LogLevel   string
	PromptsDir string
}

func Load() Config {
	return Config{
		HTTPAddr:   platformconfig.String("HTTP_ADDR", ":8082"),
		LogLevel:   platformconfig.String("LOG_LEVEL", "info"),
		PromptsDir: platformconfig.String("PROMPTS_DIR", "prompts"),
	}
}
