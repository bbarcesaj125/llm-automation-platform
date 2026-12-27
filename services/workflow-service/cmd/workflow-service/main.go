package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bbarcesaj125/llm-automation-platform/internal/platform/httpserver"
	"github.com/bbarcesaj125/llm-automation-platform/internal/platform/logging"
	workflowapi "github.com/bbarcesaj125/llm-automation-platform/services/workflow-service/internal/api"
	"github.com/bbarcesaj125/llm-automation-platform/services/workflow-service/internal/config"
	"github.com/bbarcesaj125/llm-automation-platform/services/workflow-service/internal/repository"
	"github.com/bbarcesaj125/llm-automation-platform/services/workflow-service/internal/service"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("load config", "service", "workflow-service", "error", err)
		os.Exit(1)
	}
	logger := logging.New("workflow-service", cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("create database pool", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	err = pool.Ping(pingCtx)
	cancel()
	if err != nil {
		logger.Error("ping database", "error", err)
		os.Exit(1)
	}

	if err := repository.Migrate(ctx, pool); err != nil {
		logger.Error("apply database migrations", "error", err)
		os.Exit(1)
	}

	store := repository.NewPostgres(pool)
	svc := service.New(store)
	apiHandler := workflowapi.NewHandler(svc, logger, cfg.MaxRequestBodyBytes)

	ready := func(ctx context.Context) error {
		pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		return pool.Ping(pingCtx)
	}

	handler := httpserver.NewHandlerWithRoutes("workflow-service", logger, ready, apiHandler.Register)
	if err := httpserver.Run(ctx, cfg.HTTPAddr, handler, logger); err != nil {
		logger.Error("http server stopped with error", "error", err)
		os.Exit(1)
	}
}
