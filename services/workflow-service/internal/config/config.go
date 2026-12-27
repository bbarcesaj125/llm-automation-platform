package config

import (
	"fmt"
	"strconv"

	platformconfig "github.com/bbarcesaj125/llm-automation-platform/internal/platform/config"
)

type Config struct {
	HTTPAddr            string
	LogLevel            string
	DatabaseURL         string
	MaxRequestBodyBytes int64
}

func Load() (Config, error) {
	databaseURL, err := platformconfig.Required("DATABASE_URL")
	if err != nil {
		return Config{}, err
	}
	maxRequestBodyBytes := int64(10 << 20)
	if raw := platformconfig.String("MAX_REQUEST_BODY_BYTES", ""); raw != "" {
		parsed, parseErr := strconv.ParseInt(raw, 10, 64)
		if parseErr != nil || parsed <= 0 {
			return Config{}, fmt.Errorf("MAX_REQUEST_BODY_BYTES must be a positive integer")
		}
		maxRequestBodyBytes = parsed
	}
	return Config{
		HTTPAddr:            platformconfig.String("HTTP_ADDR", ":8080"),
		LogLevel:            platformconfig.String("LOG_LEVEL", "info"),
		DatabaseURL:         databaseURL,
		MaxRequestBodyBytes: maxRequestBodyBytes,
	}, nil
}
