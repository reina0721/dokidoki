// Package worker implements the minute-precision scheduled publishing worker
// (domains.studio.worker) and the heavy async CSV/PDF business report export
// worker (domains.studio.export-worker).
package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/search"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/internal/analytics"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/internal/registry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/internal/reports"
)

const defaultClaimBatchLimit = 50

// ExportJobPayload carries the export identifier through the heavy job queue.
// Exported field names match JSON keys case-insensitively without json tags.
type ExportJobPayload struct {
	ExportID string
}

// SearchIndexer structurally matches search.indexer@1.0.0 without importing community/search/api.
type SearchIndexer interface {
	UpsertDocument(ctx context.Context, doc search.Document) error
}

// PublishRunner claims due schedules atomically, executes matching studio.publish-hooks@1
// contributors (or transitions cloud drafts to published), and notifies optional search
// indexers and feed fanout consumers.
type PublishRunner struct {
	Store         api.Store
	Hooks         *registry.Registry
	SearchIndex   search.IndexClient
	SearchIndexer SearchIndexer
	FeedFanout    any
	Clock         clock.Source
}

// HandlerSpec returns the jobs.handlers@1 specification for "studio.publish-due".
func (r *PublishRunner) HandlerSpec() jobs.HandlerSpec {
	return jobs.HandlerSpec{
		ID:    api.JobKindPublishDue,
		Queue: jobs.QueueGeneral,
		Kind:  api.JobKindPublishDue,
		Lease: 2 * time.Minute,
		Handle: func(ctx context.Context, _ jobs.JobContext) error {
			_, err := r.ProcessDue(ctx, clock.Now(r.Clock).UnixMilli())
			return err
		},
	}
}

// ScheduleSpec returns the minute-interval jobs.schedules@1 specification for "studio.publish-sweep".
func (r *PublishRunner) ScheduleSpec() jobs.ScheduleSpec {
	return jobs.ScheduleSpec{
		ID:       api.JobIDPublishSweep,
		Queue:    jobs.QueueGeneral,
		Kind:     api.JobKindPublishDue,
		Interval: time.Minute,
	}
}

// ProcessDue atomically claims due schedules (scheduledAt <= now) and publishes each one.
func (r *PublishRunner) ProcessDue(ctx context.Context, now int64) (int, error) {
	if r == nil || r.Store == nil {
		return 0, api.ErrStorageUnavailable
	}
	if now <= 0 {
		now = clock.Now(r.Clock).UnixMilli()
	}
	due, err := r.Store.ClaimDueSchedules(ctx, now, defaultClaimBatchLimit)
	if err != nil {
		return 0, err
	}
	publishedCount := 0
	for _, sched := range due {
		payload := sched.Payload
		title := sched.Title
		var draft *api.Draft
		if sched.DraftID != "" {
			if dr, gErr := r.Store.GetDraft(ctx, sched.DraftID, sched.AuthorAccountID); gErr == nil {
				draft = &dr
				if title == "" {
					title = dr.Title
				}
				if len(payload) == 0 {
					if raw, mErr := json.Marshal(map[string]any{
						"draftId":       dr.DraftID,
						"kind":          dr.Kind,
						"title":         dr.Title,
						"description":   dr.Summary,
						"body":          dr.Body,
						"cover":         dr.CoverAssetKey,
						"partition":     dr.Partition,
						"subPartition":  dr.SubPartition,
						"visibility":    dr.Visibility,
						"tags":          dr.Tags,
						"mediaKeys":     dr.MediaKeys,
						"metadata":      dr.Metadata,
						"authorUid":     dr.AuthorUID,
					}); mErr == nil {
						payload = raw
					}
				}
			}
		}

		var publishedID string
		if r.Hooks != nil {
			if hook, found := r.Hooks.Get(sched.Kind); found && hook.Publish != nil {
				pubID, hErr := hook.Publish(ctx, sched.AuthorAccountID, sched.TargetID, payload, now)
				if hErr != nil {
					_ = r.Store.FailSchedule(ctx, sched.ScheduleID, "publish_hook_failed", now)
					continue
				}
				publishedID = strings.TrimSpace(pubID)
			}
		}
		if sched.DraftID != "" {
			if mErr := r.Store.MarkDraftPublished(ctx, sched.DraftID, sched.AuthorAccountID, now); mErr != nil {
				_ = r.Store.FailSchedule(ctx, sched.ScheduleID, "draft_publish_failed", now)
				continue
			}
			if publishedID == "" {
				publishedID = sched.DraftID
			}
		}
		if publishedID == "" {
			publishedID = sched.TargetID
		}
		if publishedID == "" {
			publishedID = sched.ScheduleID
		}
		if cErr := r.Store.CompleteSchedule(ctx, sched.ScheduleID, publishedID, now); cErr != nil {
			return publishedCount, cErr
		}
		publishedCount++

		// Best-effort post-publish notifications to optional search indexer and feed fanout.
		var summary, cover, partition string
		var tags []string
		if draft != nil {
			summary = draft.Summary
			cover = draft.CoverAssetKey
			partition = draft.Partition
			tags = draft.Tags
		}
		r.notifySearch(ctx, search.Document{
			ID:              publishedID,
			Kind:            sched.Kind,
			Title:           title,
			Body:            summary,
			Tags:            tags,
			AuthorAccountID: sched.AuthorAccountID,
			AuthorUID:       sched.AuthorUID,
			Partition:       partition,
			PublishedAt:     now,
		})
		r.notifyFeed(ctx, content.FeedItem{
			Kind:            sched.Kind,
			ID:              publishedID,
			Title:           title,
			Summary:         summary,
			CoverURL:        cover,
			AuthorAccountID: sched.AuthorAccountID,
			AuthorUID:       sched.AuthorUID,
			Partition:       partition,
			Tags:            tags,
			CreatedAt:       now,
		})
	}
	return publishedCount, nil
}

func (r *PublishRunner) notifySearch(ctx context.Context, doc search.Document) {
	if r.SearchIndexer != nil {
		_ = r.SearchIndexer.UpsertDocument(ctx, doc)
		return
	}
	if r.SearchIndex != nil && r.SearchIndex.Enabled() {
		_ = r.SearchIndex.Upsert(ctx, doc)
	}
}

func (r *PublishRunner) notifyFeed(ctx context.Context, item content.FeedItem) {
	if r.FeedFanout == nil {
		return
	}
	switch fn := r.FeedFanout.(type) {
	case interface {
		PublishItem(context.Context, content.FeedItem) error
	}:
		_ = fn.PublishItem(ctx, item)
		return
	case interface {
		NotifyPublished(context.Context, content.FeedItem) error
	}:
		_ = fn.NotifyPublished(ctx, item)
		return
	}
	// Structural fallback for feed.fanout@1 whose PublishToFollowers returns a named outcome struct.
	val := reflect.ValueOf(r.FeedFanout)
	if !val.IsValid() || (val.Kind() == reflect.Pointer && val.IsNil()) {
		return
	}
	method := val.MethodByName("PublishToFollowers")
	if !method.IsValid() {
		return
	}
	mt := method.Type()
	if mt.NumIn() == 4 &&
		mt.In(0) == reflect.TypeFor[context.Context]() &&
		mt.In(1) == reflect.TypeFor[content.FeedItem]() &&
		mt.In(2) == reflect.TypeFor[[]string]() &&
		mt.In(3) == reflect.TypeFor[int64]() {
		_ = method.Call([]reflect.Value{
			reflect.ValueOf(ctx),
			reflect.ValueOf(item),
			reflect.ValueOf([]string{}),
			reflect.ValueOf(int64(0)),
		})
	}
}

// ExportRunner generates CSV or PDF creator business reports on QueueHeavy and uploads
// the artifact into storage.objects@1.
type ExportRunner struct {
	Store   api.Store
	Objects objectstore.Store
	Clock   clock.Source
}

// HandlerSpec returns the jobs.heavy-handlers@1 specification for "studio.export-report".
func (e *ExportRunner) HandlerSpec() jobs.HandlerSpec {
	return jobs.HandlerSpec{
		ID:    api.JobKindExportReport,
		Queue: jobs.QueueHeavy,
		Kind:  api.JobKindExportReport,
		Lease: 5 * time.Minute,
		Handle: func(ctx context.Context, job jobs.JobContext) error {
			var payload ExportJobPayload
			if err := json.Unmarshal(job.Payload, &payload); err != nil {
				return err
			}
			return e.ProcessExport(ctx, payload.ExportID, job.Heartbeat)
		},
	}
}

// ProcessExport renders the requested CSV or PDF report and persists it to object storage.
func (e *ExportRunner) ProcessExport(ctx context.Context, exportID string, heartbeat func(context.Context, int, string) error) error {
	if e == nil || e.Store == nil {
		return api.ErrStorageUnavailable
	}
	exportID = strings.TrimSpace(exportID)
	if exportID == "" {
		return api.ErrInvalidInput
	}
	nowTime := clock.Now(e.Clock).UTC()
	now := nowTime.UnixMilli()

	rec, err := e.Store.GetReportExportByID(ctx, exportID)
	if err != nil {
		return err
	}
	if err := e.Store.MarkReportExportRunning(ctx, exportID, now); err != nil {
		return err
	}
	if heartbeat != nil {
		_ = heartbeat(ctx, 15, "loading_metrics")
	}

	normRange, days, ok := api.NormalizeRange(rec.Range, api.Range30d)
	if !ok {
		_ = e.Store.FailReportExport(ctx, exportID, "invalid_range", now)
		return api.ErrInvalidInput
	}
	curStart, curEnd, prevStart, prevEnd := analytics.DateWindow(nowTime, days)
	curRows, err := e.Store.ListDailyMetrics(ctx, rec.AuthorAccountID, curStart, curEnd)
	if err != nil {
		_ = e.Store.FailReportExport(ctx, exportID, "metrics_load_failed", now)
		return err
	}
	prevRows, err := e.Store.ListDailyMetrics(ctx, rec.AuthorAccountID, prevStart, prevEnd)
	if err != nil {
		_ = e.Store.FailReportExport(ctx, exportID, "metrics_load_failed", now)
		return err
	}
	audRows, err := e.Store.ListAudienceProfiles(ctx, rec.AuthorAccountID, curStart, curEnd)
	if err != nil {
		_ = e.Store.FailReportExport(ctx, exportID, "audience_load_failed", now)
		return err
	}
	overview := analytics.BuildOverview(normRange, days, curStart, curEnd, curRows, prevRows, rec.AuthorAccountID)
	audience := analytics.AggregateAudience(normRange, days, curStart, curEnd, audRows, 20)

	if heartbeat != nil {
		_ = heartbeat(ctx, 55, "rendering_report")
	}

	var data []byte
	var contentType, ext string
	switch strings.ToLower(strings.TrimSpace(rec.Format)) {
	case api.ExportFormatCSV:
		data, err = reports.GenerateCSV(rec.AuthorAccountID, overview, audience)
		contentType = "text/csv; charset=utf-8"
		ext = ".csv"
	case api.ExportFormatPDF:
		data, err = reports.GeneratePDF(rec.AuthorAccountID, overview, audience, nowTime)
		contentType = "application/pdf"
		ext = ".pdf"
	default:
		_ = e.Store.FailReportExport(ctx, exportID, "unsupported_format", now)
		return api.ErrInvalidInput
	}
	if err != nil {
		_ = e.Store.FailReportExport(ctx, exportID, "render_failed", now)
		return err
	}

	if e.Objects == nil {
		_ = e.Store.FailReportExport(ctx, exportID, "object_storage_unavailable", now)
		return errors.New("object storage unavailable for studio report export")
	}
	if heartbeat != nil {
		_ = heartbeat(ctx, 85, "uploading_report")
	}
	objectKey := "studio-reports/" + rec.AuthorAccountID + "/" + rec.ExportID + ext
	if _, err := e.Objects.PutObject(ctx, objectstore.PutInput{
		Key:          objectKey,
		Body:         bytes.NewReader(data),
		Size:         int64(len(data)),
		ContentType:  contentType,
		CacheControl: "private, max-age=300",
	}); err != nil {
		_ = e.Store.FailReportExport(ctx, exportID, "upload_failed", now)
		return err
	}
	doneAt := clock.Now(e.Clock).UnixMilli()
	if err := e.Store.CompleteReportExport(ctx, exportID, objectKey, contentType, int64(len(data)), doneAt); err != nil {
		return err
	}
	if heartbeat != nil {
		_ = heartbeat(ctx, 100, "completed")
	}
	return nil
}
