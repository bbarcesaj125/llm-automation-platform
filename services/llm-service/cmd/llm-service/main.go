package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/bbarcesaj125/llm-automation-platform/internal/platform/httpserver"
	"github.com/bbarcesaj125/llm-automation-platform/internal/platform/logging"
	"github.com/bbarcesaj125/llm-automation-platform/services/llm-service/internal/adapters"
	llmapi "github.com/bbarcesaj125/llm-automation-platform/services/llm-service/internal/api"
	"github.com/bbarcesaj125/llm-automation-platform/services/llm-service/internal/config"
	"github.com/bbarcesaj125/llm-automation-platform/services/llm-service/internal/service"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("load config", "service", "llm-service", "error", err)
		os.Exit(1)
	}
	logger := logging.New("llm-service", cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	promptLoader := adapters.NewFilePromptLoader(cfg.PromptsDir)
	provider := adapters.NewOpenRouter(cfg.OpenRouterAPIKey, cfg.OpenRouterBaseURL, cfg.LLMModel, cfg.LLMTimeout)
	svc := service.New(provider, promptLoader)
	apiHandler := llmapi.NewHandler(svc, logger)

	logger.Info("llm provider configured",
		"provider", "openrouter",
		"model", cfg.LLMModel,
		"prompts_dir", cfg.PromptsDir,
	)

	handler := httpserver.NewHandlerWithRoutes("llm-service", logger, nil, apiHandler.Register)
	options := httpserver.DefaultOptions()
	options.WriteTimeout = cfg.LLMTimeout + 10*time.Second
	if err := httpserver.RunWithOptions(ctx, cfg.HTTPAddr, handler, logger, options); err != nil {
		logger.Error("http server stopped with error", "error", err)
		os.Exit(1)
	}
}
