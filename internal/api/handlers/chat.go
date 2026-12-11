package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/personal-document-ai/internal/api/middleware"
	"github.com/personal-document-ai/internal/database"
	"github.com/personal-document-ai/internal/models"
	"github.com/personal-document-ai/internal/rag/pipeline"
)

// ChatHandler handles question-answering requests.
type ChatHandler struct {
	pipeline *pipeline.Pipeline
	store    *database.Store
}

func NewChatHandler(p *pipeline.Pipeline, store *database.Store) *ChatHandler {
	return &ChatHandler{pipeline: p, store: store}
}

func (h *ChatHandler) Ask(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	var req models.AskRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	resp, err := h.pipeline.Answer(c.Request.Context(), userID, req.Question)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to process question: " + err.Error()})
		return
	}

	// Persist both messages (best-effort; don't fail the response on DB errors)
	sourcesJSON, _ := json.Marshal(resp.Sources)
	h.store.SaveChatMessage(c.Request.Context(), &models.ChatMessage{ //nolint:errcheck
		UserID:      userID,
		Role:        "user",
		Content:     req.Question,
		SourcesJSON: "[]",
	})
	h.store.SaveChatMessage(c.Request.Context(), &models.ChatMessage{ //nolint:errcheck
		UserID:      userID,
		Role:        "assistant",
		Content:     resp.Answer,
		SourcesJSON: string(sourcesJSON),
	})

	c.JSON(http.StatusOK, resp)
}

func (h *ChatHandler) History(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	limitStr := c.DefaultQuery("limit", "50")
	limit, err := strconv.Atoi(limitStr)
	if err != nil || limit <= 0 || limit > 500 {
		limit = 50
	}

	messages, err := h.store.GetChatHistory(c.Request.Context(), userID, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
		return
	}
	if messages == nil {
		messages = []models.ChatMessage{}
	}
	c.JSON(http.StatusOK, gin.H{"messages": messages, "count": len(messages)})
}
