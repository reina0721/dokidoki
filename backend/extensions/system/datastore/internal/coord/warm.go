package coord

import (
	"context"
	"fmt"
	"maps"
	"slices"

	datastoreport "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

type warmBinding struct {
	slot   *scopeSlot
	poolID string
	name   string
}

type warmBatch struct {
	coord     *Coordinator
	top       storageport.Topology
	bindings  []warmBinding
	next      map[string]*poolGeneration
	opened    []*poolGeneration
	retired   []*poolGeneration
	committed bool
}

// Legacy routers only deliver post-publication notifications.
func (c *Coordinator) onTopologyChanged(next storageport.Topology) {
	prepared, err := c.prepareTopology(c.swapCtx, next)
	if err != nil {
		c.logWarn("datastore topology warmup failed", "error", err)
		return
	}
	prepared.Commit()
	prepared.Release()
}

// prepareTopology serializes candidate ownership through persistence while
// keeping the active pools open to reads and in-flight transactions.
func (c *Coordinator) prepareTopology(ctx context.Context, top storageport.Topology) (storageport.PreparedTopology, error) {
	c.swapMu.Lock()
	if !c.initialized.Load() || c.quiescing.Load() || c.admissionStopped.Load() {
		c.swapMu.Unlock()
		return storageport.PreparedTopology{}, datastoreport.ErrUnavailable
	}
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(c.swapCtx, cancel)
	defer func() { stop(); cancel() }()
	batch := &warmBatch{coord: c, next: map[string]*poolGeneration{}}
	if err := batch.prepare(ctx, top); err != nil {
		batch.release()
		return storageport.PreparedTopology{}, err
	}
	return storageport.PreparedTopology{Commit: batch.commit, Release: batch.release}, nil
}

func (b *warmBatch) prepare(ctx context.Context, top storageport.Topology) error {
	b.top = top.Clone()
	c := b.coord
	c.mu.RLock()
	slots := make([]*scopeSlot, 0, len(c.slots))
	for _, owner := range slices.Sorted(maps.Keys(c.slots)) {
		slots = append(slots, c.slots[owner])
	}
	active := maps.Clone(c.activeByStore)
	c.mu.RUnlock()
	targets := map[string][]*scopeSlot{}
	targetPools := map[string]storageport.ResolvedPool{}
	for _, slot := range slots {
		rp, name, err := resolveScopePool(top, slot.snapshotScope())
		if err != nil {
			slot.recordSwapError(err, c.now().UnixMilli())
			return fmt.Errorf("resolve datastore scope %q: %w", slot.owner, err)
		}
		b.bindings = append(b.bindings, warmBinding{slot, rp.PoolID, name})
		if cur := slot.active.Load(); cur != nil && resolvedPoolEqual(cur.poolSpec, rp) {
			b.next[rp.PoolID] = cur
			continue
		}
		targets[rp.PoolID] = append(targets[rp.PoolID], slot)
		targetPools[rp.PoolID] = rp
	}
	for _, id := range slices.Sorted(maps.Keys(targets)) {
		rp := targetPools[id]
		members := targets[id]
		warmCtx, cancel := c.warmupContext(ctx, rp.Primary)
		gen, err := c.ensureGenerationLocked(warmCtx, rp, members)
		if err == nil {
			if gen != active[id] {
				b.opened = append(b.opened, gen)
			}
			err = c.seedBackend(warmCtx, gen.backend, members)
		}
		if err == nil {
			err = warmCtx.Err()
		}
		cancel()
		if err != nil {
			for _, slot := range members {
				slot.recordSwapError(err, c.now().UnixMilli())
			}
			return fmt.Errorf("warm datastore %q: %w", id, err)
		}
		b.next[id] = gen
	}
	return ctx.Err()
}

// commit holds the admission gate until the router publishes the same version.
func (b *warmBatch) commit() {
	c := b.coord
	now := c.now().UnixMilli()
	c.mu.Lock()
	for _, item := range b.bindings {
		slot := item.slot
		next := b.next[item.poolID]
		old := slot.active.Swap(next)
		if old != next {
			slot.recordSwapSuccess(item.name, now)
		} else {
			slot.mu.Lock()
			slot.slotName = item.name
			slot.mu.Unlock()
		}
		if old != nil && b.next[old.poolSpec.PoolID] != old {
			slot.addDraining(old.gen)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(c.activeByStore)) {
		old := c.activeByStore[id]
		if b.next[id] == old {
			continue
		}
		b.retired = append(b.retired, old)
		c.drainingGens[old.gen] = old
		old.startDrain()
	}
	c.activeByStore = b.next
	b.committed = true
	c.health.syncTopology(b.top, now)
}

func (b *warmBatch) release() {
	c := b.coord
	defer c.swapMu.Unlock()
	if !b.committed {
		for _, gen := range b.opened {
			closeCtx, cancel := context.WithTimeout(context.Background(), c.closeTimeout)
			if err := gen.closeBackend(closeCtx); err != nil {
				c.logWarn("close abandoned datastore candidate", "storeId", gen.endpoint.ID, "error", err)
			}
			cancel()
		}
		return
	}
	c.mu.Unlock()
	for _, item := range b.bindings {
		item.slot.wakeFreezeWaiters()
	}
	for _, gen := range b.retired {
		c.drainWG.Add(1)
		go func() {
			defer c.drainWG.Done()
			c.drainAndCloseGeneration(gen)
		}()
	}
}
