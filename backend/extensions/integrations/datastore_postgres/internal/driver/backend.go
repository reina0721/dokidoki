package driver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
)

type queryRunner interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	SendBatch(ctx context.Context, b *pgx.Batch) pgx.BatchResults
}

type pgTxHandle struct {
	backend *Backend
	tx      pgx.Tx
}

type ttlRule struct {
	Field         string `json:"field"`
	ExpireAfterMs int64  `json:"expireAfterMs"`
}

type collectionMeta struct {
	name       string
	tableName  string
	primaryKey string
	ttlRules   []ttlRule
	columns    []persistedColumnMeta
	indexes    map[string]datastore.IndexInfo
}

func (m *collectionMeta) hasTTL() bool {
	return m != nil && len(m.ttlRules) > 0
}

func (m *collectionMeta) computeExpiresAt(doc datastore.Document) *time.Time {
	if m == nil || len(m.ttlRules) == 0 || doc == nil {
		return nil
	}
	var earliest *time.Time
	for _, rule := range m.ttlRules {
		raw, ok := datastore.ExtractPath(doc, rule.Field)
		if !ok || raw == nil {
			continue
		}
		base, ok := parseTimestampValue(raw)
		if !ok || base.IsZero() {
			continue
		}
		exp := base.UTC().Add(time.Duration(rule.ExpireAfterMs) * time.Millisecond)
		if earliest == nil || exp.Before(*earliest) {
			t := exp
			earliest = &t
		}
	}
	return earliest
}

func parseTimestampValue(v any) (time.Time, bool) {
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
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return time.UnixMilli(n).UTC(), true
		}
		return time.Time{}, false
	default:
		return time.Time{}, false
	}
}

func extractTTLRules(spec datastore.CollectionSpec) []ttlRule {
	var rules []ttlRule
	retentionCovered := false
	for _, idx := range spec.Indexes {
		if idx.ExpireAfter > 0 && len(idx.Keys) > 0 {
			field := idx.Keys[0].Field
			if field == spec.RetentionAt {
				retentionCovered = true
			}
			rules = append(rules, ttlRule{
				Field:         field,
				ExpireAfterMs: idx.ExpireAfter.Milliseconds(),
			})
		}
	}
	if spec.RetentionAt != "" && !retentionCovered {
		rules = append(rules, ttlRule{
			Field:         spec.RetentionAt,
			ExpireAfterMs: 0,
		})
	}
	return rules
}

const (
	pgTTLPurgeInterval   = 5 * time.Second
	pgTTLPurgeBatchLimit = 256
)

// Backend implements datastore.Backend on top of a pure-Go pgxpool.Pool.
type Backend struct {
	endpointID string
	pool       *pgxpool.Pool
	closed     atomic.Bool

	mu    sync.RWMutex
	metas map[string]*collectionMeta

	ttlPurgeMu   sync.Mutex
	lastTTLPurge map[string]int64
}

var _ datastore.Backend = (*Backend)(nil)

// Open validates ep, establishes a pgxpool connection pool, verifies connectivity,
// and ensures internal driver metadata tables exist.
func Open(ctx context.Context, ep storage.Endpoint) (datastore.Backend, error) {
	poolCfg, timeout, err := BuildPoolConfig(ep)
	if err != nil {
		return nil, err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	initCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	pool, err := pgxpool.NewWithConfig(initCtx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("open postgresql pool %q: %w", ep.ID, err)
	}
	if err := pool.Ping(initCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgresql store %q: %w", ep.ID, err)
	}

	for _, ddl := range InitMetaTablesDDL() {
		if _, err := pool.Exec(initCtx, ddl); err != nil {
			pool.Close()
			return nil, fmt.Errorf("initialize postgresql metadata on %q: %w", ep.ID, err)
		}
	}

	return &Backend{
		endpointID:   ep.ID,
		pool:         pool,
		metas:        map[string]*collectionMeta{},
		lastTTLPurge: map[string]int64{},
	}, nil
}

func (b *Backend) DriverName() string { return canonicalDriverName }
func (b *Backend) EndpointID() string { return b.endpointID }

func (b *Backend) checkOpen() error {
	if b == nil || b.pool == nil || b.closed.Load() {
		return datastore.ErrUnavailable
	}
	return nil
}

// Ping verifies live connectivity to PostgreSQL.
func (b *Backend) Ping(ctx context.Context) error {
	if err := b.checkOpen(); err != nil {
		return err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return b.pool.Ping(ctx)
}

// Close shuts down the underlying connection pool idempotently.
func (b *Backend) Close(_ context.Context) error {
	if b == nil || b.pool == nil {
		return nil
	}
	if b.closed.Swap(true) {
		return nil
	}
	b.pool.Close()
	return nil
}

func (b *Backend) resolveTx(ctx context.Context, owner string) (pgx.Tx, bool, error) {
	raw, found, err := transaction.HandleFrom(ctx, owner)
	if err != nil {
		return nil, false, err
	}
	if !found {
		return nil, false, nil
	}
	if h, ok := raw.(*pgTxHandle); ok && h.backend == b && h.tx != nil {
		return h.tx, true, nil
	}
	return nil, false, nil
}

func (b *Backend) runner(ctx context.Context, owner string) (queryRunner, bool, error) {
	if err := b.checkOpen(); err != nil {
		return nil, false, err
	}
	tx, inTx, err := b.resolveTx(ctx, owner)
	if err != nil {
		return nil, false, err
	}
	if inTx {
		return tx, true, nil
	}
	return b.pool, false, nil
}

// WithinTx executes fn inside an owner-isolated PostgreSQL transaction.
// Nested calls from the same owner create a SAVEPOINT; calls from a foreign owner
// fail with transaction.ErrCrossOwnerTransaction.
func (b *Backend) WithinTx(ctx context.Context, owner string, fn func(txCtx context.Context) error) error {
	if fn == nil {
		return fmt.Errorf("%w: transaction callback is required", datastore.ErrInvalidQuery)
	}
	if err := b.checkOpen(); err != nil {
		return err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	existingTx, inTx, err := b.resolveTx(ctx, owner)
	if err != nil {
		return err
	}

	var tx pgx.Tx
	if inTx {
		tx, err = existingTx.Begin(ctx)
		if err != nil {
			return MapPgError(err)
		}
	} else {
		tx, err = b.pool.Begin(ctx)
		if err != nil {
			return MapPgError(err)
		}
	}

	committed := false
	defer func() {
		if committed {
			return
		}
		rbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = tx.Rollback(rbCtx)
	}()

	txCtx := transaction.WithHandle(ctx, owner, &pgTxHandle{backend: b, tx: tx})
	if err := fn(txCtx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return MapPgError(err)
	}
	committed = true
	return nil
}

func (b *Backend) runInTx(ctx context.Context, owner string, fn func(tx pgx.Tx) error) (bool, error) {
	if err := b.checkOpen(); err != nil {
		return false, err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	existingTx, inOuter, err := b.resolveTx(ctx, owner)
	if err != nil {
		return false, err
	}
	if inOuter {
		return true, fn(existingTx)
	}

	tx, err := b.pool.Begin(ctx)
	if err != nil {
		return false, MapPgError(err)
	}
	committed := false
	defer func() {
		if committed {
			return
		}
		rbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = tx.Rollback(rbCtx)
	}()

	if err := fn(tx); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, MapPgError(err)
	}
	committed = true
	return false, nil
}

// indexDirectory maps the physical B-tree and GIN indexes back to the declared field names.
func indexDirectory(table string, spec datastore.CollectionSpec) map[string]datastore.IndexInfo {
	out := make(map[string]datastore.IndexInfo)
	for _, idx := range spec.Indexes {
		name := deriveIndexName(idx)
		var scalar, multi []string
		for _, key := range idx.Keys {
			if key.Direction == datastore.KeyMultikey && idx.ExpireAfter == 0 {
				multi = append(multi, key.Field)
			} else {
				scalar = append(scalar, key.Field)
			}
		}
		if len(scalar) > 0 {
			out[indexIdent(table, name)] = datastore.IndexInfo{Name: name, Keys: scalar}
		}
		if len(multi) > 0 {
			if len(scalar) > 0 {
				name += "_gin"
			}
			out[indexIdent(table, name)] = datastore.IndexInfo{Name: name, Keys: multi}
		}
	}
	return out
}

// EnsureCollection creates the physical JSONB table, declarative secondary/unique/GIN/TTL indexes,
// and persists collection metadata idempotently.
func (b *Backend) EnsureCollection(ctx context.Context, spec datastore.CollectionSpec) error {
	if err := b.checkOpen(); err != nil {
		return err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	stmts, err := CompileCollectionDDL(spec)
	if err != nil {
		return err
	}
	tableName, err := TableName(spec.Name)
	if err != nil {
		return err
	}
	pk := spec.PrimaryKey
	if pk == "" {
		pk = "_id"
	}
	indexes := indexDirectory(tableName, spec)
	indexJSON, err := json.Marshal(indexes)
	if err != nil {
		return err
	}
	rules := extractTTLRules(spec)
	rulesJSON, err := json.Marshal(rules)
	if err != nil {
		return err
	}

	projCols, _, err := compileProjectedColumnsDDL(tableName, spec.Columns)
	if err != nil {
		return err
	}
	if prev, ok := b.metas[spec.Name]; ok && len(prev.columns) > 0 && len(projCols) == 0 {
		projCols = prev.columns
	}
	projJSON, err := json.Marshal(projCols)
	if err != nil {
		return err
	}

	for _, ddl := range stmts {
		if _, err := b.pool.Exec(ctx, ddl); err != nil {
			return fmt.Errorf("ensure collection %q ddl: %w", spec.Name, MapPgError(err))
		}
	}
	if len(projCols) > 0 {
		if err := b.backfillPGProjectedColumns(ctx, tableName, projCols); err != nil {
			return fmt.Errorf("backfill projected columns %q: %w", spec.Name, err)
		}
	}

	const upsertMetaSQL = `INSERT INTO "` + metaCollectionsTable + `" ("name", "table_name", "primary_key", "retention_at", "ttl_rules", "index_directory", "projected_columns", "updated_at") ` +
		`VALUES ($1, $2, $3, $4, $5::jsonb, $6::jsonb, $7::jsonb, NOW()) ` +
		`ON CONFLICT ("name") DO UPDATE SET ` +
		`"table_name" = EXCLUDED."table_name", ` +
		`"primary_key" = EXCLUDED."primary_key", ` +
		`"retention_at" = EXCLUDED."retention_at", ` +
		`"ttl_rules" = EXCLUDED."ttl_rules", ` +
		`"index_directory" = EXCLUDED."index_directory", ` +
		`"projected_columns" = EXCLUDED."projected_columns", ` +
		`"updated_at" = NOW()`

	if _, err := b.pool.Exec(ctx, upsertMetaSQL, spec.Name, tableName, pk, spec.RetentionAt, string(rulesJSON), string(indexJSON), string(projJSON)); err != nil {
		return fmt.Errorf("record collection metadata %q: %w", spec.Name, MapPgError(err))
	}

	meta := &collectionMeta{
		name:       spec.Name,
		tableName:  tableName,
		primaryKey: pk,
		ttlRules:   rules,
		columns:    projCols,
		indexes:    indexes,
	}
	b.mu.Lock()
	b.metas[spec.Name] = meta
	b.mu.Unlock()

	if meta.hasTTL() {
		_ = b.purgeExpired(ctx, b.pool, tableName)
	}
	return nil
}

func (b *Backend) getCollectionMeta(ctx context.Context, name string) (*collectionMeta, error) {
	b.mu.RLock()
	if meta, ok := b.metas[name]; ok {
		b.mu.RUnlock()
		return meta, nil
	}
	b.mu.RUnlock()

	tableName, err := TableName(name)
	if err != nil {
		return nil, err
	}
	if err := b.checkOpen(); err != nil {
		return nil, err
	}
	if ctx == nil {
		ctx = context.Background()
	}

	var storedTable, pk string
	var rulesRaw, indexRaw, colsRaw []byte
	const q = `SELECT "table_name", "primary_key", "ttl_rules", "index_directory", "projected_columns" FROM "` + metaCollectionsTable + `" WHERE "name" = $1`
	err = b.pool.QueryRow(ctx, q, name).Scan(&storedTable, &pk, &rulesRaw, &indexRaw, &colsRaw)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &collectionMeta{
				name:       name,
				tableName:  tableName,
				primaryKey: "_id",
			}, nil
		}
		return nil, MapPgError(err)
	}
	if pk == "" {
		pk = "_id"
	}
	var indexes map[string]datastore.IndexInfo
	if err := json.Unmarshal(indexRaw, &indexes); err != nil {
		return nil, fmt.Errorf("decode index directory: %w", err)
	}
	var rules []ttlRule
	if len(rulesRaw) > 0 {
		_ = json.Unmarshal(rulesRaw, &rules)
	}
	var cols []persistedColumnMeta
	if len(colsRaw) > 0 {
		_ = json.Unmarshal(colsRaw, &cols)
	}
	meta := &collectionMeta{
		name:       name,
		tableName:  storedTable,
		primaryKey: pk,
		ttlRules:   rules,
		columns:    cols,
		indexes:    indexes,
	}
	b.mu.Lock()
	b.metas[name] = meta
	b.mu.Unlock()
	return meta, nil
}

func (b *Backend) shouldPurgeTTL(tableName string) bool {
	nowNano := time.Now().UnixNano()
	b.ttlPurgeMu.Lock()
	last := b.lastTTLPurge[tableName]
	if last != 0 && nowNano-last < int64(pgTTLPurgeInterval) {
		b.ttlPurgeMu.Unlock()
		return false
	}
	b.lastTTLPurge[tableName] = nowNano
	b.ttlPurgeMu.Unlock()
	return true
}

func (b *Backend) maybePurgeExpired(ctx context.Context, r queryRunner, tableName string) error {
	if !b.shouldPurgeTTL(tableName) {
		return nil
	}
	qTable := QuoteIdent(tableName)
	sql := fmt.Sprintf(
		`DELETE FROM %s WHERE "_id" IN (SELECT "_id" FROM %s WHERE "_expires_at" IS NOT NULL AND "_expires_at" <= NOW() LIMIT %d)`,
		qTable, qTable, pgTTLPurgeBatchLimit,
	)
	_, err := r.Exec(ctx, sql)
	return MapPgError(err)
}

func (b *Backend) purgeExpired(ctx context.Context, r queryRunner, tableName string) error {
	sql := fmt.Sprintf(`DELETE FROM %s WHERE "_expires_at" IS NOT NULL AND "_expires_at" <= NOW()`, QuoteIdent(tableName))
	_, err := r.Exec(ctx, sql)
	return MapPgError(err)
}

func (b *Backend) tableExists(ctx context.Context, r queryRunner, tableName string) (bool, error) {
	var exists bool
	const q = `SELECT EXISTS (` +
		`SELECT 1 FROM pg_class c ` +
		`JOIN pg_namespace n ON n.oid = c.relnamespace ` +
		`WHERE c.relname = $1 AND c.relkind = 'r' AND n.nspname = current_schema()` +
		`)`
	if err := r.QueryRow(ctx, q, tableName).Scan(&exists); err != nil {
		return false, MapPgError(err)
	}
	return exists, nil
}

// Collection returns an owner-scoped Collection handle bound to name.
func (b *Backend) Collection(owner, name string) datastore.Collection {
	return &collection{
		backend: b,
		owner:   owner,
		name:    name,
	}
}

// NextSequence atomically increments (owner, key) by step and returns the new value.
func (b *Backend) NextSequence(ctx context.Context, owner, key string, step int64) (int64, error) {
	if strings.TrimSpace(key) == "" {
		return 0, fmt.Errorf("%w: sequence key is required", datastore.ErrInvalidQuery)
	}
	if step < 0 {
		return 0, fmt.Errorf("%w: sequence step must be non-negative", datastore.ErrInvalidQuery)
	}
	if step == 0 {
		step = 1
	}
	if ctx == nil {
		ctx = context.Background()
	}
	r, _, err := b.runner(ctx, owner)
	if err != nil {
		return 0, err
	}

	const q = `INSERT INTO "` + metaSequencesTable + `" ("owner", "seq_key", "val") ` +
		`VALUES ($1, $2, $3) ` +
		`ON CONFLICT ("owner", "seq_key") DO UPDATE ` +
		`SET "val" = "` + metaSequencesTable + `"."val" + EXCLUDED."val" ` +
		`RETURNING "val"`

	var val int64
	if err := r.QueryRow(ctx, q, owner, key, step).Scan(&val); err != nil {
		return 0, MapPgError(err)
	}
	return val, nil
}

// EnsureSequenceAtLeast atomically advances (owner, key) to at least floor and returns the current value.
// When floor <= 0, it performs a read-only lookup and returns 0 when absent.
func (b *Backend) EnsureSequenceAtLeast(ctx context.Context, owner, key string, floor int64) (int64, error) {
	if strings.TrimSpace(key) == "" {
		return 0, fmt.Errorf("%w: sequence key is required", datastore.ErrInvalidQuery)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	r, _, err := b.runner(ctx, owner)
	if err != nil {
		return 0, err
	}
	if floor <= 0 {
		const selQ = `SELECT "val" FROM "` + metaSequencesTable + `" WHERE "owner" = $1 AND "seq_key" = $2`
		var val int64
		if err := r.QueryRow(ctx, selQ, owner, key).Scan(&val); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return 0, nil
			}
			return 0, MapPgError(err)
		}
		return val, nil
	}

	const q = `INSERT INTO "` + metaSequencesTable + `" ("owner", "seq_key", "val") ` +
		`VALUES ($1, $2, $3) ` +
		`ON CONFLICT ("owner", "seq_key") DO UPDATE ` +
		`SET "val" = GREATEST("` + metaSequencesTable + `"."val", EXCLUDED."val") ` +
		`RETURNING "val"`

	var val int64
	if err := r.QueryRow(ctx, q, owner, key, floor).Scan(&val); err != nil {
		return 0, MapPgError(err)
	}
	return val, nil
}

// ListCollections returns all registered logical collections in deterministic lexical order.
func (b *Backend) ListCollections(ctx context.Context) ([]string, error) {
	if err := b.checkOpen(); err != nil {
		return nil, err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	rows, err := b.pool.Query(ctx, `SELECT "name" FROM "`+metaCollectionsTable+`" ORDER BY "name" ASC`)
	if err != nil {
		return nil, MapPgError(err)
	}
	defer rows.Close()

	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, MapPgError(err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		return nil, MapPgError(err)
	}
	return names, nil
}

// Inspect reports live document count and active PostgreSQL indexes for collection name.
func (b *Backend) Inspect(ctx context.Context, name string) (datastore.CollectionStats, error) {
	if err := b.checkOpen(); err != nil {
		return datastore.CollectionStats{}, err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	tableName, err := TableName(name)
	if err != nil {
		return datastore.CollectionStats{}, err
	}

	exists, err := b.tableExists(ctx, b.pool, tableName)
	if err != nil {
		return datastore.CollectionStats{}, err
	}
	if !exists {
		return datastore.CollectionStats{Name: name}, nil
	}

	var count int64
	countSQL := fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE %s`, QuoteIdent(tableName), ttlLiveCondition)
	if err := b.pool.QueryRow(ctx, countSQL).Scan(&count); err != nil {
		return datastore.CollectionStats{}, MapPgError(err)
	}

	meta, err := b.getCollectionMeta(ctx, name)
	if err != nil {
		return datastore.CollectionStats{}, err
	}
	const idxSQL = `SELECT ic.relname, ix.indisunique, pg_get_indexdef(ix.indexrelid) ` +
		`FROM pg_index ix ` +
		`JOIN pg_class tc ON tc.oid = ix.indrelid ` +
		`JOIN pg_class ic ON ic.oid = ix.indexrelid ` +
		`JOIN pg_namespace ns ON ns.oid = tc.relnamespace ` +
		`WHERE tc.relname = $1 AND ns.nspname = current_schema() ` +
		`ORDER BY ic.relname ASC`

	rows, err := b.pool.Query(ctx, idxSQL, tableName)
	if err != nil {
		return datastore.CollectionStats{}, MapPgError(err)
	}
	defer rows.Close()

	var indexes []datastore.IndexInfo
	reportedKey := map[string]bool{}
	for rows.Next() {
		var idxName, idxDef string
		var unique bool
		if err := rows.Scan(&idxName, &unique, &idxDef); err != nil {
			return datastore.CollectionStats{}, MapPgError(err)
		}
		if isPGGuardIndexName(idxName) {
			continue
		}
		keys := parseIndexDefKeys(idxDef)
		if info, ok := meta.indexes[idxName]; ok {
			idxName = info.Name
			keys = append([]string(nil), info.Keys...)
		}
		indexes = append(indexes, datastore.IndexInfo{
			Name:   idxName,
			Unique: unique,
			Keys:   keys,
		})
		if len(keys) == 1 {
			reportedKey[keys[0]] = true
		}
	}
	if err := rows.Err(); err != nil {
		return datastore.CollectionStats{}, MapPgError(err)
	}
	if meta.hasTTL() {
		for _, rule := range meta.ttlRules {
			if rule.Field != "" && !reportedKey[rule.Field] {
				indexes = append(indexes, datastore.IndexInfo{
					Name: "ttl_" + strings.ReplaceAll(rule.Field, ".", "_"),
					Keys: []string{rule.Field},
				})
				reportedKey[rule.Field] = true
			}
		}
	}

	return datastore.CollectionStats{
		Name:    name,
		Count:   count,
		Indexes: indexes,
	}, nil
}

// parseIndexDefKeys extracts the comma-separated top-level key expressions from a
// PostgreSQL pg_get_indexdef() string.
func parseIndexDefKeys(indexDef string) []string {
	upper := strings.ToUpper(indexDef)
	usingIdx := strings.Index(upper, " USING ")
	searchFrom := 0
	if usingIdx >= 0 {
		searchFrom = usingIdx + len(" USING ")
	}
	openIdx := strings.IndexByte(indexDef[searchFrom:], '(')
	if openIdx < 0 {
		return nil
	}
	start := searchFrom + openIdx + 1
	depth := 1
	end := -1
	inQuote := false
	for i := start; i < len(indexDef); i++ {
		c := indexDef[i]
		if c == '\'' {
			inQuote = !inQuote
			continue
		}
		if inQuote {
			continue
		}
		switch c {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				end = i
			}
		}
		if end >= 0 {
			break
		}
	}
	if end < 0 {
		return nil
	}
	inner := indexDef[start:end]
	var keys []string
	var cur strings.Builder
	depth = 0
	inQuote = false
	for i := 0; i < len(inner); i++ {
		c := inner[i]
		if c == '\'' {
			inQuote = !inQuote
			cur.WriteByte(c)
			continue
		}
		if !inQuote {
			switch c {
			case '(':
				depth++
			case ')':
				depth--
			case ',':
				if depth == 0 {
					if part := strings.TrimSpace(cur.String()); part != "" {
						keys = append(keys, part)
					}
					cur.Reset()
					continue
				}
			}
		}
		cur.WriteByte(c)
	}
	if part := strings.TrimSpace(cur.String()); part != "" {
		keys = append(keys, part)
	}
	return keys
}

// ScanCollection streams live documents from name in deterministic "_id" keyset order.
func (b *Backend) ScanCollection(ctx context.Context, name string, batchSize int, fn func(batch []datastore.RawDoc) error) error {
	if fn == nil {
		return fmt.Errorf("%w: scan callback is required", datastore.ErrInvalidQuery)
	}
	if err := b.checkOpen(); err != nil {
		return err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if batchSize <= 0 {
		batchSize = 500
	}

	tableName, err := TableName(name)
	if err != nil {
		return err
	}
	exists, err := b.tableExists(ctx, b.pool, tableName)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}

	quotedTable := QuoteIdent(tableName)
	var lastID string
	hasCursor := false

	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		var rows pgx.Rows
		if !hasCursor {
			q := fmt.Sprintf(
				`SELECT "_id", "_doc", "_expires_at" FROM %s WHERE %s ORDER BY "_id" ASC LIMIT $1`,
				quotedTable, ttlLiveCondition,
			)
			rows, err = b.pool.Query(ctx, q, batchSize)
		} else {
			q := fmt.Sprintf(
				`SELECT "_id", "_doc", "_expires_at" FROM %s WHERE %s AND "_id" > $1 ORDER BY "_id" ASC LIMIT $2`,
				quotedTable, ttlLiveCondition,
			)
			rows, err = b.pool.Query(ctx, q, lastID, batchSize)
		}
		if err != nil {
			return MapPgError(err)
		}

		batch := make([]datastore.RawDoc, 0, batchSize)
		for rows.Next() {
			var id string
			var rawJSON []byte
			var exp *time.Time
			if err := rows.Scan(&id, &rawJSON, &exp); err != nil {
				rows.Close()
				return MapPgError(err)
			}
			doc, err := datastore.UnmarshalCanonicalJSON(rawJSON)
			if err != nil {
				rows.Close()
				return err
			}
			var expCopy *time.Time
			if exp != nil {
				t := exp.UTC()
				expCopy = &t
			}
			batch = append(batch, datastore.RawDoc{
				ID:        id,
				Doc:       doc,
				ExpiresAt: expCopy,
			})
			lastID = id
		}
		rowErr := rows.Err()
		rows.Close()
		if rowErr != nil {
			return MapPgError(rowErr)
		}
		if len(batch) == 0 {
			return nil
		}
		hasCursor = true
		if err := fn(batch); err != nil {
			return err
		}
		if len(batch) < batchSize {
			return nil
		}
	}
}

// UpsertRawBatch atomically upserts a batch of engine-neutral RawDocs into collection name.
func (b *Backend) UpsertRawBatch(ctx context.Context, name string, batch []datastore.RawDoc) error {
	if len(batch) == 0 {
		return nil
	}
	if err := b.checkOpen(); err != nil {
		return err
	}
	if ctx == nil {
		ctx = context.Background()
	}

	meta, err := b.getCollectionMeta(ctx, name)
	if err != nil {
		return err
	}

	exists, err := b.tableExists(ctx, b.pool, meta.tableName)
	if err != nil {
		return err
	}
	if !exists {
		if err := b.EnsureCollection(ctx, datastore.CollectionSpec{Name: name}); err != nil {
			return err
		}
		meta, err = b.getCollectionMeta(ctx, name)
		if err != nil {
			return err
		}
	}

	type preparedRow struct {
		args []any
	}
	rows := make([]preparedRow, 0, len(batch))
	for _, item := range batch {
		var doc datastore.Document
		if item.Doc != nil {
			doc = datastore.CloneDoc(item.Doc)
		} else {
			doc = datastore.Document{}
		}
		id := item.ID
		if id != "" {
			doc["_id"] = id
		} else {
			id = datastore.EnsureDocID(doc, meta.primaryKey)
		}
		raw, err := datastore.MarshalCanonicalJSON(doc)
		if err != nil {
			return err
		}
		var exp *time.Time
		if item.ExpiresAt != nil {
			t := item.ExpiresAt.UTC()
			exp = &t
		} else {
			exp = meta.computeExpiresAt(doc)
		}
		rows = append(rows, preparedRow{
			args: buildPGRowArgs(meta.columns, id, string(raw), exp, doc),
		})
	}

	upsertSQL := buildPGUpsertStmt(meta.tableName, meta.columns)

	_, err = b.runInTx(ctx, "", func(tx pgx.Tx) error {
		var pgBatch pgx.Batch
		for _, row := range rows {
			pgBatch.Queue(upsertSQL, row.args...)
		}
		br := tx.SendBatch(ctx, &pgBatch)
		for range rows {
			if _, err := br.Exec(); err != nil {
				_ = br.Close() // best-effort batch close while returning primary Exec error
				return MapPgError(err)
			}
		}
		return MapPgError(br.Close())
	})
	return err
}
