// Package store implements engine-agnostic datastore persistence, transactions,
// search fallback, asset reference inventory, and account lifecycle hooks for
// domains.cocreate.
package store

import (
	"context"
	"io"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/api"
)

// AssetReferences structurally matches assets.references@1 without cross-leaf Go imports.
type AssetReferences interface {
	Attach(ctx context.Context, owner, purpose, entity, slot, name string) error
	Mark(ctx context.Context, entity, stage string) error
	Detach(ctx context.Context, owner, purpose, entity, slot string) error
}

// CocreateStore implements api.Store over the ten collections owned by domains.cocreate.
type CocreateStore struct {
	Store      datastore.Store
	Clock      clock.Source
	Random     io.Reader
	References AssetReferences
}

func (s *CocreateStore) store() (datastore.Store, error) {
	if s == nil || s.Store == nil {
		return nil, api.ErrStorageUnavailable
	}
	return s.Store, nil
}

func (s *CocreateStore) nowMillis(explicit int64) int64 {
	if explicit > 0 {
		return explicit
	}
	return clock.Now(s.Clock).UTC().UnixMilli()
}

func (s *CocreateStore) newUUID(nowMillis int64) (string, error) {
	return entropy.UUIDv7At(entropy.Reader(s.Random), time.UnixMilli(nowMillis))
}

func mapAssetRefError(err error) error {
	if err == nil {
		return nil
	}
	if strings.Contains(strings.ToLower(err.Error()), "ownership mismatch") {
		return api.ErrAssetOwnershipMismatch
	}
	return err
}

func (s *CocreateStore) attachPollOptionImages(ctx context.Context, owner, pollID string, opts []api.PollOption) ([]string, error) {
	if s.References == nil {
		return nil, nil
	}
	entity := "poll/" + pollID
	attachedSlots := make([]string, 0, len(opts))
	for _, opt := range opts {
		if opt.ImageKey == "" {
			continue
		}
		slot := "option/" + opt.OptionID
		if err := s.References.Attach(ctx, owner, api.PurposePollImage, entity, slot, opt.ImageKey); err != nil {
			s.detachPollOptionImages(ctx, owner, pollID, attachedSlots)
			return nil, mapAssetRefError(err)
		}
		attachedSlots = append(attachedSlots, slot)
	}
	return attachedSlots, nil
}

func (s *CocreateStore) detachPollOptionImages(ctx context.Context, owner, pollID string, slots []string) {
	if s.References == nil || len(slots) == 0 {
		return
	}
	entity := "poll/" + pollID
	for _, slot := range slots {
		// Compensation detach best-effort after failed write; orphan sweeps handle residual entries.
		_ = s.References.Detach(ctx, owner, api.PurposePollImage, entity, slot)
	}
}
