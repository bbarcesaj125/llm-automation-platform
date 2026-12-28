package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/bbarcesaj125/llm-automation-platform/internal/platform/httpserver"
	"github.com/bbarcesaj125/llm-automation-platform/internal/platform/logging"
	"github.com/bbarcesaj125/llm-automation-platform/services/newsletter-service/internal/adapters"
	newsletterapi "github.com/bbarcesaj125/llm-automation-platform/services/newsletter-service/internal/api"
	"github.com/bbarcesaj125/llm-automation-platform/services/newsletter-service/internal/config"
	"github.com/bbarcesaj125/llm-automation-platform/services/newsletter-service/internal/service"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("load config", "service", "newsletter-service", "error", err)
		os.Exit(1)
	}
	logger := logging.New("newsletter-service", cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	renderer, err := adapters.NewTemplateRenderer(cfg.PreviewURL)
	if err != nil {
		logger.Error("init newsletter renderer", "error", err)
		os.Exit(1)
	}
	sender := adapters.NewSMTPClient(
		cfg.SMTPHost,
		cfg.SMTPPort,
		cfg.SMTPTLSMode,
		cfg.SMTPUsername,
		cfg.SMTPPassword,
		cfg.SMTPFrom,
		cfg.SMTPFromName,
		cfg.SMTPTimeout,
	)
	svc := service.New(renderer, sender)
	apiHandler := newsletterapi.NewHandler(svc, logger)

	handler := httpserver.NewHandlerWithRoutes("newsletter-service", logger, nil, apiHandler.Register)
	if err := httpserver.Run(ctx, cfg.HTTPAddr, handler, logger); err != nil {
		logger.Error("http server stopped with error", "error", err)
		os.Exit(1)
	}
}
