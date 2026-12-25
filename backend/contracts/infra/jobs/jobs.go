// Package jobs defines vendor-neutral durable background job queue and recurring schedule contracts.
package jobs

import (
	"context"
	"errors"
	"time"
)

const (
	QueueGeneral = "general"
	QueueMedia   = "media"
	QueueHeavy   = "heavy"
)

var (
	ErrDuplicateJob     = errors.New("job with active dedupe key already exists")
	ErrJobNotFound      = errors.New("job not found")
	ErrJobNotRetryable  = errors.New("job state does not allow retry")
	ErrJobNotCancelable = errors.New("job state does not allow cancellation")
	ErrScheduleNotFound = errors.New("job schedule not found")
	ErrUnavailable      = errors.New("job queue unavailable")
)

type State string

const (
	StatePending   State = "pending"
	StateRunning   State = "running"
	StateSucceeded State = "succeeded"
	StateFailed    State = "failed"
	StateManual    State = "manual"
	StateCanceled  State = "canceled"
)

type Request struct {
	Queue       string
	Kind        string
	DedupeKey   string
	Payload     []byte
	RunAt       time.Time
	MaxAttempts int
	Priority    int
}

type Record struct {
	ID           string
	Queue        string
	Kind         string
	DedupeKey    string
	State        State
	Attempts     int
	MaxAttempts  int
	ProgressPct  int
	Stage        string
	LastError    string
	RunAt        time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
	FinishedAt   *time.Time
}

type Enqueuer interface {
	Enqueue(ctx context.Context, req Request) (string, error)
	CancelByDedupe(ctx context.Context, dedupeKey string) error
	GetStatus(ctx context.Context, jobID string) (Record, bool, error)
}

type JobContext struct {
	JobID      string
	Queue      string
	Kind       string
	Attempt    int
	LeaseEpoch int64
	LeaseUntil time.Time
	Payload    []byte
	Heartbeat  func(ctx context.Context, progressPct int, stage string) error
}

type HandlerSpec struct {
	ID     string
	Queue  string
	Kind   string
	Lease  time.Duration
	Handle func(ctx context.Context, job JobContext) error
}

type HandlerSink interface {
	AddHandler(HandlerSpec) error
}

type ScheduleSpec struct {
	ID       string
	Queue    string
	Kind     string
	Interval time.Duration
	CronExpr string // optional standard 5-field cron expression; overrides Interval when set
	Payload  []byte
}

type ScheduleSink interface {
	AddSchedule(ScheduleSpec) error
}

// ListFilter filters durable background job records for SRE inspection.
type ListFilter struct {
	Queue    string
	Kind     string
	State    State
	Query    string
	Page     int
	PageSize int
}

// QueueStats summarizes per-queue job counts across lifecycle states.
type QueueStats struct {
	Queue     string `json:"queue"`
	Pending   int64  `json:"pending"`
	Running   int64  `json:"running"`
	Succeeded int64  `json:"succeeded"`
	Failed    int64  `json:"failed"`
	Manual    int64  `json:"manual"`
	Canceled  int64  `json:"canceled"`
	Total     int64  `json:"total"`
}

// ScheduleRecord describes a persisted recurring schedule watermark.
type ScheduleRecord struct {
	ID         string     `json:"id"`
	Queue      string     `json:"queue"`
	Kind       string     `json:"kind"`
	IntervalMs int64      `json:"intervalMs"`
	CronExpr   string     `json:"cronExpr,omitempty"`
	LastRunAt  *time.Time `json:"lastRunAt,omitempty"`
	NextRunAt  time.Time  `json:"nextRunAt"`
	LastJobID  string     `json:"lastJobId,omitempty"`
	UpdatedAt  time.Time  `json:"updatedAt"`
}

// Inspector is an optional operational facet implemented by concrete job stores.
type Inspector interface {
	ListJobs(ctx context.Context, filter ListFilter) ([]Record, int64, error)
	QueueSummary(ctx context.Context) ([]QueueStats, error)
	RetryJob(ctx context.Context, jobID string) (Record, error)
	CancelJob(ctx context.Context, jobID string) (Record, error)
	ListSchedules(ctx context.Context) ([]ScheduleRecord, error)
	TriggerSchedule(ctx context.Context, scheduleID string) (string, error)
}
