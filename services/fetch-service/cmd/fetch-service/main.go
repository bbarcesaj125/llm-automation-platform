package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/bbarcesaj125/llm-automation-platform/internal/platform/httpserver"
	"github.com/bbarcesaj125/llm-automation-platform/internal/platform/logging"
	"github.com/bbarcesaj125/llm-automation-platform/services/fetch-service/internal/adapters"
	fetchapi "github.com/bbarcesaj125/llm-automation-platform/services/fetch-service/internal/api"
	"github.com/bbarcesaj125/llm-automation-platform/services/fetch-service/internal/config"
	"github.com/bbarcesaj125/llm-automation-platform/services/fetch-service/internal/service"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("load config", "service", "fetch-service", "error", err)
		os.Exit(1)
	}
	logger := logging.New("fetch-service", cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	fetcher := adapters.NewRSSFetcher(cfg.FetchTimeout, 0)
	svc := service.New(fetcher)
	apiHandler := fetchapi.NewHandler(svc, logger)

	handler := httpserver.NewHandlerWithRoutes("fetch-service", logger, nil, apiHandler.Register)
	if err := httpserver.Run(ctx, cfg.HTTPAddr, handler, logger); err != nil {
		logger.Error("http server stopped with error", "error", err)
		os.Exit(1)
	}
}
