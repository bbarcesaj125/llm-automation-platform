package config

import platformconfig "github.com/bbarcesaj125/llm-automation-platform/internal/platform/config"

type Config struct {
	HTTPAddr string
	LogLevel string
}

func Load() Config {
	return Config{
		HTTPAddr: platformconfig.String("HTTP_ADDR", ":8083"),
		LogLevel: platformconfig.String("LOG_LEVEL", "info"),
	}
}
