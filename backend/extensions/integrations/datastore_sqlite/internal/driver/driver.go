// Package driver implements the pluggable SQLite backend for contracts/infra/datastore.
package driver

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	_ "modernc.org/sqlite"
)

const (
	defaultMaxFileConns = 4
	defaultScanBatch    = 256
	ttlPurgeInterval    = 5 * time.Second
	ttlPurgeBatchLimit  = 256
)

type sqlExecQuerier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type ttlRule struct {
	Field         string `json:"field"`
	ExpireAfterNs int64  `json:"expireAfterNs"`
}

type persistedIndexMeta struct {
	LogicalName  string   `json:"logicalName"`
	PhysicalName string   `json:"physicalName"`
	Unique       bool     `json:"unique"`
	Keys         []string `json:"keys"`
}

type collectionMeta struct {
	Name        string                `json:"name"`
	TableName   string                `json:"tableName"`
	PrimaryKey  string                `json:"primaryKey"`
	RetentionAt string                `json:"retentionAt,omitempty"`
	TTLRules    []ttlRule             `json:"ttlRules,omitempty"`
	HasRawTTL   bool                  `json:"hasRawTTL,omitempty"`
	Columns     []persistedColumnMeta `json:"columns,omitempty"`
	Indexes     []persistedIndexMeta  `json:"indexes,omitempty"`
}

func (m *collectionMeta) clone() *collectionMeta {
	if m == nil {
		return nil
	}
	cp := *m
	cp.TTLRules = slices.Clone(m.TTLRules)
	cp.Columns = slices.Clone(m.Columns)
	cp.Indexes = make([]persistedIndexMeta, len(m.Indexes))
	for i, idx := range m.Indexes {
		cp.Indexes[i] = persistedIndexMeta{
			LogicalName:  idx.LogicalName,
			PhysicalName: idx.PhysicalName,
			Unique:       idx.Unique,
			Keys:         slices.Clone(idx.Keys),
		}
	}
	return &cp
}

func (m *collectionMeta) hasTTL() bool {
	return m != nil && (len(m.TTLRules) > 0 || m.HasRawTTL)
}

type sqliteTx struct {
	backend     *sqliteBackend
	tx          *sql.Tx
	owner       string
	pendingMeta map[string]*collectionMeta
}

type sqliteBackend struct {
	endpointID string
	isMemory   bool
	db         *sql.DB

	writeMu sync.Mutex
	metaMu  sync.RWMutex
	metas   map[string]*collectionMeta

	ttlPurgeMu   sync.Mutex
	lastTTLPurge map[string]int64

	closed atomic.Bool
}

// Open opens a SQLite DataStore backend for ep, creating parent directories for
// file-backed databases, applying SQLite durability and concurrency PRAGMAs, and
// initializing internal collection metadata and sequence tables.
func Open(ctx context.Context, ep storage.Endpoint) (datastore.Backend, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	dsn, filePath, isMemory, err := buildSQLiteDSN(ep)
	if err != nil {
		return nil, err
	}
	if !isMemory && filePath != "" {
		if dir := filepath.Dir(filePath); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o750); err != nil {
				return nil, fmt.Errorf("create sqlite parent directory %q: %w", dir, err)
			}
		}
	}

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite database: %w", err)
	}
	configurePool(db, isMemory, ep.MaxPoolSize)

	if err := applyInitPragmas(ctx, db, isMemory, resolveSQLiteBusyTimeout(ep)); err != nil {
		_ = db.Close() // best-effort handle cleanup on init pragma error
		return nil, err
	}
	if err := initSystemTables(ctx, db); err != nil {
		_ = db.Close() // best-effort handle cleanup on system table bootstrap error
		return nil, err
	}

	b := &sqliteBackend{
		endpointID:   ep.ID,
		isMemory:     isMemory,
		db:           db,
		metas:        map[string]*collectionMeta{},
		lastTTLPurge: map[string]int64{},
	}
	if err := b.loadMetadata(ctx); err != nil {
		_ = db.Close() // best-effort handle cleanup on metadata load error
		return nil, err
	}
	return b, nil
}

// Probe verifies live SQLite connectivity by opening the target database, executing
// SELECT 1, measuring latency, and closing the temporary handle.
func Probe(ctx context.Context, ep storage.Endpoint) storage.ProbeResult {
	start := time.Now()
	res := storage.ProbeResult{
		StoreID: ep.ID,
		Driver:  strings.TrimSpace(ep.Driver),
		Kind:    ep.Kind,
	}
	if res.Driver == "" {
		res.Driver = "sqlite"
	}
	if res.Kind == "" {
		res.Kind = storage.KindRelational
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if ep.Timeout != "" {
		if d, err := time.ParseDuration(strings.TrimSpace(ep.Timeout)); err == nil && d > 0 {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, d)
			defer cancel()
		}
	}

	dsn, filePath, isMemory, err := buildSQLiteDSN(ep)
	if err != nil {
		res.Error = err.Error()
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}
	if !isMemory && filePath != "" {
		if dir := filepath.Dir(filePath); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o750); err != nil {
				res.Error = err.Error()
				res.LatencyMs = time.Since(start).Milliseconds()
				return res
			}
		}
	}

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		res.Error = err.Error()
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}
	defer func() { _ = db.Close() }() // temporary probe handle; probe outcome is already captured
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	var one int
	if err := db.QueryRowContext(ctx, "SELECT 1").Scan(&one); err != nil {
		res.Error = err.Error()
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}
	var version string
	_ = db.QueryRowContext(ctx, "SELECT sqlite_version()").Scan(&version)

	res.Reachable = true
	res.LatencyMs = time.Since(start).Milliseconds()
	res.Details = map[string]string{
		"path": strings.TrimSpace(ep.Path),
	}
	if version != "" {
		res.Details["sqliteVersion"] = version
	}
	return res
}

func buildSQLiteDSN(ep storage.Endpoint) (dsn string, filePath string, isMemory bool, err error) {
	raw := strings.TrimSpace(ep.Path)
	if raw == "" && strings.TrimSpace(ep.URI) != "" {
		raw = strings.TrimSpace(ep.URI)
		raw = strings.TrimPrefix(raw, "sqlite3://")
		raw = strings.TrimPrefix(raw, "sqlite://")
	}
	if raw == "" {
		return "", "", false, errors.New("sqlite endpoint requires path")
	}

	base, rawQuery, hasQuery := strings.Cut(raw, "?")
	q := url.Values{}
	if hasQuery {
		parsed, parseErr := url.ParseQuery(rawQuery)
		if parseErr != nil {
			return "", "", false, fmt.Errorf("invalid sqlite dsn query: %w", parseErr)
		}
		q = parsed
	}

	isMemory = base == ":memory:" || strings.HasPrefix(base, "file::memory:") || strings.EqualFold(q.Get("mode"), "memory")
	if !isMemory {
		filePath = strings.TrimPrefix(base, "file:")
	}

	if q.Get("_txlock") == "" {
		q.Set("_txlock", "immediate")
	}
	if q.Get("_busy_timeout") == "" && q.Get("_timeout") == "" {
		q.Set("_busy_timeout", resolveSQLiteBusyTimeout(ep))
	}
	if q.Get("_synchronous") == "" && q.Get("_sync") == "" {
		q.Set("_synchronous", "NORMAL")
	}
	if q.Get("_foreign_keys") == "" && q.Get("_fk") == "" {
		q.Set("_foreign_keys", "ON")
	}
	if !isMemory && q.Get("_journal_mode") == "" && q.Get("_journal") == "" {
		q.Set("_journal_mode", "WAL")
	}

	return base + "?" + q.Encode(), filePath, isMemory, nil
}

func configurePool(db *sql.DB, isMemory bool, maxPoolSize uint64) {
	if isMemory {
		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(1)
		db.SetConnMaxIdleTime(0)
		db.SetConnMaxLifetime(0)
		return
	}
	maxConns := defaultMaxFileConns
	if maxPoolSize > 0 {
		maxConns = int(maxPoolSize)
	}
	if maxConns < 2 {
		maxConns = 2
	}
	db.SetMaxOpenConns(maxConns)
	db.SetMaxIdleConns(maxConns)
}

func resolveSQLiteBusyTimeout(ep storage.Endpoint) string {
	if ep.Options != nil {
		for _, key := range []string{"busy_timeout", "_busy_timeout", "busyTimeout"} {
			if raw := strings.TrimSpace(ep.Options[key]); raw != "" {
				allDigits := true
				for i := 0; i < len(raw); i++ {
					if raw[i] < '0' || raw[i] > '9' {
						allDigits = false
						break
					}
				}
				if allDigits {
					return raw
				}
			}
		}
	}
	return "30000"
}

func applyInitPragmas(ctx context.Context, db *sql.DB, isMemory bool, busyTimeout string) error {
	if busyTimeout == "" {
		busyTimeout = "30000"
	}
	pragmas := []string{
		"PRAGMA busy_timeout=" + busyTimeout + ";",
		"PRAGMA synchronous=NORMAL;",
		"PRAGMA foreign_keys=ON;",
	}
	if !isMemory {
		pragmas = append([]string{"PRAGMA journal_mode=WAL;"}, pragmas...)
	}
	for _, stmt := range pragmas {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("apply sqlite %s: %w", stmt, err)
		}
	}
	return nil
}

func initSystemTables(ctx context.Context, db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS _dokidoki_collections (
			name TEXT PRIMARY KEY,
			table_name TEXT NOT NULL UNIQUE,
			spec_json TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS _dokidoki_sequences (
			owner TEXT NOT NULL,
			seq_key TEXT NOT NULL,
			val INTEGER NOT NULL,
			PRIMARY KEY (owner, seq_key)
		)`,
	}
	for _, stmt := range stmts {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("init sqlite system table: %w", err)
		}
	}
	return nil
}

func (b *sqliteBackend) loadMetadata(ctx context.Context) error {
	rows, err := b.db.QueryContext(ctx, `SELECT name, table_name, spec_json FROM _dokidoki_collections`)
	if err != nil {
		return fmt.Errorf("load sqlite collection metadata: %w", err)
	}
	defer func() { _ = rows.Close() }() // read-only cursor; row iteration errors are checked via rows.Err()

	loaded := map[string]*collectionMeta{}
	for rows.Next() {
		var name, tableName, specJSON string
		if err := rows.Scan(&name, &tableName, &specJSON); err != nil {
			return err
		}
		meta := &collectionMeta{
			Name:       name,
			TableName:  tableName,
			PrimaryKey: "_id",
		}
		if specJSON != "" {
			_ = json.Unmarshal([]byte(specJSON), meta)
		}
		if meta.Name == "" {
			meta.Name = name
		}
		if meta.TableName == "" {
			meta.TableName = tableName
		}
		if meta.PrimaryKey == "" {
			meta.PrimaryKey = "_id"
		}
		loaded[name] = meta
	}
	if err := rows.Err(); err != nil {
		return err
	}

	b.metaMu.Lock()
	b.metas = loaded
	b.metaMu.Unlock()
	return nil
}

func (b *sqliteBackend) DriverName() string { return "sqlite" }
func (b *sqliteBackend) EndpointID() string { return b.endpointID }

func (b *sqliteBackend) Collection(owner, name string) datastore.Collection {
	return &sqliteCollection{
		backend: b,
		owner:   owner,
		name:    name,
	}
}

func (b *sqliteBackend) txFromContext(ctx context.Context, owner string) (*sqliteTx, bool, error) {
	if activeOwner := transaction.OwnerFrom(ctx); activeOwner != "" && owner != "" && activeOwner != owner {
		return nil, false, transaction.ErrCrossOwnerTransaction
	}
	handle, ok, err := transaction.HandleFrom(ctx, owner)
	if err != nil {
		return nil, false, err
	}
	if !ok {
		return nil, false, nil
	}
	stx, isMine := handle.(*sqliteTx)
	if !isMine || stx == nil || stx.backend != b {
		return nil, false, nil
	}
	return stx, true, nil
}

func (b *sqliteBackend) lookupMeta(name string, stx *sqliteTx) *collectionMeta {
	if stx != nil && stx.pendingMeta != nil {
		if m, ok := stx.pendingMeta[name]; ok {
			return m.clone()
		}
	}
	b.metaMu.RLock()
	m := b.metas[name]
	b.metaMu.RUnlock()
	return m.clone()
}

// resolveMeta returns cached collection metadata or queries _dokidoki_collections on cache miss
// so collections created by sibling processes after Open() are discovered transparently.
func (b *sqliteBackend) resolveMeta(ctx context.Context, q sqlExecQuerier, name string, stx *sqliteTx) (*collectionMeta, error) {
	if m := b.lookupMeta(name, stx); m != nil {
		return m, nil
	}
	if b.isMemory || q == nil {
		return nil, nil
	}
	var tableName, specJSON string
	err := q.QueryRowContext(ctx, `SELECT table_name, spec_json FROM _dokidoki_collections WHERE name = ?`, name).Scan(&tableName, &specJSON)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, mapSQLiteErr(err)
	}
	meta := &collectionMeta{
		Name:       name,
		TableName:  tableName,
		PrimaryKey: "_id",
	}
	if specJSON != "" {
		_ = json.Unmarshal([]byte(specJSON), meta)
	}
	if meta.Name == "" {
		meta.Name = name
	}
	if meta.TableName == "" {
		meta.TableName = tableName
	}
	if meta.PrimaryKey == "" {
		meta.PrimaryKey = "_id"
	}
	b.metaMu.Lock()
	if existing, ok := b.metas[name]; ok && existing != nil {
		b.metaMu.Unlock()
		return existing.clone(), nil
	}
	b.metas[name] = meta.clone()
	b.metaMu.Unlock()
	return meta, nil
}

func (b *sqliteBackend) withWriteTx(ctx context.Context, owner string, fn func(tx *sql.Tx, stx *sqliteTx) error) error {
	return b.withWriteTxMode(ctx, owner, func(tx *sql.Tx, stx *sqliteTx) (bool, error) {
		return false, fn(tx, stx)
	})
}

func (b *sqliteBackend) withWriteTxMode(ctx context.Context, owner string, fn func(tx *sql.Tx, stx *sqliteTx) (commitOnErr bool, err error)) error {
	if b.closed.Load() {
		return datastore.ErrUnavailable
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	stx, inTx, err := b.txFromContext(ctx, owner)
	if err != nil {
		return err
	}
	if inTx {
		_, runErr := fn(stx.tx, stx)
		return runErr
	}

	b.writeMu.Lock()
	defer b.writeMu.Unlock()

	if b.closed.Load() {
		return datastore.ErrUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return mapSQLiteErr(err)
	}
	local := &sqliteTx{
		backend: b,
		tx:      tx,
		owner:   owner,
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	commitOnErr, runErr := fn(tx, local)
	if runErr != nil && !commitOnErr {
		return runErr
	}
	if err := tx.Commit(); err != nil {
		return mapSQLiteErr(err)
	}
	committed = true
	if local.pendingMeta != nil {
		b.metaMu.Lock()
		for k, v := range local.pendingMeta {
			b.metas[k] = v.clone()
		}
		b.metaMu.Unlock()
	}
	return runErr
}

func (b *sqliteBackend) withReadConn(ctx context.Context, owner string, fn func(q sqlExecQuerier, stx *sqliteTx) error) error {
	if b.closed.Load() {
		return datastore.ErrUnavailable
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	stx, inTx, err := b.txFromContext(ctx, owner)
	if err != nil {
		return err
	}
	if inTx {
		return fn(stx.tx, stx)
	}
	return fn(b.db, nil)
}

func (b *sqliteBackend) WithinTx(ctx context.Context, owner string, fn func(txCtx context.Context) error) error {
	if fn == nil {
		return errors.New("datastore_sqlite: transaction callback is nil")
	}
	if b.closed.Load() {
		return datastore.ErrUnavailable
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if activeOwner := transaction.OwnerFrom(ctx); activeOwner != "" && activeOwner != owner {
		return transaction.ErrCrossOwnerTransaction
	}
	stx, inTx, err := b.txFromContext(ctx, owner)
	if err != nil {
		return err
	}
	if inTx && stx != nil {
		return fn(ctx)
	}

	b.writeMu.Lock()
	defer b.writeMu.Unlock()

	if b.closed.Load() {
		return datastore.ErrUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return mapSQLiteErr(err)
	}
	root := &sqliteTx{
		backend: b,
		tx:      tx,
		owner:   owner,
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	txCtx := transaction.WithHandle(ctx, owner, root)
	if err := fn(txCtx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return mapSQLiteErr(err)
	}
	committed = true
	if root.pendingMeta != nil {
		b.metaMu.Lock()
		for k, v := range root.pendingMeta {
			b.metas[k] = v.clone()
		}
		b.metaMu.Unlock()
	}
	return nil
}

func (b *sqliteBackend) EnsureCollection(ctx context.Context, spec datastore.CollectionSpec) error {
	if err := validateCollectionName(spec.Name); err != nil {
		return err
	}
	if spec.PrimaryKey != "" {
		if err := datastore.ValidateFieldPath(spec.PrimaryKey); err != nil {
			return err
		}
	}
	if spec.RetentionAt != "" {
		if err := datastore.ValidateFieldPath(spec.RetentionAt); err != nil {
			return err
		}
	}
	return b.withWriteTx(ctx, "", func(tx *sql.Tx, stx *sqliteTx) error {
		_, err := b.ensureCollectionTx(ctx, tx, stx, spec)
		return err
	})
}

func (b *sqliteBackend) ensureCollectionTx(ctx context.Context, tx *sql.Tx, stx *sqliteTx, spec datastore.CollectionSpec) (*collectionMeta, error) {
	tableName, err := sanitizeTableName(spec.Name)
	if err != nil {
		return nil, err
	}

	meta, err := b.resolveMeta(ctx, tx, spec.Name, stx)
	if err != nil {
		return nil, err
	}
	if meta == nil {
		meta = &collectionMeta{
			Name:       spec.Name,
			TableName:  tableName,
			PrimaryKey: "_id",
		}
	}
	if spec.PrimaryKey != "" {
		meta.PrimaryKey = spec.PrimaryKey
	}
	if spec.RetentionAt != "" {
		meta.RetentionAt = spec.RetentionAt
	}

	createTableSQL := fmt.Sprintf(
		`CREATE TABLE IF NOT EXISTS %s (_id TEXT PRIMARY KEY, _doc TEXT NOT NULL, _expires_at INTEGER)`,
		quoteIdent(meta.TableName),
	)
	if _, err := tx.ExecContext(ctx, createTableSQL); err != nil {
		return nil, mapSQLiteErr(err)
	}
	if err := ensureProjectedColumnsTx(ctx, tx, meta, spec.Columns); err != nil {
		return nil, err
	}

	existingIdx := make(map[string]persistedIndexMeta, len(meta.Indexes))
	for _, item := range meta.Indexes {
		existingIdx[item.PhysicalName] = item
	}

	ttlMap := make(map[string]int64, len(meta.TTLRules))
	for _, r := range meta.TTLRules {
		ttlMap[r.Field] = r.ExpireAfterNs
	}

	for _, idx := range spec.Indexes {
		if idx.ExpireAfter > 0 {
			field := spec.RetentionAt
			if len(idx.Keys) > 0 && idx.Keys[0].Field != "" {
				field = idx.Keys[0].Field
			}
			if field != "" {
				if err := datastore.ValidateFieldPath(field); err != nil {
					return nil, err
				}
				ttlMap[field] = int64(idx.ExpireAfter)
			}
		}
		if len(idx.Keys) == 0 {
			continue
		}
		physName, logicalName, ddl, keySummary, err := compileCreateIndexSQL(meta.TableName, idx)
		if err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, ddl); err != nil {
			return nil, mapSQLiteErr(err)
		}
		guardDDLs, err := compileGuardIndexDDLs(meta.TableName, idx)
		if err != nil {
			return nil, err
		}
		for _, gDDL := range guardDDLs {
			if _, err := tx.ExecContext(ctx, gDDL); err != nil {
				return nil, mapSQLiteErr(err)
			}
		}
		existingIdx[physName] = persistedIndexMeta{
			LogicalName:  logicalName,
			PhysicalName: physName,
			Unique:       idx.Unique,
			Keys:         keySummary,
		}
	}

	if meta.RetentionAt != "" {
		if _, exists := ttlMap[meta.RetentionAt]; !exists {
			ttlMap[meta.RetentionAt] = 0
		}
	}

	meta.TTLRules = meta.TTLRules[:0]
	for field, durNs := range ttlMap {
		meta.TTLRules = append(meta.TTLRules, ttlRule{Field: field, ExpireAfterNs: durNs})
	}
	slices.SortFunc(meta.TTLRules, func(a, b ttlRule) int {
		return strings.Compare(a.Field, b.Field)
	})

	meta.Indexes = meta.Indexes[:0]
	for _, item := range existingIdx {
		meta.Indexes = append(meta.Indexes, item)
	}
	slices.SortFunc(meta.Indexes, func(a, b persistedIndexMeta) int {
		return strings.Compare(a.LogicalName, b.LogicalName)
	})

	if meta.hasTTL() {
		if err := ensureTTLIndexTx(ctx, tx, meta.TableName); err != nil {
			return nil, err
		}
	}

	if err := saveCollectionMetaTx(ctx, tx, stx, meta); err != nil {
		return nil, err
	}
	return meta, nil
}

func ensureTTLIndexTx(ctx context.Context, tx *sql.Tx, tableName string) error {
	ddl := fmt.Sprintf(
		`CREATE INDEX IF NOT EXISTS %s ON %s (_expires_at) WHERE _expires_at IS NOT NULL`,
		quoteIdent(ttlIndexName(tableName)),
		quoteIdent(tableName),
	)
	_, err := tx.ExecContext(ctx, ddl)
	return mapSQLiteErr(err)
}

func saveCollectionMetaTx(ctx context.Context, tx *sql.Tx, stx *sqliteTx, meta *collectionMeta) error {
	raw, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(
		ctx,
		`INSERT INTO _dokidoki_collections (name, table_name, spec_json) VALUES (?, ?, ?)
		 ON CONFLICT (name) DO UPDATE SET table_name = excluded.table_name, spec_json = excluded.spec_json`,
		meta.Name, meta.TableName, string(raw),
	)
	if err != nil {
		return mapSQLiteErr(err)
	}
	if stx != nil {
		if stx.pendingMeta == nil {
			stx.pendingMeta = map[string]*collectionMeta{}
		}
		stx.pendingMeta[meta.Name] = meta.clone()
	}
	return nil
}

func (b *sqliteBackend) ensureTableExistsTx(ctx context.Context, tx *sql.Tx, stx *sqliteTx, name string) (*collectionMeta, error) {
	meta, err := b.resolveMeta(ctx, tx, name, stx)
	if err != nil {
		return nil, err
	}
	if meta != nil {
		return meta, nil
	}
	return b.ensureCollectionTx(ctx, tx, stx, datastore.CollectionSpec{Name: name})
}

func (b *sqliteBackend) NextSequence(ctx context.Context, owner, key string, step int64) (int64, error) {
	if strings.TrimSpace(key) == "" {
		return 0, fmt.Errorf("%w: sequence key cannot be empty", datastore.ErrInvalidQuery)
	}
	if step <= 0 {
		step = 1
	}
	var next int64
	err := b.withWriteTx(ctx, owner, func(tx *sql.Tx, _ *sqliteTx) error {
		return mapSQLiteErr(tx.QueryRowContext(
			ctx,
			`INSERT INTO _dokidoki_sequences (owner, seq_key, val)
			 VALUES (?, ?, ?)
			 ON CONFLICT (owner, seq_key) DO UPDATE SET val = val + excluded.val
			 RETURNING val`,
			owner, key, step,
		).Scan(&next))
	})
	if err != nil {
		return 0, err
	}
	return next, nil
}

func (b *sqliteBackend) EnsureSequenceAtLeast(ctx context.Context, owner, key string, floor int64) (int64, error) {
	if strings.TrimSpace(key) == "" {
		return 0, fmt.Errorf("%w: sequence key cannot be empty", datastore.ErrInvalidQuery)
	}
	if floor <= 0 {
		var current int64
		err := b.withReadConn(ctx, owner, func(q sqlExecQuerier, _ *sqliteTx) error {
			err := q.QueryRowContext(
				ctx,
				`SELECT val FROM _dokidoki_sequences WHERE owner = ? AND seq_key = ?`,
				owner, key,
			).Scan(&current)
			if errors.Is(err, sql.ErrNoRows) {
				current = 0
				return nil
			}
			return mapSQLiteErr(err)
		})
		if err != nil {
			return 0, err
		}
		return current, nil
	}
	var current int64
	err := b.withWriteTx(ctx, owner, func(tx *sql.Tx, _ *sqliteTx) error {
		return mapSQLiteErr(tx.QueryRowContext(
			ctx,
			`INSERT INTO _dokidoki_sequences (owner, seq_key, val)
			 VALUES (?, ?, ?)
			 ON CONFLICT (owner, seq_key) DO UPDATE SET val = CASE WHEN val < excluded.val THEN excluded.val ELSE val END
			 RETURNING val`,
			owner, key, floor,
		).Scan(&current))
	})
	if err != nil {
		return 0, err
	}
	return current, nil
}

func (b *sqliteBackend) ListCollections(ctx context.Context) ([]string, error) {
	var names []string
	err := b.withReadConn(ctx, "", func(q sqlExecQuerier, _ *sqliteTx) error {
		rows, err := q.QueryContext(ctx, `SELECT name FROM _dokidoki_collections ORDER BY name ASC`)
		if err != nil {
			return mapSQLiteErr(err)
		}
		defer func() { _ = rows.Close() }() // read-only cursor; row iteration errors are checked via rows.Err()
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				return err
			}
			names = append(names, n)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return names, nil
}

func (b *sqliteBackend) Inspect(ctx context.Context, name string) (datastore.CollectionStats, error) {
	if err := validateCollectionName(name); err != nil {
		return datastore.CollectionStats{}, err
	}
	stats := datastore.CollectionStats{Name: name}
	err := b.withReadConn(ctx, "", func(q sqlExecQuerier, stx *sqliteTx) error {
		meta, err := b.resolveMeta(ctx, q, name, stx)
		if err != nil {
			return err
		}
		if meta == nil {
			return nil
		}
		nowMs := time.Now().UTC().UnixMilli()
		countSQL := fmt.Sprintf(
			`SELECT COUNT(*) FROM %s WHERE (_expires_at IS NULL OR _expires_at > ?)`,
			quoteIdent(meta.TableName),
		)
		if err := q.QueryRowContext(ctx, countSQL, nowMs).Scan(&stats.Count); err != nil {
			return mapSQLiteErr(err)
		}

		declared := make(map[string]persistedIndexMeta, len(meta.Indexes))
		for _, item := range meta.Indexes {
			declared[item.PhysicalName] = item
		}
		ttlPhys := ttlIndexName(meta.TableName)

		rows, err := q.QueryContext(ctx, fmt.Sprintf(`PRAGMA index_list(%s)`, quoteIdent(meta.TableName)))
		if err != nil {
			return mapSQLiteErr(err)
		}
		defer func() { _ = rows.Close() }() // read-only cursor; row iteration errors are checked via rows.Err()

		hasTTLPhysical := false
		reportedKey := map[string]bool{}
		for rows.Next() {
			var seq int
			var physName string
			var unique int
			var origin string
			var partial int
			if err := rows.Scan(&seq, &physName, &unique, &origin, &partial); err != nil {
				return err
			}
			if physName == ttlPhys {
				hasTTLPhysical = true
				continue
			}
			if strings.HasPrefix(physName, guardIndexPrefix(meta.TableName)) ||
				strings.HasPrefix(physName, projIndexPrefix(meta.TableName)) {
				continue
			}
			if origin == "pk" || strings.HasPrefix(physName, "sqlite_autoindex_") {
				continue
			}
			if item, ok := declared[physName]; ok {
				stats.Indexes = append(stats.Indexes, datastore.IndexInfo{
					Name:   item.LogicalName,
					Unique: unique != 0,
					Keys:   slices.Clone(item.Keys),
				})
				if len(item.Keys) == 1 {
					reportedKey[item.Keys[0]] = true
				}
			} else {
				stats.Indexes = append(stats.Indexes, datastore.IndexInfo{
					Name:   physName,
					Unique: unique != 0,
				})
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if hasTTLPhysical {
			for _, rule := range meta.TTLRules {
				if rule.Field != "" && !reportedKey[rule.Field] {
					stats.Indexes = append(stats.Indexes, datastore.IndexInfo{
						Name: "ttl_" + strings.ReplaceAll(rule.Field, ".", "_"),
						Keys: []string{rule.Field},
					})
					reportedKey[rule.Field] = true
				}
			}
		}
		slices.SortFunc(stats.Indexes, func(a, b datastore.IndexInfo) int {
			return strings.Compare(a.Name, b.Name)
		})
		return nil
	})
	if err != nil {
		return datastore.CollectionStats{}, err
	}
	return stats, nil
}

func (b *sqliteBackend) ScanCollection(ctx context.Context, name string, batchSize int, fn func(batch []datastore.RawDoc) error) error {
	if err := validateCollectionName(name); err != nil {
		return err
	}
	if fn == nil {
		return errors.New("datastore_sqlite: scan callback is nil")
	}
	if batchSize <= 0 {
		batchSize = defaultScanBatch
	}
	if b.closed.Load() {
		return datastore.ErrUnavailable
	}
	if ctx == nil {
		ctx = context.Background()
	}

	var meta *collectionMeta
	if err := b.withReadConn(ctx, "", func(q sqlExecQuerier, stx *sqliteTx) error {
		var err error
		meta, err = b.resolveMeta(ctx, q, name, stx)
		return err
	}); err != nil {
		return err
	}
	if meta == nil {
		return nil
	}

	var lastRowID int64
	query := fmt.Sprintf(
		`SELECT rowid, _id, _doc, _expires_at FROM %s WHERE rowid > ? AND (_expires_at IS NULL OR _expires_at > ?) ORDER BY rowid ASC LIMIT ?`,
		quoteIdent(meta.TableName),
	)

	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		nowMs := time.Now().UTC().UnixMilli()
		batch := make([]datastore.RawDoc, 0, batchSize)
		var maxRowID int64
		err := b.withReadConn(ctx, "", func(q sqlExecQuerier, _ *sqliteTx) error {
			rows, err := q.QueryContext(ctx, query, lastRowID, nowMs, batchSize)
			if err != nil {
				return mapSQLiteErr(err)
			}
			defer func() { _ = rows.Close() }() // read-only cursor; row iteration errors are checked via rows.Err()
			for rows.Next() {
				var rowID int64
				var id string
				var rawDoc string
				var expMs sql.NullInt64
				if err := rows.Scan(&rowID, &id, &rawDoc, &expMs); err != nil {
					return err
				}
				doc, err := datastore.UnmarshalCanonicalJSON([]byte(rawDoc))
				if err != nil {
					return err
				}
				item := datastore.RawDoc{
					ID:  id,
					Doc: doc,
				}
				if expMs.Valid {
					t := time.UnixMilli(expMs.Int64).UTC()
					item.ExpiresAt = &t
				}
				batch = append(batch, item)
				maxRowID = rowID
			}
			return rows.Err()
		})
		if err != nil {
			return err
		}
		if len(batch) == 0 {
			return nil
		}
		if err := fn(batch); err != nil {
			return err
		}
		if len(batch) < batchSize {
			return nil
		}
		lastRowID = maxRowID
	}
}

func (b *sqliteBackend) UpsertRawBatch(ctx context.Context, name string, batch []datastore.RawDoc) error {
	if err := validateCollectionName(name); err != nil {
		return err
	}
	if len(batch) == 0 {
		return nil
	}
	return b.withWriteTx(ctx, "", func(tx *sql.Tx, stx *sqliteTx) error {
		meta, err := b.ensureTableExistsTx(ctx, tx, stx, name)
		if err != nil {
			return err
		}

		needRawTTLIndex := false
		for _, item := range batch {
			if item.ExpiresAt != nil && !meta.HasRawTTL {
				needRawTTLIndex = true
				break
			}
		}
		if needRawTTLIndex {
			meta.HasRawTTL = true
			if err := ensureTTLIndexTx(ctx, tx, meta.TableName); err != nil {
				return err
			}
			if err := saveCollectionMetaTx(ctx, tx, stx, meta); err != nil {
				return err
			}
		}

		if meta.hasTTL() {
			if err := b.maybePurgeExpiredTx(ctx, tx, meta.TableName, time.Now().UTC().UnixMilli()); err != nil {
				return err
			}
		}

		stmt := buildSQLiteUpsertRawStmt(meta)
		for _, item := range batch {
			doc := datastore.CloneDoc(item.Doc)
			if doc == nil {
				doc = datastore.Document{}
			}
			id := item.ID
			if id == "" {
				id = datastore.EnsureDocID(doc, meta.PrimaryKey)
			} else if _, has := doc["_id"]; !has {
				doc["_id"] = id
			}
			rawJSON, err := datastore.MarshalCanonicalJSON(doc)
			if err != nil {
				return err
			}
			var exp sql.NullInt64
			if item.ExpiresAt != nil {
				exp = sql.NullInt64{Int64: item.ExpiresAt.UTC().UnixMilli(), Valid: true}
			} else {
				exp = computeExpiresAt(doc, meta)
			}
			args := buildSQLiteUpsertRawArgs(meta, id, string(rawJSON), exp, doc)
			if _, err := tx.ExecContext(ctx, stmt, args...); err != nil {
				mapped := mapSQLiteErr(err)
				if errors.Is(mapped, datastore.ErrDuplicateKey) && meta.hasTTL() {
					if pErr := purgeExpiredTx(ctx, tx, meta.TableName, time.Now().UTC().UnixMilli()); pErr != nil {
						return pErr
					}
					if _, retryErr := tx.ExecContext(ctx, stmt, args...); retryErr != nil {
						return mapSQLiteErr(retryErr)
					}
					continue
				}
				return mapped
			}
		}
		return nil
	})
}

func (b *sqliteBackend) Ping(ctx context.Context) error {
	if b.closed.Load() {
		return datastore.ErrUnavailable
	}
	if ctx == nil {
		ctx = context.Background()
	}
	var one int
	if err := b.db.QueryRowContext(ctx, "SELECT 1").Scan(&one); err != nil {
		return mapSQLiteErr(err)
	}
	return nil
}

func (b *sqliteBackend) Close(_ context.Context) error {
	if !b.closed.CompareAndSwap(false, true) {
		return nil
	}
	b.writeMu.Lock()
	defer b.writeMu.Unlock()
	return b.db.Close()
}

func (b *sqliteBackend) shouldPurgeTTL(tableName string) bool {
	nowNano := time.Now().UnixNano()
	b.ttlPurgeMu.Lock()
	last := b.lastTTLPurge[tableName]
	if last != 0 && nowNano-last < int64(ttlPurgeInterval) {
		b.ttlPurgeMu.Unlock()
		return false
	}
	b.lastTTLPurge[tableName] = nowNano
	b.ttlPurgeMu.Unlock()
	return true
}

func (b *sqliteBackend) maybePurgeExpiredTx(ctx context.Context, tx *sql.Tx, tableName string, nowMs int64) error {
	if !b.shouldPurgeTTL(tableName) {
		return nil
	}
	qTable := quoteIdent(tableName)
	stmt := fmt.Sprintf(
		`DELETE FROM %s WHERE rowid IN (SELECT rowid FROM %s WHERE _expires_at IS NOT NULL AND _expires_at <= ? LIMIT %d)`,
		qTable, qTable, ttlPurgeBatchLimit,
	)
	_, err := tx.ExecContext(ctx, stmt, nowMs)
	return mapSQLiteErr(err)
}

func purgeExpiredTx(ctx context.Context, tx *sql.Tx, tableName string, nowMs int64) error {
	stmt := fmt.Sprintf(`DELETE FROM %s WHERE _expires_at IS NOT NULL AND _expires_at <= ?`, quoteIdent(tableName))
	_, err := tx.ExecContext(ctx, stmt, nowMs)
	return mapSQLiteErr(err)
}

func computeExpiresAt(doc datastore.Document, meta *collectionMeta) sql.NullInt64 {
	if meta == nil || len(meta.TTLRules) == 0 {
		return sql.NullInt64{}
	}
	var minExp int64
	found := false
	for _, rule := range meta.TTLRules {
		raw, ok := datastore.ExtractPath(doc, rule.Field)
		if !ok || raw == nil {
			continue
		}
		ts, ok := parseTTLTime(raw)
		if !ok || ts.IsZero() {
			continue
		}
		expMs := ts.Add(time.Duration(rule.ExpireAfterNs)).UnixMilli()
		if !found || expMs < minExp {
			minExp = expMs
			found = true
		}
	}
	if !found {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: minExp, Valid: true}
}

func parseTTLTime(v any) (time.Time, bool) {
	switch x := v.(type) {
	case time.Time:
		return x.UTC(), true
	case string:
		if x == "" {
			return time.Time{}, false
		}
		if t, err := time.Parse(time.RFC3339Nano, x); err == nil {
			return t.UTC(), true
		}
		if t, err := time.Parse(time.RFC3339, x); err == nil {
			return t.UTC(), true
		}
		return time.Time{}, false
	case int64:
		return time.UnixMilli(x).UTC(), true
	case float64:
		return time.UnixMilli(int64(x)).UTC(), true
	default:
		return time.Time{}, false
	}
}
