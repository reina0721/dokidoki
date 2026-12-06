// Package worker contributes the durable async job handler for outbound federation delivery.
package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/internal/engine"
)

const deliverLease = 30 * time.Second

// DeliverActivityHandler builds the jobs.handlers@1 spec for "federation.deliver-activity".
func DeliverActivityHandler(eng api.Engine, logger *slog.Logger) jobs.HandlerSpec {
	return jobs.HandlerSpec{
		ID:    engine.JobKindDeliverActivity,
		Queue: jobs.QueueGeneral,
		Kind:  engine.JobKindDeliverActivity,
		Lease: deliverLease,
		Handle: func(ctx context.Context, job jobs.JobContext) error {
			if eng == nil {
				return nil
			}
			if err := eng.DeliverJob(ctx, job.Payload); err != nil {
				if logger != nil {
					logger.Warn("federation activity delivery failed", "jobId", job.JobID, "error", err)
				}
				return err
			}
			return nil
		},
	}
}
