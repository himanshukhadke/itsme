package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/personal-document-ai/internal/api/middleware"
	"github.com/personal-document-ai/internal/config"
	"github.com/personal-document-ai/internal/database"
)

type SettingsHandler struct {
	store *database.Store
	cfg   *config.Config
}

func NewSettingsHandler(store *database.Store, cfg *config.Config) *SettingsHandler {
	return &SettingsHandler{store: store, cfg: cfg}
}

type settingsResponse struct {
	LLMModel          string `json:"llm_model"`
	EmbeddingModel    string `json:"embedding_model"`
	ChunkSize         int    `json:"chunk_size"`
	ChunkOverlap      int    `json:"chunk_overlap"`
	TopK              int    `json:"top_k"`
	DriveConnected    bool   `json:"drive_connected"`
}

func (h *SettingsHandler) Get(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	conn, _ := h.store.GetDriveConnection(c.Request.Context(), userID)
	driveConnected := conn != nil

	c.JSON(http.StatusOK, settingsResponse{
		LLMModel:       h.cfg.LLM.LLMModel,
		EmbeddingModel: h.cfg.LLM.EmbeddingModel,
		ChunkSize:      h.cfg.RAG.ChunkSize,
		ChunkOverlap:   h.cfg.RAG.ChunkOverlap,
		TopK:           h.cfg.RAG.TopK,
		DriveConnected: driveConnected,
	})
}

func (h *SettingsHandler) Update(c *gin.Context) {
	// Settings are environment-driven; this endpoint documents current config
	// and returns 200 so clients can read them back.
	c.JSON(http.StatusOK, gin.H{"message": "settings are managed via environment variables; see .env.example"})
}
