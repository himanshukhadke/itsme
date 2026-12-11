package routes

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/personal-document-ai/internal/api/handlers"
	"github.com/personal-document-ai/internal/api/middleware"
	"github.com/personal-document-ai/internal/config"
	webui "github.com/personal-document-ai/web"
	"github.com/rs/zerolog"
)

// Setup wires all routes into the Gin engine.
func Setup(
	engine *gin.Engine,
	cfg *config.Config,
	log zerolog.Logger,
	health *handlers.HealthHandler,
	auth *handlers.AuthHandler,
	docs *handlers.DocumentHandler,
	chat *handlers.ChatHandler,
	drive *handlers.DriveHandler,
	settings *handlers.SettingsHandler,
) {
	engine.Use(middleware.RequestLogger(log))
	engine.Use(middleware.Recovery(log))

	// Web UI (public)
	engine.GET("/", func(c *gin.Context) {
		c.Data(http.StatusOK, "text/html; charset=utf-8", webui.IndexHTML)
	})

	// Health (public)
	engine.GET("/health", health.Health)

	// Auth (public)
	authGroup := engine.Group("/api/v1/auth")
	{
		authGroup.POST("/register", auth.Register)
		authGroup.POST("/login", auth.Login)
	}

	// Drive OAuth endpoints (public — browser navigates to these directly, no JWT header)
	engine.GET("/api/v1/drive/connect", drive.Connect)
	engine.GET("/api/v1/drive/callback", drive.Callback)

	// Protected routes
	api := engine.Group("/api/v1")
	api.Use(middleware.Auth(cfg.Auth.JWTSecret))

	// Documents
	docGroup := api.Group("/documents")
	{
		docGroup.POST("/upload", docs.Upload)
		docGroup.GET("", docs.List)
		docGroup.GET("/folders", docs.ListFolders)
		docGroup.GET("/:id", docs.Get)
		docGroup.DELETE("/:id", docs.Delete)
		docGroup.POST("/:id/reindex", docs.Reindex)
	}

	// Chat / Q&A
	chatGroup := api.Group("/chat")
	{
		chatGroup.POST("/ask", chat.Ask)
		chatGroup.GET("/history", chat.History)
		chatGroup.GET("/sessions", chat.ListSessions)
		chatGroup.DELETE("/sessions/:id", chat.DeleteSession)
		chatGroup.PATCH("/sessions/:id/title", chat.RenameSession)
		chatGroup.GET("/sessions/:id/messages", chat.GetSessionMessages)
	}

	// Drive (protected — sync/status/disconnect require auth header)
	driveGroup := api.Group("/drive")
	{
		driveGroup.POST("/sync", drive.Sync)
		driveGroup.GET("/status", drive.Status)
		driveGroup.POST("/disconnect", drive.Disconnect)
	}

	// Settings
	settingsGroup := api.Group("/settings")
	{
		settingsGroup.GET("", settings.Get)
		settingsGroup.PUT("", settings.Update)
	}
}
