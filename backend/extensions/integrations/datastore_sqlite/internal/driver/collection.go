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
			if err := purgeExpiredTx(ctx, tx, meta.TableName, time.Now().UTC().UnixMilli()); err != nil {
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
			if err := purgeExpiredTx(ctx, tx, meta.TableName, time.Now().UTC().UnixMilli()); err != nil {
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
		meta := c.backend.lookupMeta(c.name, stx)
		if meta == nil {
			return nil
		}
		rows, err := queryMatchingRows(ctx, q, meta, filter, time.Now().UTC().UnixMilli())
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		sortStoredRows(rows, opts.Sort)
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
	if err := validateFilter(filter); err != nil {
		return err
	}
	var docs []datastore.Document
	err := c.backend.withReadConn(ctx, c.owner, func(q sqlExecQuerier, stx *sqliteTx) error {
		meta := c.backend.lookupMeta(c.name, stx)
		if meta == nil {
			return nil
		}
		rows, err := queryMatchingRows(ctx, q, meta, filter, time.Now().UTC().UnixMilli())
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
	datastore.SortDocs(docs, opts.Sort)
	if opts.Skip > 0 {
		if int(opts.Skip) >= len(docs) {
			docs = nil
		} else {
			docs = docs[opts.Skip:]
		}
	}
	if opts.Limit > 0 && int(opts.Limit) < len(docs) {
		docs = docs[:opts.Limit]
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
		meta := c.backend.lookupMeta(c.name, stx)
		if meta == nil {
			return nil
		}
		nowMs := time.Now().UTC().UnixMilli()
		if filter.IsEmpty() {
			stmt := fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE (_expires_at IS NULL OR _expires_at > ?)`, quoteIdent(meta.TableName))
			return mapSQLiteErr(q.QueryRowContext(ctx, stmt, nowMs).Scan(&count))
		}
		rows, err := queryMatchingRows(ctx, q, meta, filter, nowMs)
		if err != nil {
			return err
		}
		count = int64(len(rows))
		return nil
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
		meta = c.backend.lookupMeta(c.name, stx)
		if meta == nil {
			return datastore.UpdateResult{}, nil
		}
	}

	nowMs := time.Now().UTC().UnixMilli()
	if meta.hasTTL() {
		if err := purgeExpiredTx(ctx, tx, meta.TableName, nowMs); err != nil {
			return datastore.UpdateResult{}, err
		}
	}

	rows, err := queryMatchingRows(ctx, tx, meta, filter, nowMs)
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
	meta := c.backend.lookupMeta(c.name, stx)
	if meta == nil {
		return datastore.UpdateResult{}, nil
	}
	nowMs := time.Now().UTC().UnixMilli()
	if meta.hasTTL() {
		if err := purgeExpiredTx(ctx, tx, meta.TableName, nowMs); err != nil {
			return datastore.UpdateResult{}, err
		}
	}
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
		meta = c.backend.lookupMeta(c.name, stx)
		if meta == nil {
			return datastore.UpdateResult{}, nil
		}
	}

	nowMs := time.Now().UTC().UnixMilli()
	if meta.hasTTL() {
		if err := purgeExpiredTx(ctx, tx, meta.TableName, nowMs); err != nil {
			return datastore.UpdateResult{}, err
		}
	}

	rows, err := queryMatchingRows(ctx, tx, meta, filter, nowMs)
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
			meta = c.backend.lookupMeta(c.name, stx)
			if meta == nil {
				return datastore.ErrNotFound
			}
		}

		nowMs := time.Now().UTC().UnixMilli()
		if meta.hasTTL() {
			if err := purgeExpiredTx(ctx, tx, meta.TableName, nowMs); err != nil {
				return err
			}
		}

		rows, err := queryMatchingRows(ctx, tx, meta, filter, nowMs)
		if err != nil {
			return err
		}
		sortStoredRows(rows, opts.Sort)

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
			meta = c.backend.lookupMeta(c.name, stx)
			if meta == nil {
				return datastore.ErrNotFound
			}
		}

		nowMs := time.Now().UTC().UnixMilli()
		if meta.hasTTL() {
			if err := purgeExpiredTx(ctx, tx, meta.TableName, nowMs); err != nil {
				return err
			}
		}

		rows, err := queryMatchingRows(ctx, tx, meta, filter, nowMs)
		if err != nil {
			return err
		}
		sortStoredRows(rows, opts.Sort)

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
		meta := c.backend.lookupMeta(c.name, stx)
		if meta == nil {
			return datastore.ErrNotFound
		}
		nowMs := time.Now().UTC().UnixMilli()
		if meta.hasTTL() {
			if err := purgeExpiredTx(ctx, tx, meta.TableName, nowMs); err != nil {
				return err
			}
		}
		rows, err := queryMatchingRows(ctx, tx, meta, filter, nowMs)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return datastore.ErrNotFound
		}
		sortStoredRows(rows, opts.Sort)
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
	meta := c.backend.lookupMeta(c.name, stx)
	if meta == nil {
		return 0, nil
	}
	nowMs := time.Now().UTC().UnixMilli()
	if meta.hasTTL() {
		if err := purgeExpiredTx(ctx, tx, meta.TableName, nowMs); err != nil {
			return 0, err
		}
	}
	rows, err := queryMatchingRows(ctx, tx, meta, filter, nowMs)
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
	meta := c.backend.lookupMeta(c.name, stx)
	if meta == nil {
		return 0, nil
	}
	nowMs := time.Now().UTC().UnixMilli()
	if meta.hasTTL() {
		if err := purgeExpiredTx(ctx, tx, meta.TableName, nowMs); err != nil {
			return 0, err
		}
	}
	if filter.IsEmpty() {
		stmt := fmt.Sprintf(`DELETE FROM %s`, quoteIdent(meta.TableName))
		res, err := tx.ExecContext(ctx, stmt)
		if err != nil {
			return 0, mapSQLiteErr(err)
		}
		n, err := res.RowsAffected()
		return n, err
	}
	rows, err := queryMatchingRows(ctx, tx, meta, filter, nowMs)
	if err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, nil
	}
	stmt := fmt.Sprintf(`DELETE FROM %s WHERE _id = ?`, quoteIdent(meta.TableName))
	for _, row := range rows {
		if _, err := tx.ExecContext(ctx, stmt, row.id); err != nil {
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
							opErr = purgeExpiredTx(ctx, tx, meta.TableName, time.Now().UTC().UnixMilli())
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
	if err := validateFilter(req.Match); err != nil {
		return err
	}
	if err := validateFilter(req.PostMatch); err != nil {
		return err
	}
	if err := validateFilter(req.Having); err != nil {
		return err
	}
	if req.UnwindPath != "" {
		if err := datastore.ValidateFieldPath(req.UnwindPath); err != nil {
			return err
		}
	}
	for _, gf := range req.GroupBy {
		if err := datastore.ValidateFieldPath(gf); err != nil {
			return err
		}
	}
	for _, m := range req.Metrics {
		if m.Func != datastore.AggCount && m.Field != "" {
			if err := datastore.ValidateFieldPath(m.Field); err != nil {
				return err
			}
		}
	}

	var docs []datastore.Document
	err := c.backend.withReadConn(ctx, c.owner, func(q sqlExecQuerier, stx *sqliteTx) error {
		meta := c.backend.lookupMeta(c.name, stx)
		if meta == nil {
			return nil
		}
		rows, err := queryMatchingRows(ctx, q, meta, req.Match, time.Now().UTC().UnixMilli())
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
	grouped, err := datastore.EvaluateGroupQuery(docs, req)
	if err != nil {
		return err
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
	stmt := fmt.Sprintf(`INSERT INTO %s (_id, _doc, _expires_at) VALUES (?, ?, ?)`, quoteIdent(meta.TableName))
	if _, err := tx.ExecContext(ctx, stmt, id, string(raw), exp); err != nil {
		return mapSQLiteErr(err)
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
	stmt := fmt.Sprintf(`UPDATE %s SET _id = ?, _doc = ?, _expires_at = ? WHERE _id = ?`, quoteIdent(meta.TableName))
	if _, err := tx.ExecContext(ctx, stmt, newID, string(raw), exp, oldID); err != nil {
		return mapSQLiteErr(err)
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

func queryMatchingRows(ctx context.Context, q sqlExecQuerier, meta *collectionMeta, filter datastore.Filter, nowMs int64) ([]storedRow, error) {
	var whereParts []string
	var args []any

	whereParts = append(whereParts, "(_expires_at IS NULL OR _expires_at > ?)")
	args = append(args, nowMs)

	if clause, pushArgs, ok := compilePushdownWhere(filter); ok && clause != "" {
		whereParts = append(whereParts, "("+clause+")")
		args = append(args, pushArgs...)
	}

	query := fmt.Sprintf(
		`SELECT _id, _doc FROM %s WHERE %s ORDER BY rowid ASC`,
		quoteIdent(meta.TableName),
		strings.Join(whereParts, " AND "),
	)

	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, mapSQLiteErr(err)
	}
	defer func() { _ = rows.Close() }() // read-only cursor; row iteration errors are checked via rows.Err()

	var matched []storedRow
	for rows.Next() {
		var id string
		var rawDoc string
		if err := rows.Scan(&id, &rawDoc); err != nil {
			return nil, err
		}
		doc, err := datastore.UnmarshalCanonicalJSON([]byte(rawDoc))
		if err != nil {
			return nil, err
		}
		ok, err := datastore.MatchFilter(doc, filter)
		if err != nil {
			return nil, err
		}
		if ok {
			matched = append(matched, storedRow{id: id, doc: doc})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return matched, nil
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
