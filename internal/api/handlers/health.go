package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// HealthHandler returns service health.
type HealthHandler struct{}

func NewHealthHandler() *HealthHandler { return &HealthHandler{} }

func (h *HealthHandler) Health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
