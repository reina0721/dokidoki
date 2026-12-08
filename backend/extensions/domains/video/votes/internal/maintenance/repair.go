package maintenance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/api"
)

const repairDefinition = "votes.counters.v1:reconcile-video-votes-into-video-vote-counters"

func Repair(store datastore.Store) (port.Repair, error) {
	sum := sha256.Sum256([]byte(repairDefinition))
	def := hex.EncodeToString(sum[:])
	return port.NewRepair(
		"votes.counters",
		1,
		def,
		func(cp port.Checkpoint) bool { return cp.Phase == 0 || cp.Phase == 1 },
		func(ctx context.Context, cp port.Checkpoint, batch port.Batch) (port.Checkpoint, bool, error) {
			if store == nil {
				return cp, false, errors.New("votes datastore unavailable")
			}
			votes := store.Collection("video-votes")
			counters := store.Collection("video-vote-counters")
			lastID := string(cp.Token)
			now := time.Now().UnixMilli()

			reconcile := func(videoUUID string) error {
				up, err := votes.Count(ctx, datastore.And(
					datastore.Eq("videoUuid", videoUUID),
					datastore.Eq("direction", api.DirectionUp),
				))
				if err != nil {
					return err
				}
				down, err := votes.Count(ctx, datastore.And(
					datastore.Eq("videoUuid", videoUUID),
					datastore.Eq("direction", api.DirectionDown),
				))
				if err != nil {
					return err
				}
				var cur struct {
					Upvotes   int64 `store:"upvotes"`
					Downvotes int64 `store:"downvotes"`
				}
				err = counters.FindOne(ctx, datastore.Eq("_id", videoUUID), datastore.FindOneOptions{}, &cur)
				missing := errors.Is(err, datastore.ErrNotFound)
				if err != nil && !missing {
					return err
				}
				cp.Checked++
				if !missing && cur.Upvotes == up && cur.Downvotes == down {
					return nil
				}
				cp.Pending++
				if batch.Apply {
					_, err = counters.UpdateOne(
						ctx,
						datastore.Eq("_id", videoUUID),
						datastore.NewMutation().
							Set("upvotes", up).
							Set("downvotes", down).
							Set("updatedAt", now),
						true,
					)
					if err != nil {
						return err
					}
					cp.Changed++
				}
				return nil
			}

			if cp.Phase == 0 {
				var rows []struct {
					ID string `store:"_id"`
				}
				if err := votes.AggregateGroup(ctx, datastore.GroupQuery{
					Match:   datastore.And(datastore.Exists("videoUuid", true), datastore.Gt("videoUuid", lastID)),
					GroupBy: []string{"videoUuid"},
					Sort:    []datastore.SortField{datastore.Asc("videoUuid")},
					Limit:   int64(batch.Limit),
				}, &rows); err != nil {
					return cp, false, err
				}
				var ids []string
				for _, row := range rows {
					if row.ID != "" {
						ids = append(ids, row.ID)
					}
				}
				for _, id := range ids {
					if err := reconcile(id); err != nil {
						return cp, false, err
					}
					cp.Cursor++
					lastID = id
				}
				if len(ids) < batch.Limit {
					cp.Phase = 1
					cp.Token = nil
					return cp, false, nil
				}
				cp.Token = []byte(lastID)
				return cp, false, nil
			}

			var rows []struct {
				ID string `store:"_id"`
			}
			if err := counters.Find(
				ctx,
				datastore.Gt("_id", lastID),
				datastore.FindOptions{
					Projection: []string{"_id"},
					Sort:       []datastore.SortField{datastore.Asc("_id")},
					Limit:      int64(batch.Limit),
				},
				&rows,
			); err != nil {
				return cp, false, err
			}
			var ids []string
			for _, row := range rows {
				if row.ID != "" {
					ids = append(ids, row.ID)
				}
			}
			for _, id := range ids {
				if err := reconcile(id); err != nil {
					return cp, false, err
				}
				cp.Cursor++
				lastID = id
			}
			if len(ids) < batch.Limit {
				cp.Token = []byte(lastID)
				return cp, true, nil
			}
			cp.Token = []byte(lastID)
			return cp, false, nil
		},
	)
}
