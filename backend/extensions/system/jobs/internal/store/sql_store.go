package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"github.com/reina0721/dokidoki/backend/extensions/internal/sqlconn"
	"github.com/reina0721/dokidoki/backend/extensions/system/jobs/internal/queue"
	"github.com/robfig/cron/v3"
)

// Backend unifies relational (SQLite/PostgreSQL) and document (MongoDB) job stores.
type Backend interface {
	jobs.Enqueuer
	Claim(ctx context.Context, targetQueue string, defaultLease time.Duration, kindLeases map[string]time.Duration) (queue.ClaimedJob, bool, error)
	ExtendLease(ctx context.Context, jobID, leaseToken string, leaseDur time.Duration, progressPct int, stage string) (bool, error)
	Complete(ctx context.Context, jobID, leaseToken string) (bool, error)
	Fail(ctx context.Context, jobID, leaseToken, errMsg string, backoff time.Duration, maxAttempts int) (bool, error)
	ReleaseLease(ctx context.Context, jobID, leaseToken string) (bool, error)
	EnsureScheduleDue(ctx context.Context, spec jobs.ScheduleSpec, now time.Time) (string, bool, error)
}

// NewMulti constructs the active job store backend from whichever engine host
// bound a connection for system.jobs via storage.topology@1.
func NewMulti(sqlConn sqlconn.Connection, docConn docconn.Connection, clk clock.Source) (Backend, error) {
	if sqlConn != nil {
		return NewSQL(sqlConn, clk), nil
	}
	if docConn != nil {
		return New(docConn, clk), nil
	}
	return nil, errors.New("system.jobs requires either sqlstore.connection or docstore.connection")
}

// SQLPreparation returns the relational schema setup contribution for system.jobs.
func SQLPreparation() sqlconn.Preparation {
	return sqlconn.Preparation{
		ID:       "jobs-sql",
		Order:    5,
		Suborder: 0,
		Ensure:   EnsureSQLSchema,
	}
}

// EnsureSQLSchema creates tables and indexes on SQLite or PostgreSQL.
func EnsureSQLSchema(ctx context.Context, conn sqlconn.Connection) error {
	db := sqlconn.DB(conn)
	if db == nil {
		return jobs.ErrUnavailable
	}
	opCtx := sqlconn.Independent(ctx)
	payloadType := "BLOB"
	if isPostgres(sqlconn.Driver(conn)) {
		payloadType = "BYTEA"
	}
	ddl := []string{
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS background_jobs (
			job_id TEXT PRIMARY KEY,
			queue TEXT NOT NULL,
			kind TEXT NOT NULL,
			dedupe_key TEXT NOT NULL DEFAULT '',
			payload %s,
			status TEXT NOT NULL,
			priority INTEGER NOT NULL DEFAULT 0,
			attempts INTEGER NOT NULL DEFAULT 0,
			max_attempts INTEGER NOT NULL DEFAULT 5,
			progress_pct INTEGER NOT NULL DEFAULT 0,
			stage TEXT NOT NULL DEFAULT '',
			last_error TEXT NOT NULL DEFAULT '',
			lease_token TEXT NOT NULL DEFAULT '',
			lease_until BIGINT,
			run_at BIGINT NOT NULL,
			created_at BIGINT NOT NULL,
			updated_at BIGINT NOT NULL,
			finished_at BIGINT
		)`, payloadType),
		`CREATE UNIQUE INDEX IF NOT EXISTS background_jobs_active_dedupe_unique
			ON background_jobs (dedupe_key)
			WHERE dedupe_key <> '' AND status IN ('pending', 'running')`,
		`CREATE INDEX IF NOT EXISTS background_jobs_queue_status_run_priority
			ON background_jobs (queue, status, run_at, priority DESC)`,
		`CREATE INDEX IF NOT EXISTS background_jobs_lease_expiry
			ON background_jobs (status, lease_until)`,
		`CREATE TABLE IF NOT EXISTS background_job_schedules (
			schedule_id TEXT PRIMARY KEY,
			queue TEXT NOT NULL,
			kind TEXT NOT NULL,
			interval_ms BIGINT NOT NULL DEFAULT 0,
			cron_expr TEXT NOT NULL DEFAULT '',
			last_run_at BIGINT,
			next_run_at BIGINT NOT NULL,
			last_job_id TEXT NOT NULL DEFAULT '',
			updated_at BIGINT NOT NULL
		)`,
	}
	for _, stmt := range ddl {
		if _, err := db.ExecContext(opCtx, stmt); err != nil {
			return err
		}
	}
	return nil
}

// SQLStore implements durable SQLite/PostgreSQL-backed job queuing, leasing, and scheduling.
type SQLStore struct {
	conn               sqlconn.Connection
	clock              clock.Source
	defaultMaxAttempts int
}

// NewSQL creates a relational job store bound to the routed SQL connection publication.
func NewSQL(conn sqlconn.Connection, clk clock.Source) *SQLStore {
	return &SQLStore{
		conn:               conn,
		clock:              clk,
		defaultMaxAttempts: DefaultMaxAttempts,
	}
}

func (s *SQLStore) db() (*sql.DB, string, error) {
	if s == nil || s.conn == nil {
		return nil, "", jobs.ErrUnavailable
	}
	db := sqlconn.DB(s.conn)
	if db == nil {
		return nil, "", jobs.ErrUnavailable
	}
	return db, sqlconn.Driver(s.conn), nil
}

func isPostgres(driver string) bool {
	d := strings.ToLower(strings.TrimSpace(driver))
	return d == "postgresql" || d == "postgres"
}

func rebindSQL(driver, query string) string {
	if !isPostgres(driver) {
		return query
	}
	var b strings.Builder
	b.Grow(len(query) + 16)
	idx := 1
	for i := 0; i < len(query); i++ {
		if query[i] == '?' {
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(idx))
			idx++
			continue
		}
		b.WriteByte(query[i])
	}
	return b.String()
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint failed") ||
		strings.Contains(msg, "SQLSTATE 23505") ||
		strings.Contains(msg, "duplicate key value violates unique constraint")
}

func (s *SQLStore) nowUTC() time.Time {
	return clock.Now(s.clock).UTC()
}

// EnsureSchema ensures required relational tables and indexes exist.
func (s *SQLStore) EnsureSchema(ctx context.Context) error {
	if s == nil {
		return jobs.ErrUnavailable
	}
	return EnsureSQLSchema(ctx, s.conn)
}

func (s *SQLStore) Enqueue(ctx context.Context, req jobs.Request) (string, error) {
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
		maxAttempts = s.defaultMaxAttempts
		if maxAttempts <= 0 {
			maxAttempts = DefaultMaxAttempts
		}
	}
	db, driver, err := s.db()
	if err != nil {
		return "", err
	}
	opCtx := sqlconn.Independent(ctx)
	now := s.nowUTC()
	runAt := req.RunAt.UTC()
	if req.RunAt.IsZero() {
		runAt = now
	}
	jobID := newRandomToken()
	payload := slices.Clone(req.Payload)

	query := rebindSQL(driver, `INSERT INTO background_jobs (
		job_id, queue, kind, dedupe_key, payload, status, priority,
		attempts, max_attempts, progress_pct, stage, last_error,
		lease_token, lease_until, run_at, created_at, updated_at, finished_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, 0, ?, 0, '', '', '', NULL, ?, ?, ?, NULL)`)

	_, err = db.ExecContext(opCtx, query,
		jobID, targetQueue, kind, dedupeKey, payload, string(jobs.StatePending), req.Priority,
		maxAttempts, runAt.UnixMilli(), now.UnixMilli(), now.UnixMilli(),
	)
	if err != nil {
		if dedupeKey != "" && isUniqueViolation(err) {
			return "", jobs.ErrDuplicateJob
		}
		return "", err
	}
	return jobID, nil
}

func (s *SQLStore) EnqueueIdempotent(ctx context.Context, req jobs.Request) (string, bool, error) {
	dedupeKey := strings.TrimSpace(req.DedupeKey)
	for range 2 {
		id, err := s.Enqueue(ctx, req)
		if err == nil {
			return id, true, nil
		}
		if !errors.Is(err, jobs.ErrDuplicateJob) || dedupeKey == "" {
			return "", false, err
		}
		db, driver, dbErr := s.db()
		if dbErr != nil {
			return "", false, dbErr
		}
		opCtx := sqlconn.Independent(ctx)
		var existingID string
		q := rebindSQL(driver, `SELECT job_id FROM background_jobs WHERE dedupe_key = ? AND status IN ('pending', 'running') LIMIT 1`)
		findErr := db.QueryRowContext(opCtx, q, dedupeKey).Scan(&existingID)
		if findErr == nil {
			return existingID, false, nil
		}
		if errors.Is(findErr, sql.ErrNoRows) {
			continue
		}
		return "", false, findErr
	}
	return "", false, jobs.ErrDuplicateJob
}

func (s *SQLStore) CancelByDedupe(ctx context.Context, dedupeKey string) error {
	dedupeKey = strings.TrimSpace(dedupeKey)
	if dedupeKey == "" {
		return errInvalidDedupeKey
	}
	db, driver, err := s.db()
	if err != nil {
		return err
	}
	nowMs := s.nowUTC().UnixMilli()
	q := rebindSQL(driver, `UPDATE background_jobs
		SET status = ?, lease_token = '', lease_until = NULL, finished_at = ?, updated_at = ?
		WHERE dedupe_key = ? AND status IN ('pending', 'running')`)
	_, err = db.ExecContext(sqlconn.Independent(ctx), q, string(jobs.StateCanceled), nowMs, nowMs, dedupeKey)
	return err
}

func (s *SQLStore) GetStatus(ctx context.Context, jobID string) (jobs.Record, bool, error) {
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return jobs.Record{}, false, nil
	}
	db, driver, err := s.db()
	if err != nil {
		return jobs.Record{}, false, err
	}
	q := rebindSQL(driver, `SELECT job_id, queue, kind, dedupe_key, status, attempts, max_attempts,
		progress_pct, stage, last_error, run_at, created_at, updated_at, finished_at
		FROM background_jobs WHERE job_id = ?`)
	var (
		rec        jobs.Record
		status     string
		runMs      int64
		createdMs  int64
		updatedMs  int64
		finishedMs sql.NullInt64
	)
	err = db.QueryRowContext(sqlconn.Independent(ctx), q, jobID).Scan(
		&rec.ID, &rec.Queue, &rec.Kind, &rec.DedupeKey, &status,
		&rec.Attempts, &rec.MaxAttempts, &rec.ProgressPct, &rec.Stage, &rec.LastError,
		&runMs, &createdMs, &updatedMs, &finishedMs,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return jobs.Record{}, false, nil
	}
	if err != nil {
		return jobs.Record{}, false, err
	}
	rec.State = jobs.State(status)
	rec.RunAt = time.UnixMilli(runMs).UTC()
	rec.CreatedAt = time.UnixMilli(createdMs).UTC()
	rec.UpdatedAt = time.UnixMilli(updatedMs).UTC()
	if finishedMs.Valid {
		t := time.UnixMilli(finishedMs.Int64).UTC()
		rec.FinishedAt = &t
	}
	return rec, true, nil
}

func (s *SQLStore) Claim(ctx context.Context, targetQueue string, defaultLease time.Duration, kindLeases map[string]time.Duration) (queue.ClaimedJob, bool, error) {
	targetQueue = strings.TrimSpace(targetQueue)
	if targetQueue == "" {
		return queue.ClaimedJob{}, false, errInvalidRequest
	}
	if defaultLease <= 0 {
		return queue.ClaimedJob{}, false, errInvalidLease
	}
	db, driver, err := s.db()
	if err != nil {
		return queue.ClaimedJob{}, false, err
	}
	opCtx := sqlconn.Independent(ctx)

	var kinds []string
	if len(kindLeases) > 0 {
		kinds = slices.Sorted(maps.Keys(kindLeases))
	}

	for range maxManualSkipLoops {
		nowMs := s.nowUTC().UnixMilli()
		tx, err := db.BeginTx(opCtx, nil)
		if err != nil {
			return queue.ClaimedJob{}, false, err
		}

		args := []any{targetQueue, string(jobs.StatePending), nowMs, string(jobs.StateRunning), nowMs}
		var sb strings.Builder
		sb.WriteString(`SELECT job_id, queue, kind, dedupe_key, payload, attempts, max_attempts
			FROM background_jobs
			WHERE queue = ? AND ((status = ? AND run_at <= ?) OR (status = ? AND lease_until IS NOT NULL AND lease_until <= ?))`)
		if len(kinds) > 0 {
			sb.WriteString(" AND kind IN (")
			for i, k := range kinds {
				if i > 0 {
					sb.WriteByte(',')
				}
				sb.WriteByte('?')
				args = append(args, k)
			}
			sb.WriteByte(')')
		}
		sb.WriteString(" ORDER BY priority DESC, run_at ASC, created_at ASC LIMIT 1")
		if isPostgres(driver) {
			sb.WriteString(" FOR UPDATE SKIP LOCKED")
		}

		var (
			jobID, qName, kind, dedupeKey string
			payload                       []byte
			attempts, maxAttempts         int
		)
		err = tx.QueryRowContext(opCtx, rebindSQL(driver, sb.String()), args...).Scan(
			&jobID, &qName, &kind, &dedupeKey, &payload, &attempts, &maxAttempts,
		)
		if errors.Is(err, sql.ErrNoRows) {
			_ = tx.Rollback()
			return queue.ClaimedJob{}, false, nil
		}
		if err != nil {
			_ = tx.Rollback()
			return queue.ClaimedJob{}, false, err
		}

		if attempts >= maxAttempts {
			upd := rebindSQL(driver, `UPDATE background_jobs
				SET status = ?, lease_token = '', lease_until = NULL,
				    last_error = 'lease expired after max attempts', finished_at = ?, updated_at = ?
				WHERE job_id = ?`)
			if _, err := tx.ExecContext(opCtx, upd, string(jobs.StateManual), nowMs, nowMs, jobID); err != nil {
				_ = tx.Rollback()
				return queue.ClaimedJob{}, false, err
			}
			if err := tx.Commit(); err != nil {
				return queue.ClaimedJob{}, false, err
			}
			continue
		}

		leaseDur := defaultLease
		if d := kindLeases[kind]; d > 0 {
			leaseDur = d
		}
		leaseMs := max(leaseDur.Milliseconds(), int64(1))
		leaseUntilMs := nowMs + leaseMs
		token := newRandomToken()
		nextAttempt := attempts + 1

		upd := rebindSQL(driver, `UPDATE background_jobs
			SET status = ?, lease_token = ?, lease_until = ?, attempts = ?, finished_at = NULL, updated_at = ?
			WHERE job_id = ?`)
		if _, err := tx.ExecContext(opCtx, upd, string(jobs.StateRunning), token, leaseUntilMs, nextAttempt, nowMs, jobID); err != nil {
			_ = tx.Rollback()
			return queue.ClaimedJob{}, false, err
		}
		if err := tx.Commit(); err != nil {
			return queue.ClaimedJob{}, false, err
		}

		return queue.ClaimedJob{
			JobID:       jobID,
			Queue:       qName,
			Kind:        kind,
			DedupeKey:   dedupeKey,
			Payload:     slices.Clone(payload),
			Attempt:     nextAttempt,
			MaxAttempts: maxAttempts,
			LeaseToken:  token,
			LeaseUntil:  time.UnixMilli(leaseUntilMs).UTC(),
		}, true, nil
	}
	return queue.ClaimedJob{}, false, nil
}

func (s *SQLStore) ExtendLease(ctx context.Context, jobID, leaseToken string, leaseDur time.Duration, progressPct int, stage string) (bool, error) {
	if jobID == "" || leaseToken == "" {
		return false, nil
	}
	if leaseDur <= 0 {
		return false, errInvalidLease
	}
	db, driver, err := s.db()
	if err != nil {
		return false, err
	}
	nowMs := s.nowUTC().UnixMilli()
	leaseUntilMs := nowMs + max(leaseDur.Milliseconds(), int64(1))

	sets := []string{"lease_until = ?", "updated_at = ?"}
	args := []any{leaseUntilMs, nowMs}
	if progressPct >= 0 {
		if progressPct > 100 {
			progressPct = 100
		}
		sets = append(sets, "progress_pct = ?")
		args = append(args, progressPct)
	}
	if stage != "" {
		sets = append(sets, "stage = ?")
		args = append(args, stage)
	}
	args = append(args, jobID, string(jobs.StateRunning), leaseToken, nowMs)

	q := rebindSQL(driver, "UPDATE background_jobs SET "+strings.Join(sets, ", ")+
		" WHERE job_id = ? AND status = ? AND lease_token = ? AND lease_until IS NOT NULL AND lease_until > ?")
	res, err := db.ExecContext(sqlconn.Independent(ctx), q, args...)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n == 1, nil
}

func (s *SQLStore) Complete(ctx context.Context, jobID, leaseToken string) (bool, error) {
	if jobID == "" || leaseToken == "" {
		return false, nil
	}
	db, driver, err := s.db()
	if err != nil {
		return false, err
	}
	nowMs := s.nowUTC().UnixMilli()
	q := rebindSQL(driver, `UPDATE background_jobs
		SET status = ?, progress_pct = 100, lease_token = '', lease_until = NULL,
		    last_error = '', finished_at = ?, updated_at = ?
		WHERE job_id = ? AND status = ? AND lease_token = ? AND lease_until IS NOT NULL AND lease_until > ?`)
	res, err := db.ExecContext(sqlconn.Independent(ctx), q,
		string(jobs.StateSucceeded), nowMs, nowMs,
		jobID, string(jobs.StateRunning), leaseToken, nowMs,
	)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n == 1, nil
}

func (s *SQLStore) Fail(ctx context.Context, jobID, leaseToken, errMsg string, backoff time.Duration, maxAttempts int) (bool, error) {
	if jobID == "" || leaseToken == "" {
		return false, nil
	}
	db, driver, err := s.db()
	if err != nil {
		return false, err
	}
	nowMs := s.nowUTC().UnixMilli()
	nextRunMs := nowMs
	if backoff > 0 {
		nextRunMs = nowMs + backoff.Milliseconds()
	}
	truncated := truncateError(errMsg)

	var q string
	var args []any
	if maxAttempts > 0 {
		q = rebindSQL(driver, `UPDATE background_jobs
			SET status = CASE WHEN attempts >= ? THEN ? ELSE ? END,
			    lease_token = '',
			    lease_until = NULL,
			    last_error = ?,
			    run_at = CASE WHEN attempts >= ? THEN run_at ELSE ? END,
			    finished_at = CASE WHEN attempts >= ? THEN ? ELSE NULL END,
			    updated_at = ?
			WHERE job_id = ? AND status = ? AND lease_token = ? AND lease_until IS NOT NULL AND lease_until > ?`)
		args = []any{
			maxAttempts, string(jobs.StateManual), string(jobs.StatePending),
			truncated,
			maxAttempts, nextRunMs,
			maxAttempts, nowMs,
			nowMs,
			jobID, string(jobs.StateRunning), leaseToken, nowMs,
		}
	} else {
		q = rebindSQL(driver, `UPDATE background_jobs
			SET status = CASE WHEN attempts >= max_attempts THEN ? ELSE ? END,
			    lease_token = '',
			    lease_until = NULL,
			    last_error = ?,
			    run_at = CASE WHEN attempts >= max_attempts THEN run_at ELSE ? END,
			    finished_at = CASE WHEN attempts >= max_attempts THEN ? ELSE NULL END,
			    updated_at = ?
			WHERE job_id = ? AND status = ? AND lease_token = ? AND lease_until IS NOT NULL AND lease_until > ?`)
		args = []any{
			string(jobs.StateManual), string(jobs.StatePending),
			truncated,
			nextRunMs,
			nowMs,
			nowMs,
			jobID, string(jobs.StateRunning), leaseToken, nowMs,
		}
	}

	res, err := db.ExecContext(sqlconn.Independent(ctx), q, args...)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n == 1, nil
}

func (s *SQLStore) ReleaseLease(ctx context.Context, jobID, leaseToken string) (bool, error) {
	if jobID == "" || leaseToken == "" {
		return false, nil
	}
	db, driver, err := s.db()
	if err != nil {
		return false, err
	}
	nowMs := s.nowUTC().UnixMilli()
	q := rebindSQL(driver, `UPDATE background_jobs
		SET status = ?, lease_token = '', lease_until = NULL, run_at = ?,
		    attempts = CASE WHEN attempts > 0 THEN attempts - 1 ELSE 0 END,
		    updated_at = ?
		WHERE job_id = ? AND status = ? AND lease_token = ?`)
	res, err := db.ExecContext(sqlconn.Independent(ctx), q,
		string(jobs.StatePending), nowMs, nowMs,
		jobID, string(jobs.StateRunning), leaseToken,
	)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n == 1, nil
}

func (s *SQLStore) EnsureScheduleDue(ctx context.Context, spec jobs.ScheduleSpec, now time.Time) (string, bool, error) {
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

	db, driver, err := s.db()
	if err != nil {
		return "", false, err
	}
	opCtx := sqlconn.Independent(ctx)
	nowMs := now.UnixMilli()
	nextMs := nextRunAt.UnixMilli()

	tx, err := db.BeginTx(opCtx, nil)
	if err != nil {
		return "", false, err
	}
	upd := rebindSQL(driver, `UPDATE background_job_schedules
		SET queue = ?, kind = ?, interval_ms = ?, cron_expr = ?,
		    last_run_at = ?, next_run_at = ?, updated_at = ?
		WHERE schedule_id = ? AND next_run_at <= ?`)
	res, err := tx.ExecContext(opCtx, upd, targetQueue, kind, intervalMs, cronExpr, nowMs, nextMs, nowMs, id, nowMs)
	if err != nil {
		_ = tx.Rollback()
		return "", false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		_ = tx.Rollback()
		return "", false, err
	}
	claimed := affected == 1
	if !claimed {
		ins := rebindSQL(driver, `INSERT INTO background_job_schedules (
			schedule_id, queue, kind, interval_ms, cron_expr, last_run_at, next_run_at, last_job_id, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, '', ?) ON CONFLICT (schedule_id) DO NOTHING`)
		insRes, insErr := tx.ExecContext(opCtx, ins, id, targetQueue, kind, intervalMs, cronExpr, nowMs, nextMs, nowMs)
		if insErr != nil {
			_ = tx.Rollback()
			return "", false, insErr
		}
		insRows, err := insRes.RowsAffected()
		if err != nil {
			_ = tx.Rollback()
			return "", false, err
		}
		claimed = insRows == 1
	}
	if err := tx.Commit(); err != nil {
		return "", false, err
	}
	if !claimed {
		return "", false, nil
	}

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
		return "", false, nil
	}
	if err != nil {
		rollbackCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		rbQ := rebindSQL(driver, `UPDATE background_job_schedules SET next_run_at = ? WHERE schedule_id = ? AND next_run_at = ?`)
		_, _ = db.ExecContext(rollbackCtx, rbQ, nowMs, id, nextMs)
		return "", false, err
	}
	updPtr := rebindSQL(driver, `UPDATE background_job_schedules SET last_job_id = ? WHERE schedule_id = ? AND next_run_at = ?`)
	_, _ = db.ExecContext(opCtx, updPtr, jobID, id, nextMs)
	return jobID, true, nil
}
