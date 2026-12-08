package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
)

type memCollectionData struct {
	spec datastore.CollectionSpec
	docs map[string]datastore.Document
}

type memStore struct {
	mu          sync.Mutex
	owner       string
	storeID     string
	collections map[string]*memCollectionData
	sequences   map[string]int64
}

func newMemStore(owner, storeID string, schemas ...datastore.SchemaSpec) *memStore {
	m := &memStore{
		owner:       owner,
		storeID:     storeID,
		collections: map[string]*memCollectionData{},
		sequences:   map[string]int64{},
	}
	for _, sc := range schemas {
		for _, col := range sc.Collections {
			cp := col
			if cp.PrimaryKey == "" {
				cp.PrimaryKey = "_id"
			}
			cp.Indexes = slices.Clone(col.Indexes)
			m.collections[cp.Name] = &memCollectionData{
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

func (m *memStore) ensureColLocked(name string) *memCollectionData {
	col, ok := m.collections[name]
	if !ok {
		col = &memCollectionData{
			spec: datastore.CollectionSpec{Name: name, PrimaryKey: "_id"},
			docs: map[string]datastore.Document{},
		}
		m.collections[name] = col
	}
	return col
}

func (m *memStore) Owner() string        { return m.owner }
func (m *memStore) StoreID() string      { return m.storeID }
func (m *memStore) ActiveDriver() string { return "memory" }

func (m *memStore) Collection(name string) datastore.Collection {
	return &memCollection{store: m, name: name}
}

func (m *memStore) WithinTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	if err := m.checkCtx(ctx); err != nil {
		return err
	}
	return fn(transaction.WithOwner(ctx, m.owner))
}

func (m *memStore) DetachTx(ctx context.Context) context.Context {
	return transaction.DetachOwner(ctx)
}

func (m *memStore) NextSequence(ctx context.Context, key string, step int64) (int64, error) {
	if err := m.checkCtx(ctx); err != nil {
		return 0, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sequences[key] += step
	return m.sequences[key], nil
}

func (m *memStore) EnsureSequenceAtLeast(ctx context.Context, key string, floor int64) (int64, error) {
	if err := m.checkCtx(ctx); err != nil {
		return 0, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.sequences[key] < floor {
		m.sequences[key] = floor
	}
	return m.sequences[key], nil
}

func (m *memStore) Inspect(ctx context.Context, collection string) (datastore.CollectionStats, error) {
	if err := m.checkCtx(ctx); err != nil {
		return datastore.CollectionStats{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	col := m.ensureColLocked(collection)
	return datastore.CollectionStats{Name: collection, Count: int64(len(col.docs))}, nil
}

func (m *memStore) ListCollections(ctx context.Context) ([]string, error) {
	if err := m.checkCtx(ctx); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	names := make([]string, 0, len(m.collections))
	for k := range m.collections {
		names = append(names, k)
	}
	slices.Sort(names)
	return names, nil
}

func (m *memStore) ScanCollection(ctx context.Context, collection string, batchSize int, fn func(batch []datastore.RawDoc) error) error {
	if err := m.checkCtx(ctx); err != nil {
		return err
	}
	m.mu.Lock()
	col := m.ensureColLocked(collection)
	all := make([]datastore.RawDoc, 0, len(col.docs))
	for id, d := range col.docs {
		all = append(all, datastore.RawDoc{ID: id, Doc: datastore.CloneDoc(d)})
	}
	m.mu.Unlock()
	if batchSize <= 0 {
		batchSize = len(all)
	}
	for i := 0; i < len(all); i += batchSize {
		end := min(i+batchSize, len(all))
		if err := fn(all[i:end]); err != nil {
			return err
		}
	}
	return nil
}

func (m *memStore) UpsertRawBatch(ctx context.Context, collection string, batch []datastore.RawDoc) error {
	if err := m.checkCtx(ctx); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	col := m.ensureColLocked(collection)
	for _, r := range batch {
		doc := datastore.CloneDoc(r.Doc)
		id := r.ID
		if id == "" {
			id = datastore.EnsureDocID(doc, col.spec.PrimaryKey)
		}
		col.docs[id] = doc
	}
	return nil
}

func (m *memStore) Ping(ctx context.Context) error {
	return m.checkCtx(ctx)
}

func checkUniqueIndexesLocked(col *memCollectionData, candidateID string, candidate datastore.Document) error {
	for _, idx := range col.spec.Indexes {
		if !idx.Unique || len(idx.Keys) == 0 {
			continue
		}
		if !idx.PartialFilter.IsEmpty() {
			matched, err := datastore.MatchFilter(candidate, idx.PartialFilter)
			if err != nil {
				return err
			}
			if !matched {
				continue
			}
		}
		candKey := indexTupleKey(candidate, idx.Keys)
		for otherID, otherDoc := range col.docs {
			if otherID == candidateID {
				continue
			}
			if !idx.PartialFilter.IsEmpty() {
				matched, err := datastore.MatchFilter(otherDoc, idx.PartialFilter)
				if err != nil {
					return err
				}
				if !matched {
					continue
				}
			}
			if indexTupleKey(otherDoc, idx.Keys) == candKey {
				return datastore.ErrDuplicateKey
			}
		}
	}
	return nil
}

func indexTupleKey(doc datastore.Document, keys []datastore.IndexKey) string {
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

func (c *memCollection) InsertOne(ctx context.Context, doc any) error {
	if err := c.store.checkCtx(ctx); err != nil {
		return err
	}
	encoded, err := datastore.EncodeDoc(doc)
	if err != nil {
		return err
	}
	c.store.mu.Lock()
	defer c.store.mu.Unlock()
	col := c.store.ensureColLocked(c.name)
	id := datastore.EnsureDocID(encoded, col.spec.PrimaryKey)
	if _, exists := col.docs[id]; exists {
		return datastore.ErrDuplicateKey
	}
	if err := checkUniqueIndexesLocked(col, id, encoded); err != nil {
		return err
	}
	col.docs[id] = datastore.CloneDoc(encoded)
	return nil
}

func (c *memCollection) InsertMany(ctx context.Context, docs []any, ordered bool) error {
	for _, d := range docs {
		if err := c.InsertOne(ctx, d); err != nil {
			if ordered {
				return err
			}
		}
	}
	return nil
}

func (c *memCollection) matchedDocsLocked(col *memCollectionData, filter datastore.Filter, sortFields []datastore.SortField) ([]datastore.Document, error) {
	var matched []datastore.Document
	for _, d := range col.docs {
		ok, err := datastore.MatchFilter(d, filter)
		if err != nil {
			return nil, err
		}
		if ok {
			matched = append(matched, datastore.CloneDoc(d))
		}
	}
	datastore.SortDocs(matched, sortFields)
	return matched, nil
}

func (c *memCollection) FindOne(ctx context.Context, filter datastore.Filter, opts datastore.FindOneOptions, out any) error {
	if err := c.store.checkCtx(ctx); err != nil {
		return err
	}
	c.store.mu.Lock()
	col := c.store.ensureColLocked(c.name)
	matched, err := c.matchedDocsLocked(col, filter, opts.Sort)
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
	matched, err := c.matchedDocsLocked(col, filter, opts.Sort)
	c.store.mu.Unlock()
	if err != nil {
		return err
	}
	start := min(int(max(opts.Skip, 0)), len(matched))
	matched = matched[start:]
	if opts.Limit > 0 && int(opts.Limit) < len(matched) {
		matched = matched[:opts.Limit]
	}
	projected := make([]datastore.Document, len(matched))
	for i, d := range matched {
		projected[i] = datastore.ProjectDoc(d, opts.Projection)
	}
	return datastore.DecodeSlice(projected, outSlicePtr)
}

func (c *memCollection) Count(ctx context.Context, filter datastore.Filter) (int64, error) {
	if err := c.store.checkCtx(ctx); err != nil {
		return 0, err
	}
	c.store.mu.Lock()
	defer c.store.mu.Unlock()
	col := c.store.ensureColLocked(c.name)
	var count int64
	for _, d := range col.docs {
		ok, err := datastore.MatchFilter(d, filter)
		if err != nil {
			return 0, err
		}
		if ok {
			count++
		}
	}
	return count, nil
}

func (c *memCollection) UpdateOne(ctx context.Context, filter datastore.Filter, mutation datastore.Mutation, upsert bool) (datastore.UpdateResult, error) {
	if err := c.store.checkCtx(ctx); err != nil {
		return datastore.UpdateResult{}, err
	}
	c.store.mu.Lock()
	defer c.store.mu.Unlock()
	col := c.store.ensureColLocked(c.name)
	matched, err := c.matchedDocsLocked(col, filter, nil)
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
		if err := checkUniqueIndexesLocked(col, id, doc); err != nil {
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
	if err := checkUniqueIndexesLocked(col, id, target); err != nil {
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
	matched, err := c.matchedDocsLocked(col, filter, nil)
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
		if err := checkUniqueIndexesLocked(col, id, target); err != nil {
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

func (c *memCollection) ReplaceOne(ctx context.Context, filter datastore.Filter, doc any, upsert bool) (datastore.UpdateResult, error) {
	if err := c.store.checkCtx(ctx); err != nil {
		return datastore.UpdateResult{}, err
	}
	encoded, err := datastore.EncodeDoc(doc)
	if err != nil {
		return datastore.UpdateResult{}, err
	}
	c.store.mu.Lock()
	defer c.store.mu.Unlock()
	col := c.store.ensureColLocked(c.name)
	matched, err := c.matchedDocsLocked(col, filter, nil)
	if err != nil {
		return datastore.UpdateResult{}, err
	}
	if len(matched) == 0 {
		if !upsert {
			return datastore.UpdateResult{}, nil
		}
		id := datastore.EnsureDocID(encoded, col.spec.PrimaryKey)
		if err := checkUniqueIndexesLocked(col, id, encoded); err != nil {
			return datastore.UpdateResult{}, err
		}
		col.docs[id] = encoded
		return datastore.UpdateResult{Upserted: 1}, nil
	}
	oldID := datastore.EnsureDocID(matched[0], col.spec.PrimaryKey)
	encoded["_id"] = oldID
	if err := checkUniqueIndexesLocked(col, oldID, encoded); err != nil {
		return datastore.UpdateResult{}, err
	}
	col.docs[oldID] = encoded
	return datastore.UpdateResult{Matched: 1, Modified: 1}, nil
}

func (c *memCollection) FindOneAndUpdate(ctx context.Context, filter datastore.Filter, mutation datastore.Mutation, opts datastore.FindOneAndUpdateOptions, out any) error {
	if err := c.store.checkCtx(ctx); err != nil {
		return err
	}
	c.store.mu.Lock()
	defer c.store.mu.Unlock()
	col := c.store.ensureColLocked(c.name)
	matched, err := c.matchedDocsLocked(col, filter, opts.Sort)
	if err != nil {
		return err
	}
	if len(matched) == 0 {
		if !opts.Upsert {
			return datastore.ErrNotFound
		}
		doc := datastore.Document{}
		datastore.SeedUpsertFilter(doc, filter)
		if _, err := datastore.ApplyMutation(doc, mutation, true); err != nil {
			return err
		}
		id := datastore.EnsureDocID(doc, col.spec.PrimaryKey)
		if err := checkUniqueIndexesLocked(col, id, doc); err != nil {
			return err
		}
		col.docs[id] = datastore.CloneDoc(doc)
		if opts.ReturnAfter {
			return datastore.DecodeDoc(datastore.ProjectDoc(doc, opts.Projection), out)
		}
		return datastore.ErrNotFound
	}
	before := datastore.CloneDoc(matched[0])
	after := datastore.CloneDoc(matched[0])
	id := datastore.EnsureDocID(after, col.spec.PrimaryKey)
	if _, err := datastore.ApplyMutation(after, mutation, false); err != nil {
		return err
	}
	if err := checkUniqueIndexesLocked(col, id, after); err != nil {
		return err
	}
	col.docs[id] = datastore.CloneDoc(after)
	result := before
	if opts.ReturnAfter {
		result = after
	}
	return datastore.DecodeDoc(datastore.ProjectDoc(result, opts.Projection), out)
}

func (c *memCollection) FindOneAndReplace(ctx context.Context, filter datastore.Filter, doc any, opts datastore.FindOneAndUpdateOptions, out any) error {
	if err := c.store.checkCtx(ctx); err != nil {
		return err
	}
	encoded, err := datastore.EncodeDoc(doc)
	if err != nil {
		return err
	}
	c.store.mu.Lock()
	defer c.store.mu.Unlock()
	col := c.store.ensureColLocked(c.name)
	matched, err := c.matchedDocsLocked(col, filter, opts.Sort)
	if err != nil {
		return err
	}
	if len(matched) == 0 {
		return datastore.ErrNotFound
	}
	before := datastore.CloneDoc(matched[0])
	oldID := datastore.EnsureDocID(before, col.spec.PrimaryKey)
	encoded["_id"] = oldID
	if err := checkUniqueIndexesLocked(col, oldID, encoded); err != nil {
		return err
	}
	col.docs[oldID] = datastore.CloneDoc(encoded)
	result := before
	if opts.ReturnAfter {
		result = encoded
	}
	return datastore.DecodeDoc(datastore.ProjectDoc(result, opts.Projection), out)
}

func (c *memCollection) FindOneAndDelete(ctx context.Context, filter datastore.Filter, opts datastore.FindOneOptions, out any) error {
	if err := c.store.checkCtx(ctx); err != nil {
		return err
	}
	c.store.mu.Lock()
	defer c.store.mu.Unlock()
	col := c.store.ensureColLocked(c.name)
	matched, err := c.matchedDocsLocked(col, filter, opts.Sort)
	if err != nil {
		return err
	}
	if len(matched) == 0 {
		return datastore.ErrNotFound
	}
	id := datastore.EnsureDocID(matched[0], col.spec.PrimaryKey)
	delete(col.docs, id)
	return datastore.DecodeDoc(datastore.ProjectDoc(matched[0], opts.Projection), out)
}

func (c *memCollection) DeleteOne(ctx context.Context, filter datastore.Filter) (int64, error) {
	if err := c.store.checkCtx(ctx); err != nil {
		return 0, err
	}
	c.store.mu.Lock()
	defer c.store.mu.Unlock()
	col := c.store.ensureColLocked(c.name)
	matched, err := c.matchedDocsLocked(col, filter, nil)
	if err != nil {
		return 0, err
	}
	if len(matched) == 0 {
		return 0, nil
	}
	id := datastore.EnsureDocID(matched[0], col.spec.PrimaryKey)
	delete(col.docs, id)
	return 1, nil
}

func (c *memCollection) DeleteMany(ctx context.Context, filter datastore.Filter) (int64, error) {
	if err := c.store.checkCtx(ctx); err != nil {
		return 0, err
	}
	c.store.mu.Lock()
	defer c.store.mu.Unlock()
	col := c.store.ensureColLocked(c.name)
	matched, err := c.matchedDocsLocked(col, filter, nil)
	if err != nil {
		return 0, err
	}
	for _, d := range matched {
		id := datastore.EnsureDocID(d, col.spec.PrimaryKey)
		delete(col.docs, id)
	}
	return int64(len(matched)), nil
}

func (c *memCollection) BulkWrite(ctx context.Context, ops []datastore.BulkOp, ordered bool) (datastore.BulkResult, error) {
	return datastore.BulkResult{}, errors.New("bulk write not implemented in test mock")
}

func (c *memCollection) AggregateGroup(ctx context.Context, req datastore.GroupQuery, outSlicePtr any) error {
	if err := c.store.checkCtx(ctx); err != nil {
		return err
	}
	c.store.mu.Lock()
	col := c.store.ensureColLocked(c.name)
	all := make([]datastore.Document, 0, len(col.docs))
	for _, d := range col.docs {
		all = append(all, datastore.CloneDoc(d))
	}
	c.store.mu.Unlock()
	out, err := datastore.EvaluateGroupQuery(all, req)
	if err != nil {
		return err
	}
	return datastore.DecodeSlice(out, outSlicePtr)
}
