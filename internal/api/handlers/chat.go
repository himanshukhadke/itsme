package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/personal-document-ai/internal/api/middleware"
	"github.com/personal-document-ai/internal/database"
	"github.com/personal-document-ai/internal/models"
	"github.com/personal-document-ai/internal/rag/pipeline"
)

// ChatHandler handles question-answering and session management.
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

	ctx := c.Request.Context()

	// Resolve or create session
	var session *models.ChatSession
	if req.SessionID != nil {
		s, err := h.store.GetChatSession(ctx, *req.SessionID, userID)
		if err != nil || s == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
			return
		}
		session = s
	} else {
		title := truncateTitle(req.Question, 80)
		s, err := h.store.CreateChatSession(ctx, userID, title, req.FolderName)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create session"})
			return
		}
		session = s
	}

	// Use folder from session (set at creation time) unless override provided
	folderName := session.FolderName
	if req.FolderName != "" {
		folderName = req.FolderName
	}

	resp, err := h.pipeline.Answer(ctx, userID, req.Question, folderName)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to process question: " + err.Error()})
		return
	}
	resp.SessionID = session.ID

	sourcesJSON, _ := json.Marshal(resp.Sources)
	h.store.SaveChatMessage(ctx, &models.ChatMessage{ //nolint:errcheck
		UserID:      userID,
		SessionID:   session.ID,
		Role:        "user",
		Content:     req.Question,
		SourcesJSON: "[]",
	})
	h.store.SaveChatMessage(ctx, &models.ChatMessage{ //nolint:errcheck
		UserID:      userID,
		SessionID:   session.ID,
		Role:        "assistant",
		Content:     resp.Answer,
		SourcesJSON: string(sourcesJSON),
	})
	h.store.UpdateChatSessionTimestamp(ctx, session.ID) //nolint:errcheck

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

func (h *ChatHandler) ListSessions(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	sessions, err := h.store.ListChatSessions(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
		return
	}
	if sessions == nil {
		sessions = []models.ChatSession{}
	}
	c.JSON(http.StatusOK, gin.H{"sessions": sessions})
}

func (h *ChatHandler) GetSessionMessages(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	sessID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid session id"})
		return
	}

	sess, err := h.store.GetChatSession(c.Request.Context(), sessID, userID)
	if err != nil || sess == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}

	messages, err := h.store.GetChatHistoryBySession(c.Request.Context(), sessID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
		return
	}
	if messages == nil {
		messages = []models.ChatMessage{}
	}
	c.JSON(http.StatusOK, gin.H{"session": sess, "messages": messages})
}

func (h *ChatHandler) DeleteSession(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	sessID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid session id"})
		return
	}

	if err := h.store.DeleteChatSession(c.Request.Context(), sessID, userID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete session"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "session deleted"})
}

func (h *ChatHandler) RenameSession(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	sessID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid session id"})
		return
	}

	var body struct {
		Title string `json:"title" binding:"required,min=1,max=500"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	sess, err := h.store.GetChatSession(c.Request.Context(), sessID, userID)
	if err != nil || sess == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}

	if err := h.store.UpdateChatSessionTitle(c.Request.Context(), sessID, body.Title); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to rename session"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "session renamed"})
}

func truncateTitle(s string, maxRunes int) string {
	s = s
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxRunes]) + "…"
}
