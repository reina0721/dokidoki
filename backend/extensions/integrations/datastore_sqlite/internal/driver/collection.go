package driver

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

type storedRow struct {
	id  string
	doc datastore.Document
}

type sqliteCollection struct {
	backend *sqliteBackend
	owner   string
	name    string
}

func (c *sqliteCollection) Name() string { return c.name }

func (c *sqliteCollection) InsertOne(ctx context.Context, doc any) error {
	if err := validateCollectionName(c.name); err != nil {
		return err
	}
	encoded, err := datastore.EncodeDoc(doc)
	if err != nil {
		return err
	}
	return c.backend.withWriteTx(ctx, c.owner, func(tx *sql.Tx, stx *sqliteTx) error {
		meta, err := c.backend.ensureTableExistsTx(ctx, tx, stx, c.name)
		if err != nil {
			return err
		}
		if meta.hasTTL() {
			if err := c.backend.maybePurgeExpiredTx(ctx, tx, meta.TableName, time.Now().UTC().UnixMilli()); err != nil {
				return err
			}
		}
		return insertDocTx(ctx, tx, meta, encoded)
	})
}

func (c *sqliteCollection) InsertMany(ctx context.Context, docs []any, ordered bool) error {
	if err := validateCollectionName(c.name); err != nil {
		return err
	}
	if len(docs) == 0 {
		return nil
	}
	encoded := make([]datastore.Document, len(docs))
	for i, raw := range docs {
		d, err := datastore.EncodeDoc(raw)
		if err != nil {
			return err
		}
		encoded[i] = d
	}

	return c.backend.withWriteTxMode(ctx, c.owner, func(tx *sql.Tx, stx *sqliteTx) (bool, error) {
		meta, err := c.backend.ensureTableExistsTx(ctx, tx, stx, c.name)
		if err != nil {
			return false, err
		}
		if meta.hasTTL() {
			if err := c.backend.maybePurgeExpiredTx(ctx, tx, meta.TableName, time.Now().UTC().UnixMilli()); err != nil {
				return false, err
			}
		}
		var errs []error
		for _, d := range encoded {
			if err := insertDocTx(ctx, tx, meta, d); err != nil {
				if ordered {
					return errors.Is(err, datastore.ErrDuplicateKey), err
				}
				if !errors.Is(err, datastore.ErrDuplicateKey) {
					return false, err
				}
				errs = append(errs, err)
			}
		}
		if len(errs) > 0 {
			return true, errors.Join(errs...)
		}
		return false, nil
	})
}

func (c *sqliteCollection) FindOne(ctx context.Context, filter datastore.Filter, opts datastore.FindOneOptions, out any) error {
	if err := validateCollectionName(c.name); err != nil {
		return err
	}
	if err := validateFilter(filter); err != nil {
		return err
	}
	var chosen datastore.Document
	found := false
	err := c.backend.withReadConn(ctx, c.owner, func(q sqlExecQuerier, stx *sqliteTx) error {
		meta, err := c.backend.resolveMeta(ctx, q, c.name, stx)
		if err != nil {
			return err
		}
		if meta == nil {
			return nil
		}
		rows, err := queryPage(ctx, q, meta, filter, time.Now().UTC().UnixMilli(), datastore.FindOptions{Sort: opts.Sort, Limit: 1})
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		chosen = rows[0].doc
		found = true
		return nil
	})
	if err != nil {
		return err
	}
	if !found {
		return datastore.ErrNotFound
	}
	if len(opts.Projection) > 0 {
		chosen = datastore.ProjectDoc(chosen, opts.Projection)
	}
	return datastore.DecodeDoc(chosen, out)
}

func (c *sqliteCollection) Find(ctx context.Context, filter datastore.Filter, opts datastore.FindOptions, outSlicePtr any) error {
	if err := validateCollectionName(c.name); err != nil {
		return err
	}
	if opts.Skip < 0 || opts.Limit < 0 {
		return fmt.Errorf("%w: skip and limit must be non-negative", datastore.ErrInvalidQuery)
	}
	if err := validateFilter(filter); err != nil {
		return err
	}
	var docs []datastore.Document
	err := c.backend.withReadConn(ctx, c.owner, func(q sqlExecQuerier, stx *sqliteTx) error {
		meta, err := c.backend.resolveMeta(ctx, q, c.name, stx)
		if err != nil {
			return err
		}
		if meta == nil {
			return nil
		}
		rows, err := queryPage(ctx, q, meta, filter, time.Now().UTC().UnixMilli(), opts)
		if err != nil {
			return err
		}
		docs = make([]datastore.Document, len(rows))
		for i, r := range rows {
			docs[i] = r.doc
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(opts.Projection) > 0 {
		for i, d := range docs {
			docs[i] = datastore.ProjectDoc(d, opts.Projection)
		}
	}
	return datastore.DecodeSlice(docs, outSlicePtr)
}

func (c *sqliteCollection) Count(ctx context.Context, filter datastore.Filter) (int64, error) {
	if err := validateCollectionName(c.name); err != nil {
		return 0, err
	}
	if err := validateFilter(filter); err != nil {
		return 0, err
	}
	var count int64
	err := c.backend.withReadConn(ctx, c.owner, func(q sqlExecQuerier, stx *sqliteTx) error {
		meta, err := c.backend.resolveMeta(ctx, q, c.name, stx)
		if err != nil {
			return err
		}
		if meta == nil {
			return nil
		}
		nowMs := time.Now().UTC().UnixMilli()
		var countErr error
		count, countErr = countMatchingRows(ctx, q, meta, filter, nowMs)
		return countErr
	})
	if err != nil {
		return 0, err
	}
	return count, nil
}

func (c *sqliteCollection) UpdateOne(ctx context.Context, filter datastore.Filter, mutation datastore.Mutation, upsert bool) (datastore.UpdateResult, error) {
	if err := validateCollectionName(c.name); err != nil {
		return datastore.UpdateResult{}, err
	}
	if err := validateFilter(filter); err != nil {
		return datastore.UpdateResult{}, err
	}
	var res datastore.UpdateResult
	err := c.backend.withWriteTx(ctx, c.owner, func(tx *sql.Tx, stx *sqliteTx) error {
		var opErr error
		res, opErr = c.updateOneTx(ctx, tx, stx, filter, mutation, upsert)
		return opErr
	})
	return res, err
}

func (c *sqliteCollection) updateOneTx(ctx context.Context, tx *sql.Tx, stx *sqliteTx, filter datastore.Filter, mutation datastore.Mutation, upsert bool) (datastore.UpdateResult, error) {
	var meta *collectionMeta
	var err error
	if upsert {
		meta, err = c.backend.ensureTableExistsTx(ctx, tx, stx, c.name)
		if err != nil {
			return datastore.UpdateResult{}, err
		}
	} else {
		meta, err = c.backend.resolveMeta(ctx, tx, c.name, stx)
		if err != nil {
			return datastore.UpdateResult{}, err
		}
		if meta == nil {
			return datastore.UpdateResult{}, nil
		}
	}

	nowMs := time.Now().UTC().UnixMilli()
	if upsert && meta.hasTTL() {
		if err := c.backend.maybePurgeExpiredTx(ctx, tx, meta.TableName, nowMs); err != nil {
			return datastore.UpdateResult{}, err
		}
	}

	rows, err := queryPage(ctx, tx, meta, filter, nowMs, datastore.FindOptions{Limit: 1})
	if err != nil {
		return datastore.UpdateResult{}, err
	}
	if len(rows) == 0 {
		if !upsert {
			return datastore.UpdateResult{}, nil
		}
		doc := datastore.Document{}
		datastore.SeedUpsertFilter(doc, filter)
		if _, err := datastore.ApplyMutation(doc, mutation, true); err != nil {
			return datastore.UpdateResult{}, err
		}
		if err := insertDocTx(ctx, tx, meta, doc); err != nil {
			return datastore.UpdateResult{}, err
		}
		return datastore.UpdateResult{Upserted: 1}, nil
	}

	target := rows[0]
	changed, err := datastore.ApplyMutation(target.doc, mutation, false)
	if err != nil {
		return datastore.UpdateResult{}, err
	}
	if !changed {
		return datastore.UpdateResult{Matched: 1}, nil
	}
	if err := updateDocTx(ctx, tx, meta, target.id, target.doc); err != nil {
		return datastore.UpdateResult{}, err
	}
	return datastore.UpdateResult{Matched: 1, Modified: 1}, nil
}

func (c *sqliteCollection) UpdateMany(ctx context.Context, filter datastore.Filter, mutation datastore.Mutation) (datastore.UpdateResult, error) {
	if err := validateCollectionName(c.name); err != nil {
		return datastore.UpdateResult{}, err
	}
	if err := validateFilter(filter); err != nil {
		return datastore.UpdateResult{}, err
	}
	var res datastore.UpdateResult
	err := c.backend.withWriteTx(ctx, c.owner, func(tx *sql.Tx, stx *sqliteTx) error {
		var opErr error
		res, opErr = c.updateManyTx(ctx, tx, stx, filter, mutation)
		return opErr
	})
	return res, err
}

func (c *sqliteCollection) updateManyTx(ctx context.Context, tx *sql.Tx, stx *sqliteTx, filter datastore.Filter, mutation datastore.Mutation) (datastore.UpdateResult, error) {
	meta, err := c.backend.resolveMeta(ctx, tx, c.name, stx)
	if err != nil {
		return datastore.UpdateResult{}, err
	}
	if meta == nil {
		return datastore.UpdateResult{}, nil
	}
	nowMs := time.Now().UTC().UnixMilli()
	rows, err := queryMatchingRows(ctx, tx, meta, filter, nowMs)
	if err != nil {
		return datastore.UpdateResult{}, err
	}
	var res datastore.UpdateResult
	for _, row := range rows {
		res.Matched++
		changed, err := datastore.ApplyMutation(row.doc, mutation, false)
		if err != nil {
			return datastore.UpdateResult{}, err
		}
		if !changed {
			continue
		}
		if err := updateDocTx(ctx, tx, meta, row.id, row.doc); err != nil {
			return datastore.UpdateResult{}, err
		}
		res.Modified++
	}
	return res, nil
}

func (c *sqliteCollection) ReplaceOne(ctx context.Context, filter datastore.Filter, doc any, upsert bool) (datastore.UpdateResult, error) {
	if err := validateCollectionName(c.name); err != nil {
		return datastore.UpdateResult{}, err
	}
	if err := validateFilter(filter); err != nil {
		return datastore.UpdateResult{}, err
	}
	replacement, err := datastore.EncodeDoc(doc)
	if err != nil {
		return datastore.UpdateResult{}, err
	}
	var res datastore.UpdateResult
	err = c.backend.withWriteTx(ctx, c.owner, func(tx *sql.Tx, stx *sqliteTx) error {
		var opErr error
		res, opErr = c.replaceOneTx(ctx, tx, stx, filter, replacement, upsert)
		return opErr
	})
	return res, err
}

func (c *sqliteCollection) replaceOneTx(ctx context.Context, tx *sql.Tx, stx *sqliteTx, filter datastore.Filter, replacement datastore.Document, upsert bool) (datastore.UpdateResult, error) {
	var meta *collectionMeta
	var err error
	if upsert {
		meta, err = c.backend.ensureTableExistsTx(ctx, tx, stx, c.name)
		if err != nil {
			return datastore.UpdateResult{}, err
		}
	} else {
		meta, err = c.backend.resolveMeta(ctx, tx, c.name, stx)
		if err != nil {
			return datastore.UpdateResult{}, err
		}
		if meta == nil {
			return datastore.UpdateResult{}, nil
		}
	}

	nowMs := time.Now().UTC().UnixMilli()
	if upsert && meta.hasTTL() {
		if err := c.backend.maybePurgeExpiredTx(ctx, tx, meta.TableName, nowMs); err != nil {
			return datastore.UpdateResult{}, err
		}
	}

	rows, err := queryPage(ctx, tx, meta, filter, nowMs, datastore.FindOptions{Limit: 1})
	if err != nil {
		return datastore.UpdateResult{}, err
	}
	if len(rows) == 0 {
		if !upsert {
			return datastore.UpdateResult{}, nil
		}
		if err := insertDocTx(ctx, tx, meta, replacement); err != nil {
			return datastore.UpdateResult{}, err
		}
		return datastore.UpdateResult{Upserted: 1}, nil
	}

	existing := rows[0]
	preserveDocID(replacement, existing.id)
	oldJSON, _ := datastore.MarshalCanonicalJSON(existing.doc)
	newJSON, err := datastore.MarshalCanonicalJSON(replacement)
	if err != nil {
		return datastore.UpdateResult{}, err
	}
	if string(oldJSON) == string(newJSON) {
		return datastore.UpdateResult{Matched: 1}, nil
	}
	if err := updateDocTx(ctx, tx, meta, existing.id, replacement); err != nil {
		return datastore.UpdateResult{}, err
	}
	return datastore.UpdateResult{Matched: 1, Modified: 1}, nil
}

func (c *sqliteCollection) FindOneAndUpdate(ctx context.Context, filter datastore.Filter, mutation datastore.Mutation, opts datastore.FindOneAndUpdateOptions, out any) error {
	if err := validateCollectionName(c.name); err != nil {
		return err
	}
	if err := validateFilter(filter); err != nil {
		return err
	}

	// Fast lock-free WAL read pre-check for non-upsert polls outside explicit transactions
	// (such as idle background job queue claimers) to avoid acquiring exclusive BEGIN IMMEDIATE
	// file write locks when zero rows match.
	if !opts.Upsert {
		if _, inTx, txErr := c.backend.txFromContext(ctx, c.owner); txErr == nil && !inTx {
			hasCandidate := true
			preErr := c.backend.withReadConn(ctx, c.owner, func(q sqlExecQuerier, stx *sqliteTx) error {
				meta, mErr := c.backend.resolveMeta(ctx, q, c.name, stx)
				if mErr != nil {
					return mErr
				}
				if meta == nil {
					hasCandidate = false
					return nil
				}
				n, countErr := countMatchingRows(ctx, q, meta, filter, time.Now().UTC().UnixMilli())
				if countErr != nil {
					return countErr
				}
				hasCandidate = n > 0
				return nil
			})
			if preErr != nil {
				return preErr
			}
			if !hasCandidate {
				return datastore.ErrNotFound
			}
		}
	}

	var resultDoc datastore.Document
	hasResult := false

	err := c.backend.withWriteTx(ctx, c.owner, func(tx *sql.Tx, stx *sqliteTx) error {
		var meta *collectionMeta
		var err error
		if opts.Upsert {
			meta, err = c.backend.ensureTableExistsTx(ctx, tx, stx, c.name)
			if err != nil {
				return err
			}
		} else {
			meta, err = c.backend.resolveMeta(ctx, tx, c.name, stx)
			if err != nil {
				return err
			}
			if meta == nil {
				return datastore.ErrNotFound
			}
		}

		nowMs := time.Now().UTC().UnixMilli()
		if opts.Upsert && meta.hasTTL() {
			if err := c.backend.maybePurgeExpiredTx(ctx, tx, meta.TableName, nowMs); err != nil {
				return err
			}
		}

		rows, err := queryPage(ctx, tx, meta, filter, nowMs, datastore.FindOptions{Sort: opts.Sort, Limit: 1})
		if err != nil {
			return err
		}

		if len(rows) == 0 {
			if !opts.Upsert {
				return datastore.ErrNotFound
			}
			doc := datastore.Document{}
			datastore.SeedUpsertFilter(doc, filter)
			if _, err := datastore.ApplyMutation(doc, mutation, true); err != nil {
				return err
			}
			if err := insertDocTx(ctx, tx, meta, doc); err != nil {
				return err
			}
			if opts.ReturnAfter {
				resultDoc = doc
				hasResult = true
			}
			return nil
		}

		row := rows[0]
		before := datastore.CloneDoc(row.doc)
		after := datastore.CloneDoc(row.doc)
		changed, err := datastore.ApplyMutation(after, mutation, false)
		if err != nil {
			return err
		}
		if changed {
			if err := updateDocTx(ctx, tx, meta, row.id, after); err != nil {
				return err
			}
		}
		if opts.ReturnAfter {
			resultDoc = after
		} else {
			resultDoc = before
		}
		hasResult = true
		return nil
	})
	if err != nil {
		return err
	}
	if !hasResult || out == nil {
		return nil
	}
	if len(opts.Projection) > 0 {
		resultDoc = datastore.ProjectDoc(resultDoc, opts.Projection)
	}
	return datastore.DecodeDoc(resultDoc, out)
}

func (c *sqliteCollection) FindOneAndReplace(ctx context.Context, filter datastore.Filter, doc any, opts datastore.FindOneAndUpdateOptions, out any) error {
	if err := validateCollectionName(c.name); err != nil {
		return err
	}
	if err := validateFilter(filter); err != nil {
		return err
	}
	replacement, err := datastore.EncodeDoc(doc)
	if err != nil {
		return err
	}

	var resultDoc datastore.Document
	hasResult := false

	err = c.backend.withWriteTx(ctx, c.owner, func(tx *sql.Tx, stx *sqliteTx) error {
		var meta *collectionMeta
		var err error
		if opts.Upsert {
			meta, err = c.backend.ensureTableExistsTx(ctx, tx, stx, c.name)
			if err != nil {
				return err
			}
		} else {
			meta, err = c.backend.resolveMeta(ctx, tx, c.name, stx)
			if err != nil {
				return err
			}
			if meta == nil {
				return datastore.ErrNotFound
			}
		}

		nowMs := time.Now().UTC().UnixMilli()
		if opts.Upsert && meta.hasTTL() {
			if err := c.backend.maybePurgeExpiredTx(ctx, tx, meta.TableName, nowMs); err != nil {
				return err
			}
		}

		rows, err := queryPage(ctx, tx, meta, filter, nowMs, datastore.FindOptions{Sort: opts.Sort, Limit: 1})
		if err != nil {
			return err
		}

		if len(rows) == 0 {
			if !opts.Upsert {
				return datastore.ErrNotFound
			}
			if err := insertDocTx(ctx, tx, meta, replacement); err != nil {
				return err
			}
			if opts.ReturnAfter {
				resultDoc = replacement
				hasResult = true
			}
			return nil
		}

		row := rows[0]
		before := datastore.CloneDoc(row.doc)
		preserveDocID(replacement, row.id)
		if err := updateDocTx(ctx, tx, meta, row.id, replacement); err != nil {
			return err
		}
		if opts.ReturnAfter {
			resultDoc = replacement
		} else {
			resultDoc = before
		}
		hasResult = true
		return nil
	})
	if err != nil {
		return err
	}
	if !hasResult || out == nil {
		return nil
	}
	if len(opts.Projection) > 0 {
		resultDoc = datastore.ProjectDoc(resultDoc, opts.Projection)
	}
	return datastore.DecodeDoc(resultDoc, out)
}

func (c *sqliteCollection) FindOneAndDelete(ctx context.Context, filter datastore.Filter, opts datastore.FindOneOptions, out any) error {
	if err := validateCollectionName(c.name); err != nil {
		return err
	}
	if err := validateFilter(filter); err != nil {
		return err
	}

	var deletedDoc datastore.Document
	err := c.backend.withWriteTx(ctx, c.owner, func(tx *sql.Tx, stx *sqliteTx) error {
		meta, err := c.backend.resolveMeta(ctx, tx, c.name, stx)
		if err != nil {
			return err
		}
		if meta == nil {
			return datastore.ErrNotFound
		}
		nowMs := time.Now().UTC().UnixMilli()
		rows, err := queryPage(ctx, tx, meta, filter, nowMs, datastore.FindOptions{Sort: opts.Sort, Limit: 1})
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return datastore.ErrNotFound
		}
		row := rows[0]
		stmt := fmt.Sprintf(`DELETE FROM %s WHERE _id = ?`, quoteIdent(meta.TableName))
		if _, err := tx.ExecContext(ctx, stmt, row.id); err != nil {
			return mapSQLiteErr(err)
		}
		deletedDoc = row.doc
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

func (c *sqliteCollection) DeleteOne(ctx context.Context, filter datastore.Filter) (int64, error) {
	if err := validateCollectionName(c.name); err != nil {
		return 0, err
	}
	if err := validateFilter(filter); err != nil {
		return 0, err
	}
	var deleted int64
	err := c.backend.withWriteTx(ctx, c.owner, func(tx *sql.Tx, stx *sqliteTx) error {
		var opErr error
		deleted, opErr = c.deleteOneTx(ctx, tx, stx, filter)
		return opErr
	})
	return deleted, err
}

func (c *sqliteCollection) deleteOneTx(ctx context.Context, tx *sql.Tx, stx *sqliteTx, filter datastore.Filter) (int64, error) {
	meta, err := c.backend.resolveMeta(ctx, tx, c.name, stx)
	if err != nil {
		return 0, err
	}
	if meta == nil {
		return 0, nil
	}
	nowMs := time.Now().UTC().UnixMilli()
	rows, err := queryPage(ctx, tx, meta, filter, nowMs, datastore.FindOptions{Limit: 1})
	if err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, nil
	}
	stmt := fmt.Sprintf(`DELETE FROM %s WHERE _id = ?`, quoteIdent(meta.TableName))
	if _, err := tx.ExecContext(ctx, stmt, rows[0].id); err != nil {
		return 0, mapSQLiteErr(err)
	}
	return 1, nil
}

func (c *sqliteCollection) DeleteMany(ctx context.Context, filter datastore.Filter) (int64, error) {
	if err := validateCollectionName(c.name); err != nil {
		return 0, err
	}
	if err := validateFilter(filter); err != nil {
		return 0, err
	}
	var deleted int64
	err := c.backend.withWriteTx(ctx, c.owner, func(tx *sql.Tx, stx *sqliteTx) error {
		var opErr error
		deleted, opErr = c.deleteManyTx(ctx, tx, stx, filter)
		return opErr
	})
	return deleted, err
}

func (c *sqliteCollection) deleteManyTx(ctx context.Context, tx *sql.Tx, stx *sqliteTx, filter datastore.Filter) (int64, error) {
	meta, err := c.backend.resolveMeta(ctx, tx, c.name, stx)
	if err != nil {
		return 0, err
	}
	if meta == nil {
		return 0, nil
	}
	nowMs := time.Now().UTC().UnixMilli()
	if meta.hasTTL() {
		if err := c.backend.maybePurgeExpiredTx(ctx, tx, meta.TableName, nowMs); err != nil {
			return 0, err
		}
	}
	s := selectCandidates(meta, filter, nowMs)
	if s.recheck == "" {
		res, err := tx.ExecContext(ctx, "DELETE"+s.source, s.args...)
		if err != nil {
			return 0, mapSQLiteErr(err)
		}
		return res.RowsAffected()
	}
	if s.recheck != "1" {
		var needsFallback int
		probeSQL := "SELECT COALESCE(MAX(CASE WHEN " + s.recheck + " THEN 1 ELSE 0 END), 0)" + s.source
		if err := tx.QueryRowContext(ctx, probeSQL, s.args...).Scan(&needsFallback); err != nil {
			return 0, mapSQLiteErr(err)
		}
		if needsFallback == 0 {
			res, err := tx.ExecContext(ctx, "DELETE"+s.source, s.args...)
			if err != nil {
				return 0, mapSQLiteErr(err)
			}
			return res.RowsAffected()
		}
	}
	rows, err := queryMatchingRows(ctx, tx, meta, filter, nowMs)
	if err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, nil
	}
	qTable := quoteIdent(meta.TableName)
	const batchCap = 500
	for start := 0; start < len(rows); start += batchCap {
		end := min(start+batchCap, len(rows))
		chunk := rows[start:end]
		args := make([]any, len(chunk))
		for i, r := range chunk {
			args[i] = r.id
		}
		stmt := fmt.Sprintf(`DELETE FROM %s WHERE _id IN (%s)`, qTable, strings.Repeat("?,", len(args)-1)+"?")
		if _, err := tx.ExecContext(ctx, stmt, args...); err != nil {
			return 0, mapSQLiteErr(err)
		}
	}
	return int64(len(rows)), nil
}

func (c *sqliteCollection) BulkWrite(ctx context.Context, ops []datastore.BulkOp, ordered bool) (datastore.BulkResult, error) {
	if err := validateCollectionName(c.name); err != nil {
		return datastore.BulkResult{}, err
	}
	if len(ops) == 0 {
		return datastore.BulkResult{}, nil
	}
	for _, op := range ops {
		if err := validateFilter(op.Filter); err != nil {
			return datastore.BulkResult{}, err
		}
	}

	var result datastore.BulkResult
	err := c.backend.withWriteTxMode(ctx, c.owner, func(tx *sql.Tx, stx *sqliteTx) (bool, error) {
		var errs []error
		for _, op := range ops {
			var opErr error
			switch op.Kind {
			case datastore.BulkInsert:
				var doc datastore.Document
				doc, opErr = datastore.EncodeDoc(op.Doc)
				if opErr == nil {
					var meta *collectionMeta
					meta, opErr = c.backend.ensureTableExistsTx(ctx, tx, stx, c.name)
					if opErr == nil {
						if meta.hasTTL() {
							opErr = c.backend.maybePurgeExpiredTx(ctx, tx, meta.TableName, time.Now().UTC().UnixMilli())
						}
						if opErr == nil {
							opErr = insertDocTx(ctx, tx, meta, doc)
						}
					}
				}
				if opErr == nil {
					result.Inserted++
				}
			case datastore.BulkUpdateOne:
				var u datastore.UpdateResult
				u, opErr = c.updateOneTx(ctx, tx, stx, op.Filter, op.Mutation, op.Upsert)
				if opErr == nil {
					result.Matched += u.Matched
					result.Modified += u.Modified
					result.Upserted += u.Upserted
				}
			case datastore.BulkUpdateMany:
				var u datastore.UpdateResult
				u, opErr = c.updateManyTx(ctx, tx, stx, op.Filter, op.Mutation)
				if opErr == nil {
					result.Matched += u.Matched
					result.Modified += u.Modified
				}
			case datastore.BulkReplaceOne:
				var replacement datastore.Document
				replacement, opErr = datastore.EncodeDoc(op.Doc)
				if opErr == nil {
					var u datastore.UpdateResult
					u, opErr = c.replaceOneTx(ctx, tx, stx, op.Filter, replacement, op.Upsert)
					if opErr == nil {
						result.Matched += u.Matched
						result.Modified += u.Modified
						result.Upserted += u.Upserted
					}
				}
			case datastore.BulkDeleteOne:
				var n int64
				n, opErr = c.deleteOneTx(ctx, tx, stx, op.Filter)
				if opErr == nil {
					result.Deleted += n
				}
			case datastore.BulkDeleteMany:
				var n int64
				n, opErr = c.deleteManyTx(ctx, tx, stx, op.Filter)
				if opErr == nil {
					result.Deleted += n
				}
			default:
				opErr = fmt.Errorf("%w: unsupported bulk op kind %q", datastore.ErrInvalidQuery, op.Kind)
			}

			if opErr != nil {
				if ordered {
					return errors.Is(opErr, datastore.ErrDuplicateKey), opErr
				}
				if !errors.Is(opErr, datastore.ErrDuplicateKey) {
					return false, opErr
				}
				errs = append(errs, opErr)
			}
		}
		if len(errs) > 0 {
			return true, errors.Join(errs...)
		}
		return false, nil
	})
	return result, err
}

func (c *sqliteCollection) AggregateGroup(ctx context.Context, req datastore.GroupQuery, outSlicePtr any) error {
	if err := validateCollectionName(c.name); err != nil {
		return err
	}
	if err := validateSQLiteGroupQuery(req); err != nil {
		return err
	}

	var (
		grouped      []datastore.Document
		pushedOK     bool
		fallbackDocs []datastore.Document
	)
	err := c.backend.withReadConn(ctx, c.owner, func(q sqlExecQuerier, stx *sqliteTx) error {
		meta, err := c.backend.resolveMeta(ctx, q, c.name, stx)
		if err != nil {
			return err
		}
		if meta == nil {
			pushedOK = true
			return nil
		}
		nowMs := time.Now().UTC().UnixMilli()
		rows, ok, err := executeSQLiteGroupPushdown(ctx, q, meta, req, nowMs)
		if err != nil {
			return err
		}
		if ok {
			grouped = rows
			pushedOK = true
			return nil
		}
		rawRows, err := queryMatchingRows(ctx, q, meta, req.Match, nowMs)
		if err != nil {
			return err
		}
		fallbackDocs = make([]datastore.Document, len(rawRows))
		for i, r := range rawRows {
			fallbackDocs[i] = r.doc
		}
		return nil
	})
	if err != nil {
		return err
	}
	if !pushedOK {
		var evalErr error
		grouped, evalErr = datastore.EvaluateGroupQuery(fallbackDocs, req)
		if evalErr != nil {
			return evalErr
		}
	}
	return datastore.DecodeSlice(grouped, outSlicePtr)
}

func insertDocTx(ctx context.Context, tx *sql.Tx, meta *collectionMeta, doc datastore.Document) error {
	id := datastore.EnsureDocID(doc, meta.PrimaryKey)
	raw, err := datastore.MarshalCanonicalJSON(doc)
	if err != nil {
		return err
	}
	exp := computeExpiresAt(doc, meta)
	stmt, args := buildSQLiteInsertSQL(meta, id, string(raw), exp, doc)
	if _, err := tx.ExecContext(ctx, stmt, args...); err != nil {
		mapped := mapSQLiteErr(err)
		if errors.Is(mapped, datastore.ErrDuplicateKey) && meta.hasTTL() {
			if pErr := purgeExpiredTx(ctx, tx, meta.TableName, time.Now().UTC().UnixMilli()); pErr != nil {
				return pErr
			}
			if _, retryErr := tx.ExecContext(ctx, stmt, args...); retryErr != nil {
				return mapSQLiteErr(retryErr)
			}
			return nil
		}
		return mapped
	}
	return nil
}

func updateDocTx(ctx context.Context, tx *sql.Tx, meta *collectionMeta, oldID string, doc datastore.Document) error {
	newID := datastore.EnsureDocID(doc, meta.PrimaryKey)
	raw, err := datastore.MarshalCanonicalJSON(doc)
	if err != nil {
		return err
	}
	exp := computeExpiresAt(doc, meta)
	stmt, args := buildSQLiteUpdateSQL(meta, oldID, newID, string(raw), exp, doc)
	if _, err := tx.ExecContext(ctx, stmt, args...); err != nil {
		mapped := mapSQLiteErr(err)
		if errors.Is(mapped, datastore.ErrDuplicateKey) && meta.hasTTL() {
			if pErr := purgeExpiredTx(ctx, tx, meta.TableName, time.Now().UTC().UnixMilli()); pErr != nil {
				return pErr
			}
			if _, retryErr := tx.ExecContext(ctx, stmt, args...); retryErr != nil {
				return mapSQLiteErr(retryErr)
			}
			return nil
		}
		return mapped
	}
	return nil
}

func preserveDocID(doc datastore.Document, existingID string) {
	if existingID == "" {
		return
	}
	if rawID, ok := doc["_id"]; !ok || rawID == nil || fmt.Sprint(rawID) == "" {
		doc["_id"] = existingID
	}
}

func sortStoredRows(rows []storedRow, sortFields []datastore.SortField) {
	if len(sortFields) == 0 || len(rows) <= 1 {
		return
	}
	slices.SortStableFunc(rows, func(a, b storedRow) int {
		for _, sf := range sortFields {
			va, _ := datastore.ExtractPath(a.doc, sf.Field)
			vb, _ := datastore.ExtractPath(b.doc, sf.Field)
			c, ok := datastore.CompareValues(va, vb)
			if !ok {
				c = strings.Compare(fmt.Sprint(va), fmt.Sprint(vb))
			}
			if c != 0 {
				if sf.Desc {
					return -c
				}
				return c
			}
		}
		return 0
	})
}
