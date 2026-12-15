package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	_ "modernc.org/sqlite"
)

// SQLiteBackend implements Backend over an embedded zero-dependency single-file SQLite database (WAL mode).
type SQLiteBackend struct {
	path string
	mu   sync.RWMutex
	db   *sql.DB
}

func NewSQLiteBackend(path string) *SQLiteBackend {
	return &SQLiteBackend{path: strings.TrimSpace(path)}
}

func (b *SQLiteBackend) Open(ctx context.Context) error {
	if b.path == "" {
		return errors.New("sqlite control store path is required")
	}
	if b.path != ":memory:" && !strings.HasPrefix(b.path, "file::memory:") {
		dir := filepath.Dir(b.path)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return fmt.Errorf("create control store directory: %w", err)
			}
		}
	}
	db, err := sql.Open("sqlite", b.path)
	if err != nil {
		return fmt.Errorf("open sqlite control store: %w", err)
	}
	// Single writer pool eliminates SQLITE_BUSY write contention across goroutines.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	pragmas := []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA synchronous=NORMAL;",
		"PRAGMA busy_timeout=5000;",
		"PRAGMA foreign_keys=ON;",
	}
	for _, stmt := range pragmas {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			// Best-effort SQLite handle cleanup while returning the primary pragma error.
			_ = db.Close()
			return fmt.Errorf("apply sqlite pragma %q: %w", stmt, err)
		}
	}
	if err := initSQLiteSchema(ctx, db); err != nil {
		// Best-effort SQLite handle cleanup while returning the primary schema error.
		_ = db.Close()
		return err
	}
	b.mu.Lock()
	b.db = db
	b.mu.Unlock()
	return nil
}

func initSQLiteSchema(ctx context.Context, db *sql.DB) error {
	ddl := []string{
		`CREATE TABLE IF NOT EXISTS control_config_namespaces (
			namespace TEXT PRIMARY KEY,
			version INTEGER NOT NULL,
			raw_json TEXT NOT NULL,
			updated_by TEXT NOT NULL DEFAULT '',
			change_note TEXT NOT NULL DEFAULT '',
			updated_at INTEGER NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS control_config_revisions (
			namespace TEXT NOT NULL,
			version INTEGER NOT NULL,
			raw_json TEXT NOT NULL,
			actor_account_id TEXT NOT NULL DEFAULT '',
			change_note TEXT NOT NULL DEFAULT '',
			action TEXT NOT NULL,
			restored_from INTEGER NOT NULL DEFAULT 0,
			created_at INTEGER NOT NULL,
			PRIMARY KEY (namespace, version)
		);`,
		`CREATE TABLE IF NOT EXISTS control_feature_flags (
			flag_key TEXT PRIMARY KEY,
			payload_json TEXT NOT NULL,
			version INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS control_feature_flag_revisions (
			flag_key TEXT NOT NULL,
			version INTEGER NOT NULL,
			payload_json TEXT NOT NULL,
			actor_account_id TEXT NOT NULL DEFAULT '',
			action TEXT NOT NULL,
			reason TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL,
			PRIMARY KEY (flag_key, version)
		);`,
		`CREATE TABLE IF NOT EXISTS control_change_events (
			change_seq INTEGER PRIMARY KEY AUTOINCREMENT,
			kind TEXT NOT NULL,
			target_key TEXT NOT NULL,
			target_version INTEGER NOT NULL,
			reload_mode TEXT NOT NULL,
			created_at INTEGER NOT NULL
		);`,
	}
	for _, stmt := range ddl {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("init sqlite control schema: %w", err)
		}
	}
	return nil
}

func (b *SQLiteBackend) Close(context.Context) error {
	b.mu.Lock()
	db := b.db
	b.db = nil
	b.mu.Unlock()
	if db == nil {
		return nil
	}
	return db.Close()
}

func (b *SQLiteBackend) conn() (*sql.DB, error) {
	b.mu.RLock()
	db := b.db
	b.mu.RUnlock()
	if db == nil {
		return nil, runtimecfg.ErrUnavailable
	}
	return db, nil
}

func (b *SQLiteBackend) Ping(ctx context.Context) error {
	db, err := b.conn()
	if err != nil {
		return err
	}
	return db.PingContext(ctx)
}

func (b *SQLiteBackend) GetNamespace(ctx context.Context, namespace string) (runtimecfg.NamespaceRecord, bool, error) {
	db, err := b.conn()
	if err != nil {
		return runtimecfg.NamespaceRecord{}, false, err
	}
	var (
		rec     runtimecfg.NamespaceRecord
		rawJSON string
	)
	err = db.QueryRowContext(ctx,
		`SELECT namespace, version, raw_json, updated_by, change_note, updated_at FROM control_config_namespaces WHERE namespace = ?`,
		namespace,
	).Scan(&rec.Namespace, &rec.Version, &rawJSON, &rec.UpdatedBy, &rec.ChangeNote, &rec.UpdatedAtMilli)
	if errors.Is(err, sql.ErrNoRows) {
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

func (b *SQLiteBackend) SaveNamespace(ctx context.Context, rec runtimecfg.NamespaceRecord, rev runtimecfg.NamespaceRevision, expectedVersion *int64, reloadMode runtimecfg.ReloadMode) (int64, error) {
	db, err := b.conn()
	if err != nil {
		return 0, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var curVer int64
	err = tx.QueryRowContext(ctx, `SELECT version FROM control_config_namespaces WHERE namespace = ?`, rec.Namespace).Scan(&curVer)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if expectedVersion != nil && curVer != *expectedVersion {
		return 0, runtimecfg.ErrVersionConflict
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO control_config_namespaces (namespace, version, raw_json, updated_by, change_note, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(namespace) DO UPDATE SET
			version = excluded.version,
			raw_json = excluded.raw_json,
			updated_by = excluded.updated_by,
			change_note = excluded.change_note,
			updated_at = excluded.updated_at`,
		rec.Namespace, rec.Version, string(rec.RawJSON), rec.UpdatedBy, rec.ChangeNote, rec.UpdatedAtMilli,
	); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO control_config_revisions (namespace, version, raw_json, actor_account_id, change_note, action, restored_from, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		rev.Namespace, rev.Version, string(rev.RawJSON), rev.ActorAccountID, rev.ChangeNote, rev.Action, rev.RestoredFrom, rev.CreatedAtMilli,
	); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `
		INSERT INTO control_change_events (kind, target_key, target_version, reload_mode, created_at)
		VALUES ('namespace', ?, ?, ?, ?)`,
		rec.Namespace, rec.Version, string(reloadMode), rec.UpdatedAtMilli,
	)
	if err != nil {
		return 0, err
	}
	seq, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return seq, nil
}

func (b *SQLiteBackend) GetNamespaceRevision(ctx context.Context, namespace string, version int64) (runtimecfg.NamespaceRevision, bool, error) {
	db, err := b.conn()
	if err != nil {
		return runtimecfg.NamespaceRevision{}, false, err
	}
	var (
		rev     runtimecfg.NamespaceRevision
		rawJSON string
	)
	err = db.QueryRowContext(ctx, `
		SELECT namespace, version, raw_json, actor_account_id, change_note, action, restored_from, created_at
		FROM control_config_revisions WHERE namespace = ? AND version = ?`,
		namespace, version,
	).Scan(&rev.Namespace, &rev.Version, &rawJSON, &rev.ActorAccountID, &rev.ChangeNote, &rev.Action, &rev.RestoredFrom, &rev.CreatedAtMilli)
	if errors.Is(err, sql.ErrNoRows) {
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

func (b *SQLiteBackend) ListNamespaceRevisions(ctx context.Context, namespace string, page, pageSize int) ([]runtimecfg.NamespaceRevision, int64, error) {
	db, err := b.conn()
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM control_config_revisions WHERE namespace = ?`, namespace).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * pageSize
	rows, err := db.QueryContext(ctx, `
		SELECT namespace, version, raw_json, actor_account_id, change_note, action, restored_from, created_at
		FROM control_config_revisions WHERE namespace = ? ORDER BY version DESC LIMIT ? OFFSET ?`,
		namespace, pageSize, offset,
	)
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Rows already iterated or primary query error captured; close error does not alter returned items.
		_ = rows.Close()
	}()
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

func (b *SQLiteBackend) ListFlags(ctx context.Context, page, pageSize int) ([]runtimecfg.FeatureFlag, int64, error) {
	db, err := b.conn()
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM control_feature_flags`).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * pageSize
	rows, err := db.QueryContext(ctx, `SELECT payload_json FROM control_feature_flags ORDER BY flag_key ASC LIMIT ? OFFSET ?`, pageSize, offset)
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Rows already iterated or primary query error captured; close error does not alter returned items.
		_ = rows.Close()
	}()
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

func (b *SQLiteBackend) GetFlag(ctx context.Context, key string) (runtimecfg.FeatureFlag, bool, error) {
	db, err := b.conn()
	if err != nil {
		return runtimecfg.FeatureFlag{}, false, err
	}
	var raw string
	err = db.QueryRowContext(ctx, `SELECT payload_json FROM control_feature_flags WHERE flag_key = ?`, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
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

func (b *SQLiteBackend) InsertFlag(ctx context.Context, flag runtimecfg.FeatureFlag, rev runtimecfg.FeatureFlagRevision) (int64, error) {
	db, err := b.conn()
	if err != nil {
		return 0, err
	}
	payload, err := json.Marshal(flag)
	if err != nil {
		return 0, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM control_feature_flags WHERE flag_key = ?`, flag.Key).Scan(&exists); err != nil {
		return 0, err
	}
	if exists > 0 {
		return 0, runtimecfg.ErrAlreadyExists
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO control_feature_flags (flag_key, payload_json, version, updated_at) VALUES (?, ?, ?, ?)`,
		flag.Key, string(payload), flag.Version, flag.UpdatedAtMilli); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO control_feature_flag_revisions (flag_key, version, payload_json, actor_account_id, action, reason, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		rev.Key, rev.Version, string(payload), rev.ActorAccountID, rev.Action, rev.Reason, rev.CreatedAtMilli); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO control_change_events (kind, target_key, target_version, reload_mode, created_at) VALUES ('flag', ?, ?, ?, ?)`,
		flag.Key, flag.Version, string(runtimecfg.ReloadHot), flag.UpdatedAtMilli)
	if err != nil {
		return 0, err
	}
	seq, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return seq, nil
}

func (b *SQLiteBackend) SaveFlag(ctx context.Context, flag runtimecfg.FeatureFlag, rev runtimecfg.FeatureFlagRevision, expectedVersion *int64) (int64, error) {
	db, err := b.conn()
	if err != nil {
		return 0, err
	}
	payload, err := json.Marshal(flag)
	if err != nil {
		return 0, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var curVer int64
	err = tx.QueryRowContext(ctx, `SELECT version FROM control_feature_flags WHERE flag_key = ?`, flag.Key).Scan(&curVer)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, runtimecfg.ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if expectedVersion != nil && curVer != *expectedVersion {
		return 0, runtimecfg.ErrVersionConflict
	}
	if _, err := tx.ExecContext(ctx, `UPDATE control_feature_flags SET payload_json = ?, version = ?, updated_at = ? WHERE flag_key = ?`,
		string(payload), flag.Version, flag.UpdatedAtMilli, flag.Key); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO control_feature_flag_revisions (flag_key, version, payload_json, actor_account_id, action, reason, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		rev.Key, rev.Version, string(payload), rev.ActorAccountID, rev.Action, rev.Reason, rev.CreatedAtMilli); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO control_change_events (kind, target_key, target_version, reload_mode, created_at) VALUES ('flag', ?, ?, ?, ?)`,
		flag.Key, flag.Version, string(runtimecfg.ReloadHot), flag.UpdatedAtMilli)
	if err != nil {
		return 0, err
	}
	seq, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return seq, nil
}

func (b *SQLiteBackend) DeleteFlag(ctx context.Context, key string, rev runtimecfg.FeatureFlagRevision) (int64, error) {
	db, err := b.conn()
	if err != nil {
		return 0, err
	}
	payload, err := json.Marshal(rev.Snapshot)
	if err != nil {
		return 0, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, `DELETE FROM control_feature_flags WHERE flag_key = ?`, key)
	if err != nil {
		return 0, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if affected == 0 {
		return 0, runtimecfg.ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO control_feature_flag_revisions (flag_key, version, payload_json, actor_account_id, action, reason, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		rev.Key, rev.Version, string(payload), rev.ActorAccountID, rev.Action, rev.Reason, rev.CreatedAtMilli); err != nil {
		return 0, err
	}
	evRes, err := tx.ExecContext(ctx, `INSERT INTO control_change_events (kind, target_key, target_version, reload_mode, created_at) VALUES ('flag', ?, ?, ?, ?)`,
		key, rev.Version, string(runtimecfg.ReloadHot), rev.CreatedAtMilli)
	if err != nil {
		return 0, err
	}
	seq, err := evRes.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return seq, nil
}

func (b *SQLiteBackend) LatestChangeSeq(ctx context.Context) (int64, error) {
	db, err := b.conn()
	if err != nil {
		return 0, err
	}
	var seq sql.NullInt64
	if err := db.QueryRowContext(ctx, `SELECT MAX(change_seq) FROM control_change_events`).Scan(&seq); err != nil {
		return 0, err
	}
	if !seq.Valid {
		return 0, nil
	}
	return seq.Int64, nil
}

func (b *SQLiteBackend) ListChangeEventsSince(ctx context.Context, afterSeq int64, limit int) ([]ChangeEvent, error) {
	db, err := b.conn()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 256
	}
	rows, err := db.QueryContext(ctx, `
		SELECT change_seq, kind, target_key, target_version, reload_mode, created_at
		FROM control_change_events WHERE change_seq > ? ORDER BY change_seq ASC LIMIT ?`,
		afterSeq, limit,
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Rows already iterated or primary query error captured; close error does not alter returned items.
		_ = rows.Close()
	}()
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

type sqliteFileStamp struct {
	mainModNs int64
	mainSize  int64
	walModNs  int64
	walSize   int64
}

func statSQLiteFiles(path string) sqliteFileStamp {
	var st sqliteFileStamp
	if info, err := os.Stat(path); err == nil {
		st.mainModNs = info.ModTime().UnixNano()
		st.mainSize = info.Size()
	}
	if info, err := os.Stat(path + "-wal"); err == nil {
		st.walModNs = info.ModTime().UnixNano()
		st.walSize = info.Size()
	}
	return st
}

// WatchPush monitors the local SQLite database and WAL file metadata every 50ms with zero SQL
// read locks when idle, waking sibling single_node processes promptly on control-plane commits.
func (b *SQLiteBackend) WatchPush(ctx context.Context, onWakeup func(seq int64)) error {
	if b.path == "" || b.path == ":memory:" || strings.HasPrefix(b.path, "file::memory:") {
		<-ctx.Done()
		return nil
	}
	prev := statSQLiteFiles(b.path)
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			cur := statSQLiteFiles(b.path)
			if cur != prev {
				prev = cur
				if onWakeup != nil {
					onWakeup(0)
				}
			}
		}
	}
}
