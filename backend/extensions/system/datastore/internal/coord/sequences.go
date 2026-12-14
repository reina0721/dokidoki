package coord

import (
	"context"
	"fmt"
	"slices"
	"strings"

	datastoreport "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

func scanSequences(ctx context.Context, b datastoreport.Backend, owner string, names []string, fn func(string, int64) error) error {
	scanner, ok := b.(datastoreport.SequenceScanner)
	if !ok {
		return fmt.Errorf("scan sequences for %q: %w", owner, datastoreport.ErrNotSupported)
	}
	return scanner.ScanSequences(ctx, owner, func(key string, value int64) error {
		for _, name := range names {
			if key == name || strings.HasSuffix(name, ":") && strings.HasPrefix(key, name) {
				return fn(key, value)
			}
		}
		return nil
	})
}

func (plan migrationPlan) recoverSequences(ctx context.Context, c *Coordinator, src, dst datastoreport.Backend) error {
	for owner, names := range plan.sequences {
		err := scanSequences(ctx, src, owner, names, func(key string, value int64) error {
			got, err := dst.EnsureSequenceAtLeast(ctx, owner, key, value)
			if err != nil {
				return err
			}
			if got < value {
				return fmt.Errorf("sequence high-water mark mismatch for %q", owner)
			}
			return nil
		})
		if err != nil {
			return fmt.Errorf("restore sequences for %q: %w", owner, err)
		}
	}
	return c.seedBackend(ctx, dst, plan.slots)
}

// Seed callbacks use a private proxy pinned to the unpublished destination.
// Borrowing the generation leaves ownership of the backend with the caller.
func (c *Coordinator) seedBackend(ctx context.Context, b datastoreport.Backend, slots []*scopeSlot) error {
	ep := storageport.Endpoint{ID: b.EndpointID()}
	gen := newPoolGeneration(0, storageport.ResolvedPool{PoolID: ep.ID, Primary: ep}, b, nil)
	defer gen.startDrain()
	for _, sc := range c.schemaList() {
		if sc.Spec.Seed == nil {
			continue
		}
		owner := scopeOwner(sc.Scope)
		if !slices.ContainsFunc(slots, func(s *scopeSlot) bool { return s.owner == owner }) {
			continue
		}
		slot := newScopeSlot(sc.Scope, owner)
		slot.active.Store(gen)
		if err := sc.Spec.Seed(ctx, slot.proxy); err != nil {
			return fmt.Errorf("seed %q: %w", sc.Spec.ID, err)
		}
	}
	return nil
}
