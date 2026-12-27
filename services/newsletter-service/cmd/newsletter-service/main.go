package main

import (
	"context"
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
	cfg := config.Load()
	logger := logging.New("newsletter-service", cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	renderer, err := adapters.NewTemplateRenderer()
	if err != nil {
		logger.Error("init newsletter renderer", "error", err)
		os.Exit(1)
	}
	svc := service.New(renderer)
	apiHandler := newsletterapi.NewHandler(svc, logger)

	handler := httpserver.NewHandlerWithRoutes("newsletter-service", logger, nil, apiHandler.Register)
	if err := httpserver.Run(ctx, cfg.HTTPAddr, handler, logger); err != nil {
		logger.Error("http server stopped with error", "error", err)
		os.Exit(1)
	}
}
