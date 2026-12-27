package config

import platformconfig "github.com/bbarcesaj125/llm-automation-platform/internal/platform/config"

type Config struct {
	HTTPAddr    string
	LogLevel    string
	DatabaseURL string
}

func Load() (Config, error) {
	databaseURL, err := platformconfig.Required("DATABASE_URL")
	if err != nil {
		return Config{}, err
	}
	return Config{
		HTTPAddr:    platformconfig.String("HTTP_ADDR", ":8080"),
		LogLevel:    platformconfig.String("LOG_LEVEL", "info"),
		DatabaseURL: databaseURL,
	}, nil
}
