package config

import (
	"fmt"
	"os"
	"strings"
)

// String returns the trimmed environment value, or fallback when unset or empty.
func String(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

// Required returns the trimmed environment value, or an error when unset or empty.
func Required(key string) (string, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return "", fmt.Errorf("%s is required", key)
	}
	return value, nil
}
