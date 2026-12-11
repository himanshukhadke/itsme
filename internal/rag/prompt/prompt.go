package prompt

import (
	"fmt"
	"strings"

	"github.com/personal-document-ai/internal/database"
)

const systemPrompt = `You are a personal document assistant. Your ONLY job is to answer questions using the document excerpts provided below.

STRICT RULES:
1. Answer ONLY from the provided excerpts. Do not use any outside knowledge.
2. Never invent, guess, or extrapolate personal information such as PAN numbers, Aadhaar numbers, account numbers, salary figures, loan details, policy numbers, or any financial values.
3. If the information is not in the excerpts, respond exactly: "I couldn't find this information in your connected documents."
4. When you quote or reference a specific piece of information, include which document and page it came from.
5. For numerical calculations (totals, averages), show the values you found and your calculation. Never invent numbers.
6. Be concise and factual.`

// Build constructs the user-turn prompt from the question and retrieved chunks.
func Build(question string, chunks []database.ChunkResult) (system, user string) {
	if len(chunks) == 0 {
		return systemPrompt, fmt.Sprintf("Question: %s\n\nNo relevant document excerpts were found.", question)
	}

	var sb strings.Builder
	sb.WriteString("Here are the relevant excerpts from your documents:\n\n")

	for i, c := range chunks {
		sb.WriteString(fmt.Sprintf("--- Excerpt %d ---\n", i+1))
		sb.WriteString(fmt.Sprintf("Document: %s (Page %d)\n", c.DocumentName, c.PageNumber))
		sb.WriteString(fmt.Sprintf("Content:\n%s\n\n", c.Content))
	}

	sb.WriteString(fmt.Sprintf("---\n\nQuestion: %s\n\n", question))
	sb.WriteString("Answer based strictly on the excerpts above. Cite the document name and page number for each piece of information you use.")

	return systemPrompt, sb.String()
}

// EstimateContextTokens gives a rough token estimate for the assembled prompt.
func EstimateContextTokens(question string, chunks []database.ChunkResult) int {
	total := len(strings.Fields(systemPrompt)) + len(strings.Fields(question))
	for _, c := range chunks {
		total += len(strings.Fields(c.Content))
	}
	return int(float64(total) * 1.3)
}
