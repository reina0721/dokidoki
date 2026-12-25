package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
)

const (
	defaultListPageSize = 20
	maxListPageSize     = 100
)

func toScheduleRecord(doc scheduleDocument) jobs.ScheduleRecord {
	var lastRun *time.Time
	if doc.LastRunAt != nil {
		t := doc.LastRunAt.UTC()
		lastRun = &t
	}
	return jobs.ScheduleRecord{
		ID:         doc.ScheduleID,
		Queue:      doc.Queue,
		Kind:       doc.Kind,
		IntervalMs: doc.IntervalMs,
		CronExpr:   doc.CronExpr,
		LastRunAt:  lastRun,
		NextRunAt:  doc.NextRunAt.UTC(),
		LastJobID:  doc.LastJobID,
		UpdatedAt:  doc.UpdatedAt.UTC(),
	}
}

// ListJobs queries durable background jobs with queue/kind/state/query filtering and pagination.
func (s *Store) ListJobs(ctx context.Context, filter jobs.ListFilter) ([]jobs.Record, int64, error) {
	opCtx, col, err := s.collection(ctx, JobsCollection)
	if err != nil {
		return nil, 0, err
	}

	page := filter.Page
	if page < 1 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize <= 0 {
		pageSize = defaultListPageSize
	}
	if pageSize > maxListPageSize {
		pageSize = maxListPageSize
	}

	var preds []datastore.Filter
	if qName := strings.TrimSpace(filter.Queue); qName != "" {
		preds = append(preds, datastore.Eq("queue", qName))
	}
	if kind := strings.TrimSpace(filter.Kind); kind != "" {
		preds = append(preds, datastore.Eq("kind", kind))
	}
	if state := strings.TrimSpace(string(filter.State)); state != "" {
		preds = append(preds, datastore.Eq("status", state))
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		preds = append(preds, datastore.Or(
			datastore.Contains("jobId", q, true),
			datastore.Contains("kind", q, true),
			datastore.Contains("dedupeKey", q, true),
			datastore.Contains("stage", q, true),
			datastore.Contains("lastError", q, true),
		))
	}
	pred := datastore.And(preds...)

	total, err := col.Count(opCtx, pred)
	if err != nil {
		return nil, 0, wrapStoreErr(err)
	}
	skip := int64((page - 1) * pageSize)
	if total == 0 || skip >= total {
		return []jobs.Record{}, total, nil
	}

	var docs []jobDocument
	if err := col.Find(opCtx, pred, datastore.FindOptions{
		Sort: []datastore.SortField{
			datastore.Desc("updatedAt"),
			datastore.Desc("jobId"),
		},
		Skip:  skip,
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, wrapStoreErr(err)
	}

	out := make([]jobs.Record, 0, len(docs))
	for _, doc := range docs {
		out = append(out, toRecord(doc))
	}
	return out, total, nil
}

// QueueSummary counts jobs grouped by queue and lifecycle state across all known queues.
func (s *Store) QueueSummary(ctx context.Context) ([]jobs.QueueStats, error) {
	opCtx, col, err := s.collection(ctx, JobsCollection)
	if err != nil {
		return nil, err
	}

	type bucketRow struct {
		Queue  string `store:"queue" json:"queue"`
		Status string `store:"status" json:"status"`
		Count  int64  `store:"count" json:"count"`
	}
	var rows []bucketRow
	if err := col.AggregateGroup(opCtx, datastore.GroupQuery{
		GroupBy: []string{"queue", "status"},
		Metrics: []datastore.GroupMetric{
			{As: "count", Func: datastore.AggCount},
		},
	}, &rows); err != nil {
		return nil, wrapStoreErr(err)
	}

	order := []string{jobs.QueueGeneral, jobs.QueueMedia, jobs.QueueHeavy}
	byQueue := make(map[string]*jobs.QueueStats, len(order))
	for _, q := range order {
		byQueue[q] = &jobs.QueueStats{Queue: q}
	}
	for _, row := range rows {
		qName := strings.TrimSpace(row.Queue)
		if qName == "" {
			continue
		}
		st, ok := byQueue[qName]
		if !ok {
			st = &jobs.QueueStats{Queue: qName}
			byQueue[qName] = st
			order = append(order, qName)
		}
		switch jobs.State(row.Status) {
		case jobs.StatePending:
			st.Pending += row.Count
		case jobs.StateRunning:
			st.Running += row.Count
		case jobs.StateSucceeded:
			st.Succeeded += row.Count
		case jobs.StateFailed:
			st.Failed += row.Count
		case jobs.StateManual:
			st.Manual += row.Count
		case jobs.StateCanceled:
			st.Canceled += row.Count
		}
		st.Total += row.Count
	}

	out := make([]jobs.QueueStats, 0, len(order))
	for _, q := range order {
		out = append(out, *byQueue[q])
	}
	return out, nil
}

// RetryJob resets a terminal failed, manual (dead-letter), or canceled job back to pending
// with immediate runAt and reset attempt counter so workers pick it up cleanly.
func (s *Store) RetryJob(ctx context.Context, jobID string) (jobs.Record, error) {
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return jobs.Record{}, jobs.ErrJobNotFound
	}
	opCtx, col, err := s.collection(ctx, JobsCollection)
	if err != nil {
		return jobs.Record{}, err
	}

	var existing jobDocument
	if err := col.FindOne(opCtx, datastore.Eq("jobId", jobID), datastore.FindOneOptions{}, &existing); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return jobs.Record{}, jobs.ErrJobNotFound
		}
		return jobs.Record{}, wrapStoreErr(err)
	}
	switch jobs.State(existing.Status) {
	case jobs.StateFailed, jobs.StateManual, jobs.StateCanceled:
	default:
		return jobs.Record{}, jobs.ErrJobNotRetryable
	}

	now := s.nowUTC()
	mut := datastore.NewMutation().
		Set("status", string(jobs.StatePending)).
		Set("attempts", 0).
		Set("progressPct", 0).
		Set("stage", "").
		Set("lastError", "").
		Set("leaseToken", "").
		Unset("leaseUntil", "finishedAt").
		Set("runAt", now).
		Set("updatedAt", now)

	var updated jobDocument
	err = col.FindOneAndUpdate(
		opCtx,
		datastore.And(
			datastore.Eq("jobId", jobID),
			datastore.In("status", []string{
				string(jobs.StateFailed),
				string(jobs.StateManual),
				string(jobs.StateCanceled),
			}),
		),
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return jobs.Record{}, jobs.ErrJobNotRetryable
		}
		if errors.Is(err, datastore.ErrDuplicateKey) {
			return jobs.Record{}, jobs.ErrDuplicateJob
		}
		return jobs.Record{}, wrapStoreErr(err)
	}
	return toRecord(updated), nil
}

// CancelJob cancels a single pending or running job by jobID, fencing out active leases.
func (s *Store) CancelJob(ctx context.Context, jobID string) (jobs.Record, error) {
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return jobs.Record{}, jobs.ErrJobNotFound
	}
	opCtx, col, err := s.collection(ctx, JobsCollection)
	if err != nil {
		return jobs.Record{}, err
	}

	var existing jobDocument
	if err := col.FindOne(opCtx, datastore.Eq("jobId", jobID), datastore.FindOneOptions{}, &existing); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return jobs.Record{}, jobs.ErrJobNotFound
		}
		return jobs.Record{}, wrapStoreErr(err)
	}
	switch jobs.State(existing.Status) {
	case jobs.StatePending, jobs.StateRunning:
	default:
		return jobs.Record{}, jobs.ErrJobNotCancelable
	}

	now := s.nowUTC()
	mut := datastore.NewMutation().
		Set("status", string(jobs.StateCanceled)).
		Set("leaseToken", "").
		Unset("leaseUntil").
		Set("finishedAt", now).
		Set("updatedAt", now)

	var updated jobDocument
	err = col.FindOneAndUpdate(
		opCtx,
		datastore.And(
			datastore.Eq("jobId", jobID),
			datastore.In("status", []string{
				string(jobs.StatePending),
				string(jobs.StateRunning),
			}),
		),
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return jobs.Record{}, jobs.ErrJobNotCancelable
		}
		return jobs.Record{}, wrapStoreErr(err)
	}
	return toRecord(updated), nil
}

// ListSchedules lists all persisted recurring schedule watermarks sorted by scheduleId.
func (s *Store) ListSchedules(ctx context.Context) ([]jobs.ScheduleRecord, error) {
	opCtx, col, err := s.collection(ctx, SchedulesCollection)
	if err != nil {
		return nil, err
	}
	var docs []scheduleDocument
	if err := col.Find(opCtx, datastore.All(), datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Asc("scheduleId")},
		Limit: 200,
	}, &docs); err != nil {
		return nil, wrapStoreErr(err)
	}
	out := make([]jobs.ScheduleRecord, 0, len(docs))
	for _, doc := range docs {
		out = append(out, toScheduleRecord(doc))
	}
	return out, nil
}

// TriggerSchedule immediately enqueues a run for an existing recurring schedule using its
// schedule-scoped dedupe key so duplicate concurrent runs are rejected cleanly.
func (s *Store) TriggerSchedule(ctx context.Context, scheduleID string) (string, error) {
	scheduleID = strings.TrimSpace(scheduleID)
	if scheduleID == "" {
		return "", jobs.ErrScheduleNotFound
	}
	opCtx, schedulesCol, err := s.collection(ctx, SchedulesCollection)
	if err != nil {
		return "", err
	}
	var doc scheduleDocument
	if err := schedulesCol.FindOne(opCtx, datastore.Eq("scheduleId", scheduleID), datastore.FindOneOptions{}, &doc); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return "", jobs.ErrScheduleNotFound
		}
		return "", wrapStoreErr(err)
	}
	now := s.nowUTC()
	jobID, err := s.Enqueue(opCtx, jobs.Request{
		Queue:     doc.Queue,
		Kind:      doc.Kind,
		DedupeKey: "schedule:" + doc.ScheduleID,
		RunAt:     now,
	})
	if err != nil {
		return "", err
	}
	_, _ = schedulesCol.UpdateOne( // Best-effort watermark update; durable job already inserted.
		opCtx,
		datastore.Eq("scheduleId", doc.ScheduleID),
		datastore.NewMutation().
			Set("lastRunAt", now).
			Set("lastJobId", jobID).
			Set("updatedAt", now),
		false,
	)
	return jobID, nil
}
