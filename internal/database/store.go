package database

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/personal-document-ai/internal/models"
	"github.com/pgvector/pgvector-go"
)

// Store wraps all database operations.
type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// --- Users ---

func (s *Store) CreateUser(ctx context.Context, email, passwordHash string) (*models.User, error) {
	u := &models.User{}
	err := s.pool.QueryRow(ctx,
		`INSERT INTO users (email, password_hash) VALUES ($1, $2)
		 RETURNING id, email, password_hash, created_at, updated_at, last_login_at`,
		email, passwordHash,
	).Scan(&u.ID, &u.Email, &u.PasswordHash, &u.CreatedAt, &u.UpdatedAt, &u.LastLoginAt)
	return u, err
}

func (s *Store) GetUserByEmail(ctx context.Context, email string) (*models.User, error) {
	u := &models.User{}
	err := s.pool.QueryRow(ctx,
		`SELECT id, email, password_hash, created_at, updated_at, last_login_at
		 FROM users WHERE email = $1`, email,
	).Scan(&u.ID, &u.Email, &u.PasswordHash, &u.CreatedAt, &u.UpdatedAt, &u.LastLoginAt)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return u, err
}

func (s *Store) GetUserByID(ctx context.Context, id uuid.UUID) (*models.User, error) {
	u := &models.User{}
	err := s.pool.QueryRow(ctx,
		`SELECT id, email, password_hash, created_at, updated_at, last_login_at
		 FROM users WHERE id = $1`, id,
	).Scan(&u.ID, &u.Email, &u.PasswordHash, &u.CreatedAt, &u.UpdatedAt, &u.LastLoginAt)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return u, err
}

func (s *Store) UpdateUserLastLogin(ctx context.Context, id uuid.UUID) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE users SET last_login_at = NOW() WHERE id = $1`, id)
	return err
}

// --- Documents ---

func (s *Store) CreateDocument(ctx context.Context, doc *models.Document) error {
	return s.pool.QueryRow(ctx,
		`INSERT INTO documents
		 (user_id, filename, original_name, mime_type, size_bytes, storage_path, status, content_hash, drive_file_id, folder_name)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		 RETURNING id, created_at, updated_at`,
		doc.UserID, doc.Filename, doc.OriginalName, doc.MimeType,
		doc.SizeBytes, doc.StoragePath, doc.Status, doc.ContentHash, doc.DriveFileID, doc.FolderName,
	).Scan(&doc.ID, &doc.CreatedAt, &doc.UpdatedAt)
}

func (s *Store) GetDocument(ctx context.Context, id, userID uuid.UUID) (*models.Document, error) {
	doc := &models.Document{}
	err := s.pool.QueryRow(ctx,
		`SELECT id, user_id, filename, original_name, mime_type, size_bytes, storage_path,
		 status, error_message, page_count, chunk_count, content_hash, folder_name,
		 drive_file_id, drive_mod_time, created_at, updated_at, indexed_at
		 FROM documents WHERE id = $1 AND user_id = $2`, id, userID,
	).Scan(
		&doc.ID, &doc.UserID, &doc.Filename, &doc.OriginalName, &doc.MimeType,
		&doc.SizeBytes, &doc.StoragePath, &doc.Status, &doc.ErrorMessage,
		&doc.PageCount, &doc.ChunkCount, &doc.ContentHash, &doc.FolderName,
		&doc.DriveFileID, &doc.DriveModTime, &doc.CreatedAt, &doc.UpdatedAt, &doc.IndexedAt,
	)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return doc, err
}

func (s *Store) ListDocuments(ctx context.Context, userID uuid.UUID) ([]models.Document, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, user_id, filename, original_name, mime_type, size_bytes, storage_path,
		 status, error_message, page_count, chunk_count, content_hash, folder_name,
		 drive_file_id, drive_mod_time, created_at, updated_at, indexed_at
		 FROM documents WHERE user_id = $1 ORDER BY folder_name ASC, created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var docs []models.Document
	for rows.Next() {
		doc := models.Document{}
		if err := rows.Scan(
			&doc.ID, &doc.UserID, &doc.Filename, &doc.OriginalName, &doc.MimeType,
			&doc.SizeBytes, &doc.StoragePath, &doc.Status, &doc.ErrorMessage,
			&doc.PageCount, &doc.ChunkCount, &doc.ContentHash, &doc.FolderName,
			&doc.DriveFileID, &doc.DriveModTime, &doc.CreatedAt, &doc.UpdatedAt, &doc.IndexedAt,
		); err != nil {
			return nil, err
		}
		docs = append(docs, doc)
	}
	return docs, rows.Err()
}

func (s *Store) ListFolders(ctx context.Context, userID uuid.UUID) ([]string, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT folder_name FROM documents
		 WHERE user_id = $1 AND folder_name != ''
		 ORDER BY folder_name ASC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var folders []string
	for rows.Next() {
		var f string
		if err := rows.Scan(&f); err != nil {
			return nil, err
		}
		folders = append(folders, f)
	}
	return folders, rows.Err()
}

func (s *Store) UpdateDocumentStatus(ctx context.Context, id uuid.UUID, status models.DocumentStatus, errMsg string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE documents SET status = $1, error_message = $2, updated_at = NOW() WHERE id = $3`,
		status, errMsg, id)
	return err
}

func (s *Store) UpdateDocumentIndexed(ctx context.Context, id uuid.UUID, pageCount, chunkCount int) error {
	now := time.Now()
	_, err := s.pool.Exec(ctx,
		`UPDATE documents SET status = $1, page_count = $2, chunk_count = $3,
		 indexed_at = $4, updated_at = NOW() WHERE id = $5`,
		models.StatusIndexed, pageCount, chunkCount, now, id)
	return err
}

func (s *Store) DeleteDocument(ctx context.Context, id, userID uuid.UUID) error {
	_, err := s.pool.Exec(ctx,
		`DELETE FROM documents WHERE id = $1 AND user_id = $2`, id, userID)
	return err
}

func (s *Store) GetDocumentByDriveFileID(ctx context.Context, driveFileID string, userID uuid.UUID) (*models.Document, error) {
	doc := &models.Document{}
	err := s.pool.QueryRow(ctx,
		`SELECT id, user_id, filename, original_name, mime_type, size_bytes, storage_path,
		 status, error_message, page_count, chunk_count, content_hash, folder_name,
		 drive_file_id, drive_mod_time, created_at, updated_at, indexed_at
		 FROM documents WHERE drive_file_id = $1 AND user_id = $2`, driveFileID, userID,
	).Scan(
		&doc.ID, &doc.UserID, &doc.Filename, &doc.OriginalName, &doc.MimeType,
		&doc.SizeBytes, &doc.StoragePath, &doc.Status, &doc.ErrorMessage,
		&doc.PageCount, &doc.ChunkCount, &doc.ContentHash, &doc.FolderName,
		&doc.DriveFileID, &doc.DriveModTime, &doc.CreatedAt, &doc.UpdatedAt, &doc.IndexedAt,
	)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return doc, err
}

func (s *Store) GetDocumentByContentHash(ctx context.Context, hash string, userID uuid.UUID) (*models.Document, error) {
	doc := &models.Document{}
	err := s.pool.QueryRow(ctx,
		`SELECT id FROM documents WHERE content_hash = $1 AND user_id = $2`, hash, userID,
	).Scan(&doc.ID)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return doc, err
}

func (s *Store) UpdateDocumentDriveModTime(ctx context.Context, id uuid.UUID, modTime time.Time) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE documents SET drive_mod_time = $1, updated_at = NOW() WHERE id = $2`,
		modTime, id)
	return err
}

// --- Chunks ---

func (s *Store) CreateChunk(ctx context.Context, chunk *models.Chunk, embedding []float32) error {
	vec := pgvector.NewVector(embedding)
	return s.pool.QueryRow(ctx,
		`INSERT INTO chunks (document_id, user_id, chunk_index, page_number, content, embedding, token_count)
		 VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id, created_at`,
		chunk.DocumentID, chunk.UserID, chunk.ChunkIndex, chunk.PageNumber,
		chunk.Content, vec, chunk.TokenCount,
	).Scan(&chunk.ID, &chunk.CreatedAt)
}

func (s *Store) DeleteChunksByDocument(ctx context.Context, documentID uuid.UUID) error {
	_, err := s.pool.Exec(ctx,
		`DELETE FROM chunks WHERE document_id = $1`, documentID)
	return err
}

// ChunkResult is a chunk row joined with the parent document name and a similarity score.
type ChunkResult struct {
	ID           uuid.UUID
	DocumentID   uuid.UUID
	UserID       uuid.UUID
	ChunkIndex   int
	PageNumber   int
	Content      string
	DocumentName string
	Similarity   float64
}

// SearchChunks performs cosine-similarity vector search filtered to a user.
func (s *Store) SearchChunks(ctx context.Context, userID uuid.UUID, embedding []float32, limit int, threshold float64) ([]ChunkResult, error) {
	vec := pgvector.NewVector(embedding)
	rows, err := s.pool.Query(ctx,
		`SELECT c.id, c.document_id, c.user_id, c.chunk_index, c.page_number, c.content,
		        d.original_name,
		        1 - (c.embedding <=> $1) AS similarity
		 FROM chunks c
		 JOIN documents d ON d.id = c.document_id
		 WHERE c.user_id = $2
		   AND 1 - (c.embedding <=> $1) >= $3
		 ORDER BY c.embedding <=> $1
		 LIMIT $4`,
		vec, userID, threshold, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("vector search: %w", err)
	}
	defer rows.Close()
	return scanChunkResults(rows)
}

// SearchChunksByFolder is like SearchChunks but restricted to one folder.
func (s *Store) SearchChunksByFolder(ctx context.Context, userID uuid.UUID, embedding []float32, limit int, threshold float64, folder string) ([]ChunkResult, error) {
	vec := pgvector.NewVector(embedding)
	rows, err := s.pool.Query(ctx,
		`SELECT c.id, c.document_id, c.user_id, c.chunk_index, c.page_number, c.content,
		        d.original_name,
		        1 - (c.embedding <=> $1) AS similarity
		 FROM chunks c
		 JOIN documents d ON d.id = c.document_id
		 WHERE c.user_id = $2
		   AND d.folder_name = $5
		   AND 1 - (c.embedding <=> $1) >= $3
		 ORDER BY c.embedding <=> $1
		 LIMIT $4`,
		vec, userID, threshold, limit, folder,
	)
	if err != nil {
		return nil, fmt.Errorf("vector search (folder): %w", err)
	}
	defer rows.Close()
	return scanChunkResults(rows)
}

// SearchChunksKeyword performs a full-text keyword search.
func (s *Store) SearchChunksKeyword(ctx context.Context, userID uuid.UUID, query string, limit int) ([]ChunkResult, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT c.id, c.document_id, c.user_id, c.chunk_index, c.page_number, c.content,
		        d.original_name,
		        ts_rank(to_tsvector('english', c.content), plainto_tsquery('english', $2)) AS similarity
		 FROM chunks c
		 JOIN documents d ON d.id = c.document_id
		 WHERE c.user_id = $1
		   AND to_tsvector('english', c.content) @@ plainto_tsquery('english', $2)
		 ORDER BY similarity DESC
		 LIMIT $3`,
		userID, query, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("keyword search: %w", err)
	}
	defer rows.Close()
	return scanChunkResults(rows)
}

// SearchChunksKeywordByFolder is like SearchChunksKeyword but restricted to one folder.
func (s *Store) SearchChunksKeywordByFolder(ctx context.Context, userID uuid.UUID, query string, limit int, folder string) ([]ChunkResult, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT c.id, c.document_id, c.user_id, c.chunk_index, c.page_number, c.content,
		        d.original_name,
		        ts_rank(to_tsvector('english', c.content), plainto_tsquery('english', $2)) AS similarity
		 FROM chunks c
		 JOIN documents d ON d.id = c.document_id
		 WHERE c.user_id = $1
		   AND d.folder_name = $4
		   AND to_tsvector('english', c.content) @@ plainto_tsquery('english', $2)
		 ORDER BY similarity DESC
		 LIMIT $3`,
		userID, query, limit, folder,
	)
	if err != nil {
		return nil, fmt.Errorf("keyword search (folder): %w", err)
	}
	defer rows.Close()
	return scanChunkResults(rows)
}

func scanChunkResults(rows pgx.Rows) ([]ChunkResult, error) {
	var results []ChunkResult
	for rows.Next() {
		r := ChunkResult{}
		if err := rows.Scan(
			&r.ID, &r.DocumentID, &r.UserID, &r.ChunkIndex, &r.PageNumber,
			&r.Content, &r.DocumentName, &r.Similarity,
		); err != nil {
			return nil, err
		}
		results = append(results, r)
	}
	return results, rows.Err()
}

// --- Processing Jobs ---

func (s *Store) CreateProcessingJob(ctx context.Context, documentID, userID uuid.UUID) (*models.ProcessingJob, error) {
	job := &models.ProcessingJob{}
	err := s.pool.QueryRow(ctx,
		`INSERT INTO processing_jobs (document_id, user_id) VALUES ($1, $2)
		 RETURNING id, document_id, user_id, status, attempts, error, created_at, updated_at`,
		documentID, userID,
	).Scan(&job.ID, &job.DocumentID, &job.UserID, &job.Status, &job.Attempts, &job.Error, &job.CreatedAt, &job.UpdatedAt)
	return job, err
}

func (s *Store) ClaimNextJob(ctx context.Context) (*models.ProcessingJob, error) {
	job := &models.ProcessingJob{}
	err := s.pool.QueryRow(ctx,
		`UPDATE processing_jobs
		 SET status = 'processing', attempts = attempts + 1, updated_at = NOW()
		 WHERE id = (
		   SELECT id FROM processing_jobs
		   WHERE status = 'pending'
		   ORDER BY created_at ASC
		   FOR UPDATE SKIP LOCKED
		   LIMIT 1
		 )
		 RETURNING id, document_id, user_id, status, attempts, error, created_at, updated_at`,
	).Scan(&job.ID, &job.DocumentID, &job.UserID, &job.Status, &job.Attempts, &job.Error, &job.CreatedAt, &job.UpdatedAt)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return job, err
}

func (s *Store) FailJob(ctx context.Context, id uuid.UUID, errMsg string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE processing_jobs SET status = 'failed', error = $1, updated_at = NOW() WHERE id = $2`,
		errMsg, id)
	return err
}

func (s *Store) CompleteJob(ctx context.Context, id uuid.UUID) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE processing_jobs SET status = 'completed', updated_at = NOW() WHERE id = $1`, id)
	return err
}

func (s *Store) RetryJob(ctx context.Context, id uuid.UUID) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE processing_jobs SET status = 'pending', updated_at = NOW() WHERE id = $1`, id)
	return err
}

// --- Chat Sessions ---

func (s *Store) CreateChatSession(ctx context.Context, userID uuid.UUID, title, folderName string) (*models.ChatSession, error) {
	sess := &models.ChatSession{}
	err := s.pool.QueryRow(ctx,
		`INSERT INTO chat_sessions (user_id, title, folder_name) VALUES ($1,$2,$3)
		 RETURNING id, user_id, title, folder_name, created_at, updated_at`,
		userID, title, folderName,
	).Scan(&sess.ID, &sess.UserID, &sess.Title, &sess.FolderName, &sess.CreatedAt, &sess.UpdatedAt)
	return sess, err
}

func (s *Store) GetChatSession(ctx context.Context, id, userID uuid.UUID) (*models.ChatSession, error) {
	sess := &models.ChatSession{}
	err := s.pool.QueryRow(ctx,
		`SELECT id, user_id, title, folder_name, created_at, updated_at
		 FROM chat_sessions WHERE id = $1 AND user_id = $2`, id, userID,
	).Scan(&sess.ID, &sess.UserID, &sess.Title, &sess.FolderName, &sess.CreatedAt, &sess.UpdatedAt)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return sess, err
}

func (s *Store) ListChatSessions(ctx context.Context, userID uuid.UUID) ([]models.ChatSession, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, user_id, title, folder_name, created_at, updated_at
		 FROM chat_sessions WHERE user_id = $1 ORDER BY updated_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var sessions []models.ChatSession
	for rows.Next() {
		s := models.ChatSession{}
		if err := rows.Scan(&s.ID, &s.UserID, &s.Title, &s.FolderName, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, err
		}
		sessions = append(sessions, s)
	}
	return sessions, rows.Err()
}

func (s *Store) UpdateChatSessionTitle(ctx context.Context, id uuid.UUID, title string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE chat_sessions SET title = $1, updated_at = NOW() WHERE id = $2`, title, id)
	return err
}

func (s *Store) UpdateChatSessionTimestamp(ctx context.Context, id uuid.UUID) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE chat_sessions SET updated_at = NOW() WHERE id = $1`, id)
	return err
}

func (s *Store) DeleteChatSession(ctx context.Context, id, userID uuid.UUID) error {
	_, err := s.pool.Exec(ctx,
		`DELETE FROM chat_sessions WHERE id = $1 AND user_id = $2`, id, userID)
	return err
}

// --- Chat Messages ---

func (s *Store) SaveChatMessage(ctx context.Context, msg *models.ChatMessage) error {
	sourcesJSON, err := json.Marshal(msg.SourcesJSON)
	if err != nil {
		sourcesJSON = []byte("[]")
	}
	return s.pool.QueryRow(ctx,
		`INSERT INTO chat_messages (user_id, session_id, role, content, sources_json) VALUES ($1,$2,$3,$4,$5)
		 RETURNING id, created_at`,
		msg.UserID, msg.SessionID, msg.Role, msg.Content, string(sourcesJSON),
	).Scan(&msg.ID, &msg.CreatedAt)
}

func (s *Store) GetChatHistoryBySession(ctx context.Context, sessionID uuid.UUID) ([]models.ChatMessage, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, user_id, COALESCE(session_id, '00000000-0000-0000-0000-000000000000'::uuid),
		 role, content, sources_json, created_at
		 FROM chat_messages WHERE session_id = $1 ORDER BY created_at ASC`,
		sessionID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanChatMessages(rows)
}

func (s *Store) GetChatHistory(ctx context.Context, userID uuid.UUID, limit int) ([]models.ChatMessage, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, user_id, COALESCE(session_id, '00000000-0000-0000-0000-000000000000'::uuid),
		 role, content, sources_json, created_at
		 FROM chat_messages WHERE user_id = $1 ORDER BY created_at DESC LIMIT $2`,
		userID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanChatMessages(rows)
}

func scanChatMessages(rows pgx.Rows) ([]models.ChatMessage, error) {
	var msgs []models.ChatMessage
	for rows.Next() {
		m := models.ChatMessage{}
		if err := rows.Scan(&m.ID, &m.UserID, &m.SessionID, &m.Role, &m.Content, &m.SourcesJSON, &m.CreatedAt); err != nil {
			return nil, err
		}
		msgs = append(msgs, m)
	}
	return msgs, rows.Err()
}

// --- Drive connections ---

func (s *Store) UpsertDriveConnection(ctx context.Context, conn *models.DriveConnection) error {
	return s.pool.QueryRow(ctx,
		`INSERT INTO drive_connections (user_id, access_token_enc, refresh_token_enc, token_expiry)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (user_id) DO UPDATE
		 SET access_token_enc = EXCLUDED.access_token_enc,
		     refresh_token_enc = EXCLUDED.refresh_token_enc,
		     token_expiry = EXCLUDED.token_expiry
		 RETURNING id, connected_at`,
		conn.UserID, conn.AccessTokenEnc, conn.RefreshTokenEnc, conn.TokenExpiry,
	).Scan(&conn.ID, &conn.ConnectedAt)
}

func (s *Store) GetDriveConnection(ctx context.Context, userID uuid.UUID) (*models.DriveConnection, error) {
	c := &models.DriveConnection{}
	err := s.pool.QueryRow(ctx,
		`SELECT id, user_id, access_token_enc, refresh_token_enc, token_expiry,
		        last_sync_at, sync_status, connected_at
		 FROM drive_connections WHERE user_id = $1`, userID,
	).Scan(&c.ID, &c.UserID, &c.AccessTokenEnc, &c.RefreshTokenEnc, &c.TokenExpiry,
		&c.LastSyncAt, &c.SyncStatus, &c.ConnectedAt)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return c, err
}

func (s *Store) UpdateDriveSync(ctx context.Context, userID uuid.UUID, status string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE drive_connections SET last_sync_at = NOW(), sync_status = $1 WHERE user_id = $2`,
		status, userID)
	return err
}

func (s *Store) DeleteDriveConnection(ctx context.Context, userID uuid.UUID) error {
	_, err := s.pool.Exec(ctx,
		`DELETE FROM drive_connections WHERE user_id = $1`, userID)
	return err
}
