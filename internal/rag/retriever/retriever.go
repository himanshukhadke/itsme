package retriever

import (
	"context"
	"sort"

	"github.com/google/uuid"
	"github.com/personal-document-ai/internal/database"
	"github.com/personal-document-ai/internal/embedding"
	"github.com/personal-document-ai/internal/models"
)

// SearchStore is the minimal interface the retriever needs from the database.
type SearchStore interface {
	SearchChunks(ctx context.Context, userID uuid.UUID, embedding []float32, limit int, threshold float64) ([]database.ChunkResult, error)
	SearchChunksKeyword(ctx context.Context, userID uuid.UUID, query string, limit int) ([]database.ChunkResult, error)
	SearchChunksByFolder(ctx context.Context, userID uuid.UUID, embedding []float32, limit int, threshold float64, folder string) ([]database.ChunkResult, error)
	SearchChunksKeywordByFolder(ctx context.Context, userID uuid.UUID, query string, limit int, folder string) ([]database.ChunkResult, error)
}

// Retriever performs hybrid vector + keyword search.
type Retriever struct {
	store     SearchStore
	embedder  embedding.Embedder
	topK      int
	threshold float64
}

// New creates a Retriever using the full database.Store.
func New(store *database.Store, embedder embedding.Embedder, topK int, threshold float64) *Retriever {
	return &Retriever{store: store, embedder: embedder, topK: topK, threshold: threshold}
}

// NewWithStore creates a Retriever using any SearchStore (useful for testing).
func NewWithStore(store SearchStore, embedder embedding.Embedder, topK int, threshold float64) *Retriever {
	return &Retriever{store: store, embedder: embedder, topK: topK, threshold: threshold}
}

// Retrieve runs hybrid search and returns deduplicated results.
// If folderName is non-empty, search is scoped to that folder only.
func (r *Retriever) Retrieve(ctx context.Context, userID uuid.UUID, query, folderName string) ([]database.ChunkResult, error) {
	vec, err := r.embedder.Embed(ctx, query)
	if err != nil {
		return nil, err
	}

	var vectorResults, keywordResults []database.ChunkResult

	if folderName != "" {
		vectorResults, err = r.store.SearchChunksByFolder(ctx, userID, vec, r.topK, r.threshold, folderName)
		if err != nil {
			return nil, err
		}
		keywordResults, _ = r.store.SearchChunksKeywordByFolder(ctx, userID, query, r.topK, folderName)
	} else {
		vectorResults, err = r.store.SearchChunks(ctx, userID, vec, r.topK, r.threshold)
		if err != nil {
			return nil, err
		}
		keywordResults, _ = r.store.SearchChunksKeyword(ctx, userID, query, r.topK)
	}

	seen := make(map[uuid.UUID]bool)
	var merged []database.ChunkResult

	for _, cr := range vectorResults {
		if !seen[cr.ID] {
			seen[cr.ID] = true
			merged = append(merged, cr)
		}
	}
	for _, cr := range keywordResults {
		if !seen[cr.ID] {
			seen[cr.ID] = true
			cr.Similarity = 0.5
			merged = append(merged, cr)
		}
	}

	sort.Slice(merged, func(i, j int) bool {
		return merged[i].Similarity > merged[j].Similarity
	})

	limit := r.topK * 2
	if len(merged) > limit {
		merged = merged[:limit]
	}
	return merged, nil
}

// ToSources converts chunk results to API source citations.
func ToSources(chunks []database.ChunkResult) []models.Source {
	sources := make([]models.Source, 0, len(chunks))
	for _, c := range chunks {
		excerpt := c.Content
		if len([]rune(excerpt)) > 300 {
			runes := []rune(excerpt)
			excerpt = string(runes[:300]) + "…"
		}
		sources = append(sources, models.Source{
			DocumentID:   c.DocumentID,
			DocumentName: c.DocumentName,
			Page:         c.PageNumber,
			Excerpt:      excerpt,
			Score:        c.Similarity,
		})
	}
	return sources
}
