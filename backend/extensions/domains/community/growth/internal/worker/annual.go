// Package worker implements the heavy background job handler
// (domains.growth.annual-worker -> jobs.heavy-handlers@1 "growth.generate-annual-report")
// for offline personal annual community footprint aggregation and snapshot generation.
package worker

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
)

const (
	HandlerID        = api.JobKindGenerateAnnualReport
	defaultPageLimit = 200
)

// AnnualReportJobPayload carries target year and optional single account scope.
// Exported field names match camelCase JSON keys case-insensitively without json tags.
type AnnualReportJobPayload struct {
	Year      int
	AccountID string
	UID       int64
}

// RunSummary captures execution counters for one annual report generation run.
type RunSummary struct {
	Year      int
	Processed int
	Created   int
	Skipped   int
}

// AnnualReportRunner executes heavy batch or single-account annual footprint snapshot jobs.
type AnnualReportRunner struct {
	Store api.Store
	Clock clock.Source
}

// HandlerSpec returns the heavy job handler contributed to jobs.heavy-handlers@1.
func (r AnnualReportRunner) HandlerSpec() jobs.HandlerSpec {
	return jobs.HandlerSpec{
		ID:    HandlerID,
		Queue: jobs.QueueHeavy,
		Kind:  api.JobKindGenerateAnnualReport,
		Lease: 30 * time.Minute,
		Handle: func(ctx context.Context, job jobs.JobContext) error {
			var payload AnnualReportJobPayload
			if len(job.Payload) > 0 {
				if err := json.Unmarshal(job.Payload, &payload); err != nil {
					return err
				}
			}
			_, err := r.Run(ctx, payload, job.Heartbeat)
			return err
		},
	}
}

// Run generates immutable annual footprint snapshots for one account or all active accounts.
func (r AnnualReportRunner) Run(
	ctx context.Context,
	payload AnnualReportJobPayload,
	heartbeat func(context.Context, int, string) error,
) (RunSummary, error) {
	if r.Store == nil {
		return RunSummary{}, errors.New("annual report worker requires growth store")
	}
	now := clock.Now(r.Clock).UTC()
	year := payload.Year
	if year == 0 {
		year = now.Year()
	}
	if year < api.MinAnnualReportYear || year > api.MaxAnnualReportYear {
		return RunSummary{}, api.ErrInvalidYear
	}

	nowMs := now.UnixMilli()
	summary := RunSummary{Year: year}
	reportHeartbeat(ctx, heartbeat, 5, "start")

	acctID := strings.TrimSpace(payload.AccountID)
	if acctID != "" {
		_, created, err := r.Store.GenerateAnnualReportSnapshot(ctx, acctID, payload.UID, year, nowMs)
		if err != nil {
			return summary, err
		}
		summary.Processed = 1
		if created {
			summary.Created = 1
		} else {
			summary.Skipped = 1
		}
		reportHeartbeat(ctx, heartbeat, 100, "completed")
		return summary, nil
	}

	var cursor string
	for {
		if err := ctx.Err(); err != nil {
			return summary, err
		}
		batch, err := r.Store.ListAnnualReportCandidateAccounts(ctx, cursor, defaultPageLimit)
		if err != nil {
			return summary, err
		}
		if len(batch) == 0 {
			break
		}
		for _, acct := range batch {
			if err := ctx.Err(); err != nil {
				return summary, err
			}
			_, created, genErr := r.Store.GenerateAnnualReportSnapshot(ctx, acct.AccountID, acct.UID, year, nowMs)
			if genErr != nil {
				return summary, genErr
			}
			summary.Processed++
			if created {
				summary.Created++
			} else {
				summary.Skipped++
			}
			cursor = acct.AccountID
		}
		pct := min(95, 10+summary.Processed)
		reportHeartbeat(ctx, heartbeat, pct, "aggregating")
		if len(batch) < defaultPageLimit {
			break
		}
	}

	reportHeartbeat(ctx, heartbeat, 100, "completed")
	return summary, nil
}

func reportHeartbeat(ctx context.Context, fn func(context.Context, int, string) error, pct int, stage string) {
	if fn == nil {
		return
	}
	// Job progress heartbeats are advisory; lease renewal and timeouts are managed by the worker loop.
	_ = fn(ctx, pct, stage)
}
