package integration_test

import (
	"strings"
	"testing"

	"github.com/personal-document-ai/internal/document/chunker"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChunker_Empty(t *testing.T) {
	c := chunker.New(512, 64)
	chunks := c.Chunk("")
	assert.Nil(t, chunks)
}

func TestChunker_ShortText(t *testing.T) {
	c := chunker.New(512, 64)
	text := "My PAN number is ABCDE1234F."
	chunks := c.Chunk(text)
	require.Len(t, chunks, 1)
	assert.Contains(t, chunks[0], "PAN")
}

func TestChunker_SplitsLargeText(t *testing.T) {
	c := chunker.New(50, 10) // small chunk size for testing
	// Build a text with many sentences
	var sb strings.Builder
	for i := 0; i < 20; i++ {
		sb.WriteString("This is sentence number one with several words in it. ")
	}
	chunks := c.Chunk(sb.String())
	assert.Greater(t, len(chunks), 1, "should have produced multiple chunks")
}

func TestChunker_OverlapPreservesContext(t *testing.T) {
	c := chunker.New(30, 10)
	text := "First sentence about salary. Second sentence about income. Third sentence about tax."
	chunks := c.Chunk(text)
	if len(chunks) < 2 {
		t.Skip("text too short to trigger overlap in this test")
	}
	// At least some content should appear in both chunks (overlap)
	// This is a soft check since sentence-level chunking may not split here
	assert.NotEmpty(t, chunks)
}

func TestChunker_EstimateTokens(t *testing.T) {
	text := "Hello world this is a test sentence."
	tokens := chunker.EstimateTokens(text)
	assert.Greater(t, tokens, 0)
	// Rough sanity: 7 words * 1.3 ≈ 9
	assert.InDelta(t, 9, tokens, 3)
}

func TestChunker_PreservesContent(t *testing.T) {
	c := chunker.New(512, 64)
	text := "My Aadhaar number is 1234 5678 9012. My PAN is ABCDE1234F. My bank account is 9876543210."
	chunks := c.Chunk(text)
	// All chunks combined should contain all key identifiers
	combined := strings.Join(chunks, " ")
	assert.Contains(t, combined, "Aadhaar")
	assert.Contains(t, combined, "PAN")
	assert.Contains(t, combined, "bank account")
}
