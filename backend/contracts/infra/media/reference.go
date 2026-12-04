// Package media describes bounded observations shared by the asset journal and independent
// business writers. Readers pass locator fingerprints to the inventory, never signed URLs.
package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
)

type Use struct{ Entity, Slot, Fingerprint string }

// Offset is the zero-based ordinal of the first emitted slot in one owner's complete scan.
type Page struct {
	Offset uint64
	Uses   []Use
}
type Visit func(Page) error

type Reader interface {
	AssetUses(context.Context, int, Visit) error
}

// Source binds one owning domain's asset-use reader into the multi-provider assets.uses@1 slot.
type Source struct {
	ID     string
	Reader Reader
}

func (s Source) Identity() string { return s.ID }

type SourceSink interface {
	AddSource(Source) error
}

const MaxPage = 128

// ReadPages bounds memory while a native cursor remains open. The consumer processes
// each slice synchronously before this method reuses its backing array.
func ReadPages(ctx context.Context, limit int, visit Visit, scan func(func(Use) error) error) error {
	if limit < 1 || limit > MaxPage || visit == nil {
		return errors.New("invalid asset inventory page")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	var next uint64
	items := make([]Use, 0, limit)
	flush := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if len(items) == 0 {
			return nil
		}
		if err := visit(Page{Offset: next, Uses: items}); err != nil {
			return err
		}
		next += uint64(len(items))
		clear(items)
		items = items[:0]
		return nil
	}
	err := scan(func(u Use) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		items = append(items, u)
		if len(items) == limit {
			return flush()
		}
		return nil
	})
	if err != nil {
		return err
	}
	return flush()
}

func Fingerprint(value string) string {
	h := sha256.Sum256([]byte(value))
	return hex.EncodeToString(h[:])
}
