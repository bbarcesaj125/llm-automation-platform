package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/bbarcesaj125/llm-automation-platform/internal/platform/httpserver"
	"github.com/bbarcesaj125/llm-automation-platform/internal/platform/logging"
	"github.com/bbarcesaj125/llm-automation-platform/services/newsletter-service/internal/config"
)

func main() {
	cfg := config.Load()
	logger := logging.New("newsletter-service", cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	handler := httpserver.NewHandler("newsletter-service", logger, nil)
	if err := httpserver.Run(ctx, cfg.HTTPAddr, handler, logger); err != nil {
		logger.Error("http server stopped with error", "error", err)
		os.Exit(1)
	}
}
