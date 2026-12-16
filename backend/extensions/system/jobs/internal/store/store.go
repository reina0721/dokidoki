// Package store persists durable background jobs and recurring schedules over contracts/infra/datastore.
package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/extensions/system/jobs/internal/queue"
	"github.com/robfig/cron/v3"
)

const (
	JobsCollection           = "system-jobs"
	SchedulesCollection      = "system-job-schedules"
	DefaultMaxAttempts       = 5
	DefaultFinishedRetention = 30 * 24 * time.Hour
	maxErrorRunes            = 2048
)

var (
	errInvalidRequest   = errors.New("invalid job request")
	errInvalidDedupeKey = errors.New("dedupe key is required")
	errInvalidSchedule  = errors.New("invalid job schedule")
	errInvalidLease     = errors.New("lease duration must be positive")
)

// Schema returns the engine-agnostic datastore.schemas@1 specification for system.jobs.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "jobs",
		Order:    5,
		Suborder: 0,
		Collections: []datastore.CollectionSpec{
			{
				Name:       JobsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "system_jobs_job_id_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("jobId")},
						Unique: true,
					},
					{
						Name: "system_jobs_queue_status_run_at",
						Keys: []datastore.IndexKey{
							datastore.AscKey("queue"),
							datastore.AscKey("status"),
							datastore.AscKey("runAt"),
							datastore.DescKey("priority"),
						},
					},
					{
						Name: "system_jobs_active_dedupe_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("queue"),
							datastore.AscKey("dedupeKey"),
						},
						Unique: true,
						PartialFilter: datastore.And(
							datastore.Exists("dedupeKey", true),
							datastore.In("status", []string{
								string(jobs.StatePending),
								string(jobs.StateRunning),
							}),
						),
					},
					{
						Name: "system_jobs_lease_expiry",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.AscKey("leaseUntil"),
						},
					},
					{
						Name: "system_jobs_updated_at",
						Keys: []datastore.IndexKey{datastore.AscKey("updatedAt")},
					},
					{
						Name:        "system_jobs_finished_ttl",
						Keys:        []datastore.IndexKey{datastore.AscKey("finishedAt")},
						ExpireAfter: DefaultFinishedRetention,
					},
				},
			},
			{
				Name:       SchedulesCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "system_job_schedules_id_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("scheduleId")},
						Unique: true,
					},
				},
			},
		},
	}
}

type jobDocument struct {
	ID          string     `store:"_id" json:"_id"`
	JobID       string     `store:"jobId" json:"jobId"`
	Queue       string     `store:"queue" json:"queue"`
	Kind        string     `store:"kind" json:"kind"`
	DedupeKey   string     `store:"dedupeKey,omitempty" json:"dedupeKey,omitempty"`
	Payload     []byte     `store:"payload,omitempty" json:"payload,omitempty"`
	Status      string     `store:"status" json:"status"`
	Priority    int        `store:"priority" json:"priority"`
	Attempts    int        `store:"attempts" json:"attempts"`
	MaxAttempts int        `store:"maxAttempts" json:"maxAttempts"`
	LeaseEpoch  int64      `store:"leaseEpoch,omitempty" json:"leaseEpoch,omitempty"`
	ProgressPct int        `store:"progressPct" json:"progressPct"`
	Stage       string     `store:"stage,omitempty" json:"stage,omitempty"`
	LastError   string     `store:"lastError,omitempty" json:"lastError,omitempty"`
	LeaseToken  string     `store:"leaseToken,omitempty" json:"leaseToken,omitempty"`
	LeaseUntil  *time.Time `store:"leaseUntil,omitempty" json:"leaseUntil,omitempty"`
	RunAt       time.Time  `store:"runAt" json:"runAt"`
	CreatedAt   time.Time  `store:"createdAt" json:"createdAt"`
	UpdatedAt   time.Time  `store:"updatedAt" json:"updatedAt"`
	FinishedAt  *time.Time `store:"finishedAt,omitempty" json:"finishedAt,omitempty"`
}

type scheduleDocument struct {
	ID         string     `store:"_id" json:"_id"`
	ScheduleID string     `store:"scheduleId" json:"scheduleId"`
	Queue      string     `store:"queue" json:"queue"`
	Kind       string     `store:"kind" json:"kind"`
	IntervalMs int64      `store:"intervalMs" json:"intervalMs"`
	CronExpr   string     `store:"cronExpr,omitempty" json:"cronExpr,omitempty"`
	LastRunAt  *time.Time `store:"lastRunAt,omitempty" json:"lastRunAt,omitempty"`
	NextRunAt  time.Time  `store:"nextRunAt" json:"nextRunAt"`
	LastJobID  string     `store:"lastJobId,omitempty" json:"lastJobId,omitempty"`
	UpdatedAt  time.Time  `store:"updatedAt" json:"updatedAt"`
}

// Store implements durable engine-agnostic job queuing, leasing, retention pruning, and scheduling.
type Store struct {
	ds                 datastore.Store
	clock              clock.Source
	defaultMaxAttempts int
}

// New creates a job store bound to the routed engine-agnostic DataStore handle.
func New(ds datastore.Store, clk clock.Source) *Store {
	return &Store{
		ds:                 ds,
		clock:              clk,
		defaultMaxAttempts: DefaultMaxAttempts,
	}
}

func (s *Store) collection(ctx context.Context, name string) (context.Context, datastore.Collection, error) {
	if s == nil || s.ds == nil {
		return nil, nil, jobs.ErrUnavailable
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return s.ds.DetachTx(ctx), s.ds.Collection(name), nil
}

func (s *Store) nowUTC() time.Time {
	return clock.Now(s.clock).UTC()
}

func wrapStoreErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, datastore.ErrUnavailable) {
		return fmt.Errorf("%w: %w", jobs.ErrUnavailable, err)
	}
	return err
}

func newRandomToken() string {
	var raw [16]byte
	_, _ = rand.Read(raw[:]) // crypto/rand.Read never fails on supported Go platforms.
	return hex.EncodeToString(raw[:])
}

func truncateError(msg string) string {
	runes := []rune(msg)
	if len(runes) <= maxErrorRunes {
		return msg
	}
	return string(runes[:maxErrorRunes])
}

// Enqueue inserts a new durable pending job, returning jobs.ErrDuplicateJob when
// another pending or running job in the same queue holds the same non-empty dedupeKey.
func (s *Store) Enqueue(ctx context.Context, req jobs.Request) (string, error) {
	kind := strings.TrimSpace(req.Kind)
	if kind == "" {
		return "", errInvalidRequest
	}
	targetQueue := strings.TrimSpace(req.Queue)
	if targetQueue == "" {
		targetQueue = jobs.QueueGeneral
	}
	dedupeKey := strings.TrimSpace(req.DedupeKey)
	maxAttempts := req.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = DefaultMaxAttempts
		if s != nil && s.defaultMaxAttempts > 0 {
			maxAttempts = s.defaultMaxAttempts
		}
	}

	opCtx, col, err := s.collection(ctx, JobsCollection)
	if err != nil {
		return "", err
	}

	now := s.nowUTC()
	runAt := req.RunAt.UTC()
	if req.RunAt.IsZero() {
		runAt = now
	}

	jobID := newRandomToken()
	doc := jobDocument{
		ID:          jobID,
		JobID:       jobID,
		Queue:       targetQueue,
		Kind:        kind,
		DedupeKey:   dedupeKey,
		Payload:     slices.Clone(req.Payload),
		Status:      string(jobs.StatePending),
		Priority:    req.Priority,
		Attempts:    0,
		MaxAttempts: maxAttempts,
		ProgressPct: 0,
		RunAt:       runAt,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	if err := col.InsertOne(opCtx, doc); err != nil {
		if errors.Is(err, datastore.ErrDuplicateKey) && dedupeKey != "" {
			return "", jobs.ErrDuplicateJob
		}
		return "", wrapStoreErr(err)
	}
	return doc.JobID, nil
}

// EnqueueIdempotent inserts a job or returns the active job's ID when the
// dedupeKey already maps to a pending or running job in the target queue.
func (s *Store) EnqueueIdempotent(ctx context.Context, req jobs.Request) (string, bool, error) {
	dedupeKey := strings.TrimSpace(req.DedupeKey)
	targetQueue := strings.TrimSpace(req.Queue)
	if targetQueue == "" {
		targetQueue = jobs.QueueGeneral
	}
	for range 2 {
		id, err := s.Enqueue(ctx, req)
		if err == nil {
			return id, true, nil
		}
		if !errors.Is(err, jobs.ErrDuplicateJob) || dedupeKey == "" {
			return "", false, err
		}
		opCtx, col, colErr := s.collection(ctx, JobsCollection)
		if colErr != nil {
			return "", false, colErr
		}
		var existing struct {
			JobID string `store:"jobId" json:"jobId"`
		}
		filter := datastore.And(
			datastore.Eq("queue", targetQueue),
			datastore.Eq("dedupeKey", dedupeKey),
			datastore.In("status", []string{string(jobs.StatePending), string(jobs.StateRunning)}),
		)
		findErr := col.FindOne(opCtx, filter, datastore.FindOneOptions{Projection: []string{"jobId"}}, &existing)
		if findErr == nil {
			return existing.JobID, false, nil
		}
		if errors.Is(findErr, datastore.ErrNotFound) {
			// Active job finished between insert conflict and lookup; retry once.
			continue
		}
		return "", false, wrapStoreErr(findErr)
	}
	return "", false, jobs.ErrDuplicateJob
}

// CancelByDedupe cancels any pending or running job matching dedupeKey, fencing
// out active leases and releasing the dedupe key for future jobs.
func (s *Store) CancelByDedupe(ctx context.Context, dedupeKey string) error {
	dedupeKey = strings.TrimSpace(dedupeKey)
	if dedupeKey == "" {
		return errInvalidDedupeKey
	}
	opCtx, col, err := s.collection(ctx, JobsCollection)
	if err != nil {
		return err
	}
	now := s.nowUTC()
	filter := datastore.And(
		datastore.Eq("dedupeKey", dedupeKey),
		datastore.In("status", []string{string(jobs.StatePending), string(jobs.StateRunning)}),
	)
	mut := datastore.NewMutation().
		Set("status", string(jobs.StateCanceled)).
		Set("leaseToken", "").
		Unset("leaseUntil").
		Set("finishedAt", now).
		Set("updatedAt", now)
	_, err = col.UpdateMany(opCtx, filter, mut)
	return wrapStoreErr(err)
}

// GetStatus returns the current durable record for jobID.
func (s *Store) GetStatus(ctx context.Context, jobID string) (jobs.Record, bool, error) {
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return jobs.Record{}, false, nil
	}
	opCtx, col, err := s.collection(ctx, JobsCollection)
	if err != nil {
		return jobs.Record{}, false, err
	}
	var doc jobDocument
	err = col.FindOne(opCtx, datastore.Eq("jobId", jobID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return jobs.Record{}, false, nil
	}
	if err != nil {
		return jobs.Record{}, false, wrapStoreErr(err)
	}
	return toRecord(doc), true, nil
}

func toRecord(doc jobDocument) jobs.Record {
	var finished *time.Time
	if doc.FinishedAt != nil {
		t := doc.FinishedAt.UTC()
		finished = &t
	}
	return jobs.Record{
		ID:          doc.JobID,
		Queue:       doc.Queue,
		Kind:        doc.Kind,
		DedupeKey:   doc.DedupeKey,
		State:       jobs.State(doc.Status),
		Attempts:    doc.Attempts,
		MaxAttempts: doc.MaxAttempts,
		ProgressPct: doc.ProgressPct,
		Stage:       doc.Stage,
		LastError:   doc.LastError,
		RunAt:       doc.RunAt.UTC(),
		CreatedAt:   doc.CreatedAt.UTC(),
		UpdatedAt:   doc.UpdatedAt.UTC(),
		FinishedAt:  finished,
	}
}

func initialClaimLease(defaultLease time.Duration, kindLeases map[string]time.Duration) time.Duration {
	base := max(defaultLease, time.Millisecond)
	if len(kindLeases) == 0 {
		return base
	}
	var common time.Duration
	first := true
	for _, d := range kindLeases {
		if d <= 0 {
			return base
		}
		norm := max(d, time.Millisecond)
		if first {
			common = norm
			first = false
			continue
		}
		if norm != common {
			return base
		}
	}
	if !first {
		return common
	}
	return base
}

// Claim atomically dead-letters expired running jobs that exhausted maxAttempts
// and claims the highest-priority due pending job or expired running lease in targetQueue.
func (s *Store) Claim(ctx context.Context, targetQueue string, defaultLease time.Duration, kindLeases map[string]time.Duration) (queue.ClaimedJob, bool, error) {
	targetQueue = strings.TrimSpace(targetQueue)
	if targetQueue == "" {
		return queue.ClaimedJob{}, false, errInvalidRequest
	}
	if defaultLease <= 0 {
		return queue.ClaimedJob{}, false, errInvalidLease
	}
	opCtx, col, err := s.collection(ctx, JobsCollection)
	if err != nil {
		return queue.ClaimedJob{}, false, err
	}

	now := s.nowUTC()
	var kinds []string
	if len(kindLeases) > 0 {
		kinds = slices.Sorted(maps.Keys(kindLeases))
	}

	// Step 1: transition expired running leases that already reached maxAttempts to manual dead-letter.
	exhaustedFilter := datastore.And(
		datastore.Eq("queue", targetQueue),
		datastore.Eq("status", string(jobs.StateRunning)),
		datastore.Exists("leaseUntil", true),
		datastore.Ne("leaseUntil", nil),
		datastore.Lte("leaseUntil", now),
		datastore.FieldCmp("attempts", datastore.OpGte, "maxAttempts"),
	)
	if len(kinds) > 0 {
		exhaustedFilter = datastore.And(exhaustedFilter, datastore.In("kind", kinds))
	}
	exhaustedMut := datastore.NewMutation().
		Set("status", string(jobs.StateManual)).
		Set("leaseToken", "").
		Unset("leaseUntil").
		Set("lastError", "lease expired after max attempts").
		Set("finishedAt", now).
		Set("updatedAt", now)
	if _, err := col.UpdateMany(opCtx, exhaustedFilter, exhaustedMut); err != nil {
		return queue.ClaimedJob{}, false, wrapStoreErr(err)
	}

	// Step 2: atomically claim the single highest-priority due job with remaining attempts.
	dueFilter := datastore.And(
		datastore.Eq("queue", targetQueue),
		datastore.FieldCmp("attempts", datastore.OpLt, "maxAttempts"),
		datastore.Or(
			datastore.And(
				datastore.Eq("status", string(jobs.StatePending)),
				datastore.Lte("runAt", now),
			),
			datastore.And(
				datastore.Eq("status", string(jobs.StateRunning)),
				datastore.Exists("leaseUntil", true),
				datastore.Ne("leaseUntil", nil),
				datastore.Lte("leaseUntil", now),
			),
		),
	)
	if len(kinds) > 0 {
		dueFilter = datastore.And(dueFilter, datastore.In("kind", kinds))
	}

	token := newRandomToken()
	claimLease := initialClaimLease(defaultLease, kindLeases)
	leaseUntil := now.Add(claimLease)

	claimMut := datastore.NewMutation().
		Set("status", string(jobs.StateRunning)).
		Set("leaseToken", token).
		Set("leaseUntil", leaseUntil).
		Inc("attempts", 1).
		Inc("leaseEpoch", 1).
		Unset("finishedAt").
		Set("updatedAt", now)

	var doc jobDocument
	err = col.FindOneAndUpdate(
		opCtx,
		dueFilter,
		claimMut,
		datastore.FindOneAndUpdateOptions{
			SkipLocked: true,
			Sort: []datastore.SortField{
				datastore.Desc("priority"),
				datastore.Asc("runAt"),
				datastore.Asc("createdAt"),
			},
			ReturnAfter: true,
		},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return queue.ClaimedJob{}, false, nil
	}
	if err != nil {
		return queue.ClaimedJob{}, false, wrapStoreErr(err)
	}

	// Apply per-kind lease override under our unique leaseToken when kinds use heterogeneous leases.
	if d := kindLeases[doc.Kind]; d > 0 {
		kindLease := max(d, time.Millisecond)
		if kindLease != claimLease {
			adjusted := now.Add(kindLease)
			res, adjErr := col.UpdateOne(
				opCtx,
				datastore.And(
					datastore.Eq("jobId", doc.JobID),
					datastore.Eq("status", string(jobs.StateRunning)),
					datastore.Eq("leaseToken", token),
				),
				datastore.NewMutation().Set("leaseUntil", adjusted),
				false,
			)
			if adjErr != nil {
				return queue.ClaimedJob{}, false, wrapStoreErr(adjErr)
			}
			if res.Matched == 0 {
				return queue.ClaimedJob{}, false, nil
			}
			doc.LeaseUntil = &adjusted
		}
	}

	var claimedUntil time.Time
	if doc.LeaseUntil != nil {
		claimedUntil = doc.LeaseUntil.UTC()
	}
	leaseEpoch := max(doc.LeaseEpoch, int64(doc.Attempts))
	return queue.ClaimedJob{
		JobID:       doc.JobID,
		Queue:       doc.Queue,
		Kind:        doc.Kind,
		DedupeKey:   doc.DedupeKey,
		Payload:     slices.Clone(doc.Payload),
		Attempt:     doc.Attempts,
		MaxAttempts: doc.MaxAttempts,
		LeaseEpoch:  leaseEpoch,
		LeaseToken:  doc.LeaseToken,
		LeaseUntil:  claimedUntil,
	}, true, nil
}

func activeLeaseFilter(jobID, leaseToken string, now time.Time) datastore.Filter {
	return datastore.And(
		datastore.Eq("jobId", jobID),
		datastore.Eq("status", string(jobs.StateRunning)),
		datastore.Eq("leaseToken", leaseToken),
		datastore.Exists("leaseUntil", true),
		datastore.Ne("leaseUntil", nil),
		datastore.Gt("leaseUntil", now),
	)
}

// ExtendLease renews an active fenced lease and optionally updates progressPct
// (when >= 0) and stage. Returns false if the lease expired or was fenced out.
func (s *Store) ExtendLease(ctx context.Context, jobID, leaseToken string, leaseDur time.Duration, progressPct int, stage string) (bool, error) {
	if jobID == "" || leaseToken == "" {
		return false, nil
	}
	if leaseDur <= 0 {
		return false, errInvalidLease
	}
	opCtx, col, err := s.collection(ctx, JobsCollection)
	if err != nil {
		return false, err
	}
	now := s.nowUTC()
	leaseUntil := now.Add(max(leaseDur, time.Millisecond))

	mut := datastore.NewMutation().
		Set("leaseUntil", leaseUntil).
		Set("updatedAt", now)
	if progressPct >= 0 {
		if progressPct > 100 {
			progressPct = 100
		}
		mut = mut.Set("progressPct", progressPct)
	}
	if stage != "" {
		mut = mut.Set("stage", stage)
	}
	res, err := col.UpdateOne(opCtx, activeLeaseFilter(jobID, leaseToken, now), mut, false)
	if err != nil {
		return false, wrapStoreErr(err)
	}
	return res.Matched == 1, nil
}

// Complete marks a fenced running job succeeded and releases its active dedupe key.
func (s *Store) Complete(ctx context.Context, jobID, leaseToken string) (bool, error) {
	if jobID == "" || leaseToken == "" {
		return false, nil
	}
	opCtx, col, err := s.collection(ctx, JobsCollection)
	if err != nil {
		return false, err
	}
	now := s.nowUTC()
	mut := datastore.NewMutation().
		Set("status", string(jobs.StateSucceeded)).
		Set("progressPct", 100).
		Set("leaseToken", "").
		Unset("leaseUntil").
		Set("lastError", "").
		Set("finishedAt", now).
		Set("updatedAt", now)
	res, err := col.UpdateOne(opCtx, activeLeaseFilter(jobID, leaseToken, now), mut, false)
	if err != nil {
		return false, wrapStoreErr(err)
	}
	return res.Matched == 1, nil
}

// Fail settles a failed attempt: retries via pending with backoff when attempts
// remain, or dead-letters to manual once attempts reach maxAttempts.
func (s *Store) Fail(ctx context.Context, jobID, leaseToken, errMsg string, backoff time.Duration, maxAttempts int) (bool, error) {
	if jobID == "" || leaseToken == "" {
		return false, nil
	}
	opCtx, col, err := s.collection(ctx, JobsCollection)
	if err != nil {
		return false, err
	}
	now := s.nowUTC()
	truncated := truncateError(errMsg)
	baseFilter := activeLeaseFilter(jobID, leaseToken, now)

	var exhaustedPred, retryPred datastore.Filter
	if maxAttempts > 0 {
		exhaustedPred = datastore.Gte("attempts", maxAttempts)
		retryPred = datastore.Lt("attempts", maxAttempts)
	} else {
		exhaustedPred = datastore.FieldCmp("attempts", datastore.OpGte, "maxAttempts")
		retryPred = datastore.FieldCmp("attempts", datastore.OpLt, "maxAttempts")
	}

	// Disjoint atomic update 1: attempts exhausted -> dead-letter to manual.
	manualMut := datastore.NewMutation().
		Set("status", string(jobs.StateManual)).
		Set("leaseToken", "").
		Unset("leaseUntil").
		Set("lastError", truncated).
		Set("finishedAt", now).
		Set("updatedAt", now)
	res, err := col.UpdateOne(opCtx, datastore.And(baseFilter, exhaustedPred), manualMut, false)
	if err != nil {
		return false, wrapStoreErr(err)
	}
	if res.Matched == 1 {
		return true, nil
	}

	// Disjoint atomic update 2: attempts remain -> reschedule to pending with backoff.
	nextRunAt := now
	if backoff > 0 {
		nextRunAt = now.Add(backoff)
	}
	retryMut := datastore.NewMutation().
		Set("status", string(jobs.StatePending)).
		Set("leaseToken", "").
		Unset("leaseUntil").
		Set("lastError", truncated).
		Set("runAt", nextRunAt).
		Unset("finishedAt").
		Set("updatedAt", now)
	res, err = col.UpdateOne(opCtx, datastore.And(baseFilter, retryPred), retryMut, false)
	if err != nil {
		return false, wrapStoreErr(err)
	}
	return res.Matched == 1, nil
}

// ReleaseLease returns an interrupted running job back to pending immediately
// without burning its retry budget so another worker can pick it up right away.
func (s *Store) ReleaseLease(ctx context.Context, jobID, leaseToken string) (bool, error) {
	if jobID == "" || leaseToken == "" {
		return false, nil
	}
	opCtx, col, err := s.collection(ctx, JobsCollection)
	if err != nil {
		return false, err
	}
	now := s.nowUTC()
	baseFilter := datastore.And(
		datastore.Eq("jobId", jobID),
		datastore.Eq("status", string(jobs.StateRunning)),
		datastore.Eq("leaseToken", leaseToken),
	)

	decMut := datastore.NewMutation().
		Set("status", string(jobs.StatePending)).
		Set("leaseToken", "").
		Unset("leaseUntil").
		Set("runAt", now).
		Inc("attempts", -1).
		Set("updatedAt", now)
	res, err := col.UpdateOne(opCtx, datastore.And(baseFilter, datastore.Gt("attempts", 0)), decMut, false)
	if err != nil {
		return false, wrapStoreErr(err)
	}
	if res.Matched == 1 {
		return true, nil
	}

	zeroMut := datastore.NewMutation().
		Set("status", string(jobs.StatePending)).
		Set("leaseToken", "").
		Unset("leaseUntil").
		Set("runAt", now).
		Set("attempts", 0).
		Set("updatedAt", now)
	res, err = col.UpdateOne(opCtx, datastore.And(baseFilter, datastore.Lte("attempts", 0)), zeroMut, false)
	if err != nil {
		return false, wrapStoreErr(err)
	}
	return res.Matched == 1, nil
}

// PruneFinished deletes terminal (succeeded, failed, manual, canceled) jobs whose
// updatedAt timestamp is at or before now - olderThan.
func (s *Store) PruneFinished(ctx context.Context, olderThan time.Duration) (int64, error) {
	if olderThan <= 0 {
		olderThan = DefaultFinishedRetention
	}
	opCtx, col, err := s.collection(ctx, JobsCollection)
	if err != nil {
		return 0, err
	}
	cutoff := s.nowUTC().Add(-olderThan)
	filter := datastore.And(
		datastore.In("status", []string{
			string(jobs.StateSucceeded),
			string(jobs.StateFailed),
			string(jobs.StateManual),
			string(jobs.StateCanceled),
		}),
		datastore.Lte("updatedAt", cutoff),
	)
	deleted, err := col.DeleteMany(opCtx, filter)
	return deleted, wrapStoreErr(err)
}

// EnsureScheduleDue atomically advances a recurring schedule when due and
// enqueues its job with a schedule-scoped active dedupeKey to prevent pile-ups.
func (s *Store) EnsureScheduleDue(ctx context.Context, spec jobs.ScheduleSpec, now time.Time) (string, bool, error) {
	id := strings.TrimSpace(spec.ID)
	kind := strings.TrimSpace(spec.Kind)
	cronExpr := strings.TrimSpace(spec.CronExpr)
	if id == "" || kind == "" {
		return "", false, errInvalidSchedule
	}
	var cronSched cron.Schedule
	if cronExpr != "" {
		parsed, err := cron.ParseStandard(cronExpr)
		if err != nil {
			return "", false, errInvalidSchedule
		}
		cronSched = parsed
	} else if spec.Interval < time.Millisecond {
		return "", false, errInvalidSchedule
	}
	targetQueue := strings.TrimSpace(spec.Queue)
	if targetQueue == "" {
		targetQueue = jobs.QueueGeneral
	}

	opCtx, schedulesCol, err := s.collection(ctx, SchedulesCollection)
	if err != nil {
		return "", false, err
	}

	if now.IsZero() {
		now = s.nowUTC()
	}
	now = now.UTC()
	var nextRunAt time.Time
	var intervalMs int64
	if cronSched != nil {
		nextRunAt = cronSched.Next(now)
	} else {
		intervalMs = spec.Interval.Milliseconds()
		nextRunAt = now.Add(spec.Interval)
	}

	// Step 1: atomically claim an existing due schedule slot.
	dueFilter := datastore.And(
		datastore.Eq("scheduleId", id),
		datastore.Lte("nextRunAt", now),
	)
	dueMut := datastore.NewMutation().
		Set("queue", targetQueue).
		Set("kind", kind).
		Set("intervalMs", intervalMs).
		Set("cronExpr", cronExpr).
		Set("lastRunAt", now).
		Set("nextRunAt", nextRunAt).
		Set("updatedAt", now)

	var prev scheduleDocument
	err = schedulesCol.FindOneAndUpdate(
		opCtx,
		dueFilter,
		dueMut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: false},
		&prev,
	)
	claimed := false
	switch {
	case err == nil:
		claimed = true
	case errors.Is(err, datastore.ErrNotFound):
		// Either first-ever run or not yet due; race-safe insert decides.
		doc := scheduleDocument{
			ID:         id,
			ScheduleID: id,
			Queue:      targetQueue,
			Kind:       kind,
			IntervalMs: intervalMs,
			CronExpr:   cronExpr,
			LastRunAt:  &now,
			NextRunAt:  nextRunAt,
			UpdatedAt:  now,
		}
		insErr := schedulesCol.InsertOne(opCtx, doc)
		if insErr == nil {
			claimed = true
		} else if !errors.Is(insErr, datastore.ErrDuplicateKey) {
			return "", false, wrapStoreErr(insErr)
		}
	default:
		return "", false, wrapStoreErr(err)
	}
	if !claimed {
		return "", false, nil
	}

	// A due scheduled run must be immediately claimable even when tests supply
	// a forward-shifted timestamp to advance schedules.
	runAt := now
	if wallNow := s.nowUTC(); runAt.After(wallNow) {
		runAt = wallNow
	}
	jobID, err := s.Enqueue(opCtx, jobs.Request{
		Queue:     targetQueue,
		Kind:      kind,
		DedupeKey: "schedule:" + id,
		Payload:   spec.Payload,
		RunAt:     runAt,
	})
	if errors.Is(err, jobs.ErrDuplicateJob) {
		// Previous scheduled execution is still pending or running; avoid backlog pile-up.
		return "", false, nil
	}
	if err != nil {
		// Roll back nextRunAt so the next tick retries promptly after transient failures.
		rollbackCtx, cancel := context.WithTimeout(s.ds.DetachTx(context.Background()), 2*time.Second)
		defer cancel()
		_, _ = schedulesCol.UpdateOne( // Best-effort schedule rollback; if it fails, next interval still triggers cleanly.
			rollbackCtx,
			datastore.And(datastore.Eq("scheduleId", id), datastore.Eq("nextRunAt", nextRunAt)),
			datastore.NewMutation().Set("nextRunAt", now),
			false,
		)
		return "", false, err
	}

	_, _ = schedulesCol.UpdateOne( // Best-effort audit pointer update; the durable job is already enqueued.
		opCtx,
		datastore.And(datastore.Eq("scheduleId", id), datastore.Eq("nextRunAt", nextRunAt)),
		datastore.NewMutation().Set("lastJobId", jobID),
		false,
	)
	return jobID, true, nil
}
