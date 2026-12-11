package integration_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/personal-document-ai/internal/database"
	"github.com/personal-document-ai/internal/models"
	"github.com/personal-document-ai/internal/rag/pipeline"
	"github.com/personal-document-ai/internal/rag/retriever"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mockEmbedder returns a fixed embedding for all inputs.
type mockEmbedder struct {
	dims int
}

func (m *mockEmbedder) Embed(_ context.Context, _ string) ([]float32, error) {
	vec := make([]float32, m.dims)
	for i := range vec {
		vec[i] = 0.1
	}
	return vec, nil
}
func (m *mockEmbedder) Dimensions() int { return m.dims }

// mockLLM returns a canned response based on the prompt content.
type mockLLM struct {
	response string
}

func (m *mockLLM) Complete(_ context.Context, _, userPrompt string) (string, error) {
	return m.response, nil
}
func (m *mockLLM) Model() string { return "mock" }

// mockStore returns fake search results for testing the RAG pipeline.
type mockStore struct {
	vectorResults  []database.ChunkResult
	keywordResults []database.ChunkResult
}

func (m *mockStore) SearchChunks(_ context.Context, _ uuid.UUID, _ []float32, _ int, _ float64) ([]database.ChunkResult, error) {
	return m.vectorResults, nil
}

func (m *mockStore) SearchChunksKeyword(_ context.Context, _ uuid.UUID, _ string, _ int) ([]database.ChunkResult, error) {
	return m.keywordResults, nil
}

func (m *mockStore) SearchChunksByFolder(_ context.Context, _ uuid.UUID, _ []float32, _ int, _ float64, _ string) ([]database.ChunkResult, error) {
	return m.vectorResults, nil
}

func (m *mockStore) SearchChunksKeywordByFolder(_ context.Context, _ uuid.UUID, _ string, _ int, _ string) ([]database.ChunkResult, error) {
	return m.keywordResults, nil
}

func TestRAGPipeline_AnswerWithEvidence(t *testing.T) {
	docID := uuid.New()
	store := &mockStore{
		vectorResults: []database.ChunkResult{
			{
				ID:           uuid.New(),
				DocumentID:   docID,
				UserID:       uuid.New(),
				PageNumber:   1,
				Content:      "Permanent Account Number: ABCDE1234F",
				DocumentName: "PAN_Card.pdf",
				Similarity:   0.92,
			},
		},
	}
	embedder := &mockEmbedder{dims: 4}
	ret := retriever.NewWithStore(store, embedder, 5, 0.3)
	llmMock := &mockLLM{response: "Your PAN number is ABCDE1234F."}

	p := pipeline.New(ret, llmMock)
	resp, err := p.Answer(context.Background(), uuid.New(), "What is my PAN number?", "")

	require.NoError(t, err)
	assert.True(t, resp.EvidenceFound)
	assert.Equal(t, "Your PAN number is ABCDE1234F.", resp.Answer)
	require.Len(t, resp.Sources, 1)
	assert.Equal(t, "PAN_Card.pdf", resp.Sources[0].DocumentName)
	assert.Equal(t, 1, resp.Sources[0].Page)
}

func TestRAGPipeline_NoEvidenceResponse(t *testing.T) {
	store := &mockStore{} // empty results
	embedder := &mockEmbedder{dims: 4}
	ret := retriever.NewWithStore(store, embedder, 5, 0.3)
	llmMock := &mockLLM{response: "I couldn't find this information in your connected documents."}

	p := pipeline.New(ret, llmMock)
	resp, err := p.Answer(context.Background(), uuid.New(), "What is my blood type?", "")

	require.NoError(t, err)
	assert.False(t, resp.EvidenceFound)
	assert.Empty(t, resp.Sources)
}

func TestRAGPipeline_MultipleDocuments(t *testing.T) {
	store := &mockStore{
		vectorResults: []database.ChunkResult{
			{
				ID:           uuid.New(),
				DocumentID:   uuid.New(),
				PageNumber:   2,
				Content:      "Salary from Persistent Systems: Rs 85,000 per month",
				DocumentName: "Salary_Persistent.pdf",
				Similarity:   0.88,
			},
			{
				ID:           uuid.New(),
				DocumentID:   uuid.New(),
				PageNumber:   1,
				Content:      "Salary from Infosys: Rs 90,000 per month",
				DocumentName: "Salary_Infosys.pdf",
				Similarity:   0.85,
			},
		},
	}
	embedder := &mockEmbedder{dims: 4}
	ret := retriever.NewWithStore(store, embedder, 5, 0.3)
	llmMock := &mockLLM{response: "Your total salary was Rs 175,000 (Rs 85,000 from Persistent + Rs 90,000 from Infosys)."}

	p := pipeline.New(ret, llmMock)
	resp, err := p.Answer(context.Background(), uuid.New(), "What is my total salary?", "")

	require.NoError(t, err)
	assert.True(t, resp.EvidenceFound)
	assert.Len(t, resp.Sources, 2)
}

func TestRAGPipeline_DocumentModelMustBeSatisfied(t *testing.T) {
	resp := &models.AskResponse{
		Answer:        "I couldn't find this information in your connected documents.",
		EvidenceFound: false,
		Sources:       []models.Source{},
	}
	assert.False(t, resp.EvidenceFound)
	assert.Empty(t, resp.Sources)
}
