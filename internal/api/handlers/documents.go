package handlers

import (
	"fmt"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/personal-document-ai/internal/api/middleware"
	"github.com/personal-document-ai/internal/config"
	"github.com/personal-document-ai/internal/database"
	"github.com/personal-document-ai/internal/document/processor"
	"github.com/personal-document-ai/internal/models"
	"github.com/personal-document-ai/internal/storage"
	"github.com/rs/zerolog"
)

var allowedMIMETypes = map[string]bool{
	"application/pdf": true,
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document": true,
	"application/msword": true,
	"text/plain":          true,
	"text/csv":            true,
	"application/csv":     true,
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet": true,
	"application/vnd.ms-excel": true,
}

var allowedExtensions = map[string]string{
	".pdf":  "application/pdf",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".doc":  "application/msword",
	".txt":  "text/plain",
	".csv":  "text/csv",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
}

// DocumentHandler handles document CRUD and upload.
type DocumentHandler struct {
	store    *database.Store
	storage  *storage.LocalStorage
	cfg      *config.Config
	log      zerolog.Logger
	jobQueue chan<- uuid.UUID
}

func NewDocumentHandler(
	store *database.Store,
	stor *storage.LocalStorage,
	cfg *config.Config,
	log zerolog.Logger,
	jobQueue chan<- uuid.UUID,
) *DocumentHandler {
	return &DocumentHandler{
		store:    store,
		storage:  stor,
		cfg:      cfg,
		log:      log,
		jobQueue: jobQueue,
	}
}

func (h *DocumentHandler) Upload(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	if err := c.Request.ParseMultipartForm(h.cfg.Storage.MaxUploadSize); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file too large or invalid form"})
		return
	}

	file, header, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file field required"})
		return
	}
	defer file.Close()

	if err := validateUpload(header, h.cfg.Storage.MaxUploadSize); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	mimeType := detectMIME(header)

	// Read optional folder name from form field
	folderName := sanitizeFolderName(c.PostForm("folder"))

	storagePath, err := h.storage.Save(userID, header.Filename, file)
	if err != nil {
		h.log.Error().Err(err).Msg("storage save failed")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to store file"})
		return
	}

	hash, err := processor.HashFile(storagePath)
	if err != nil {
		h.log.Warn().Err(err).Msg("hash failed")
	}

	if hash != "" {
		existing, _ := h.store.GetDocumentByContentHash(c.Request.Context(), hash, userID)
		if existing != nil {
			h.storage.Delete(storagePath) //nolint:errcheck
			c.JSON(http.StatusConflict, gin.H{
				"error":       "duplicate document",
				"document_id": existing.ID,
			})
			return
		}
	}

	doc := &models.Document{
		UserID:       userID,
		Filename:     processor.SanitizeFilename(header.Filename),
		OriginalName: header.Filename,
		MimeType:     mimeType,
		SizeBytes:    header.Size,
		StoragePath:  storagePath,
		Status:       models.StatusPending,
		ContentHash:  hash,
		FolderName:   folderName,
	}

	if err := h.store.CreateDocument(c.Request.Context(), doc); err != nil {
		h.storage.Delete(storagePath) //nolint:errcheck
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to record document"})
		return
	}

	job, err := h.store.CreateProcessingJob(c.Request.Context(), doc.ID, userID)
	if err != nil {
		h.log.Warn().Err(err).Msg("failed to create processing job")
	} else {
		select {
		case h.jobQueue <- job.DocumentID:
		default:
		}
	}

	c.JSON(http.StatusAccepted, gin.H{
		"document_id": doc.ID,
		"filename":    doc.OriginalName,
		"folder":      doc.FolderName,
		"status":      doc.Status,
		"message":     "document upload accepted; indexing started in background",
	})
}

func (h *DocumentHandler) List(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	docs, err := h.store.ListDocuments(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
		return
	}
	if docs == nil {
		docs = []models.Document{}
	}
	c.JSON(http.StatusOK, gin.H{"documents": docs, "count": len(docs)})
}

func (h *DocumentHandler) ListFolders(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	folders, err := h.store.ListFolders(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
		return
	}
	if folders == nil {
		folders = []string{}
	}
	c.JSON(http.StatusOK, gin.H{"folders": folders})
}

func (h *DocumentHandler) Get(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	docID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid document id"})
		return
	}

	doc, err := h.store.GetDocument(c.Request.Context(), docID, userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
		return
	}
	if doc == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "document not found"})
		return
	}
	c.JSON(http.StatusOK, doc)
}

func (h *DocumentHandler) Delete(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	docID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid document id"})
		return
	}

	doc, err := h.store.GetDocument(c.Request.Context(), docID, userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
		return
	}
	if doc == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "document not found"})
		return
	}

	if err := h.store.DeleteChunksByDocument(c.Request.Context(), docID); err != nil {
		h.log.Warn().Err(err).Msg("delete chunks failed")
	}

	if err := h.store.DeleteDocument(c.Request.Context(), docID, userID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete document"})
		return
	}

	if err := h.storage.Delete(doc.StoragePath); err != nil {
		h.log.Warn().Err(err).Str("path", doc.StoragePath).Msg("storage delete failed")
	}

	c.JSON(http.StatusOK, gin.H{"message": "document deleted"})
}

func (h *DocumentHandler) Reindex(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	docID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid document id"})
		return
	}

	doc, err := h.store.GetDocument(c.Request.Context(), docID, userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
		return
	}
	if doc == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "document not found"})
		return
	}

	if err := h.store.UpdateDocumentStatus(c.Request.Context(), docID, models.StatusPending, ""); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to reset document status"})
		return
	}

	job, err := h.store.CreateProcessingJob(c.Request.Context(), docID, userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create reindex job"})
		return
	}
	select {
	case h.jobQueue <- job.DocumentID:
	default:
	}

	c.JSON(http.StatusAccepted, gin.H{
		"document_id": docID,
		"message":     "reindex started",
	})
}

func validateUpload(header *multipart.FileHeader, maxSize int64) error {
	if header.Size > maxSize {
		return fmt.Errorf("file too large (max %dMB)", maxSize/(1024*1024))
	}
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if _, ok := allowedExtensions[ext]; !ok {
		return fmt.Errorf("unsupported file type: %s", ext)
	}
	return nil
}

func detectMIME(header *multipart.FileHeader) string {
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if mime, ok := allowedExtensions[ext]; ok {
		return mime
	}
	ct := header.Header.Get("Content-Type")
	if allowedMIMETypes[ct] {
		return ct
	}
	return "application/octet-stream"
}

// sanitizeFolderName strips path separators and trims whitespace.
func sanitizeFolderName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.ReplaceAll(name, "/", "")
	name = strings.ReplaceAll(name, "\\", "")
	if len(name) > 200 {
		name = name[:200]
	}
	return name
}
