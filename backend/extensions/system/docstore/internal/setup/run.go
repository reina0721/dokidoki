// Package setup validates and orders passive document-store preparations before initialization.
package setup

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Entry = docconn.Preparation

// ScopedEntry binds a preparation descriptor to its submitting extension's ConsumerScope.
type ScopedEntry struct {
	Scope spi.ConsumerScope
	Entry Entry
}

// Collection is populated synchronously by the generated binding, then frozen during Init.
type Collection struct {
	mu      sync.Mutex
	entries []ScopedEntry
	sealed  bool
}

func (c *Collection) AddSetup(item Entry) error {
	return c.AddScopedSetup(spi.ConsumerScope{}, item)
}

func (c *Collection) AddScopedSetup(scope spi.ConsumerScope, item Entry) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sealed {
		return fmt.Errorf("document setup collection is sealed")
	}
	if strings.TrimSpace(item.ID) == "" || item.Ensure == nil {
		return fmt.Errorf("document setup %q requires an ID and an Ensure function", item.ID)
	}
	for _, old := range c.entries {
		if old.Entry.ID == item.ID {
			return fmt.Errorf("duplicate document setup ID %q", item.ID)
		}
		if old.Entry.Order == item.Order && old.Entry.Suborder == item.Suborder {
			return fmt.Errorf("document setups %q and %q share order %d", min(old.Entry.ID, item.ID), max(old.Entry.ID, item.ID), item.Order)
		}
	}
	c.entries = append(c.entries, ScopedEntry{Scope: scope, Entry: item})
	return nil
}

func (c *Collection) Freeze() []Entry {
	scoped := c.FreezeScoped()
	out := make([]Entry, len(scoped))
	for i, s := range scoped {
		out[i] = s.Entry
	}
	return out
}

func (c *Collection) FreezeScoped() []ScopedEntry {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sealed = true
	ordered := slices.Clone(c.entries)
	slices.SortFunc(ordered, func(a, b ScopedEntry) int {
		return cmp.Or(cmp.Compare(a.Entry.Order, b.Entry.Order), cmp.Compare(a.Entry.Suborder, b.Entry.Suborder))
	})
	return ordered
}

func Run(ctx context.Context, db *mongo.Database, entries []Entry) error {
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("document setup %q: %w", entry.ID, err)
		}
		if err := ensure(ctx, "", "", db, entry); err != nil {
			return fmt.Errorf("document setup %q: %w", entry.ID, err)
		}
	}
	return ctx.Err()
}

func RunScoped(ctx context.Context, owner, storeID string, db *mongo.Database, entries []Entry) error {
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("document setup %q: %w", entry.ID, err)
		}
		if err := ensure(ctx, owner, storeID, db, entry); err != nil {
			return fmt.Errorf("document setup %q on %q: %w", entry.ID, storeID, err)
		}
	}
	return ctx.Err()
}

func ensure(ctx context.Context, owner, storeID string, db *mongo.Database, entry Entry) error {
	var candidate atomic.Pointer[mongo.Database]
	candidate.Store(db)
	defer candidate.Store(nil)
	return entry.Ensure(ctx, docconn.NewScoped(owner, storeID, candidate.Load))
}
