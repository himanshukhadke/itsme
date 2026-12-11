package pipeline

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/personal-document-ai/internal/llm"
	"github.com/personal-document-ai/internal/models"
	"github.com/personal-document-ai/internal/rag/prompt"
	"github.com/personal-document-ai/internal/rag/retriever"
	"github.com/rs/zerolog"
)

// Pipeline is the full RAG question-answering pipeline.
type Pipeline struct {
	retriever *retriever.Retriever
	llm       llm.LLM
	log       zerolog.Logger
}

// New creates a Pipeline with a zerolog logger.
func New(r *retriever.Retriever, l llm.LLM, loggers ...zerolog.Logger) *Pipeline {
	var log zerolog.Logger
	if len(loggers) > 0 {
		log = loggers[0]
	} else {
		log = zerolog.Nop()
	}
	return &Pipeline{retriever: r, llm: l, log: log}
}

// Answer runs the full RAG pipeline for a question, optionally scoped to a folder.
func (p *Pipeline) Answer(ctx context.Context, userID uuid.UUID, question, folderName string) (*models.AskResponse, error) {
	chunks, err := p.retriever.Retrieve(ctx, userID, question, folderName)
	if err != nil {
		return nil, err
	}
	p.log.Debug().Int("chunks_retrieved", len(chunks)).Str("folder", folderName).Msg("retrieval complete")

	evidenceFound := len(chunks) > 0

	system, user := prompt.Build(question, chunks)

	answer, err := p.llm.Complete(ctx, system, user)
	if err != nil {
		return nil, err
	}

	if isNoAnswerResponse(answer) {
		evidenceFound = false
	}

	sources := retriever.ToSources(chunks)

	return &models.AskResponse{
		Answer:        strings.TrimSpace(answer),
		EvidenceFound: evidenceFound,
		Sources:       sources,
	}, nil
}

func isNoAnswerResponse(answer string) bool {
	lower := strings.ToLower(answer)
	markers := []string{
		"couldn't find",
		"could not find",
		"not found in your",
		"no information",
		"not available in",
	}
	for _, m := range markers {
		if strings.Contains(lower, m) {
			return true
		}
	}
	return false
}
