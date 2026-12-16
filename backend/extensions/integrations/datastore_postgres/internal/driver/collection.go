package driver

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const maxUpsertConflictRetries = 3

type collection struct {
	backend *Backend
	owner   string
	name    string
}

var _ datastore.Collection = (*collection)(nil)

func (c *collection) Name() string { return c.name }

type lockedDoc struct {
	id  string
	doc datastore.Document
}

func validateSortFields(sortFields []datastore.SortField) error {
	for _, sf := range sortFields {
		if err := datastore.ValidateFieldPath(sf.Field); err != nil {
			return err
		}
	}
	return nil
}

func validateProjection(projection []string) error {
	for _, p := range projection {
		if err := datastore.ValidateFieldPath(p); err != nil {
			return err
		}
	}
	return nil
}

func validateMutation(m datastore.Mutation) error {
	for _, step := range m.Steps {
		if err := datastore.ValidateFieldPath(step.Field); err != nil {
			return err
		}
		switch step.Op {
		case datastore.MutSet, datastore.MutSetOnInsert, datastore.MutUnset,
			datastore.MutInc, datastore.MutMax, datastore.MutMin,
			datastore.MutPush, datastore.MutAddToSet, datastore.MutPull:
		case datastore.MutPullFilter:
			if step.SubFilter != nil {
				if err := validateFilterRec(*step.SubFilter, true); err != nil {
					return err
				}
			}
		default:
			return fmt.Errorf("%w: unknown mutation op %q", datastore.ErrInvalidQuery, step.Op)
		}
	}
	return nil
}

func validateGroupQuery(req datastore.GroupQuery) error {
	if err := ValidateFilter(req.Match); err != nil {
		return err
	}
	if req.UnwindPath != "" {
		if err := datastore.ValidateFieldPath(req.UnwindPath); err != nil {
			return err
		}
	}
	if err := ValidateFilter(req.PostMatch); err != nil {
		return err
	}
	for _, g := range req.GroupBy {
		if err := datastore.ValidateFieldPath(g); err != nil {
			return err
		}
	}
	for _, m := range req.Metrics {
		if m.As == "" {
			return fmt.Errorf("%w: group metric missing output alias", datastore.ErrInvalidQuery)
		}
		switch m.Func {
		case datastore.AggCount:
		case datastore.AggSum, datastore.AggMin, datastore.AggMax, datastore.AggAvg:
			if err := datastore.ValidateFieldPath(m.Field); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%w: unsupported group metric func %q", datastore.ErrInvalidQuery, m.Func)
		}
	}
	if err := ValidateFilter(req.Having); err != nil {
		return err
	}
	if err := validateSortFields(req.Sort); err != nil {
		return err
	}
	if req.Skip < 0 || req.Limit < 0 {
		return fmt.Errorf("%w: skip and limit must be non-negative", datastore.ErrInvalidQuery)
	}
	return nil
}

func extractTopLevelIDFilter(f datastore.Filter) (string, bool) {
	if f.IsEmpty() {
		return "", false
	}
	switch f.Op {
	case datastore.OpEq:
		if f.Field == "_id" && f.Value != nil {
			s := fmt.Sprint(f.Value)
			if s != "" && s != "<nil>" {
				return s, true
			}
		}
	case datastore.OpAnd:
		for _, ch := range f.Children {
			if id, ok := extractTopLevelIDFilter(ch); ok {
				return id, true
			}
		}
	}
	return "", false
}

func (c *collection) InsertOne(ctx context.Context, doc any) error {
	if ctx == nil {
		ctx = context.Background()
	}
	encoded, err := datastore.EncodeDoc(doc)
	if err != nil {
		return err
	}
	meta, err := c.backend.getCollectionMeta(ctx, c.name)
	if err != nil {
		return err
	}
	r, inTx, err := c.backend.runner(ctx, c.owner)
	if err != nil {
		return err
	}
	if meta.hasTTL() {
		if err := c.backend.maybePurgeExpired(ctx, r, meta.tableName); err != nil {
			return err
		}
	}

	id := datastore.EnsureDocID(encoded, meta.primaryKey)
	exp := meta.computeExpiresAt(encoded)
	raw, err := datastore.MarshalCanonicalJSON(encoded)
	if err != nil {
		return err
	}

	insertSQL := buildPGInsertStmt(meta.tableName, meta.columns)
	args := buildPGRowArgs(meta.columns, id, string(raw), exp, encoded)
	return c.execInsertWithTTLRetry(ctx, r, inTx, meta, insertSQL, args)
}

func (c *collection) InsertMany(ctx context.Context, docs []any, ordered bool) error {
	if len(docs) == 0 {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	meta, err := c.backend.getCollectionMeta(ctx, c.name)
	if err != nil {
		return err
	}

	type preparedInsert struct {
		args []any
	}
	items := make([]preparedInsert, 0, len(docs))
	for _, d := range docs {
		encoded, err := datastore.EncodeDoc(d)
		if err != nil {
			return err
		}
		id := datastore.EnsureDocID(encoded, meta.primaryKey)
		exp := meta.computeExpiresAt(encoded)
		raw, err := datastore.MarshalCanonicalJSON(encoded)
		if err != nil {
			return err
		}
		items = append(items, preparedInsert{args: buildPGRowArgs(meta.columns, id, string(raw), exp, encoded)})
	}

	r, inTx, err := c.backend.runner(ctx, c.owner)
	if err != nil {
		return err
	}
	if meta.hasTTL() {
		if err := c.backend.maybePurgeExpired(ctx, r, meta.tableName); err != nil {
			return err
		}
	}

	insertSQL := buildPGInsertStmt(meta.tableName, meta.columns)

	if ordered {
		for _, item := range items {
			if err := c.execInsertWithTTLRetry(ctx, r, inTx, meta, insertSQL, item.args); err != nil {
				return err
			}
		}
		return nil
	}

	// Unordered inserts attempt every document. Inside an active PostgreSQL transaction,
	// isolate each row with a SAVEPOINT so one failure does not abort subsequent inserts.
	var errs []error
	if inTx {
		tx := r.(pgx.Tx)
		for _, item := range items {
			if execErr := c.execInsertWithTTLRetry(ctx, tx, true, meta, insertSQL, item.args); execErr != nil {
				errs = append(errs, execErr)
			}
		}
		return errors.Join(errs...)
	}

	for _, item := range items {
		if execErr := c.execInsertWithTTLRetry(ctx, r, false, meta, insertSQL, item.args); execErr != nil {
			errs = append(errs, execErr)
		}
	}
	return errors.Join(errs...)
}

func (c *collection) queryDocs(ctx context.Context, r queryRunner, tableName string, compiled CompiledWhere, filter datastore.Filter, limitOne bool) ([]datastore.Document, error) {
	var matches []datastore.Document
	err := c.visitMatches(ctx, r, tableName, compiled, filter, func(doc datastore.Document) bool {
		matches = append(matches, doc)
		return !limitOne
	})
	return matches, err
}

func (c *collection) visitMatches(ctx context.Context, r queryRunner, tableName string, compiled CompiledWhere, filter datastore.Filter, visit func(datastore.Document) bool) error {
	q := fmt.Sprintf(`SELECT "_doc" FROM %s WHERE %s`, QuoteIdent(tableName), compiled.SQL)
	rows, err := r.Query(ctx, q, compiled.Args...)
	if err != nil {
		return MapPgError(err)
	}
	defer rows.Close()

	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return MapPgError(err)
		}
		doc, err := datastore.UnmarshalCanonicalJSON(raw)
		if err != nil {
			return err
		}
		if !compiled.Exact {
			ok, err := datastore.MatchFilter(doc, filter)
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
		}
		if !visit(doc) {
			break
		}
	}
	if err := rows.Err(); err != nil {
		return MapPgError(err)
	}
	return nil
}

func (c *collection) selectForUpdate(ctx context.Context, tx pgx.Tx, tableName string, compiled CompiledWhere, filter datastore.Filter, firstOnly bool, claim *datastore.FindOneAndUpdateOptions) ([]lockedDoc, error) {
	order := ` ORDER BY "_id" ASC`
	if claim != nil {
		if !compiled.Exact {
			return nil, fmt.Errorf("%w: claim requires an exact filter", datastore.ErrNotSupported)
		}
		var err error
		order, _, _, err = orderSQL(claim.Sort, true)
		if err != nil {
			return nil, err
		}
	}
	q := fmt.Sprintf(`SELECT "_id", "_doc" FROM %s WHERE %s`, QuoteIdent(tableName), compiled.SQL) + order
	if firstOnly && compiled.Exact {
		q += " LIMIT 1"
	}
	q += " FOR UPDATE"
	if claim != nil {
		q += " SKIP LOCKED"
	}
	rows, err := tx.Query(ctx, q, compiled.Args...)
	if err != nil {
		return nil, MapPgError(err)
	}

	var matched []lockedDoc
	for rows.Next() {
		var id string
		var raw []byte
		if err := rows.Scan(&id, &raw); err != nil {
			rows.Close()
			return nil, MapPgError(err)
		}
		doc, err := datastore.UnmarshalCanonicalJSON(raw)
		if err != nil {
			rows.Close()
			return nil, err
		}
		if !compiled.Exact {
			ok, err := datastore.MatchFilter(doc, filter)
			if err != nil {
				rows.Close()
				return nil, err
			}
			if !ok {
				continue
			}
		}
		matched = append(matched, lockedDoc{id: id, doc: doc})
		if firstOnly {
			break
		}
	}
	rowErr := rows.Err()
	rows.Close()
	if rowErr != nil {
		return nil, MapPgError(rowErr)
	}
	return matched, nil
}

func (c *collection) FindOne(ctx context.Context, filter datastore.Filter, opts datastore.FindOneOptions, out any) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := validateSortFields(opts.Sort); err != nil {
		return err
	}
	if err := validateProjection(opts.Projection); err != nil {
		return err
	}
	meta, err := c.backend.getCollectionMeta(ctx, c.name)
	if err != nil {
		return err
	}
	compiled, err := CompileFilterWithTTLMeta(filter, meta)
	if err != nil {
		return err
	}
	r, _, err := c.backend.runner(ctx, c.owner)
	if err != nil {
		return err
	}

	matches, err := c.readPage(ctx, r, meta.tableName, compiled, filter, datastore.FindOptions{Sort: opts.Sort, Limit: 1, Projection: opts.Projection})
	if err != nil {
		return err
	}
	if len(matches) == 0 {
		return datastore.ErrNotFound
	}
	selected := matches[0]
	if len(opts.Projection) > 0 {
		selected = datastore.ProjectDoc(selected, opts.Projection)
	}
	return datastore.DecodeDoc(selected, out)
}

func (c *collection) Find(ctx context.Context, filter datastore.Filter, opts datastore.FindOptions, outSlicePtr any) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if opts.Skip < 0 || opts.Limit < 0 {
		return fmt.Errorf("%w: skip and limit must be non-negative", datastore.ErrInvalidQuery)
	}
	if err := validateSortFields(opts.Sort); err != nil {
		return err
	}
	if err := validateProjection(opts.Projection); err != nil {
		return err
	}
	meta, err := c.backend.getCollectionMeta(ctx, c.name)
	if err != nil {
		return err
	}
	compiled, err := CompileFilterWithTTLMeta(filter, meta)
	if err != nil {
		return err
	}
	r, _, err := c.backend.runner(ctx, c.owner)
	if err != nil {
		return err
	}

	matches, err := c.readPage(ctx, r, meta.tableName, compiled, filter, opts)
	if err != nil {
		return err
	}
	if len(opts.Projection) > 0 && len(matches) > 0 {
		projected := make([]datastore.Document, len(matches))
		for i, doc := range matches {
			projected[i] = datastore.ProjectDoc(doc, opts.Projection)
		}
		matches = projected
	}
	return datastore.DecodeSlice(matches, outSlicePtr)
}

func (c *collection) Count(ctx context.Context, filter datastore.Filter) (int64, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	meta, err := c.backend.getCollectionMeta(ctx, c.name)
	if err != nil {
		return 0, err
	}
	compiled, err := CompileFilterWithTTLMeta(filter, meta)
	if err != nil {
		return 0, err
	}
	r, _, err := c.backend.runner(ctx, c.owner)
	if err != nil {
		return 0, err
	}

	if compiled.Exact {
		var count int64
		q := fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE %s`, QuoteIdent(meta.tableName), compiled.SQL)
		if err := r.QueryRow(ctx, q, compiled.Args...).Scan(&count); err != nil {
			return 0, MapPgError(err)
		}
		return count, nil
	}

	var count int64
	err = c.visitMatches(ctx, r, meta.tableName, compiled, filter, func(datastore.Document) bool { count++; return true })
	if err != nil {
		return 0, err
	}
	return count, nil
}

func (c *collection) upsertRow(ctx context.Context, tx pgx.Tx, tableName, id string, doc datastore.Document, meta *collectionMeta) error {
	raw, err := datastore.MarshalCanonicalJSON(doc)
	if err != nil {
		return err
	}
	var cols []persistedColumnMeta
	if meta != nil {
		cols = meta.columns
	}
	exp := meta.computeExpiresAt(doc)
	q := buildPGUpsertStmt(tableName, cols)
	args := buildPGRowArgs(cols, id, string(raw), exp, doc)
	_, err = tx.Exec(ctx, q, args...)
	return MapPgError(err)
}

func (c *collection) upsertRowWithTTLPurgeRetry(ctx context.Context, tx pgx.Tx, tableName, id string, doc datastore.Document, meta *collectionMeta, retryOnExpiredCollision bool) error {
	if !retryOnExpiredCollision || !meta.hasTTL() {
		return c.upsertRow(ctx, tx, tableName, id, doc, meta)
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return MapPgError(err)
	}
	err = c.upsertRow(ctx, sp, tableName, id, doc, meta)
	if err == nil {
		return MapPgError(sp.Commit(ctx))
	}
	if !errors.Is(err, datastore.ErrDuplicateKey) {
		_ = sp.Rollback(ctx) // best-effort savepoint rollback before returning update error
		return err
	}
	if rbErr := sp.Rollback(ctx); rbErr != nil {
		return MapPgError(rbErr)
	}
	if err := c.backend.purgeExpired(ctx, tx, tableName); err != nil {
		return err
	}
	return c.upsertRow(ctx, tx, tableName, id, doc, meta)
}

func (c *collection) execInsertWithTTLRetry(ctx context.Context, r queryRunner, inTx bool, meta *collectionMeta, insertSQL string, args []any) error {
	if !meta.hasTTL() {
		_, err := r.Exec(ctx, insertSQL, args...)
		return MapPgError(err)
	}
	if !inTx {
		_, err := r.Exec(ctx, insertSQL, args...)
		if err == nil {
			return nil
		}
		mapped := MapPgError(err)
		if !errors.Is(mapped, datastore.ErrDuplicateKey) {
			return mapped
		}
		if pErr := c.backend.purgeExpired(ctx, r, meta.tableName); pErr != nil {
			return pErr
		}
		_, retryErr := r.Exec(ctx, insertSQL, args...)
		return MapPgError(retryErr)
	}
	tx := r.(pgx.Tx)
	sp, err := tx.Begin(ctx)
	if err != nil {
		return MapPgError(err)
	}
	if _, execErr := sp.Exec(ctx, insertSQL, args...); execErr != nil {
		mapped := MapPgError(execErr)
		if rbErr := sp.Rollback(ctx); rbErr != nil && !errors.Is(mapped, datastore.ErrDuplicateKey) {
			return mapped
		}
		if !errors.Is(mapped, datastore.ErrDuplicateKey) {
			return mapped
		}
		if pErr := c.backend.purgeExpired(ctx, tx, meta.tableName); pErr != nil {
			return pErr
		}
		sp2, spErr := tx.Begin(ctx)
		if spErr != nil {
			return MapPgError(spErr)
		}
		if _, retryErr := sp2.Exec(ctx, insertSQL, args...); retryErr != nil {
			_ = sp2.Rollback(ctx) // Savepoint rollback restores outer tx health after duplicate retry failure.
			return MapPgError(retryErr)
		}
		return MapPgError(sp2.Commit(ctx))
	}
	return MapPgError(sp.Commit(ctx))
}

func (c *collection) insertRow(ctx context.Context, tx pgx.Tx, tableName, id string, doc datastore.Document, meta *collectionMeta) error {
	raw, err := datastore.MarshalCanonicalJSON(doc)
	if err != nil {
		return err
	}
	var cols []persistedColumnMeta
	if meta != nil {
		cols = meta.columns
	}
	exp := meta.computeExpiresAt(doc)
	q := buildPGInsertStmt(tableName, cols)
	args := buildPGRowArgs(cols, id, string(raw), exp, doc)
	return c.execInsertWithTTLRetry(ctx, tx, true, meta, q, args)
}

func (c *collection) UpdateOne(ctx context.Context, filter datastore.Filter, mutation datastore.Mutation, upsert bool) (datastore.UpdateResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := validateMutation(mutation); err != nil {
		return datastore.UpdateResult{}, err
	}
	compiled, err := CompileFilterWithTTL(filter)
	if err != nil {
		return datastore.UpdateResult{}, err
	}
	meta, err := c.backend.getCollectionMeta(ctx, c.name)
	if err != nil {
		return datastore.UpdateResult{}, err
	}

	attempts := 1
	if upsert {
		attempts = maxUpsertConflictRetries
	}
	for attempt := 0; attempt < attempts; attempt++ {
		var res datastore.UpdateResult
		upsertedAttempt := false
		inOuter, txErr := c.backend.runInTx(ctx, c.owner, func(tx pgx.Tx) error {
			if upsert && meta.hasTTL() {
				if err := c.backend.maybePurgeExpired(ctx, tx, meta.tableName); err != nil {
					return err
				}
			}
			locked, err := c.selectForUpdate(ctx, tx, meta.tableName, compiled, filter, true, nil)
			if err != nil {
				return err
			}
			if len(locked) > 0 {
				target := locked[0]
				changed, err := datastore.ApplyMutation(target.doc, mutation, false)
				if err != nil {
					return err
				}
				target.doc["_id"] = target.id
				res.Matched = 1
				if changed {
					if err := c.upsertRowWithTTLPurgeRetry(ctx, tx, meta.tableName, target.id, target.doc, meta, !upsert); err != nil {
						return err
					}
					res.Modified = 1
				}
				return nil
			}
			if !upsert {
				return nil
			}
			upsertedAttempt = true
			doc := datastore.Document{}
			datastore.SeedUpsertFilter(doc, filter)
			if _, err := datastore.ApplyMutation(doc, mutation, true); err != nil {
				return err
			}
			id := datastore.EnsureDocID(doc, meta.primaryKey)
			if err := c.insertRow(ctx, tx, meta.tableName, id, doc, meta); err != nil {
				return err
			}
			res.Upserted = 1
			return nil
		})
		if txErr == nil {
			return res, nil
		}
		if upsertedAttempt && !inOuter && errors.Is(txErr, datastore.ErrDuplicateKey) && attempt+1 < attempts {
			continue
		}
		return datastore.UpdateResult{}, txErr
	}
	return datastore.UpdateResult{}, datastore.ErrDuplicateKey
}

func (c *collection) UpdateMany(ctx context.Context, filter datastore.Filter, mutation datastore.Mutation) (datastore.UpdateResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := validateMutation(mutation); err != nil {
		return datastore.UpdateResult{}, err
	}
	compiled, err := CompileFilterWithTTL(filter)
	if err != nil {
		return datastore.UpdateResult{}, err
	}
	meta, err := c.backend.getCollectionMeta(ctx, c.name)
	if err != nil {
		return datastore.UpdateResult{}, err
	}

	var res datastore.UpdateResult
	_, err = c.backend.runInTx(ctx, c.owner, func(tx pgx.Tx) error {
		// Expired rows are excluded by the liveness predicate. This path never inserts.
		locked, err := c.selectForUpdate(ctx, tx, meta.tableName, compiled, filter, false, nil)
		if err != nil {
			return err
		}
		for _, target := range locked {
			changed, err := datastore.ApplyMutation(target.doc, mutation, false)
			if err != nil {
				return err
			}
			target.doc["_id"] = target.id
			res.Matched++
			if changed {
				if err := c.upsertRowWithTTLPurgeRetry(ctx, tx, meta.tableName, target.id, target.doc, meta, true); err != nil {
					return err
				}
				res.Modified++
			}
		}
		return nil
	})
	if err != nil {
		return datastore.UpdateResult{}, err
	}
	return res, nil
}

func (c *collection) ReplaceOne(ctx context.Context, filter datastore.Filter, doc any, upsert bool) (datastore.UpdateResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	replacement, err := datastore.EncodeDoc(doc)
	if err != nil {
		return datastore.UpdateResult{}, err
	}
	compiled, err := CompileFilterWithTTL(filter)
	if err != nil {
		return datastore.UpdateResult{}, err
	}
	meta, err := c.backend.getCollectionMeta(ctx, c.name)
	if err != nil {
		return datastore.UpdateResult{}, err
	}

	attempts := 1
	if upsert {
		attempts = maxUpsertConflictRetries
	}
	for attempt := 0; attempt < attempts; attempt++ {
		var res datastore.UpdateResult
		upsertedAttempt := false
		inOuter, txErr := c.backend.runInTx(ctx, c.owner, func(tx pgx.Tx) error {
			if upsert && meta.hasTTL() {
				if err := c.backend.maybePurgeExpired(ctx, tx, meta.tableName); err != nil {
					return err
				}
			}
			locked, err := c.selectForUpdate(ctx, tx, meta.tableName, compiled, filter, true, nil)
			if err != nil {
				return err
			}
			if len(locked) > 0 {
				target := locked[0]
				next := datastore.CloneDoc(replacement)
				if rawID, ok := next["_id"]; ok && rawID != nil {
					if s := fmt.Sprint(rawID); s != "" && s != "<nil>" && s != target.id {
						return fmt.Errorf("%w: cannot mutate immutable _id on replace", datastore.ErrInvalidQuery)
					}
				}
				next["_id"] = target.id
				oldRaw, _ := datastore.MarshalCanonicalJSON(target.doc)
				newRaw, err := datastore.MarshalCanonicalJSON(next)
				if err != nil {
					return err
				}
				res.Matched = 1
				if string(oldRaw) != string(newRaw) {
					if err := c.upsertRowWithTTLPurgeRetry(ctx, tx, meta.tableName, target.id, next, meta, !upsert); err != nil {
						return err
					}
					res.Modified = 1
				}
				return nil
			}
			if !upsert {
				return nil
			}
			upsertedAttempt = true
			next := datastore.CloneDoc(replacement)
			if _, hasID := next["_id"]; !hasID {
				if filterID, ok := extractTopLevelIDFilter(filter); ok {
					next["_id"] = filterID
				}
			}
			id := datastore.EnsureDocID(next, meta.primaryKey)
			if err := c.insertRow(ctx, tx, meta.tableName, id, next, meta); err != nil {
				return err
			}
			res.Upserted = 1
			return nil
		})
		if txErr == nil {
			return res, nil
		}
		if upsertedAttempt && !inOuter && errors.Is(txErr, datastore.ErrDuplicateKey) && attempt+1 < attempts {
			continue
		}
		return datastore.UpdateResult{}, txErr
	}
	return datastore.UpdateResult{}, datastore.ErrDuplicateKey
}

func (c *collection) FindOneAndUpdate(ctx context.Context, filter datastore.Filter, mutation datastore.Mutation, opts datastore.FindOneAndUpdateOptions, out any) error {
	if ctx == nil {
		ctx = context.Background()
	}
	var claim *datastore.FindOneAndUpdateOptions
	if opts.SkipLocked {
		if opts.Upsert {
			return fmt.Errorf("%w: SkipLocked with upsert", datastore.ErrInvalidQuery)
		}
		claim = &opts
	}
	if err := validateMutation(mutation); err != nil {
		return err
	}
	if err := validateSortFields(opts.Sort); err != nil {
		return err
	}
	if err := validateProjection(opts.Projection); err != nil {
		return err
	}
	meta, err := c.backend.getCollectionMeta(ctx, c.name)
	if err != nil {
		return err
	}
	compiled, err := CompileFilterWithTTLMeta(filter, meta)
	if err != nil {
		return err
	}

	attempts := 1
	if opts.Upsert {
		attempts = maxUpsertConflictRetries
	}
	for attempt := 0; attempt < attempts; attempt++ {
		var resultDoc datastore.Document
		hasResult := false
		upsertedAttempt := false

		inOuter, txErr := c.backend.runInTx(ctx, c.owner, func(tx pgx.Tx) error {
			if opts.Upsert && meta.hasTTL() && claim == nil {
				if err := c.backend.maybePurgeExpired(ctx, tx, meta.tableName); err != nil {
					return err
				}
			}
			locked, err := c.selectForUpdate(ctx, tx, meta.tableName, compiled, filter, len(opts.Sort) == 0 || claim != nil, claim)
			if err != nil {
				return err
			}
			if len(locked) > 0 {
				var target lockedDoc
				if len(locked) > 1 && len(opts.Sort) > 0 {
					docs := make([]datastore.Document, len(locked))
					byID := make(map[string]lockedDoc, len(locked))
					for i, item := range locked {
						docs[i] = item.doc
						byID[item.id] = item
					}
					datastore.SortDocs(docs, opts.Sort)
					chosenID := fmt.Sprint(docs[0]["_id"])
					if found, ok := byID[chosenID]; ok {
						target = found
					} else {
						target = locked[0]
					}
				} else {
					target = locked[0]
				}

				before := datastore.CloneDoc(target.doc)
				changed, err := datastore.ApplyMutation(target.doc, mutation, false)
				if err != nil {
					return err
				}
				target.doc["_id"] = target.id
				if changed {
					if err := c.upsertRowWithTTLPurgeRetry(ctx, tx, meta.tableName, target.id, target.doc, meta, !opts.Upsert); err != nil {
						return err
					}
				}
				if opts.ReturnAfter {
					resultDoc = target.doc
				} else {
					resultDoc = before
				}
				hasResult = true
				return nil
			}

			if !opts.Upsert {
				return datastore.ErrNotFound
			}
			upsertedAttempt = true
			doc := datastore.Document{}
			datastore.SeedUpsertFilter(doc, filter)
			if _, err := datastore.ApplyMutation(doc, mutation, true); err != nil {
				return err
			}
			id := datastore.EnsureDocID(doc, meta.primaryKey)
			if err := c.insertRow(ctx, tx, meta.tableName, id, doc, meta); err != nil {
				return err
			}
			if opts.ReturnAfter {
				resultDoc = doc
				hasResult = true
			}
			return nil
		})
		if txErr == nil {
			if !hasResult || out == nil {
				return nil
			}
			if len(opts.Projection) > 0 {
				resultDoc = datastore.ProjectDoc(resultDoc, opts.Projection)
			}
			return datastore.DecodeDoc(resultDoc, out)
		}
		if upsertedAttempt && !inOuter && errors.Is(txErr, datastore.ErrDuplicateKey) && attempt+1 < attempts {
			continue
		}
		return txErr
	}
	return datastore.ErrDuplicateKey
}

func (c *collection) FindOneAndReplace(ctx context.Context, filter datastore.Filter, doc any, opts datastore.FindOneAndUpdateOptions, out any) error {
	if ctx == nil {
		ctx = context.Background()
	}
	replacement, err := datastore.EncodeDoc(doc)
	if err != nil {
		return err
	}
	if err := validateSortFields(opts.Sort); err != nil {
		return err
	}
	if err := validateProjection(opts.Projection); err != nil {
		return err
	}
	meta, err := c.backend.getCollectionMeta(ctx, c.name)
	if err != nil {
		return err
	}
	compiled, err := CompileFilterWithTTLMeta(filter, meta)
	if err != nil {
		return err
	}

	attempts := 1
	if opts.Upsert {
		attempts = maxUpsertConflictRetries
	}
	for attempt := 0; attempt < attempts; attempt++ {
		var resultDoc datastore.Document
		hasResult := false
		upsertedAttempt := false

		inOuter, txErr := c.backend.runInTx(ctx, c.owner, func(tx pgx.Tx) error {
			if opts.Upsert && meta.hasTTL() {
				if err := c.backend.maybePurgeExpired(ctx, tx, meta.tableName); err != nil {
					return err
				}
			}
			locked, err := c.selectForUpdate(ctx, tx, meta.tableName, compiled, filter, len(opts.Sort) == 0, nil)
			if err != nil {
				return err
			}
			if len(locked) > 0 {
				var target lockedDoc
				if len(opts.Sort) > 0 {
					docs := make([]datastore.Document, len(locked))
					byID := make(map[string]lockedDoc, len(locked))
					for i, item := range locked {
						docs[i] = item.doc
						byID[item.id] = item
					}
					datastore.SortDocs(docs, opts.Sort)
					chosenID := fmt.Sprint(docs[0]["_id"])
					if found, ok := byID[chosenID]; ok {
						target = found
					} else {
						target = locked[0]
					}
				} else {
					target = locked[0]
				}

				before := datastore.CloneDoc(target.doc)
				next := datastore.CloneDoc(replacement)
				if rawID, ok := next["_id"]; ok && rawID != nil {
					if s := fmt.Sprint(rawID); s != "" && s != "<nil>" && s != target.id {
						return fmt.Errorf("%w: cannot mutate immutable _id on replace", datastore.ErrInvalidQuery)
					}
				}
				next["_id"] = target.id
				if err := c.upsertRowWithTTLPurgeRetry(ctx, tx, meta.tableName, target.id, next, meta, !opts.Upsert); err != nil {
					return err
				}
				if opts.ReturnAfter {
					resultDoc = next
				} else {
					resultDoc = before
				}
				hasResult = true
				return nil
			}

			if !opts.Upsert {
				return datastore.ErrNotFound
			}
			upsertedAttempt = true
			next := datastore.CloneDoc(replacement)
			if _, hasID := next["_id"]; !hasID {
				if filterID, ok := extractTopLevelIDFilter(filter); ok {
					next["_id"] = filterID
				}
			}
			id := datastore.EnsureDocID(next, meta.primaryKey)
			if err := c.insertRow(ctx, tx, meta.tableName, id, next, meta); err != nil {
				return err
			}
			if opts.ReturnAfter {
				resultDoc = next
				hasResult = true
			}
			return nil
		})
		if txErr == nil {
			if !hasResult || out == nil {
				return nil
			}
			if len(opts.Projection) > 0 {
				resultDoc = datastore.ProjectDoc(resultDoc, opts.Projection)
			}
			return datastore.DecodeDoc(resultDoc, out)
		}
		if upsertedAttempt && !inOuter && errors.Is(txErr, datastore.ErrDuplicateKey) && attempt+1 < attempts {
			continue
		}
		return txErr
	}
	return datastore.ErrDuplicateKey
}

func (c *collection) FindOneAndDelete(ctx context.Context, filter datastore.Filter, opts datastore.FindOneOptions, out any) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := validateSortFields(opts.Sort); err != nil {
		return err
	}
	if err := validateProjection(opts.Projection); err != nil {
		return err
	}
	meta, err := c.backend.getCollectionMeta(ctx, c.name)
	if err != nil {
		return err
	}
	compiled, err := CompileFilterWithTTLMeta(filter, meta)
	if err != nil {
		return err
	}

	var deletedDoc datastore.Document
	_, err = c.backend.runInTx(ctx, c.owner, func(tx pgx.Tx) error {
		locked, err := c.selectForUpdate(ctx, tx, meta.tableName, compiled, filter, len(opts.Sort) == 0, nil)
		if err != nil {
			return err
		}
		if len(locked) == 0 {
			return datastore.ErrNotFound
		}
		var target lockedDoc
		if len(opts.Sort) > 0 {
			docs := make([]datastore.Document, len(locked))
			byID := make(map[string]lockedDoc, len(locked))
			for i, item := range locked {
				docs[i] = item.doc
				byID[item.id] = item
			}
			datastore.SortDocs(docs, opts.Sort)
			chosenID := fmt.Sprint(docs[0]["_id"])
			if found, ok := byID[chosenID]; ok {
				target = found
			} else {
				target = locked[0]
			}
		} else {
			target = locked[0]
		}

		delSQL := fmt.Sprintf(`DELETE FROM %s WHERE "_id" = $1`, QuoteIdent(meta.tableName))
		if _, err := tx.Exec(ctx, delSQL, target.id); err != nil {
			return MapPgError(err)
		}
		deletedDoc = target.doc
		return nil
	})
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	if len(opts.Projection) > 0 {
		deletedDoc = datastore.ProjectDoc(deletedDoc, opts.Projection)
	}
	return datastore.DecodeDoc(deletedDoc, out)
}

func (c *collection) DeleteOne(ctx context.Context, filter datastore.Filter) (int64, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	meta, err := c.backend.getCollectionMeta(ctx, c.name)
	if err != nil {
		return 0, err
	}
	compiled, err := CompileFilterWithTTLMeta(filter, meta)
	if err != nil {
		return 0, err
	}

	// Fast path for exact primary key deletion.
	if filter.Op == datastore.OpEq && filter.Field == "_id" && filter.Value != nil {
		r, _, err := c.backend.runner(ctx, c.owner)
		if err != nil {
			return 0, err
		}
		delSQL := fmt.Sprintf(`DELETE FROM %s WHERE %s`, QuoteIdent(meta.tableName), compiled.SQL)
		tag, err := r.Exec(ctx, delSQL, compiled.Args...)
		if err != nil {
			return 0, MapPgError(err)
		}
		return tag.RowsAffected(), nil
	}

	var deleted int64
	_, err = c.backend.runInTx(ctx, c.owner, func(tx pgx.Tx) error {
		locked, err := c.selectForUpdate(ctx, tx, meta.tableName, compiled, filter, true, nil)
		if err != nil {
			return err
		}
		if len(locked) == 0 {
			return nil
		}
		delSQL := fmt.Sprintf(`DELETE FROM %s WHERE "_id" = $1`, QuoteIdent(meta.tableName))
		tag, err := tx.Exec(ctx, delSQL, locked[0].id)
		if err != nil {
			return MapPgError(err)
		}
		deleted = tag.RowsAffected()
		return nil
	})
	return deleted, err
}

func (c *collection) DeleteMany(ctx context.Context, filter datastore.Filter) (int64, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	meta, err := c.backend.getCollectionMeta(ctx, c.name)
	if err != nil {
		return 0, err
	}
	compiled, err := CompileFilterWithTTLMeta(filter, meta)
	if err != nil {
		return 0, err
	}

	if compiled.Exact {
		r, _, err := c.backend.runner(ctx, c.owner)
		if err != nil {
			return 0, err
		}
		delSQL := fmt.Sprintf(`DELETE FROM %s WHERE %s`, QuoteIdent(meta.tableName), compiled.SQL)
		tag, err := r.Exec(ctx, delSQL, compiled.Args...)
		if err != nil {
			return 0, MapPgError(err)
		}
		return tag.RowsAffected(), nil
	}

	var deleted int64
	_, err = c.backend.runInTx(ctx, c.owner, func(tx pgx.Tx) error {
		locked, err := c.selectForUpdate(ctx, tx, meta.tableName, compiled, filter, false, nil)
		if err != nil {
			return err
		}
		if len(locked) == 0 {
			return nil
		}
		ids := make([]string, len(locked))
		for i, item := range locked {
			ids[i] = item.id
		}
		delSQL := fmt.Sprintf(`DELETE FROM %s WHERE "_id" = ANY($1::text[])`, QuoteIdent(meta.tableName))
		tag, err := tx.Exec(ctx, delSQL, ids)
		if err != nil {
			return MapPgError(err)
		}
		deleted = tag.RowsAffected()
		return nil
	})
	return deleted, err
}

func (c *collection) BulkWrite(ctx context.Context, ops []datastore.BulkOp, ordered bool) (datastore.BulkResult, error) {
	if len(ops) == 0 {
		return datastore.BulkResult{}, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	for _, op := range ops {
		switch op.Kind {
		case datastore.BulkInsert, datastore.BulkUpdateOne, datastore.BulkUpdateMany,
			datastore.BulkReplaceOne, datastore.BulkDeleteOne, datastore.BulkDeleteMany:
		default:
			return datastore.BulkResult{}, fmt.Errorf("%w: unsupported bulk op kind %q", datastore.ErrInvalidQuery, op.Kind)
		}
	}

	var res datastore.BulkResult
	execOp := func(opCtx context.Context, op datastore.BulkOp) error {
		switch op.Kind {
		case datastore.BulkInsert:
			if err := c.InsertOne(opCtx, op.Doc); err != nil {
				return err
			}
			res.Inserted++
			return nil
		case datastore.BulkUpdateOne:
			ur, err := c.UpdateOne(opCtx, op.Filter, op.Mutation, op.Upsert)
			if err != nil {
				return err
			}
			res.Matched += ur.Matched
			res.Modified += ur.Modified
			res.Upserted += ur.Upserted
			return nil
		case datastore.BulkUpdateMany:
			ur, err := c.UpdateMany(opCtx, op.Filter, op.Mutation)
			if err != nil {
				return err
			}
			res.Matched += ur.Matched
			res.Modified += ur.Modified
			return nil
		case datastore.BulkReplaceOne:
			ur, err := c.ReplaceOne(opCtx, op.Filter, op.Doc, op.Upsert)
			if err != nil {
				return err
			}
			res.Matched += ur.Matched
			res.Modified += ur.Modified
			res.Upserted += ur.Upserted
			return nil
		case datastore.BulkDeleteOne:
			n, err := c.DeleteOne(opCtx, op.Filter)
			if err != nil {
				return err
			}
			res.Deleted += n
			return nil
		case datastore.BulkDeleteMany:
			n, err := c.DeleteMany(opCtx, op.Filter)
			if err != nil {
				return err
			}
			res.Deleted += n
			return nil
		default:
			return fmt.Errorf("%w: unsupported bulk op kind %q", datastore.ErrInvalidQuery, op.Kind)
		}
	}

	if ordered {
		for _, op := range ops {
			if err := execOp(ctx, op); err != nil {
				return res, err
			}
		}
		return res, nil
	}

	// Unordered: isolate each op with a savepoint when running inside an outer transaction.
	_, inTx, err := c.backend.resolveTx(ctx, c.owner)
	if err != nil {
		return datastore.BulkResult{}, err
	}
	var errs []error
	for _, op := range ops {
		if inTx {
			err := c.backend.WithinTx(ctx, c.owner, func(spCtx context.Context) error {
				return execOp(spCtx, op)
			})
			if err != nil {
				errs = append(errs, err)
			}
		} else {
			if err := execOp(ctx, op); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return res, errors.Join(errs...)
}

func (c *collection) AggregateGroup(ctx context.Context, req datastore.GroupQuery, outSlicePtr any) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := validateGroupQuery(req); err != nil {
		return err
	}
	meta, err := c.backend.getCollectionMeta(ctx, c.name)
	if err != nil {
		return err
	}
	compiled, err := CompileFilterWithTTLMeta(req.Match, meta)
	if err != nil {
		return err
	}
	r, _, err := c.backend.runner(ctx, c.owner)
	if err != nil {
		return err
	}

	if rows, ok, err := c.executePGGroupPushdown(ctx, r, meta, compiled, req); err != nil {
		return err
	} else if ok {
		return datastore.DecodeSlice(rows, outSlicePtr)
	}

	docs, err := c.queryDocs(ctx, r, meta.tableName, compiled, req.Match, false)
	if err != nil {
		return err
	}
	rows, err := datastore.EvaluateGroupQuery(docs, req)
	if err != nil {
		return err
	}
	return datastore.DecodeSlice(rows, outSlicePtr)
}
