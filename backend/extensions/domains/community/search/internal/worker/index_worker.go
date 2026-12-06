// Package worker implements the general document-indexing worker ("search.index-document")
// and the periodic heavy hot-search board recomputation worker ("search.refresh-hot-board").
package worker

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
)

// JobProcessor executes a serialized search.index-document job payload.
type JobProcessor interface {
	ProcessJob(ctx context.Context, raw []byte) error
}

// IndexWorker consumes jobs.handlers@1 ("search.index-document") to enrich and sync search documents.
type IndexWorker struct {
	Processor JobProcessor
	Logger    *slog.Logger
}

// HandlerSpec returns the general queue handler specification for "search.index-document".
func (w IndexWorker) HandlerSpec() jobs.HandlerSpec {
	return jobs.HandlerSpec{
		ID:    "search.index-document",
		Queue: jobs.QueueGeneral,
		Kind:  "search.index-document",
		Lease: 3 * time.Minute,
		Handle: func(ctx context.Context, job jobs.JobContext) error {
			if w.Processor == nil {
				return errors.New("search index worker requires processor")
			}
			reportHeartbeat(ctx, job.Heartbeat, 10, "index_document")
			if err := w.Processor.ProcessJob(ctx, job.Payload); err != nil {
				return err
			}
			reportHeartbeat(ctx, job.Heartbeat, 100, "completed")
			if w.Logger != nil {
				w.Logger.DebugContext(ctx, "search index document processed", slog.String("jobId", job.JobID))
			}
			return nil
		},
	}
}

func reportHeartbeat(ctx context.Context, fn func(context.Context, int, string) error, pct int, stage string) {
	if fn == nil {
		return
	}
	// Job progress heartbeats are advisory; lease expiry is handled by the worker loop.
	_ = fn(ctx, pct, stage)
}
