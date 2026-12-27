package config

import (
	"time"

	platformconfig "github.com/bbarcesaj125/llm-automation-platform/internal/platform/config"
)

type Config struct {
	HTTPAddr     string
	LogLevel     string
	FetchTimeout time.Duration
}

func Load() (Config, error) {
	timeout, err := platformconfig.Duration("FETCH_TIMEOUT", 15*time.Second)
	if err != nil {
		return Config{}, err
	}
	return Config{
		HTTPAddr:     platformconfig.String("HTTP_ADDR", ":8081"),
		LogLevel:     platformconfig.String("LOG_LEVEL", "info"),
		FetchTimeout: timeout,
	}, nil
}
