package processor

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/personal-document-ai/internal/database"
	"github.com/personal-document-ai/internal/document/chunker"
	"github.com/personal-document-ai/internal/document/parser"
	"github.com/personal-document-ai/internal/embedding"
	"github.com/personal-document-ai/internal/models"
	"github.com/rs/zerolog"
)

// Processor orchestrates: parse -> chunk -> embed -> store.
type Processor struct {
	store     *database.Store
	parser    *parser.Parser
	chunker   *chunker.Chunker
	embedder  embedding.Embedder
	log       zerolog.Logger
}

func New(
	store *database.Store,
	parser *parser.Parser,
	chunker *chunker.Chunker,
	embedder embedding.Embedder,
	log zerolog.Logger,
) *Processor {
	return &Processor{
		store:    store,
		parser:   parser,
		chunker:  chunker,
		embedder: embedder,
		log:      log,
	}
}

// ProcessDocument runs the full ingestion pipeline for a document.
func (p *Processor) ProcessDocument(ctx context.Context, doc *models.Document) error {
	start := time.Now()
	log := p.log.With().Str("document_id", doc.ID.String()).Str("filename", doc.OriginalName).Logger()

	log.Info().Msg("starting document processing")

	if err := p.store.UpdateDocumentStatus(ctx, doc.ID, models.StatusProcessing, ""); err != nil {
		return fmt.Errorf("update status: %w", err)
	}

	// 1. Parse
	parsed, err := p.parser.Parse(ctx, doc.StoragePath, doc.MimeType)
	if err != nil {
		p.store.UpdateDocumentStatus(ctx, doc.ID, models.StatusFailed, err.Error()) //nolint:errcheck
		return fmt.Errorf("parse: %w", err)
	}
	log.Info().Int("pages", len(parsed.Pages)).Msg("document parsed")

	// 2. Delete existing chunks (re-index scenario)
	if err := p.store.DeleteChunksByDocument(ctx, doc.ID); err != nil {
		return fmt.Errorf("delete old chunks: %w", err)
	}

	// 3. Chunk each page and generate embeddings
	chunkIndex := 0
	for _, page := range parsed.Pages {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		texts := p.chunker.Chunk(page.Content)
		for _, text := range texts {
			if strings.TrimSpace(text) == "" {
				continue
			}

			// Generate embedding
			vec, err := p.embedder.Embed(ctx, text)
			if err != nil {
				log.Warn().Err(err).Int("chunk", chunkIndex).Msg("embedding failed, skipping chunk")
				continue
			}

			chunk := &models.Chunk{
				DocumentID: doc.ID,
				UserID:     doc.UserID,
				ChunkIndex: chunkIndex,
				PageNumber: page.Number,
				Content:    text,
				TokenCount: chunker.EstimateTokens(text),
			}

			if err := p.store.CreateChunk(ctx, chunk, vec); err != nil {
				return fmt.Errorf("store chunk %d: %w", chunkIndex, err)
			}
			chunkIndex++
		}
	}

	if chunkIndex == 0 {
		p.store.UpdateDocumentStatus(ctx, doc.ID, models.StatusFailed, "no text chunks extracted") //nolint:errcheck
		return fmt.Errorf("no chunks created for document %s", doc.ID)
	}

	// 4. Mark indexed
	if err := p.store.UpdateDocumentIndexed(ctx, doc.ID, len(parsed.Pages), chunkIndex); err != nil {
		return fmt.Errorf("update indexed: %w", err)
	}

	log.Info().
		Int("chunks", chunkIndex).
		Dur("elapsed", time.Since(start)).
		Msg("document processing complete")

	return nil
}

// HashFile computes SHA-256 of a file for duplicate detection.
func HashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// SanitizeFilename returns a safe filename for storage.
func SanitizeFilename(name string) string {
	name = filepath.Base(name)
	var sb strings.Builder
	for _, r := range name {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' || r == '_' {
			sb.WriteRune(r)
		} else if r == ' ' {
			sb.WriteRune('_')
		}
	}
	result := sb.String()
	if result == "" {
		result = uuid.New().String()
	}
	return result
}
