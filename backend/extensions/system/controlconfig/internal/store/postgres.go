package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

const pgNotifyChannel = "dokidoki_controlcfg_events"

// PostgresBackend implements Backend and PushWatcher over PostgreSQL (pgx/v5)
// using transactional LISTEN/NOTIFY + monotonic BIGSERIAL change_seq events.
type PostgresBackend struct {
	dsn  string
	ep   storageport.Endpoint
	mu   sync.RWMutex
	pool *pgxpool.Pool
}

func NewPostgresBackend(dsn string) *PostgresBackend {
	trimmed := strings.TrimSpace(dsn)
	return &PostgresBackend{
		dsn: trimmed,
		ep:  storageport.Endpoint{Driver: "postgresql", URI: trimmed},
	}
}

func NewPostgresBackendFromEndpoint(ep storageport.Endpoint) *PostgresBackend {
	cloned := ep.Clone()
	cloned.URI = strings.TrimSpace(cloned.URI)
	return &PostgresBackend{
		dsn: cloned.URI,
		ep:  cloned,
	}
}

func (b *PostgresBackend) buildPoolConfig() (*pgxpool.Config, error) {
	rawURI := strings.TrimSpace(b.ep.URI)
	if rawURI == "" {
		rawURI = strings.TrimSpace(b.dsn)
	}
	if rawURI == "" {
		return nil, errors.New("postgresql control store URI is required")
	}
	cfg, err := pgxpool.ParseConfig(rawURI)
	if err != nil {
		return nil, fmt.Errorf("parse postgresql control store URI: %w", err)
	}
	if user := strings.TrimSpace(b.ep.Username); user != "" {
		cfg.ConnConfig.User = user
	}
	if b.ep.Password != "" {
		cfg.ConnConfig.Password = b.ep.Password
	}
	if db := strings.TrimSpace(b.ep.Database); db != "" {
		cfg.ConnConfig.Database = db
	}
	if rawTimeout := strings.TrimSpace(b.ep.Timeout); rawTimeout != "" {
		d, tErr := time.ParseDuration(rawTimeout)
		if tErr != nil || d <= 0 {
			return nil, fmt.Errorf("invalid postgresql control store timeout %q", b.ep.Timeout)
		}
		cfg.ConnConfig.ConnectTimeout = d
	}
	if b.ep.MaxPoolSize > 0 && b.ep.MaxPoolSize <= math.MaxInt32 {
		cfg.MaxConns = int32(b.ep.MaxPoolSize)
	}
	mode := storageport.ResolveTLSMode(b.ep)
	switch mode {
	case storageport.TLSModeDisable:
		if strings.TrimSpace(b.ep.TLSCA) == "" && strings.TrimSpace(b.ep.TLSCert) == "" && strings.TrimSpace(b.ep.TLSKey) == "" {
			cfg.ConnConfig.TLSConfig = nil
			cfg.ConnConfig.Fallbacks = nil
		}
	case storageport.TLSModeInsecure, storageport.TLSModeVerifyFull:
		tlsCfg, _, tlsErr := storageport.BuildClientTLSConfig(b.ep, cfg.ConnConfig.Host, true)
		if tlsErr != nil {
			return nil, tlsErr
		}
		cfg.ConnConfig.TLSConfig = tlsCfg
		cfg.ConnConfig.Fallbacks = nil
	default:
		if strings.TrimSpace(b.ep.TLSCA) != "" || strings.TrimSpace(b.ep.TLSCert) != "" || strings.TrimSpace(b.ep.TLSKey) != "" {
			tlsCfg, _, tlsErr := storageport.BuildClientTLSConfig(b.ep, cfg.ConnConfig.Host, true)
			if tlsErr != nil {
				return nil, tlsErr
			}
			cfg.ConnConfig.TLSConfig = tlsCfg
			cfg.ConnConfig.Fallbacks = nil
		}
	}
	return cfg, nil
}

func (b *PostgresBackend) Open(ctx context.Context) error {
	cfg, err := b.buildPoolConfig()
	if err != nil {
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return fmt.Errorf("open postgresql control store pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return fmt.Errorf("ping postgresql control store: %w", err)
	}
	if err := initPostgresSchema(ctx, pool); err != nil {
		pool.Close()
		return err
	}
	b.mu.Lock()
	b.pool = pool
	b.mu.Unlock()
	return nil
}

func initPostgresSchema(ctx context.Context, pool *pgxpool.Pool) error {
	ddl := []string{
		`CREATE TABLE IF NOT EXISTS control_config_namespaces (
			namespace TEXT PRIMARY KEY,
			version BIGINT NOT NULL,
			raw_json TEXT NOT NULL,
			updated_by TEXT NOT NULL DEFAULT '',
			change_note TEXT NOT NULL DEFAULT '',
			updated_at BIGINT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS control_config_revisions (
			namespace TEXT NOT NULL,
			version BIGINT NOT NULL,
			raw_json TEXT NOT NULL,
			actor_account_id TEXT NOT NULL DEFAULT '',
			change_note TEXT NOT NULL DEFAULT '',
			action TEXT NOT NULL,
			restored_from BIGINT NOT NULL DEFAULT 0,
			created_at BIGINT NOT NULL,
			PRIMARY KEY (namespace, version)
		);`,
		`CREATE TABLE IF NOT EXISTS control_feature_flags (
			flag_key TEXT PRIMARY KEY,
			payload_json TEXT NOT NULL,
			version BIGINT NOT NULL,
			updated_at BIGINT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS control_feature_flag_revisions (
			flag_key TEXT NOT NULL,
			version BIGINT NOT NULL,
			payload_json TEXT NOT NULL,
			actor_account_id TEXT NOT NULL DEFAULT '',
			action TEXT NOT NULL,
			reason TEXT NOT NULL DEFAULT '',
			created_at BIGINT NOT NULL,
			PRIMARY KEY (flag_key, version)
		);`,
		`CREATE TABLE IF NOT EXISTS control_change_events (
			change_seq BIGSERIAL PRIMARY KEY,
			kind TEXT NOT NULL,
			target_key TEXT NOT NULL,
			target_version BIGINT NOT NULL,
			reload_mode TEXT NOT NULL,
			created_at BIGINT NOT NULL
		);`,
	}
	for _, stmt := range ddl {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("init postgresql control schema: %w", err)
		}
	}
	return nil
}

func (b *PostgresBackend) Close(context.Context) error {
	b.mu.Lock()
	p := b.pool
	b.pool = nil
	b.mu.Unlock()
	if p != nil {
		p.Close()
	}
	return nil
}

func (b *PostgresBackend) conn() (*pgxpool.Pool, error) {
	b.mu.RLock()
	p := b.pool
	b.mu.RUnlock()
	if p == nil {
		return nil, runtimecfg.ErrUnavailable
	}
	return p, nil
}

func (b *PostgresBackend) Ping(ctx context.Context) error {
	p, err := b.conn()
	if err != nil {
		return err
	}
	return p.Ping(ctx)
}

func (b *PostgresBackend) GetNamespace(ctx context.Context, namespace string) (runtimecfg.NamespaceRecord, bool, error) {
	p, err := b.conn()
	if err != nil {
		return runtimecfg.NamespaceRecord{}, false, err
	}
	var (
		rec     runtimecfg.NamespaceRecord
		rawJSON string
	)
	err = p.QueryRow(ctx,
		`SELECT namespace, version, raw_json, updated_by, change_note, updated_at FROM control_config_namespaces WHERE namespace = $1`,
		namespace,
	).Scan(&rec.Namespace, &rec.Version, &rawJSON, &rec.UpdatedBy, &rec.ChangeNote, &rec.UpdatedAtMilli)
	if errors.Is(err, pgx.ErrNoRows) {
		return runtimecfg.NamespaceRecord{}, false, nil
	}
	if err != nil {
		return runtimecfg.NamespaceRecord{}, false, err
	}
	rec.RawJSON = []byte(rawJSON)
	vals := map[string]any{}
	if len(rec.RawJSON) > 0 {
		if err := json.Unmarshal(rec.RawJSON, &vals); err != nil {
			return runtimecfg.NamespaceRecord{}, false, err
		}
	}
	rec.Values = vals
	return rec, true, nil
}

func (b *PostgresBackend) SaveNamespace(ctx context.Context, rec runtimecfg.NamespaceRecord, rev runtimecfg.NamespaceRevision, expectedVersion *int64, reloadMode runtimecfg.ReloadMode) (int64, error) {
	p, err := b.conn()
	if err != nil {
		return 0, err
	}
	tx, err := p.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Serialize per-namespace writers (including first-insert seeds where FOR UPDATE locks zero rows).
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, rec.Namespace); err != nil {
		return 0, err
	}

	var curVer int64
	err = tx.QueryRow(ctx, `SELECT version FROM control_config_namespaces WHERE namespace = $1 FOR UPDATE`, rec.Namespace).Scan(&curVer)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return 0, err
	}
	if expectedVersion != nil && curVer != *expectedVersion {
		return 0, runtimecfg.ErrVersionConflict
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO control_config_namespaces (namespace, version, raw_json, updated_by, change_note, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (namespace) DO UPDATE SET
			version = EXCLUDED.version,
			raw_json = EXCLUDED.raw_json,
			updated_by = EXCLUDED.updated_by,
			change_note = EXCLUDED.change_note,
			updated_at = EXCLUDED.updated_at`,
		rec.Namespace, rec.Version, string(rec.RawJSON), rec.UpdatedBy, rec.ChangeNote, rec.UpdatedAtMilli,
	); err != nil {
		if isPGUniqueViolation(err) {
			return 0, runtimecfg.ErrVersionConflict
		}
		return 0, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO control_config_revisions (namespace, version, raw_json, actor_account_id, change_note, action, restored_from, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		rev.Namespace, rev.Version, string(rev.RawJSON), rev.ActorAccountID, rev.ChangeNote, rev.Action, rev.RestoredFrom, rev.CreatedAtMilli,
	); err != nil {
		if isPGUniqueViolation(err) {
			return 0, runtimecfg.ErrVersionConflict
		}
		return 0, err
	}
	return commitChange(ctx, tx, "namespace", rec.Namespace, rec.Version, string(reloadMode), rec.UpdatedAtMilli)
}

func isPGUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func (b *PostgresBackend) GetNamespaceRevision(ctx context.Context, namespace string, version int64) (runtimecfg.NamespaceRevision, bool, error) {
	p, err := b.conn()
	if err != nil {
		return runtimecfg.NamespaceRevision{}, false, err
	}
	var (
		rev     runtimecfg.NamespaceRevision
		rawJSON string
	)
	err = p.QueryRow(ctx, `
		SELECT namespace, version, raw_json, actor_account_id, change_note, action, restored_from, created_at
		FROM control_config_revisions WHERE namespace = $1 AND version = $2`,
		namespace, version,
	).Scan(&rev.Namespace, &rev.Version, &rawJSON, &rev.ActorAccountID, &rev.ChangeNote, &rev.Action, &rev.RestoredFrom, &rev.CreatedAtMilli)
	if errors.Is(err, pgx.ErrNoRows) {
		return runtimecfg.NamespaceRevision{}, false, nil
	}
	if err != nil {
		return runtimecfg.NamespaceRevision{}, false, err
	}
	rev.RawJSON = []byte(rawJSON)
	vals := map[string]any{}
	if len(rev.RawJSON) > 0 {
		if err := json.Unmarshal(rev.RawJSON, &vals); err != nil {
			return runtimecfg.NamespaceRevision{}, false, err
		}
	}
	rev.Values = vals
	return rev, true, nil
}

func (b *PostgresBackend) ListNamespaceRevisions(ctx context.Context, namespace string, page, pageSize int) ([]runtimecfg.NamespaceRevision, int64, error) {
	p, err := b.conn()
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if err := p.QueryRow(ctx, `SELECT COUNT(*) FROM control_config_revisions WHERE namespace = $1`, namespace).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * pageSize
	rows, err := p.Query(ctx, `
		SELECT namespace, version, raw_json, actor_account_id, change_note, action, restored_from, created_at
		FROM control_config_revisions WHERE namespace = $1 ORDER BY version DESC LIMIT $2 OFFSET $3`,
		namespace, pageSize, offset,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]runtimecfg.NamespaceRevision, 0, pageSize)
	for rows.Next() {
		var (
			rev     runtimecfg.NamespaceRevision
			rawJSON string
		)
		if err := rows.Scan(&rev.Namespace, &rev.Version, &rawJSON, &rev.ActorAccountID, &rev.ChangeNote, &rev.Action, &rev.RestoredFrom, &rev.CreatedAtMilli); err != nil {
			return nil, 0, err
		}
		rev.RawJSON = []byte(rawJSON)
		vals := map[string]any{}
		if len(rev.RawJSON) > 0 {
			if err := json.Unmarshal(rev.RawJSON, &vals); err != nil {
				return nil, 0, err
			}
		}
		rev.Values = vals
		out = append(out, rev)
	}
	return out, total, rows.Err()
}

func (b *PostgresBackend) ListFlags(ctx context.Context, page, pageSize int) ([]runtimecfg.FeatureFlag, int64, error) {
	p, err := b.conn()
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if err := p.QueryRow(ctx, `SELECT COUNT(*) FROM control_feature_flags`).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * pageSize
	rows, err := p.Query(ctx, `SELECT payload_json FROM control_feature_flags ORDER BY flag_key ASC LIMIT $1 OFFSET $2`, pageSize, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]runtimecfg.FeatureFlag, 0, pageSize)
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, 0, err
		}
		var flag runtimecfg.FeatureFlag
		if err := json.Unmarshal([]byte(raw), &flag); err != nil {
			return nil, 0, err
		}
		out = append(out, flag)
	}
	return out, total, rows.Err()
}

func (b *PostgresBackend) GetFlag(ctx context.Context, key string) (runtimecfg.FeatureFlag, bool, error) {
	p, err := b.conn()
	if err != nil {
		return runtimecfg.FeatureFlag{}, false, err
	}
	var raw string
	err = p.QueryRow(ctx, `SELECT payload_json FROM control_feature_flags WHERE flag_key = $1`, key).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return runtimecfg.FeatureFlag{}, false, nil
	}
	if err != nil {
		return runtimecfg.FeatureFlag{}, false, err
	}
	var flag runtimecfg.FeatureFlag
	if err := json.Unmarshal([]byte(raw), &flag); err != nil {
		return runtimecfg.FeatureFlag{}, false, err
	}
	return flag, true, nil
}

func (b *PostgresBackend) InsertFlag(ctx context.Context, flag runtimecfg.FeatureFlag, rev runtimecfg.FeatureFlagRevision) (int64, error) {
	p, err := b.conn()
	if err != nil {
		return 0, err
	}
	payload, err := json.Marshal(flag)
	if err != nil {
		return 0, err
	}
	tx, err := p.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		INSERT INTO control_feature_flags (flag_key, payload_json, version, updated_at)
		VALUES ($1, $2, $3, $4) ON CONFLICT (flag_key) DO NOTHING`,
		flag.Key, string(payload), flag.Version, flag.UpdatedAtMilli,
	)
	if err != nil {
		return 0, err
	}
	if tag.RowsAffected() == 0 {
		return 0, runtimecfg.ErrAlreadyExists
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO control_feature_flag_revisions (flag_key, version, payload_json, actor_account_id, action, reason, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		rev.Key, rev.Version, string(payload), rev.ActorAccountID, rev.Action, rev.Reason, rev.CreatedAtMilli,
	); err != nil {
		return 0, err
	}
	return commitChange(ctx, tx, "flag", flag.Key, flag.Version, string(runtimecfg.ReloadHot), flag.UpdatedAtMilli)
}

func (b *PostgresBackend) SaveFlag(ctx context.Context, flag runtimecfg.FeatureFlag, rev runtimecfg.FeatureFlagRevision, expectedVersion *int64) (int64, error) {
	p, err := b.conn()
	if err != nil {
		return 0, err
	}
	payload, err := json.Marshal(flag)
	if err != nil {
		return 0, err
	}
	tx, err := p.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var curVer int64
	err = tx.QueryRow(ctx, `SELECT version FROM control_feature_flags WHERE flag_key = $1 FOR UPDATE`, flag.Key).Scan(&curVer)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, runtimecfg.ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if expectedVersion != nil && curVer != *expectedVersion {
		return 0, runtimecfg.ErrVersionConflict
	}
	if _, err := tx.Exec(ctx, `UPDATE control_feature_flags SET payload_json = $1, version = $2, updated_at = $3 WHERE flag_key = $4`,
		string(payload), flag.Version, flag.UpdatedAtMilli, flag.Key); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO control_feature_flag_revisions (flag_key, version, payload_json, actor_account_id, action, reason, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		rev.Key, rev.Version, string(payload), rev.ActorAccountID, rev.Action, rev.Reason, rev.CreatedAtMilli,
	); err != nil {
		return 0, err
	}
	return commitChange(ctx, tx, "flag", flag.Key, flag.Version, string(runtimecfg.ReloadHot), flag.UpdatedAtMilli)
}

func (b *PostgresBackend) DeleteFlag(ctx context.Context, key string, rev runtimecfg.FeatureFlagRevision) (int64, error) {
	p, err := b.conn()
	if err != nil {
		return 0, err
	}
	payload, err := json.Marshal(rev.Snapshot)
	if err != nil {
		return 0, err
	}
	tx, err := p.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `DELETE FROM control_feature_flags WHERE flag_key = $1`, key)
	if err != nil {
		return 0, err
	}
	if tag.RowsAffected() == 0 {
		return 0, runtimecfg.ErrNotFound
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO control_feature_flag_revisions (flag_key, version, payload_json, actor_account_id, action, reason, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		rev.Key, rev.Version, string(payload), rev.ActorAccountID, rev.Action, rev.Reason, rev.CreatedAtMilli,
	); err != nil {
		return 0, err
	}
	return commitChange(ctx, tx, "flag", key, rev.Version, string(runtimecfg.ReloadHot), rev.CreatedAtMilli)
}

// commitChange serializes sequence allocation through commit. This table lock
// also conflicts with inserts from older writers without blocking journal reads.
func commitChange(ctx context.Context, tx pgx.Tx, kind, key string, version int64, mode string, createdAt int64) (int64, error) {
	if _, err := tx.Exec(ctx, `LOCK TABLE control_change_events IN SHARE ROW EXCLUSIVE MODE`); err != nil {
		return 0, err
	}
	var seq int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO control_change_events (kind, target_key, target_version, reload_mode, created_at)
		VALUES ($1, $2, $3, $4, $5) RETURNING change_seq`, kind, key, version, mode, createdAt).Scan(&seq); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `SELECT pg_notify($1, $2)`, pgNotifyChannel, strconv.FormatInt(seq, 10)); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return seq, nil
}

func (b *PostgresBackend) LatestChangeSeq(ctx context.Context) (int64, error) {
	p, err := b.conn()
	if err != nil {
		return 0, err
	}
	var seq int64
	if err := p.QueryRow(ctx, `SELECT COALESCE(MAX(change_seq), 0) FROM control_change_events`).Scan(&seq); err != nil {
		return 0, err
	}
	return seq, nil
}

func (b *PostgresBackend) ListChangeEventsSince(ctx context.Context, afterSeq int64, limit int) ([]ChangeEvent, error) {
	p, err := b.conn()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 256
	}
	rows, err := p.Query(ctx, `
		SELECT change_seq, kind, target_key, target_version, reload_mode, created_at
		FROM control_change_events WHERE change_seq > $1 ORDER BY change_seq ASC LIMIT $2`,
		afterSeq, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []ChangeEvent
	for rows.Next() {
		var (
			ev   ChangeEvent
			mode string
		)
		if err := rows.Scan(&ev.Seq, &ev.Kind, &ev.TargetKey, &ev.TargetVersion, &mode, &ev.CreatedAt); err != nil {
			return nil, err
		}
		ev.ReloadMode = runtimecfg.ReloadMode(mode)
		events = append(events, ev)
	}
	return events, rows.Err()
}

// WatchPush runs a dedicated PostgreSQL LISTEN loop with bounded backoff reconnect.
func (b *PostgresBackend) WatchPush(ctx context.Context, onWakeup func(seq int64)) error {
	const healthyDwell = 10 * time.Second
	backoff := 250 * time.Millisecond
	closeListener := func(conn *pgx.Conn) {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		// Best-effort bounded listener close on drop/shutdown so shutdown never blocks indefinitely.
		_ = conn.Close(closeCtx)
		cancel()
	}
	for {
		if ctx.Err() != nil {
			return nil
		}
		poolCfg, cfgErr := b.buildPoolConfig()
		if cfgErr != nil {
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(backoff):
				backoff = min(backoff*2, 5*time.Second)
				continue
			}
		}
		conn, err := pgx.ConnectConfig(ctx, poolCfg.ConnConfig)
		if err != nil {
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(backoff):
				backoff = min(backoff*2, 5*time.Second)
				continue
			}
		}
		if _, err := conn.Exec(ctx, "LISTEN "+pgNotifyChannel); err != nil {
			closeListener(conn)
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(backoff):
				backoff = min(backoff*2, 5*time.Second)
				continue
			}
		}
		connectedAt := time.Now()
		// Trigger an immediate catch-up sweep right after (re)subscribing so no gap occurs during reconnect.
		onWakeup(0)
		for {
			n, waitErr := conn.WaitForNotification(ctx)
			if waitErr != nil {
				closeListener(conn)
				if ctx.Err() != nil {
					return nil
				}
				if time.Since(connectedAt) >= healthyDwell {
					backoff = 250 * time.Millisecond
				}
				break
			}
			backoff = 250 * time.Millisecond
			seq, _ := strconv.ParseInt(strings.TrimSpace(n.Payload), 10, 64)
			onWakeup(seq)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(backoff):
			backoff = min(backoff*2, 5*time.Second)
		}
	}
}
