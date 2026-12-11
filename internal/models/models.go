package models

import (
	"time"

	"github.com/google/uuid"
)

type DocumentStatus string

const (
	StatusPending    DocumentStatus = "pending"
	StatusProcessing DocumentStatus = "processing"
	StatusIndexed    DocumentStatus = "indexed"
	StatusFailed     DocumentStatus = "failed"
)

type Document struct {
	ID           uuid.UUID      `json:"id" db:"id"`
	UserID       uuid.UUID      `json:"user_id" db:"user_id"`
	Filename     string         `json:"filename" db:"filename"`
	OriginalName string         `json:"original_name" db:"original_name"`
	MimeType     string         `json:"mime_type" db:"mime_type"`
	SizeBytes    int64          `json:"size_bytes" db:"size_bytes"`
	StoragePath  string         `json:"-" db:"storage_path"`
	Status       DocumentStatus `json:"status" db:"status"`
	ErrorMessage string         `json:"error_message,omitempty" db:"error_message"`
	PageCount    int            `json:"page_count" db:"page_count"`
	ChunkCount   int            `json:"chunk_count" db:"chunk_count"`
	ContentHash  string         `json:"-" db:"content_hash"`
	FolderName   string         `json:"folder_name" db:"folder_name"`
	DriveFileID  string         `json:"drive_file_id,omitempty" db:"drive_file_id"`
	DriveModTime *time.Time     `json:"-" db:"drive_mod_time"`
	CreatedAt    time.Time      `json:"created_at" db:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at" db:"updated_at"`
	IndexedAt    *time.Time     `json:"indexed_at,omitempty" db:"indexed_at"`
}

type Chunk struct {
	ID         uuid.UUID `json:"id" db:"id"`
	DocumentID uuid.UUID `json:"document_id" db:"document_id"`
	UserID     uuid.UUID `json:"user_id" db:"user_id"`
	ChunkIndex int       `json:"chunk_index" db:"chunk_index"`
	PageNumber int       `json:"page_number" db:"page_number"`
	Content    string    `json:"content" db:"content"`
	TokenCount int       `json:"token_count" db:"token_count"`
	CreatedAt  time.Time `json:"created_at" db:"created_at"`
}

type User struct {
	ID           uuid.UUID  `json:"id" db:"id"`
	Email        string     `json:"email" db:"email"`
	PasswordHash string     `json:"-" db:"password_hash"`
	CreatedAt    time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at" db:"updated_at"`
	LastLoginAt  *time.Time `json:"last_login_at,omitempty" db:"last_login_at"`
}

type ChatSession struct {
	ID         uuid.UUID `json:"id" db:"id"`
	UserID     uuid.UUID `json:"user_id" db:"user_id"`
	Title      string    `json:"title" db:"title"`
	FolderName string    `json:"folder_name" db:"folder_name"`
	CreatedAt  time.Time `json:"created_at" db:"created_at"`
	UpdatedAt  time.Time `json:"updated_at" db:"updated_at"`
}

type ChatMessage struct {
	ID          uuid.UUID `json:"id" db:"id"`
	UserID      uuid.UUID `json:"user_id" db:"user_id"`
	SessionID   uuid.UUID `json:"session_id" db:"session_id"`
	Role        string    `json:"role" db:"role"` // "user" | "assistant"
	Content     string    `json:"content" db:"content"`
	SourcesJSON string    `json:"-" db:"sources_json"`
	CreatedAt   time.Time `json:"created_at" db:"created_at"`
}

type DriveConnection struct {
	ID              uuid.UUID  `json:"id" db:"id"`
	UserID          uuid.UUID  `json:"user_id" db:"user_id"`
	AccessTokenEnc  string     `json:"-" db:"access_token_enc"`
	RefreshTokenEnc string     `json:"-" db:"refresh_token_enc"`
	TokenExpiry     *time.Time `json:"-" db:"token_expiry"`
	LastSyncAt      *time.Time `json:"last_sync_at,omitempty" db:"last_sync_at"`
	SyncStatus      string     `json:"sync_status" db:"sync_status"`
	ConnectedAt     time.Time  `json:"connected_at" db:"connected_at"`
}

// AskRequest is the payload for the question-answering endpoint.
type AskRequest struct {
	Question   string     `json:"question" binding:"required,min=1,max=2000"`
	SessionID  *uuid.UUID `json:"session_id,omitempty"`
	FolderName string     `json:"folder_name,omitempty"`
}

// Source is a citation in the RAG response.
type Source struct {
	DocumentID   uuid.UUID `json:"document_id"`
	DocumentName string    `json:"document"`
	Page         int       `json:"page"`
	Excerpt      string    `json:"excerpt"`
	Score        float64   `json:"score,omitempty"`
}

// AskResponse is what the question-answering endpoint returns.
type AskResponse struct {
	Answer        string    `json:"answer"`
	EvidenceFound bool      `json:"evidence_found"`
	Sources       []Source  `json:"sources"`
	SessionID     uuid.UUID `json:"session_id"`
}

// ProcessingJob represents a background indexing job.
type ProcessingJob struct {
	ID         uuid.UUID `json:"id" db:"id"`
	DocumentID uuid.UUID `json:"document_id" db:"document_id"`
	UserID     uuid.UUID `json:"user_id" db:"user_id"`
	Status     string    `json:"status" db:"status"`
	Attempts   int       `json:"attempts" db:"attempts"`
	Error      string    `json:"error,omitempty" db:"error"`
	CreatedAt  time.Time `json:"created_at" db:"created_at"`
	UpdatedAt  time.Time `json:"updated_at" db:"updated_at"`
}

// ParsedDocument is what the parser returns before chunking.
type ParsedDocument struct {
	Pages    []ParsedPage
	Metadata map[string]string
}

type ParsedPage struct {
	Number  int
	Content string
}
