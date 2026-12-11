package worker

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/personal-document-ai/internal/config"
	"github.com/personal-document-ai/internal/database"
	"github.com/personal-document-ai/internal/document/processor"
	"github.com/personal-document-ai/internal/models"
	"github.com/rs/zerolog"
	"golang.org/x/sync/semaphore"
)

// Worker polls the processing_jobs table and processes documents.
type Worker struct {
	store     *database.Store
	processor *processor.Processor
	cfg       *config.Config
	log       zerolog.Logger
	sem       *semaphore.Weighted
	jobs      <-chan uuid.UUID
}

func New(
	store *database.Store,
	proc *processor.Processor,
	cfg *config.Config,
	log zerolog.Logger,
	jobs <-chan uuid.UUID,
) *Worker {
	return &Worker{
		store:     store,
		processor: proc,
		cfg:       cfg,
		log:       log,
		sem:       semaphore.NewWeighted(int64(cfg.Worker.Concurrency)),
		jobs:      jobs,
	}
}

// Run starts the worker loop, blocking until ctx is cancelled.
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.cfg.Worker.PollInterval)
	defer ticker.Stop()

	w.log.Info().
		Int("concurrency", w.cfg.Worker.Concurrency).
		Dur("poll_interval", w.cfg.Worker.PollInterval).
		Msg("worker started")

	for {
		select {
		case <-ctx.Done():
			w.log.Info().Msg("worker shutting down")
			return
		case docID := <-w.jobs:
			// New job signal — drain once
			w.log.Debug().Str("doc_id", docID.String()).Msg("job signal received")
			w.claimAndProcess(ctx)
		case <-ticker.C:
			// Periodic poll for any stuck/pending jobs
			w.claimAndProcess(ctx)
		}
	}
}

func (w *Worker) claimAndProcess(ctx context.Context) {
	for {
		if !w.sem.TryAcquire(1) {
			return // all slots busy
		}

		job, err := w.store.ClaimNextJob(ctx)
		if err != nil {
			w.sem.Release(1)
			w.log.Error().Err(err).Msg("claim job failed")
			return
		}
		if job == nil {
			w.sem.Release(1)
			return // nothing pending
		}

		go func(j *models.ProcessingJob) {
			defer w.sem.Release(1)
			w.processJob(ctx, j)
		}(job)
	}
}

func (w *Worker) processJob(ctx context.Context, job *models.ProcessingJob) {
	log := w.log.With().
		Str("job_id", job.ID.String()).
		Str("doc_id", job.DocumentID.String()).
		Int("attempt", job.Attempts).
		Logger()

	log.Info().Msg("processing job")

	doc, err := w.store.GetDocument(ctx, job.DocumentID, job.UserID)
	if err != nil || doc == nil {
		log.Error().Err(err).Msg("document not found")
		w.store.FailJob(ctx, job.ID, "document not found") //nolint:errcheck
		return
	}

	const maxAttempts = 3
	if job.Attempts > maxAttempts {
		log.Warn().Msg("max attempts exceeded")
		w.store.FailJob(ctx, job.ID, "max attempts exceeded")          //nolint:errcheck
		w.store.UpdateDocumentStatus(ctx, doc.ID, models.StatusFailed, //nolint:errcheck
			"max processing attempts exceeded")
		return
	}

	if err := w.processor.ProcessDocument(ctx, doc); err != nil {
		log.Error().Err(err).Msg("processing failed")
		if job.Attempts < maxAttempts {
			w.store.RetryJob(ctx, job.ID) //nolint:errcheck
		} else {
			w.store.FailJob(ctx, job.ID, err.Error()) //nolint:errcheck
		}
		return
	}

	w.store.CompleteJob(ctx, job.ID) //nolint:errcheck
	log.Info().Msg("job complete")
}
