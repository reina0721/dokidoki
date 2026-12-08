package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

type ViewFlusher struct {
	Store datastore.Store
}

func (f ViewFlusher) FlushDeltas(ctx context.Context, deltas map[string]int64) error {
	if len(deltas) == 0 {
		return nil
	}
	if f.Store == nil {
		return errors.New("videos datastore unavailable")
	}
	ops := make([]datastore.BulkOp, 0, len(deltas))
	for videoUUID, delta := range deltas {
		if videoUUID == "" || delta <= 0 {
			continue
		}
		ops = append(ops, datastore.BulkOp{
			Kind:     datastore.BulkUpdateOne,
			Filter:   datastore.Eq("videoUuid", videoUUID),
			Mutation: datastore.NewMutation().Inc("watchedCount", delta),
		})
	}
	if len(ops) == 0 {
		return nil
	}
	_, err := f.Store.Collection("videos").BulkWrite(ctx, ops, false)
	return err
}
