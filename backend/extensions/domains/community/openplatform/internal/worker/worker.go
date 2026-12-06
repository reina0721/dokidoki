// Package worker contributes the durable async job handler for outbound webhook delivery.
package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/openplatform/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/openplatform/internal/dispatcher"
)

const webhookDeliverLease = 30 * time.Second

// WebhookDeliverHandler builds the jobs.handlers@1 spec for "openplatform.webhook-deliver".
func WebhookDeliverHandler(disp api.Dispatcher, logger *slog.Logger) jobs.HandlerSpec {
	return jobs.HandlerSpec{
		ID:    dispatcher.JobKindWebhookDeliver,
		Queue: jobs.QueueGeneral,
		Kind:  dispatcher.JobKindWebhookDeliver,
		Lease: webhookDeliverLease,
		Handle: func(ctx context.Context, job jobs.JobContext) error {
			if disp == nil {
				return nil
			}
			deliveryID, err := dispatcher.DecodeJobDeliveryID(job.Payload)
			if err != nil {
				if logger != nil {
					logger.Warn("openplatform webhook job invalid payload", "jobId", job.JobID, "error", err)
				}
				return nil
			}
			return disp.DeliverAttempt(ctx, deliveryID)
		},
	}
}
