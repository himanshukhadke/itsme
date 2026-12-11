package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	App      AppConfig
	Database DatabaseConfig
	Storage  StorageConfig
	LLM      LLMConfig
	RAG      RAGConfig
	Drive    DriveConfig
	Worker   WorkerConfig
	Auth     AuthConfig
	Log      LogConfig
}

type AppConfig struct {
	Name string
	Env  string
	Port int
	Host string
}

type DatabaseConfig struct {
	URL          string
	MaxOpenConns int
	MaxIdleConns int
}

type StorageConfig struct {
	Path          string
	MaxUploadSize int64 // bytes
}

type LLMConfig struct {
	// Ollama
	OllamaBaseURL   string
	LLMModel        string
	EmbeddingModel  string
	EmbeddingDims   int
	// OpenAI-compatible override (optional)
	OpenAIBaseURL       string
	OpenAIAPIKey        string
	OpenAILLMModel      string
	OpenAIEmbeddingModel string
}

type RAGConfig struct {
	ChunkSize           int
	ChunkOverlap        int
	TopK                int
	SimilarityThreshold float64
}

type DriveConfig struct {
	ClientID            string
	ClientSecret        string
	RedirectURL         string
	TokenEncryptionKey  string
}

type WorkerConfig struct {
	Concurrency  int
	PollInterval time.Duration
}

type AuthConfig struct {
	JWTSecret     string
	JWTExpiryHours int
}

type LogConfig struct {
	Level  string
	Format string
}

func Load() (*Config, error) {
	cfg := &Config{}

	cfg.App = AppConfig{
		Name: getEnv("APP_NAME", "personal-document-ai"),
		Env:  getEnv("APP_ENV", "development"),
		Port: getEnvInt("APP_PORT", 8080),
		Host: getEnv("APP_HOST", "0.0.0.0"),
	}

	cfg.Database = DatabaseConfig{
		URL:          requireEnv("DATABASE_URL"),
		MaxOpenConns: getEnvInt("DATABASE_MAX_OPEN_CONNS", 25),
		MaxIdleConns: getEnvInt("DATABASE_MAX_IDLE_CONNS", 5),
	}

	maxMB := int64(getEnvInt("MAX_UPLOAD_SIZE_MB", 50))
	cfg.Storage = StorageConfig{
		Path:          getEnv("STORAGE_PATH", "./data/documents"),
		MaxUploadSize: maxMB * 1024 * 1024,
	}

	cfg.LLM = LLMConfig{
		OllamaBaseURL:        getEnv("OLLAMA_BASE_URL", "http://localhost:11434"),
		LLMModel:             getEnv("LLM_MODEL", "qwen2.5:7b"),
		EmbeddingModel:       getEnv("EMBEDDING_MODEL", "snowflake-arctic-embed:137m"),
		EmbeddingDims:        getEnvInt("EMBEDDING_DIMENSIONS", 768),
		OpenAIBaseURL:        getEnv("OPENAI_BASE_URL", ""),
		OpenAIAPIKey:         getEnv("OPENAI_API_KEY", ""),
		OpenAILLMModel:       getEnv("OPENAI_LLM_MODEL", ""),
		OpenAIEmbeddingModel: getEnv("OPENAI_EMBEDDING_MODEL", ""),
	}

	threshold, _ := strconv.ParseFloat(getEnv("SIMILARITY_THRESHOLD", "0.3"), 64)
	cfg.RAG = RAGConfig{
		ChunkSize:           getEnvInt("CHUNK_SIZE", 512),
		ChunkOverlap:        getEnvInt("CHUNK_OVERLAP", 64),
		TopK:                getEnvInt("TOP_K_RESULTS", 5),
		SimilarityThreshold: threshold,
	}

	cfg.Drive = DriveConfig{
		ClientID:           getEnv("GOOGLE_CLIENT_ID", ""),
		ClientSecret:       getEnv("GOOGLE_CLIENT_SECRET", ""),
		RedirectURL:        getEnv("GOOGLE_REDIRECT_URL", "http://localhost:8080/api/v1/drive/callback"),
		TokenEncryptionKey: getEnv("GOOGLE_TOKEN_ENCRYPTION_KEY", ""),
	}

	pollSecs := getEnvInt("WORKER_POLL_INTERVAL_SECONDS", 5)
	cfg.Worker = WorkerConfig{
		Concurrency:  getEnvInt("WORKER_CONCURRENCY", 3),
		PollInterval: time.Duration(pollSecs) * time.Second,
	}

	jwtSecret := requireEnv("JWT_SECRET")
	cfg.Auth = AuthConfig{
		JWTSecret:      jwtSecret,
		JWTExpiryHours: getEnvInt("JWT_EXPIRY_HOURS", 24),
	}

	cfg.Log = LogConfig{
		Level:  getEnv("LOG_LEVEL", "info"),
		Format: getEnv("LOG_FORMAT", "json"),
	}

	return cfg, nil
}

func (c *Config) Address() string {
	return fmt.Sprintf("%s:%d", c.App.Host, c.App.Port)
}

// UseOpenAI returns true if an OpenAI-compatible provider is configured.
func (c *Config) UseOpenAI() bool {
	return c.LLM.OpenAIBaseURL != "" && c.LLM.OpenAIAPIKey != ""
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return strings.TrimSpace(v)
	}
	return def
}

func getEnvInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return i
		}
	}
	return def
}

func requireEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		// Return a placeholder; actual validation at startup will catch this.
		return ""
	}
	return strings.TrimSpace(v)
}
