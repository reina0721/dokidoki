// Package fanout implements the hybrid push/pull fanout decision engine and
// async feed.fanout-write job handler for domains.feed without storage driver imports.
package fanout

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/config"
)

// WriteJobPayload carries one bounded write-fanout chunk through the durable job queue.
// No json tags are used outside internal/http; Go matches exported fields deterministically.
type WriteJobPayload struct {
	Item                content.FeedItem
	RecipientAccountIDs []string
}

// Service implements api.Fanout (feed.fanout@1).
type Service struct {
	Store      api.Store
	Jobs       jobs.Enqueuer
	RuntimeCfg runtimecfg.Reader
	Clock      clock.Source
}

func sanitizeRecipients(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, id := range raw {
		trimmed := strings.TrimSpace(id)
		if trimmed == "" {
			continue
		}
		if _, dup := seen[trimmed]; dup {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	return out
}

func computeExpiresAt(clk clock.Source, retentionDays int) int64 {
	if retentionDays < 1 {
		retentionDays = config.DefaultInboxRetentionDays
	}
	return clock.Now(clk).Add(time.Duration(retentionDays) * 24 * time.Hour).UnixMilli()
}

// PublishToFollowers applies the hybrid push/pull fanout threshold from runtimecfg "feed":
//   - totalFollowers >= celebrityFollowerThreshold: skips write-fanout (pull-mode celebrity);
//   - totalFollowers < celebrityFollowerThreshold: enqueues chunked feed.fanout-write jobs
//     (or batch-inserts directly into feed-inbox when no durable job queue is wired).
func (s *Service) PublishToFollowers(ctx context.Context, item content.FeedItem, followerAccountIDs []string, totalFollowers int64) (api.PublishOutcome, error) {
	normKind, ok := api.NormalizeKind(item.Kind)
	if !ok || normKind == api.KindAll {
		return api.PublishOutcome{}, api.ErrInvalidKind
	}
	item.Kind = normKind
	item.ID = strings.TrimSpace(item.ID)
	if item.ID == "" {
		return api.PublishOutcome{Mode: api.ModeNoop}, nil
	}
	if item.CreatedAt <= 0 {
		item.CreatedAt = clock.Now(s.Clock).UnixMilli()
	}

	cfg := config.Load(ctx, s.RuntimeCfg)
	recipients := sanitizeRecipients(followerAccountIDs)
	effectiveTotal := totalFollowers
	if effectiveTotal <= 0 {
		effectiveTotal = int64(len(recipients))
	}
	if effectiveTotal >= int64(cfg.CelebrityFollowerThreshold) {
		return api.PublishOutcome{Mode: api.ModePullCelebrity}, nil
	}
	if len(recipients) == 0 {
		return api.PublishOutcome{Mode: api.ModeNoop}, nil
	}

	batchSize := cfg.FanoutBatchSize
	if batchSize < 1 {
		batchSize = config.DefaultFanoutBatchSize
	}

	if s.Jobs != nil {
		batches := 0
		for start := 0; start < len(recipients); start += batchSize {
			end := start + batchSize
			if end > len(recipients) {
				end = len(recipients)
			}
			chunk := recipients[start:end]
			raw, err := json.Marshal(WriteJobPayload{
				Item:                item,
				RecipientAccountIDs: chunk,
			})
			if err != nil {
				return api.PublishOutcome{}, err
			}
			dedupeKey := fmt.Sprintf("feed-fanout:%s:%s:%d", item.Kind, item.ID, batches)
			_, err = s.Jobs.Enqueue(ctx, jobs.Request{
				Queue:       jobs.QueueGeneral,
				Kind:        api.JobKindFanoutWrite,
				DedupeKey:   dedupeKey,
				Payload:     raw,
				MaxAttempts: 5,
			})
			if err != nil && !errors.Is(err, jobs.ErrDuplicateJob) {
				return api.PublishOutcome{}, err
			}
			batches++
		}
		return api.PublishOutcome{
			Mode:            api.ModePushEnqueued,
			EnqueuedBatches: batches,
		}, nil
	}

	if s.Store == nil {
		return api.PublishOutcome{}, api.ErrUnavailable
	}
	expiresAt := computeExpiresAt(s.Clock, cfg.InboxRetentionDays)
	insertedTotal := 0
	for start := 0; start < len(recipients); start += batchSize {
		end := start + batchSize
		if end > len(recipients) {
			end = len(recipients)
		}
		n, err := s.Store.BatchInsertInbox(ctx, item, recipients[start:end], expiresAt)
		if err != nil {
			return api.PublishOutcome{}, err
		}
		insertedTotal += n
	}
	return api.PublishOutcome{
		Mode:          api.ModePushDirect,
		InsertedCount: insertedTotal,
	}, nil
}

// WorkerHandler constructs the jobs.handlers@1 specification for "feed.fanout-write".
func WorkerHandler(st api.Store, runtimeCfg runtimecfg.Reader, clk clock.Source) jobs.HandlerSpec {
	return jobs.HandlerSpec{
		ID:    api.JobKindFanoutWrite,
		Queue: jobs.QueueGeneral,
		Kind:  api.JobKindFanoutWrite,
		Lease: 2 * time.Minute,
		Handle: func(ctx context.Context, job jobs.JobContext) error {
			if st == nil {
				return api.ErrUnavailable
			}
			var payload WriteJobPayload
			if err := json.Unmarshal(job.Payload, &payload); err != nil {
				return err
			}
			normKind, ok := api.NormalizeKind(payload.Item.Kind)
			if !ok || normKind == api.KindAll {
				return api.ErrInvalidKind
			}
			payload.Item.Kind = normKind
			payload.Item.ID = strings.TrimSpace(payload.Item.ID)
			if payload.Item.ID == "" {
				return nil
			}
			recipients := sanitizeRecipients(payload.RecipientAccountIDs)
			if len(recipients) == 0 {
				return nil
			}
			cfg := config.Load(ctx, runtimeCfg)
			batchSize := cfg.FanoutBatchSize
			if batchSize < 1 {
				batchSize = config.DefaultFanoutBatchSize
			}
			expiresAt := computeExpiresAt(clk, cfg.InboxRetentionDays)
			for start := 0; start < len(recipients); start += batchSize {
				end := start + batchSize
				if end > len(recipients) {
					end = len(recipients)
				}
				if _, err := st.BatchInsertInbox(ctx, payload.Item, recipients[start:end], expiresAt); err != nil {
					return err
				}
				if job.Heartbeat != nil {
					pct := (end * 100) / len(recipients)
					_ = job.Heartbeat(ctx, pct, "fanout_write")
				}
			}
			return nil
		},
	}
}
