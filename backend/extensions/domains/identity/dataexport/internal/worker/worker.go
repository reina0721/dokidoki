package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/dataexport/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/dataexport/internal/archive"
)

const (
	JobKindPackage       = "dataexport.package"
	JobKindExpireCleanup = "dataexport.expire-cleanup"
	ScheduleExpireSweep  = "dataexport.expire-sweep"

	ArchiveTTL       = 7 * 24 * time.Hour
	SweepBatchSize   = 100
	MaxSweepBatches  = 50
	PackageJobLease  = 10 * time.Minute
	CleanupJobLease  = 5 * time.Minute
	SweepInterval    = time.Hour
)

// PackagePayload carries ephemeral job inputs needed to assemble an encrypted ZIP archive.
// The archive password is never persisted in user-data-exports.
type PackagePayload struct {
	ExportID        string `json:"exportId"`
	AccountID       string `json:"accountId"`
	ArchivePassword string `json:"archivePassword"`
}

// PackageHandler returns the jobs.HandlerSpec for async personal data archive packaging.
func PackageHandler(st api.Store, objects objectstore.Store, sources []content.ExportSource, clk clock.Source) jobs.HandlerSpec {
	ordered := slices.Clone(sources)
	slices.SortFunc(ordered, func(a, b content.ExportSource) int {
		return strings.Compare(a.ID, b.ID)
	})
	return jobs.HandlerSpec{
		ID:    JobKindPackage,
		Queue: jobs.QueueGeneral,
		Kind:  JobKindPackage,
		Lease: PackageJobLease,
		Handle: func(ctx context.Context, job jobs.JobContext) error {
			if st == nil {
				return api.ErrStoreUnavailable
			}
			if objects == nil {
				return objectstore.ErrUnavailable
			}
			var payload PackagePayload
			if err := json.Unmarshal(job.Payload, &payload); err != nil {
				return fmt.Errorf("decode dataexport package payload: %w", err)
			}
			defer func() {
				payload.ArchivePassword = ""
			}()
			if payload.ExportID == "" || payload.AccountID == "" || payload.ArchivePassword == "" {
				if payload.ExportID != "" {
					_ = st.MarkFailed(ctx, payload.ExportID, "invalid_payload") // Recording permanent payload failure before aborting job.
				}
				return errors.New("incomplete dataexport package payload")
			}

			claimed, err := st.MarkProcessing(ctx, payload.ExportID)
			if err != nil {
				return err
			}
			if !claimed {
				return nil
			}
			if job.Heartbeat != nil {
				_ = job.Heartbeat(ctx, 10, JobKindPackage) // Heartbeat is advisory progress reporting; packaging proceeds regardless.
			}

			entries := make([]archive.Entry, 0, len(ordered))
			for idx, src := range ordered {
				if err := ctx.Err(); err != nil {
					return err
				}
				data, exportErr := src.Export(ctx, payload.AccountID)
				if exportErr != nil {
					_ = st.MarkFailed(ctx, payload.ExportID, "source_export_failed") // Best-effort status transition before propagating job error.
					return fmt.Errorf("export source %s: %w", src.ID, exportErr)
				}
				filename := strings.TrimSpace(src.Filename)
				if filename == "" {
					filename = src.ID + ".json"
				}
				entries = append(entries, archive.Entry{
					SourceID: src.ID,
					Filename: filename,
					Data:     data,
				})
				if job.Heartbeat != nil && len(ordered) > 0 {
					pct := 10 + (60*(idx+1))/len(ordered)
					_ = job.Heartbeat(ctx, pct, JobKindPackage) // Heartbeat is advisory progress reporting; packaging proceeds regardless.
				}
			}

			now := clock.Now(clk).UTC()
			zipBytes, err := archive.BuildEncryptedZIP(payload.ExportID, payload.AccountID, now, payload.ArchivePassword, entries)
			if err != nil {
				_ = st.MarkFailed(ctx, payload.ExportID, "archive_build_failed") // Best-effort status transition before propagating archive build error.
				return err
			}
			if job.Heartbeat != nil {
				_ = job.Heartbeat(ctx, 85, JobKindPackage) // Heartbeat is advisory progress reporting; packaging proceeds regardless.
			}

			safeAccount := strings.NewReplacer("/", "-", "\\", "-", "?", "-", "#", "-").Replace(payload.AccountID)
			objectKey := fmt.Sprintf("data-exports/%s/%s.zip", safeAccount, payload.ExportID)
			if !objectstore.ValidObjectKey(objectKey) {
				_ = st.MarkFailed(ctx, payload.ExportID, "invalid_object_key") // Best-effort status transition before propagating object key error.
				return objectstore.ErrInvalidKey
			}

			if _, err := objects.PutObject(ctx, objectstore.PutInput{
				Key:          objectKey,
				Body:         bytes.NewReader(zipBytes),
				Size:         int64(len(zipBytes)),
				ContentType:  "application/zip",
				CacheControl: "private, no-store",
			}); err != nil {
				_ = st.MarkFailed(ctx, payload.ExportID, "storage_upload_failed") // Best-effort status transition before propagating upload error.
				return err
			}

			readyAt := now.UnixMilli()
			expiresAt := now.Add(ArchiveTTL).UnixMilli()
			if err := st.MarkReady(ctx, payload.ExportID, objectKey, int64(len(zipBytes)), readyAt, expiresAt); err != nil {
				return err
			}
			if job.Heartbeat != nil {
				_ = job.Heartbeat(ctx, 100, JobKindPackage) // Final advisory progress heartbeat after ready transition.
			}
			return nil
		},
	}
}

// ExpireCleanupHandler deletes expired archive objects from object storage and marks records expired.
func ExpireCleanupHandler(st api.Store, objects objectstore.Store, clk clock.Source) jobs.HandlerSpec {
	return jobs.HandlerSpec{
		ID:    JobKindExpireCleanup,
		Queue: jobs.QueueGeneral,
		Kind:  JobKindExpireCleanup,
		Lease: CleanupJobLease,
		Handle: func(ctx context.Context, _ jobs.JobContext) error {
			if st == nil {
				return api.ErrStoreUnavailable
			}
			if objects == nil {
				return objectstore.ErrUnavailable
			}
			nowMillis := clock.Now(clk).UnixMilli()
			var errs []error
			for range MaxSweepBatches {
				if err := ctx.Err(); err != nil {
					return err
				}
				expired, err := st.ListExpiredReady(ctx, nowMillis, SweepBatchSize)
				if err != nil {
					return err
				}
				if len(expired) == 0 {
					break
				}
				progressed := 0
				for _, rec := range expired {
					if rec.ObjectKey != "" {
						if delErr := objects.DeleteObject(ctx, rec.ObjectKey); delErr != nil && !errors.Is(delErr, objectstore.ErrNotFound) {
							errs = append(errs, fmt.Errorf("delete expired export %s: %w", rec.ExportID, delErr))
							continue
						}
					}
					if markErr := st.MarkExpired(ctx, rec.ExportID); markErr != nil {
						errs = append(errs, fmt.Errorf("mark expired export %s: %w", rec.ExportID, markErr))
						continue
					}
					progressed++
				}
				if len(expired) < SweepBatchSize || progressed == 0 {
					break
				}
			}
			return errors.Join(errs...)
		},
	}
}

// ExpireSweepSchedule runs expired archive cleanup once per hour on QueueGeneral.
func ExpireSweepSchedule() jobs.ScheduleSpec {
	return jobs.ScheduleSpec{
		ID:       ScheduleExpireSweep,
		Queue:    jobs.QueueGeneral,
		Kind:     JobKindExpireCleanup,
		Interval: SweepInterval,
	}
}
