package handlers

import (
	"context"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/personal-document-ai/internal/api/middleware"
	"github.com/personal-document-ai/internal/config"
	"github.com/personal-document-ai/internal/database"
	"github.com/personal-document-ai/internal/document/processor"
	driveService "github.com/personal-document-ai/internal/drive"
	"github.com/personal-document-ai/internal/models"
	"github.com/personal-document-ai/internal/storage"
	"github.com/rs/zerolog"
)

// DriveHandler manages Google Drive OAuth and sync.
type DriveHandler struct {
	drive    *driveService.Service
	store    *database.Store
	storage  *storage.LocalStorage
	cfg      *config.Config
	log      zerolog.Logger
	jobQueue chan<- uuid.UUID
}

func NewDriveHandler(
	drv *driveService.Service,
	store *database.Store,
	stor *storage.LocalStorage,
	cfg *config.Config,
	log zerolog.Logger,
	jobQueue chan<- uuid.UUID,
) *DriveHandler {
	return &DriveHandler{
		drive:    drv,
		store:    store,
		storage:  stor,
		cfg:      cfg,
		log:      log,
		jobQueue: jobQueue,
	}
}

func (h *DriveHandler) Connect(c *gin.Context) {
	if h.cfg.Drive.ClientID == "" {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Google Drive not configured. Set GOOGLE_CLIENT_ID and GOOGLE_CLIENT_SECRET in .env"})
		return
	}

	// Accept token from query param (browser navigation can't send headers)
	tokenStr := c.Query("token")
	if tokenStr == "" {
		// Also try Authorization header as fallback
		auth := c.GetHeader("Authorization")
		parts := strings.SplitN(auth, " ", 2)
		if len(parts) == 2 {
			tokenStr = parts[1]
		}
	}
	if tokenStr == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "token required"})
		return
	}

	claims := &middleware.Claims{}
	token, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, jwt.ErrSignatureInvalid
		}
		return []byte(h.cfg.Auth.JWTSecret), nil
	})
	if err != nil || !token.Valid {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired token"})
		return
	}

	state := driveService.EncodeState(claims.UserID)
	url := h.drive.AuthURL(state)
	c.Redirect(http.StatusTemporaryRedirect, url)
}

func (h *DriveHandler) Callback(c *gin.Context) {
	code := c.Query("code")
	state := c.Query("state")

	if code == "" || state == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing code or state"})
		return
	}

	userID, err := driveService.DecodeState(state)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid state: " + err.Error()})
		return
	}

	if err := h.drive.ExchangeCode(c.Request.Context(), userID, code); err != nil {
		h.log.Error().Err(err).Msg("oauth exchange failed")
		c.Redirect(http.StatusTemporaryRedirect, "/?drive=error")
		return
	}

	c.Redirect(http.StatusTemporaryRedirect, "/?drive=connected")
}

func (h *DriveHandler) Sync(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	go h.runSync(userID)
	c.JSON(http.StatusAccepted, gin.H{"message": "Drive sync started"})
}

func (h *DriveHandler) runSync(userID uuid.UUID) {
	ctx := context.Background()
	log := h.log.With().Str("user_id", userID.String()).Logger()

	h.store.UpdateDriveSync(ctx, userID, "syncing") //nolint:errcheck

	files, err := h.drive.ListNewFiles(ctx, userID)
	if err != nil {
		log.Error().Err(err).Msg("list drive files failed")
		h.store.UpdateDriveSync(ctx, userID, "error") //nolint:errcheck
		return
	}

	imported := 0
	for _, f := range files {
		if err := h.syncFile(ctx, userID, f); err != nil {
			log.Warn().Err(err).Str("file", f.Name).Msg("sync file failed")
			continue
		}
		imported++
	}

	log.Info().Int("imported", imported).Int("total", len(files)).Msg("drive sync complete")
	h.store.UpdateDriveSync(ctx, userID, "idle") //nolint:errcheck
}

func (h *DriveHandler) syncFile(ctx context.Context, userID uuid.UUID, f driveService.SyncableFile) error {
	existing, err := h.store.GetDocumentByDriveFileID(ctx, f.ID, userID)
	if err != nil {
		return err
	}
	if existing != nil && existing.DriveModTime != nil && !existing.DriveModTime.Before(f.ModTime) {
		return nil // unchanged
	}

	tmpPath, err := h.drive.DownloadFile(ctx, userID, f.ID)
	if err != nil {
		return err
	}
	defer os.Remove(tmpPath)

	file, err := os.Open(tmpPath)
	if err != nil {
		return err
	}
	defer file.Close()

	storagePath, err := h.storage.Save(userID, f.Name, file)
	if err != nil {
		return err
	}

	hash, _ := processor.HashFile(storagePath)
	modTime := f.ModTime

	if existing != nil {
		h.store.UpdateDocumentStatus(ctx, existing.ID, models.StatusPending, "") //nolint:errcheck
		h.store.UpdateDocumentDriveModTime(ctx, existing.ID, modTime)            //nolint:errcheck
		job, _ := h.store.CreateProcessingJob(ctx, existing.ID, userID)
		if job != nil {
			select {
			case h.jobQueue <- job.DocumentID:
			default:
			}
		}
		return nil
	}

	doc := &models.Document{
		UserID:       userID,
		Filename:     processor.SanitizeFilename(f.Name),
		OriginalName: f.Name,
		MimeType:     f.MimeType,
		SizeBytes:    f.Size,
		StoragePath:  storagePath,
		Status:       models.StatusPending,
		ContentHash:  hash,
		DriveFileID:  f.ID,
		DriveModTime: &modTime,
	}
	if err := h.store.CreateDocument(ctx, doc); err != nil {
		h.storage.Delete(storagePath) //nolint:errcheck
		return err
	}
	job, _ := h.store.CreateProcessingJob(ctx, doc.ID, userID)
	if job != nil {
		select {
		case h.jobQueue <- job.DocumentID:
		default:
		}
	}
	return nil
}

func (h *DriveHandler) Status(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	status, err := h.drive.GetStatus(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
		return
	}
	c.JSON(http.StatusOK, status)
}

func (h *DriveHandler) Disconnect(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	if err := h.store.DeleteDriveConnection(c.Request.Context(), userID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to disconnect"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Google Drive disconnected"})
}
