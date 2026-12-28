package config

import (
	"fmt"
	"net/mail"
	"strconv"
	"strings"
	"time"

	platformconfig "github.com/bbarcesaj125/llm-automation-platform/internal/platform/config"
)

type Config struct {
	HTTPAddr     string
	LogLevel     string
	SMTPHost     string
	SMTPPort     int
	SMTPTLSMode  string
	SMTPUsername string
	SMTPPassword string
	SMTPFrom     string
	SMTPFromName string
	SMTPTimeout  time.Duration
	PreviewURL   string
}

func Load() (Config, error) {
	username, err := platformconfig.Required("SMTP_USERNAME")
	if err != nil {
		return Config{}, err
	}
	password, err := platformconfig.Required("SMTP_PASSWORD")
	if err != nil {
		return Config{}, err
	}
	timeout, err := platformconfig.Duration("SMTP_TIMEOUT", 30*time.Second)
	if err != nil {
		return Config{}, err
	}
	portRaw := platformconfig.String("SMTP_PORT", "587")
	port, err := strconv.Atoi(portRaw)
	if err != nil || port <= 0 || port > 65535 {
		return Config{}, fmt.Errorf("SMTP_PORT must be a valid port")
	}
	tlsMode := platformconfig.String("SMTP_TLS_MODE", "starttls")
	if tlsMode != "starttls" && tlsMode != "tls" {
		return Config{}, fmt.Errorf("SMTP_TLS_MODE must be starttls or tls")
	}
	from := platformconfig.String("SMTP_FROM", username)
	parsedFrom, err := mail.ParseAddress(from)
	if err != nil || parsedFrom.Address != from || strings.ContainsAny(from, "\r\n") {
		return Config{}, fmt.Errorf("SMTP_FROM must be a valid email address")
	}
	fromName := platformconfig.String("SMTP_FROM_NAME", "")
	if strings.ContainsAny(fromName, "\r\n") {
		return Config{}, fmt.Errorf("SMTP_FROM_NAME must not contain newlines")
	}
	return Config{
		HTTPAddr:     platformconfig.String("HTTP_ADDR", ":8083"),
		LogLevel:     platformconfig.String("LOG_LEVEL", "info"),
		SMTPHost:     platformconfig.String("SMTP_HOST", "smtp-mail.outlook.com"),
		SMTPPort:     port,
		SMTPTLSMode:  tlsMode,
		SMTPUsername: username,
		SMTPPassword: password,
		SMTPFrom:     from,
		SMTPFromName: fromName,
		SMTPTimeout:  timeout,
		PreviewURL:   platformconfig.String("NEWSLETTER_PREVIEW_URL", "https://automation.youssef.here/v1/newsletter/latest"),
	}, nil
}
