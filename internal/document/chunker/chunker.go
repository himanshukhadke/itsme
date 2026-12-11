package chunker

import (
	"strings"
	"unicode"
)

// Chunker splits document text into overlapping chunks.
type Chunker struct {
	ChunkSize    int
	ChunkOverlap int
}

func New(chunkSize, chunkOverlap int) *Chunker {
	if chunkSize <= 0 {
		chunkSize = 512
	}
	if chunkOverlap < 0 {
		chunkOverlap = 0
	}
	return &Chunker{ChunkSize: chunkSize, ChunkOverlap: chunkOverlap}
}

// Chunk splits text into overlapping chunks of approximately ChunkSize words,
// with ChunkOverlap words carried over into the next chunk.
func (c *Chunker) Chunk(text string) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}

	// Split into sentences first to avoid cutting mid-sentence.
	sentences := splitIntoSentences(text)
	if len(sentences) == 0 {
		return nil
	}

	var chunks []string
	var current []string
	currentWords := 0

	for _, sentence := range sentences {
		words := countWords(sentence)
		if currentWords+words > c.ChunkSize && len(current) > 0 {
			chunk := strings.TrimSpace(strings.Join(current, " "))
			if chunk != "" {
				chunks = append(chunks, chunk)
			}
			// Keep the overlap
			current, currentWords = applyOverlap(current, c.ChunkOverlap)
		}
		current = append(current, sentence)
		currentWords += words
	}

	if len(current) > 0 {
		chunk := strings.TrimSpace(strings.Join(current, " "))
		if chunk != "" {
			chunks = append(chunks, chunk)
		}
	}

	return chunks
}

func splitIntoSentences(text string) []string {
	var sentences []string
	var current strings.Builder
	runes := []rune(text)

	for i, r := range runes {
		current.WriteRune(r)
		if isSentenceEnd(r) {
			// Look ahead for end of sentence
			if i+1 < len(runes) && (unicode.IsSpace(runes[i+1]) || runes[i+1] == '\n') {
				s := strings.TrimSpace(current.String())
				if s != "" {
					sentences = append(sentences, s)
				}
				current.Reset()
				continue
			}
		}
		if r == '\n' {
			s := strings.TrimSpace(current.String())
			if s != "" {
				sentences = append(sentences, s)
			}
			current.Reset()
		}
	}
	if s := strings.TrimSpace(current.String()); s != "" {
		sentences = append(sentences, s)
	}
	return sentences
}

func isSentenceEnd(r rune) bool {
	return r == '.' || r == '!' || r == '?' || r == ';'
}

func countWords(s string) int {
	return len(strings.Fields(s))
}

func applyOverlap(sentences []string, overlapWords int) ([]string, int) {
	if overlapWords <= 0 || len(sentences) == 0 {
		return nil, 0
	}
	var kept []string
	total := 0
	for i := len(sentences) - 1; i >= 0; i-- {
		w := countWords(sentences[i])
		if total+w > overlapWords {
			break
		}
		kept = append([]string{sentences[i]}, kept...)
		total += w
	}
	return kept, total
}

// EstimateTokens approximates the token count (words * 1.3 is a rough heuristic).
func EstimateTokens(text string) int {
	words := len(strings.Fields(text))
	return int(float64(words) * 1.3)
}
