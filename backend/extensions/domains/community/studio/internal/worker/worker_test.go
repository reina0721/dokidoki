package worker

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/search"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/internal/registry"
)

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

type fakeWorkerStore struct {
	api.Store
	schedules        []api.Schedule
	completed        map[string]string
	failed           map[string]string
	publishedDrafts  map[string]bool
	drafts           map[string]api.Draft
	exports          map[string]api.ReportExport
	dailyMetrics     []api.DailyMetric
	audienceProfiles []api.AudienceProfileDay
}

func (f *fakeWorkerStore) ClaimDueSchedules(_ context.Context, now int64, _ int) ([]api.Schedule, error) {
	var due []api.Schedule
	for i := range f.schedules {
		if f.schedules[i].Status == api.ScheduleStatusPending && f.schedules[i].ScheduledAt <= now {
			f.schedules[i].Status = api.ScheduleStatusRunning
			due = append(due, f.schedules[i])
		}
	}
	return due, nil
}
func (f *fakeWorkerStore) GetDraft(_ context.Context, draftID, _ string) (api.Draft, error) {
	d, ok := f.drafts[draftID]
	if !ok {
		return api.Draft{}, api.ErrNotFound
	}
	return d, nil
}
func (f *fakeWorkerStore) MarkDraftPublished(_ context.Context, draftID, _ string, _ int64) error {
	f.publishedDrafts[draftID] = true
	return nil
}
func (f *fakeWorkerStore) CompleteSchedule(_ context.Context, scheduleID, publishedID string, _ int64) error {
	f.completed[scheduleID] = publishedID
	return nil
}
func (f *fakeWorkerStore) FailSchedule(_ context.Context, scheduleID, failureCode string, _ int64) error {
	f.failed[scheduleID] = failureCode
	return nil
}
func (f *fakeWorkerStore) GetReportExportByID(_ context.Context, exportID string) (api.ReportExport, error) {
	r, ok := f.exports[exportID]
	if !ok {
		return api.ReportExport{}, api.ErrNotFound
	}
	return r, nil
}
func (f *fakeWorkerStore) MarkReportExportRunning(_ context.Context, exportID string, _ int64) error {
	r := f.exports[exportID]
	r.Status = api.ExportStatusRunning
	f.exports[exportID] = r
	return nil
}
func (f *fakeWorkerStore) ListDailyMetrics(_ context.Context, _, _, _ string) ([]api.DailyMetric, error) {
	return f.dailyMetrics, nil
}
func (f *fakeWorkerStore) ListAudienceProfiles(_ context.Context, _, _, _ string) ([]api.AudienceProfileDay, error) {
	return f.audienceProfiles, nil
}
func (f *fakeWorkerStore) CompleteReportExport(_ context.Context, exportID, objectKey, contentType string, sizeBytes, now int64) error {
	r := f.exports[exportID]
	r.Status = api.ExportStatusCompleted
	r.ObjectKey = objectKey
	r.ContentType = contentType
	r.SizeBytes = sizeBytes
	r.CompletedAt = now
	f.exports[exportID] = r
	return nil
}
func (f *fakeWorkerStore) FailReportExport(_ context.Context, exportID, failureCode string, _ int64) error {
	r := f.exports[exportID]
	r.Status = api.ExportStatusFailed
	r.FailureCode = failureCode
	f.exports[exportID] = r
	return nil
}

type fakeSearchIndexer struct {
	docs []search.Document
}

func (f *fakeSearchIndexer) UpsertDocument(_ context.Context, doc search.Document) error {
	f.docs = append(f.docs, doc)
	return nil
}

// namedFanoutOutcome mimics feed/api.PublishOutcome (a named struct) to verify structural reflection dispatch.
type namedFanoutOutcome struct{ Mode string }

type fakeFeedFanout struct {
	items []content.FeedItem
}

func (f *fakeFeedFanout) PublishToFollowers(_ context.Context, item content.FeedItem, _ []string, _ int64) (namedFanoutOutcome, error) {
	f.items = append(f.items, item)
	return namedFanoutOutcome{Mode: "push_direct"}, nil
}

type fakeObjectStore struct {
	objectstore.Store
	objects map[string][]byte
	types   map[string]string
}

func (f *fakeObjectStore) PutObject(_ context.Context, in objectstore.PutInput) (objectstore.ObjectInfo, error) {
	data, err := io.ReadAll(in.Body)
	if err != nil {
		return objectstore.ObjectInfo{}, err
	}
	f.objects[in.Key] = data
	f.types[in.Key] = in.ContentType
	return objectstore.ObjectInfo{Key: in.Key, Size: int64(len(data)), ContentType: in.ContentType}, nil
}

func TestMinuteSchedulerPublishesHooksAndNotifiesDownstream(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 5, 0, 0, time.UTC)
	st := &fakeWorkerStore{
		schedules: []api.Schedule{
			{ScheduleID: "sched-due-video", AuthorAccountID: "author-1", AuthorUID: 7, Kind: api.DraftKindVideo, DraftID: "draft-1", Title: "Launch Video", ScheduledAt: now.Add(-time.Minute).UnixMilli(), Status: api.ScheduleStatusPending},
			{ScheduleID: "sched-due-draft", AuthorAccountID: "author-1", AuthorUID: 7, Kind: api.DraftKindPodcast, DraftID: "draft-2", Title: "Podcast Ep1", ScheduledAt: now.UnixMilli(), Status: api.ScheduleStatusPending},
			{ScheduleID: "sched-due-fail", AuthorAccountID: "author-1", AuthorUID: 7, Kind: api.DraftKindArticle, TargetID: "art-fail", ScheduledAt: now.UnixMilli(), Status: api.ScheduleStatusPending},
			{ScheduleID: "sched-future", AuthorAccountID: "author-1", AuthorUID: 7, Kind: api.DraftKindVideo, TargetID: "v-future", ScheduledAt: now.Add(5 * time.Minute).UnixMilli(), Status: api.ScheduleStatusPending},
		},
		drafts: map[string]api.Draft{
			"draft-1": {DraftID: "draft-1", AuthorAccountID: "author-1", Kind: api.DraftKindVideo, Title: "Launch Video", Summary: "Intro"},
			"draft-2": {DraftID: "draft-2", AuthorAccountID: "author-1", Kind: api.DraftKindPodcast, Title: "Podcast Ep1"},
		},
		completed:       map[string]string{},
		failed:          map[string]string{},
		publishedDrafts: map[string]bool{},
	}

	hooks := registry.NewPublishHooks()
	if err := hooks.AddPublishHook(content.PublishHook{
		Kind: api.DraftKindVideo,
		Publish: func(_ context.Context, authorID, _ string, payload []byte, _ int64) (string, error) {
			if authorID != "author-1" || len(payload) == 0 {
				return "", errors.New("missing author or draft payload")
			}
			return "video-uuid-published-1", nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := hooks.AddPublishHook(content.PublishHook{
		Kind: api.DraftKindArticle,
		Publish: func(context.Context, string, string, []byte, int64) (string, error) {
			return "", errors.New("simulated hook failure")
		},
	}); err != nil {
		t.Fatal(err)
	}

	idx := &fakeSearchIndexer{}
	fan := &fakeFeedFanout{}
	runner := &PublishRunner{
		Store:         st,
		Hooks:         hooks.Seal(),
		SearchIndexer: idx,
		FeedFanout:    fan,
		Clock:         clock.Source(fixedClock{now: now}),
	}

	if runner.ScheduleSpec().Interval != time.Minute {
		t.Fatalf("expected 1-minute sweep interval, got %v", runner.ScheduleSpec().Interval)
	}
	published, err := runner.ProcessDue(context.Background(), now.UnixMilli())
	if err != nil {
		t.Fatalf("ProcessDue: %v", err)
	}
	if published != 2 {
		t.Fatalf("published = %d, want 2", published)
	}
	if st.completed["sched-due-video"] != "video-uuid-published-1" {
		t.Fatalf("expected video hook published ID, got %q", st.completed["sched-due-video"])
	}
	if !st.publishedDrafts["draft-1"] || !st.publishedDrafts["draft-2"] {
		t.Fatalf("expected both due drafts marked published, got %+v", st.publishedDrafts)
	}
	if st.failed["sched-due-fail"] != "publish_hook_failed" {
		t.Fatalf("expected failed hook recorded, got %+v", st.failed)
	}
	if _, ranFuture := st.completed["sched-future"]; ranFuture {
		t.Fatal("future schedule must not be published before scheduledAt")
	}
	if len(idx.docs) != 2 || len(fan.items) != 2 {
		t.Fatalf("expected search indexer & feed fanout notified twice, got search=%d feed=%d", len(idx.docs), len(fan.items))
	}
}

func TestExportWorkerGeneratesValidCSVAndPDF(t *testing.T) {
	now := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	st := &fakeWorkerStore{
		exports: map[string]api.ReportExport{
			"exp-csv": {ExportID: "exp-csv", AuthorAccountID: "author-1", Format: api.ExportFormatCSV, Range: api.Range7d, Status: api.ExportStatusPending},
			"exp-pdf": {ExportID: "exp-pdf", AuthorAccountID: "author-1", Format: api.ExportFormatPDF, Range: api.Range30d, Status: api.ExportStatusPending},
		},
		dailyMetrics: []api.DailyMetric{
			{Date: "2026-12-07", AuthorAccountID: "author-1", NewFollowers: 10, Views: 500, Likes: 80},
		},
		audienceProfiles: []api.AudienceProfileDay{
			{Date: "2026-12-07", AuthorAccountID: "author-1", Devices: api.DeviceDistribution{Web: 20}, NewViewers: 12, ReturningViewers: 8},
		},
	}
	objs := &fakeObjectStore{objects: map[string][]byte{}, types: map[string]string{}}
	runner := &ExportRunner{
		Store:   st,
		Objects: objs,
		Clock:   fixedClock{now: now},
	}

	if err := runner.ProcessExport(context.Background(), "exp-csv", nil); err != nil {
		t.Fatalf("ProcessExport CSV: %v", err)
	}
	csvRec := st.exports["exp-csv"]
	if csvRec.Status != api.ExportStatusCompleted || csvRec.SizeBytes <= 0 {
		t.Fatalf("unexpected CSV export state: %+v", csvRec)
	}
	if !bytes.Contains(objs.objects[csvRec.ObjectKey], []byte("date,newFollowers")) {
		t.Fatalf("unexpected CSV bytes in object store: %q", string(objs.objects[csvRec.ObjectKey]))
	}

	if err := runner.ProcessExport(context.Background(), "exp-pdf", nil); err != nil {
		t.Fatalf("ProcessExport PDF: %v", err)
	}
	pdfRec := st.exports["exp-pdf"]
	if pdfRec.Status != api.ExportStatusCompleted || pdfRec.ContentType != "application/pdf" {
		t.Fatalf("unexpected PDF export state: %+v", pdfRec)
	}
	if !bytes.HasPrefix(objs.objects[pdfRec.ObjectKey], []byte("%PDF-")) {
		t.Fatalf("expected valid %%PDF- binary in object storage")
	}
}
