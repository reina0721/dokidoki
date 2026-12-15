package coord

import (
	"context"
	"errors"
	"time"

	datastoreport "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
)

// txPin pins an active transaction to the exact poolGeneration that opened it
// while preserving the underlying driver's native transaction handle.
type txPin struct {
	owner        string
	slot         *scopeSlot
	gen          *poolGeneration
	hasNative    bool
	nativeHandle any
}

func (p *txPin) backendCtx(ctx context.Context) context.Context {
	if p.hasNative {
		return transaction.WithHandle(ctx, p.owner, p.nativeHandle)
	}
	return transaction.WithHandle(ctx, p.owner, nil)
}

type proxyStore struct {
	owner string
	slot  *scopeSlot
}

var _ datastoreport.Store = (*proxyStore)(nil)

func (s *proxyStore) Owner() string {
	return s.owner
}

func (s *proxyStore) StoreID() string {
	if g := s.slot.generation(); g != nil {
		return g.endpoint.ID
	}
	return ""
}

func (s *proxyStore) ActiveDriver() string {
	if g := s.slot.generation(); g != nil {
		return g.backend.DriverName()
	}
	return ""
}

func (s *proxyStore) Collection(name string) datastoreport.Collection {
	return &proxyCollection{
		store: s,
		name:  name,
	}
}

func (s *proxyStore) DetachTx(ctx context.Context) context.Context {
	return transaction.DetachOwner(ctx)
}

func (s *proxyStore) WithinTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	if fn == nil {
		return errors.New("datastore: missing transaction callback")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	handle, hasHandle, err := transaction.HandleFrom(ctx, s.owner)
	if err != nil {
		return err
	}
	if hasHandle {
		pin, ok := handle.(*txPin)
		if !ok || pin.slot != s.slot {
			return transaction.ErrCrossOwnerTransaction
		}
		// Re-entrant transaction for the same owner and scope reuses its pinned generation.
		return fn(ctx)
	}

	if err := s.slot.beginWrite(ctx); err != nil {
		return err
	}
	defer s.slot.endWrite()

	gen, err := s.slot.acquire()
	if err != nil {
		return err
	}
	defer gen.release()

	started := time.Now()
	txErr := gen.backend.WithinTx(ctx, s.owner, func(backendTxCtx context.Context) error {
		nativeHandle, hasNative, handleErr := transaction.HandleFrom(backendTxCtx, s.owner)
		if handleErr != nil {
			return handleErr
		}
		pin := &txPin{
			owner:        s.owner,
			slot:         s.slot,
			gen:          gen,
			hasNative:    hasNative,
			nativeHandle: nativeHandle,
		}
		txCtx := transaction.WithHandle(backendTxCtx, s.owner, pin)
		return fn(txCtx)
	})
	s.recordPrimary(gen.endpoint, time.Since(started), txErr, true)
	return txErr
}

func (s *proxyStore) nowMs() int64 {
	if s.slot != nil && s.slot.coord != nil {
		return s.slot.coord.now().UnixMilli()
	}
	return time.Now().UTC().UnixMilli()
}

func (s *proxyStore) recordPrimary(ep storageport.Endpoint, elapsed time.Duration, err error, isWrite bool) {
	nowMs := s.nowMs()
	if isWrite && err == nil && s.slot != nil {
		s.slot.lastWriteMs.Store(nowMs)
	}
	if s.slot != nil && s.slot.coord != nil && s.slot.coord.health != nil {
		s.slot.coord.health.record(ep, elapsed, err, nowMs, false)
	}
}

func (s *proxyStore) pickReadBackend(ctx context.Context, gen *poolGeneration, forcePrimary bool) (datastoreport.Backend, storageport.Endpoint, bool) {
	if forcePrimary || len(gen.replicas) == 0 || s.slot == nil || s.slot.coord == nil || s.slot.coord.health == nil {
		return gen.backend, gen.endpoint, false
	}
	if _, inTx, _ := transaction.HandleFrom(ctx, s.owner); inTx {
		return gen.backend, gen.endpoint, false
	}
	nowMs := s.nowMs()
	if lastW := s.slot.lastWriteMs.Load(); lastW > 0 && nowMs-lastW <= causalStickinessWindowMs {
		return gen.backend, gen.endpoint, false
	}
	if rep, ok := s.slot.coord.health.pickReplica(gen.replicas, nowMs); ok {
		return rep.backend, rep.endpoint, true
	}
	return gen.backend, gen.endpoint, false
}

func (s *proxyStore) acquireOp(ctx context.Context, isWrite bool) (*poolGeneration, context.Context, func(), error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, nil, err
	}

	handle, hasHandle, err := transaction.HandleFrom(ctx, s.owner)
	if err != nil {
		return nil, nil, nil, err
	}
	if hasHandle {
		pin, ok := handle.(*txPin)
		if !ok || pin.slot != s.slot {
			return nil, nil, nil, transaction.ErrCrossOwnerTransaction
		}
		// Operations inside an active transaction execute on its pinned generation
		// and are already covered by the enclosing WithinTx write barrier.
		return pin.gen, pin.backendCtx(ctx), func() {}, nil
	}

	if isWrite {
		if err := s.slot.beginWrite(ctx); err != nil {
			return nil, nil, nil, err
		}
	}
	gen, err := s.slot.acquire()
	if err != nil {
		if isWrite {
			s.slot.endWrite()
		}
		return nil, nil, nil, err
	}
	release := func() {
		gen.release()
		if isWrite {
			s.slot.lastWriteMs.Store(s.nowMs())
			s.slot.endWrite()
		}
	}
	return gen, ctx, release, nil
}

func (s *proxyStore) NextSequence(ctx context.Context, key string, step int64) (int64, error) {
	gen, opCtx, release, err := s.acquireOp(ctx, true)
	if err != nil {
		return 0, err
	}
	defer release()
	return gen.backend.NextSequence(opCtx, s.owner, key, step)
}

func (s *proxyStore) EnsureSequenceAtLeast(ctx context.Context, key string, floor int64) (int64, error) {
	gen, opCtx, release, err := s.acquireOp(ctx, true)
	if err != nil {
		return 0, err
	}
	defer release()
	return gen.backend.EnsureSequenceAtLeast(opCtx, s.owner, key, floor)
}

func (s *proxyStore) Inspect(ctx context.Context, collection string) (datastoreport.CollectionStats, error) {
	gen, opCtx, release, err := s.acquireOp(ctx, false)
	if err != nil {
		return datastoreport.CollectionStats{}, err
	}
	defer release()
	return gen.backend.Inspect(opCtx, collection)
}

func (s *proxyStore) ListCollections(ctx context.Context) ([]string, error) {
	gen, opCtx, release, err := s.acquireOp(ctx, false)
	if err != nil {
		return nil, err
	}
	defer release()
	return gen.backend.ListCollections(opCtx)
}

func (s *proxyStore) ScanCollection(ctx context.Context, collection string, batchSize int, fn func(batch []datastoreport.RawDoc) error) error {
	gen, opCtx, release, err := s.acquireOp(ctx, false)
	if err != nil {
		return err
	}
	defer release()
	return gen.backend.ScanCollection(opCtx, collection, batchSize, fn)
}

func (s *proxyStore) UpsertRawBatch(ctx context.Context, collection string, batch []datastoreport.RawDoc) error {
	gen, opCtx, release, err := s.acquireOp(ctx, true)
	if err != nil {
		return err
	}
	defer release()
	return gen.backend.UpsertRawBatch(opCtx, collection, batch)
}

func (s *proxyStore) Ping(ctx context.Context) error {
	gen, opCtx, release, err := s.acquireOp(ctx, false)
	if err != nil {
		return err
	}
	defer release()
	return gen.backend.Ping(opCtx)
}

type proxyCollection struct {
	store *proxyStore
	name  string
}

var _ datastoreport.Collection = (*proxyCollection)(nil)

func (c *proxyCollection) Name() string {
	return c.name
}

func (c *proxyCollection) InsertOne(ctx context.Context, doc any) error {
	gen, opCtx, release, err := c.store.acquireOp(ctx, true)
	if err != nil {
		return err
	}
	defer release()
	return gen.backend.Collection(c.store.owner, c.name).InsertOne(opCtx, doc)
}

func (c *proxyCollection) InsertMany(ctx context.Context, docs []any, ordered bool) error {
	gen, opCtx, release, err := c.store.acquireOp(ctx, true)
	if err != nil {
		return err
	}
	defer release()
	return gen.backend.Collection(c.store.owner, c.name).InsertMany(opCtx, docs, ordered)
}

func (c *proxyCollection) FindOne(ctx context.Context, filter datastoreport.Filter, opts datastoreport.FindOneOptions, out any) error {
	gen, opCtx, release, err := c.store.acquireOp(ctx, false)
	if err != nil {
		return err
	}
	defer release()

	b, ep, isReplica := c.store.pickReadBackend(ctx, gen, opts.ReadPrimary)
	started := time.Now()
	opErr := b.Collection(c.store.owner, c.name).FindOne(opCtx, filter, opts, out)
	if isReplica {
		c.store.slot.coord.health.record(ep, time.Since(started), opErr, c.store.nowMs(), true)
		if opErr != nil && !errors.Is(opErr, datastoreport.ErrNotFound) {
			started = time.Now()
			opErr = gen.backend.Collection(c.store.owner, c.name).FindOne(opCtx, filter, opts, out)
			c.store.recordPrimary(gen.endpoint, time.Since(started), opErr, false)
		}
		return opErr
	}
	c.store.recordPrimary(ep, time.Since(started), opErr, false)
	return opErr
}

func (c *proxyCollection) Find(ctx context.Context, filter datastoreport.Filter, opts datastoreport.FindOptions, outSlicePtr any) error {
	gen, opCtx, release, err := c.store.acquireOp(ctx, false)
	if err != nil {
		return err
	}
	defer release()

	b, ep, isReplica := c.store.pickReadBackend(ctx, gen, opts.ReadPrimary)
	started := time.Now()
	opErr := b.Collection(c.store.owner, c.name).Find(opCtx, filter, opts, outSlicePtr)
	if isReplica {
		c.store.slot.coord.health.record(ep, time.Since(started), opErr, c.store.nowMs(), true)
		if opErr != nil && !errors.Is(opErr, datastoreport.ErrNotFound) {
			started = time.Now()
			opErr = gen.backend.Collection(c.store.owner, c.name).Find(opCtx, filter, opts, outSlicePtr)
			c.store.recordPrimary(gen.endpoint, time.Since(started), opErr, false)
		}
		return opErr
	}
	c.store.recordPrimary(ep, time.Since(started), opErr, false)
	return opErr
}

func (c *proxyCollection) Count(ctx context.Context, filter datastoreport.Filter) (int64, error) {
	gen, opCtx, release, err := c.store.acquireOp(ctx, false)
	if err != nil {
		return 0, err
	}
	defer release()

	b, ep, isReplica := c.store.pickReadBackend(ctx, gen, false)
	started := time.Now()
	n, opErr := b.Collection(c.store.owner, c.name).Count(opCtx, filter)
	if isReplica {
		c.store.slot.coord.health.record(ep, time.Since(started), opErr, c.store.nowMs(), true)
		if opErr != nil {
			started = time.Now()
			n, opErr = gen.backend.Collection(c.store.owner, c.name).Count(opCtx, filter)
			c.store.recordPrimary(gen.endpoint, time.Since(started), opErr, false)
		}
		return n, opErr
	}
	c.store.recordPrimary(ep, time.Since(started), opErr, false)
	return n, opErr
}

func (c *proxyCollection) UpdateOne(ctx context.Context, filter datastoreport.Filter, mutation datastoreport.Mutation, upsert bool) (datastoreport.UpdateResult, error) {
	gen, opCtx, release, err := c.store.acquireOp(ctx, true)
	if err != nil {
		return datastoreport.UpdateResult{}, err
	}
	defer release()
	return gen.backend.Collection(c.store.owner, c.name).UpdateOne(opCtx, filter, mutation, upsert)
}

func (c *proxyCollection) UpdateMany(ctx context.Context, filter datastoreport.Filter, mutation datastoreport.Mutation) (datastoreport.UpdateResult, error) {
	gen, opCtx, release, err := c.store.acquireOp(ctx, true)
	if err != nil {
		return datastoreport.UpdateResult{}, err
	}
	defer release()
	return gen.backend.Collection(c.store.owner, c.name).UpdateMany(opCtx, filter, mutation)
}

func (c *proxyCollection) ReplaceOne(ctx context.Context, filter datastoreport.Filter, doc any, upsert bool) (datastoreport.UpdateResult, error) {
	gen, opCtx, release, err := c.store.acquireOp(ctx, true)
	if err != nil {
		return datastoreport.UpdateResult{}, err
	}
	defer release()
	return gen.backend.Collection(c.store.owner, c.name).ReplaceOne(opCtx, filter, doc, upsert)
}

func (c *proxyCollection) FindOneAndUpdate(ctx context.Context, filter datastoreport.Filter, mutation datastoreport.Mutation, opts datastoreport.FindOneAndUpdateOptions, out any) error {
	gen, opCtx, release, err := c.store.acquireOp(ctx, true)
	if err != nil {
		return err
	}
	defer release()
	return gen.backend.Collection(c.store.owner, c.name).FindOneAndUpdate(opCtx, filter, mutation, opts, out)
}

func (c *proxyCollection) FindOneAndReplace(ctx context.Context, filter datastoreport.Filter, doc any, opts datastoreport.FindOneAndUpdateOptions, out any) error {
	gen, opCtx, release, err := c.store.acquireOp(ctx, true)
	if err != nil {
		return err
	}
	defer release()
	return gen.backend.Collection(c.store.owner, c.name).FindOneAndReplace(opCtx, filter, doc, opts, out)
}

func (c *proxyCollection) FindOneAndDelete(ctx context.Context, filter datastoreport.Filter, opts datastoreport.FindOneOptions, out any) error {
	gen, opCtx, release, err := c.store.acquireOp(ctx, true)
	if err != nil {
		return err
	}
	defer release()
	return gen.backend.Collection(c.store.owner, c.name).FindOneAndDelete(opCtx, filter, opts, out)
}

func (c *proxyCollection) DeleteOne(ctx context.Context, filter datastoreport.Filter) (int64, error) {
	gen, opCtx, release, err := c.store.acquireOp(ctx, true)
	if err != nil {
		return 0, err
	}
	defer release()
	return gen.backend.Collection(c.store.owner, c.name).DeleteOne(opCtx, filter)
}

func (c *proxyCollection) DeleteMany(ctx context.Context, filter datastoreport.Filter) (int64, error) {
	gen, opCtx, release, err := c.store.acquireOp(ctx, true)
	if err != nil {
		return 0, err
	}
	defer release()
	return gen.backend.Collection(c.store.owner, c.name).DeleteMany(opCtx, filter)
}

func (c *proxyCollection) BulkWrite(ctx context.Context, ops []datastoreport.BulkOp, ordered bool) (datastoreport.BulkResult, error) {
	gen, opCtx, release, err := c.store.acquireOp(ctx, true)
	if err != nil {
		return datastoreport.BulkResult{}, err
	}
	defer release()
	return gen.backend.Collection(c.store.owner, c.name).BulkWrite(opCtx, ops, ordered)
}

func (c *proxyCollection) AggregateGroup(ctx context.Context, req datastoreport.GroupQuery, outSlicePtr any) error {
	gen, opCtx, release, err := c.store.acquireOp(ctx, false)
	if err != nil {
		return err
	}
	defer release()
	return gen.backend.Collection(c.store.owner, c.name).AggregateGroup(opCtx, req, outSlicePtr)
}
