package worker_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
)

type memColData struct {
	spec datastore.CollectionSpec
	docs map[string]datastore.Document
}

type memStore struct {
	mu          sync.Mutex
	owner       string
	storeID     string
	collections map[string]*memColData
}

func newMemStore(owner, storeID string, schemas ...datastore.SchemaSpec) *memStore {
	m := &memStore{
		owner:       owner,
		storeID:     storeID,
		collections: map[string]*memColData{},
	}
	for _, sc := range schemas {
		for _, col := range sc.Collections {
			cp := col
			if cp.PrimaryKey == "" {
				cp.PrimaryKey = "_id"
			}
			cp.Indexes = slices.Clone(col.Indexes)
			m.collections[cp.Name] = &memColData{
				spec: cp,
				docs: map[string]datastore.Document{},
			}
		}
	}
	return m
}

func (m *memStore) checkCtx(ctx context.Context) error {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
		if active := transaction.OwnerFrom(ctx); active != "" && m.owner != "" && active != m.owner {
			return transaction.ErrCrossOwnerTransaction
		}
	}
	return nil
}

func (m *memStore) ensureColLocked(name string) *memColData {
	col, ok := m.collections[name]
	if !ok {
		col = &memColData{
			spec: datastore.CollectionSpec{Name: name, PrimaryKey: "_id"},
			docs: map[string]datastore.Document{},
		}
		m.collections[name] = col
	}
	return col
}

func (m *memStore) Owner() string                              { return m.owner }
func (m *memStore) StoreID() string                            { return m.storeID }
func (m *memStore) ActiveDriver() string                       { return "memory" }
func (m *memStore) Collection(name string) datastore.Collection { return &memCollection{store: m, name: name} }
func (m *memStore) DetachTx(ctx context.Context) context.Context {
	return transaction.DetachOwner(ctx)
}
func (m *memStore) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	if err := m.checkCtx(ctx); err != nil {
		return err
	}
	return fn(transaction.WithOwner(ctx, m.owner))
}
func (m *memStore) NextSequence(context.Context, string, int64) (int64, error) { return 0, nil }
func (m *memStore) EnsureSequenceAtLeast(_ context.Context, _ string, floor int64) (int64, error) {
	return floor, nil
}
func (m *memStore) Inspect(_ context.Context, name string) (datastore.CollectionStats, error) {
	return datastore.CollectionStats{Name: name}, nil
}
func (m *memStore) ListCollections(context.Context) ([]string, error) { return nil, nil }
func (m *memStore) ScanCollection(context.Context, string, int, func([]datastore.RawDoc) error) error {
	return nil
}
func (m *memStore) UpsertRawBatch(context.Context, string, []datastore.RawDoc) error { return nil }
func (m *memStore) Ping(ctx context.Context) error                                   { return m.checkCtx(ctx) }

func checkUniqueLocked(col *memColData, candID string, cand datastore.Document) error {
	for _, idx := range col.spec.Indexes {
		if !idx.Unique || len(idx.Keys) == 0 {
			continue
		}
		if !idx.PartialFilter.IsEmpty() {
			ok, err := datastore.MatchFilter(cand, idx.PartialFilter)
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
		}
		ck := tupleKey(cand, idx.Keys)
		for otherID, otherDoc := range col.docs {
			if otherID == candID {
				continue
			}
			if !idx.PartialFilter.IsEmpty() {
				ok, err := datastore.MatchFilter(otherDoc, idx.PartialFilter)
				if err != nil {
					return err
				}
				if !ok {
					continue
				}
			}
			if tupleKey(otherDoc, idx.Keys) == ck {
				return datastore.ErrDuplicateKey
			}
		}
	}
	return nil
}

func tupleKey(doc datastore.Document, keys []datastore.IndexKey) string {
	vals := make([]any, len(keys))
	for i, k := range keys {
		v, _ := datastore.ExtractPath(doc, k.Field)
		vals[i] = v
	}
	raw, _ := json.Marshal(vals)
	return string(raw)
}

type memCollection struct {
	store *memStore
	name  string
}

func (c *memCollection) Name() string { return c.name }

func (c *memCollection) matchedLocked(col *memColData, filter datastore.Filter, sortFields []datastore.SortField) ([]datastore.Document, error) {
	var out []datastore.Document
	for _, d := range col.docs {
		ok, err := datastore.MatchFilter(d, filter)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, datastore.CloneDoc(d))
		}
	}
	datastore.SortDocs(out, sortFields)
	return out, nil
}

func (c *memCollection) InsertOne(ctx context.Context, doc any) error {
	if err := c.store.checkCtx(ctx); err != nil {
		return err
	}
	enc, err := datastore.EncodeDoc(doc)
	if err != nil {
		return err
	}
	c.store.mu.Lock()
	defer c.store.mu.Unlock()
	col := c.store.ensureColLocked(c.name)
	id := datastore.EnsureDocID(enc, col.spec.PrimaryKey)
	if _, exists := col.docs[id]; exists {
		return datastore.ErrDuplicateKey
	}
	if err := checkUniqueLocked(col, id, enc); err != nil {
		return err
	}
	col.docs[id] = datastore.CloneDoc(enc)
	return nil
}

func (c *memCollection) InsertMany(ctx context.Context, docs []any, ordered bool) error {
	for _, d := range docs {
		if err := c.InsertOne(ctx, d); err != nil && ordered {
			return err
		}
	}
	return nil
}

func (c *memCollection) FindOne(ctx context.Context, filter datastore.Filter, opts datastore.FindOneOptions, out any) error {
	if err := c.store.checkCtx(ctx); err != nil {
		return err
	}
	c.store.mu.Lock()
	col := c.store.ensureColLocked(c.name)
	matched, err := c.matchedLocked(col, filter, opts.Sort)
	c.store.mu.Unlock()
	if err != nil {
		return err
	}
	if len(matched) == 0 {
		return datastore.ErrNotFound
	}
	return datastore.DecodeDoc(datastore.ProjectDoc(matched[0], opts.Projection), out)
}

func (c *memCollection) Find(ctx context.Context, filter datastore.Filter, opts datastore.FindOptions, outSlicePtr any) error {
	if err := c.store.checkCtx(ctx); err != nil {
		return err
	}
	c.store.mu.Lock()
	col := c.store.ensureColLocked(c.name)
	matched, err := c.matchedLocked(col, filter, opts.Sort)
	c.store.mu.Unlock()
	if err != nil {
		return err
	}
	start := min(int(max(opts.Skip, 0)), len(matched))
	matched = matched[start:]
	if opts.Limit > 0 && int(opts.Limit) < len(matched) {
		matched = matched[:opts.Limit]
	}
	return datastore.DecodeSlice(matched, outSlicePtr)
}

func (c *memCollection) Count(ctx context.Context, filter datastore.Filter) (int64, error) {
	if err := c.store.checkCtx(ctx); err != nil {
		return 0, err
	}
	c.store.mu.Lock()
	defer c.store.mu.Unlock()
	col := c.store.ensureColLocked(c.name)
	matched, err := c.matchedLocked(col, filter, nil)
	if err != nil {
		return 0, err
	}
	return int64(len(matched)), nil
}

func (c *memCollection) UpdateOne(ctx context.Context, filter datastore.Filter, mutation datastore.Mutation, upsert bool) (datastore.UpdateResult, error) {
	if err := c.store.checkCtx(ctx); err != nil {
		return datastore.UpdateResult{}, err
	}
	c.store.mu.Lock()
	defer c.store.mu.Unlock()
	col := c.store.ensureColLocked(c.name)
	matched, err := c.matchedLocked(col, filter, nil)
	if err != nil {
		return datastore.UpdateResult{}, err
	}
	if len(matched) == 0 {
		if !upsert {
			return datastore.UpdateResult{}, nil
		}
		doc := datastore.Document{}
		datastore.SeedUpsertFilter(doc, filter)
		if _, err := datastore.ApplyMutation(doc, mutation, true); err != nil {
			return datastore.UpdateResult{}, err
		}
		id := datastore.EnsureDocID(doc, col.spec.PrimaryKey)
		if err := checkUniqueLocked(col, id, doc); err != nil {
			return datastore.UpdateResult{}, err
		}
		col.docs[id] = doc
		return datastore.UpdateResult{Upserted: 1}, nil
	}
	target := matched[0]
	id := datastore.EnsureDocID(target, col.spec.PrimaryKey)
	changed, err := datastore.ApplyMutation(target, mutation, false)
	if err != nil {
		return datastore.UpdateResult{}, err
	}
	if err := checkUniqueLocked(col, id, target); err != nil {
		return datastore.UpdateResult{}, err
	}
	col.docs[id] = target
	res := datastore.UpdateResult{Matched: 1}
	if changed {
		res.Modified = 1
	}
	return res, nil
}

func (c *memCollection) UpdateMany(ctx context.Context, filter datastore.Filter, mutation datastore.Mutation) (datastore.UpdateResult, error) {
	if err := c.store.checkCtx(ctx); err != nil {
		return datastore.UpdateResult{}, err
	}
	c.store.mu.Lock()
	defer c.store.mu.Unlock()
	col := c.store.ensureColLocked(c.name)
	matched, err := c.matchedLocked(col, filter, nil)
	if err != nil {
		return datastore.UpdateResult{}, err
	}
	var res datastore.UpdateResult
	for _, target := range matched {
		id := datastore.EnsureDocID(target, col.spec.PrimaryKey)
		changed, err := datastore.ApplyMutation(target, mutation, false)
		if err != nil {
			return res, err
		}
		if err := checkUniqueLocked(col, id, target); err != nil {
			return res, err
		}
		col.docs[id] = target
		res.Matched++
		if changed {
			res.Modified++
		}
	}
	return res, nil
}

func (c *memCollection) ReplaceOne(context.Context, datastore.Filter, any, bool) (datastore.UpdateResult, error) {
	return datastore.UpdateResult{}, errors.New("not implemented")
}

func (c *memCollection) FindOneAndUpdate(ctx context.Context, filter datastore.Filter, mutation datastore.Mutation, opts datastore.FindOneAndUpdateOptions, out any) error {
	if err := c.store.checkCtx(ctx); err != nil {
		return err
	}
	c.store.mu.Lock()
	defer c.store.mu.Unlock()
	col := c.store.ensureColLocked(c.name)
	matched, err := c.matchedLocked(col, filter, opts.Sort)
	if err != nil {
		return err
	}
	if len(matched) == 0 {
		return datastore.ErrNotFound
	}
	before := datastore.CloneDoc(matched[0])
	after := datastore.CloneDoc(matched[0])
	id := datastore.EnsureDocID(after, col.spec.PrimaryKey)
	if _, err := datastore.ApplyMutation(after, mutation, false); err != nil {
		return err
	}
	if err := checkUniqueLocked(col, id, after); err != nil {
		return err
	}
	col.docs[id] = datastore.CloneDoc(after)
	res := before
	if opts.ReturnAfter {
		res = after
	}
	return datastore.DecodeDoc(datastore.ProjectDoc(res, opts.Projection), out)
}

func (c *memCollection) FindOneAndReplace(context.Context, datastore.Filter, any, datastore.FindOneAndUpdateOptions, any) error {
	return errors.New("not implemented")
}

func (c *memCollection) FindOneAndDelete(context.Context, datastore.Filter, datastore.FindOneOptions, any) error {
	return errors.New("not implemented")
}

func (c *memCollection) DeleteOne(context.Context, datastore.Filter) (int64, error) {
	return 0, errors.New("not implemented")
}

func (c *memCollection) DeleteMany(ctx context.Context, filter datastore.Filter) (int64, error) {
	if err := c.store.checkCtx(ctx); err != nil {
		return 0, err
	}
	c.store.mu.Lock()
	defer c.store.mu.Unlock()
	col := c.store.ensureColLocked(c.name)
	matched, err := c.matchedLocked(col, filter, nil)
	if err != nil {
		return 0, err
	}
	for _, d := range matched {
		delete(col.docs, datastore.EnsureDocID(d, col.spec.PrimaryKey))
	}
	return int64(len(matched)), nil
}

func (c *memCollection) BulkWrite(context.Context, []datastore.BulkOp, bool) (datastore.BulkResult, error) {
	return datastore.BulkResult{}, errors.New("not implemented")
}

func (c *memCollection) AggregateGroup(context.Context, datastore.GroupQuery, any) error {
	return errors.New("not implemented")
}
