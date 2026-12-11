package llm

import "context"

// LLM is the interface for language model completions.
type LLM interface {
	Complete(ctx context.Context, systemPrompt, userPrompt string) (string, error)
	Model() string
}
