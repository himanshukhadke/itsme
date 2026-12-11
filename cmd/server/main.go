package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/joho/godotenv"
	"github.com/personal-document-ai/internal/api/handlers"
	"github.com/personal-document-ai/internal/api/routes"
	"github.com/personal-document-ai/internal/config"
	"github.com/personal-document-ai/internal/database"
	"github.com/personal-document-ai/internal/document/chunker"
	"github.com/personal-document-ai/internal/document/parser"
	"github.com/personal-document-ai/internal/document/processor"
	"github.com/personal-document-ai/internal/drive"
	"github.com/personal-document-ai/internal/embedding"
	"github.com/personal-document-ai/internal/llm"
	"github.com/personal-document-ai/internal/rag/pipeline"
	"github.com/personal-document-ai/internal/rag/retriever"
	"github.com/personal-document-ai/internal/storage"
	"github.com/personal-document-ai/internal/worker"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

func main() {
	// Load .env if present (dev convenience)
	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}

	// Logger
	logger := buildLogger(cfg)

	// Fail fast on missing required config
	if cfg.Auth.JWTSecret == "" {
		logger.Fatal().Msg("JWT_SECRET is required")
	}
	if cfg.Database.URL == "" {
		logger.Fatal().Msg("DATABASE_URL is required")
	}

	// Database
	ctx := context.Background()
	pool, err := database.NewPool(ctx, cfg)
	if err != nil {
		logger.Fatal().Err(err).Msg("database connection failed")
	}
	defer pool.Close()
	logger.Info().Msg("database connected")

	// Migrations
	migrationsPath := getEnvOrDefault("MIGRATIONS_PATH", "./migrations")
	if err := database.RunMigrations(cfg.Database.URL, migrationsPath); err != nil {
		logger.Fatal().Err(err).Msg("migrations failed")
	}
	logger.Info().Msg("migrations applied")

	store := database.NewStore(pool)

	// Storage
	stor, err := storage.NewLocalStorage(cfg.Storage.Path)
	if err != nil {
		logger.Fatal().Err(err).Msg("storage init failed")
	}

	// Embedding & LLM clients
	var embedder embedding.Embedder
	var llmClient llm.LLM
	if cfg.UseOpenAI() {
		embedder = embedding.NewOpenAIEmbedder(
			cfg.LLM.OpenAIBaseURL, cfg.LLM.OpenAIAPIKey,
			cfg.LLM.OpenAIEmbeddingModel, cfg.LLM.EmbeddingDims,
		)
		llmClient = llm.NewOpenAILLM(cfg.LLM.OpenAIBaseURL, cfg.LLM.OpenAIAPIKey, cfg.LLM.OpenAILLMModel)
		logger.Info().Str("provider", "openai-compatible").Msg("LLM configured")
	} else {
		embedder = embedding.NewOllamaEmbedder(cfg.LLM.OllamaBaseURL, cfg.LLM.EmbeddingModel, cfg.LLM.EmbeddingDims)
		llmClient = llm.NewOllamaLLM(cfg.LLM.OllamaBaseURL, cfg.LLM.LLMModel)
		logger.Info().Str("provider", "ollama").Str("llm", cfg.LLM.LLMModel).
			Str("embedding", cfg.LLM.EmbeddingModel).Msg("LLM configured")
	}

	// Document pipeline
	docParser := parser.New()
	docChunker := chunker.New(cfg.RAG.ChunkSize, cfg.RAG.ChunkOverlap)
	docProcessor := processor.New(store, docParser, docChunker, embedder, logger)

	// RAG pipeline
	ret := retriever.New(store, embedder, cfg.RAG.TopK, cfg.RAG.SimilarityThreshold)
	ragPipeline := pipeline.New(ret, llmClient, logger)

	// Drive service
	driveSvc := drive.New(cfg, store, logger)

	// Job queue channel (buffered)
	jobQueue := make(chan uuid.UUID, 100)

	// Handlers
	healthH := handlers.NewHealthHandler()
	authH := handlers.NewAuthHandler(store, cfg)
	docsH := handlers.NewDocumentHandler(store, stor, cfg, logger, jobQueue)
	chatH := handlers.NewChatHandler(ragPipeline, store)
	driveH := handlers.NewDriveHandler(driveSvc, store, stor, cfg, logger, jobQueue)
	settingsH := handlers.NewSettingsHandler(store, cfg)

	// Gin router
	if cfg.App.Env == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	engine := gin.New()
	routes.Setup(engine, cfg, logger, healthH, authH, docsH, chatH, driveH, settingsH)

	// Worker
	wkr := worker.New(store, docProcessor, cfg, logger, jobQueue)
	workerCtx, cancelWorker := context.WithCancel(ctx)
	go wkr.Run(workerCtx)

	// HTTP server
	srv := &http.Server{
		Addr:         cfg.Address(),
		Handler:      engine,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 300 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	go func() {
		logger.Info().Str("addr", cfg.Address()).Msg("server starting")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatal().Err(err).Msg("server error")
		}
	}()

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info().Msg("shutting down")
	cancelWorker()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error().Err(err).Msg("shutdown error")
	}
	logger.Info().Msg("server stopped")
}

func getEnvOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func buildLogger(cfg *config.Config) zerolog.Logger {
	zerolog.TimeFieldFormat = zerolog.TimeFormatUnix
	level, err := zerolog.ParseLevel(cfg.Log.Level)
	if err != nil {
		level = zerolog.InfoLevel
	}
	zerolog.SetGlobalLevel(level)

	if cfg.Log.Format == "console" {
		return log.Output(zerolog.ConsoleWriter{Out: os.Stderr}).With().Timestamp().Logger()
	}
	return zerolog.New(os.Stderr).With().Timestamp().Logger()
}
