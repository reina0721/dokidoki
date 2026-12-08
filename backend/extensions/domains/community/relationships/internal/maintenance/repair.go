package maintenance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
)

const repairDefinition = "relationships.counters.v1:reconcile-followings-into-relationship-counters"

func Repair(ds datastore.Store) (port.Repair, error) {
	sum := sha256.Sum256([]byte(repairDefinition))
	def := hex.EncodeToString(sum[:])
	return port.NewRepair(
		"relationships.counters",
		1,
		def,
		func(cp port.Checkpoint) bool { return cp.Phase == 0 || cp.Phase == 1 },
		func(ctx context.Context, cp port.Checkpoint, batch port.Batch) (port.Checkpoint, bool, error) {
			if ds == nil {
				return cp, false, errors.New("relationships datastore unavailable")
			}
			edges := ds.Collection("followings")
			counters := ds.Collection("relationship-counters")
			lastID := string(cp.Token)
			now := time.Now().UnixMilli()

			reconcile := func(accountID string) error {
				following, err := edges.Count(ctx, datastore.And(
					datastore.Eq("followerUuid", accountID),
					datastore.Ne("relationType", "whisper"),
					datastore.Ne("followingType", "whisper"),
				))
				if err != nil {
					return err
				}
				followers, err := edges.Count(ctx, datastore.And(
					datastore.Eq("followingUuid", accountID),
					datastore.Ne("relationType", "whisper"),
					datastore.Ne("followingType", "whisper"),
				))
				if err != nil {
					return err
				}
				var cur struct {
					FollowingCount int64 `store:"followingCount"`
					FollowersCount int64 `store:"followersCount"`
				}
				err = counters.FindOne(ctx, datastore.Eq("_id", accountID), datastore.FindOneOptions{}, &cur)
				missing := errors.Is(err, datastore.ErrNotFound)
				if err != nil && !missing {
					return err
				}
				cp.Checked++
				if !missing && cur.FollowingCount == following && cur.FollowersCount == followers {
					return nil
				}
				cp.Pending++
				if batch.Apply {
					_, err = counters.UpdateOne(
						ctx,
						datastore.Eq("_id", accountID),
						datastore.NewMutation().
							Set("followingCount", following).
							Set("followersCount", followers).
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
				var followerRows []struct {
					ID string `store:"followerUuid"`
				}
				if err := edges.AggregateGroup(ctx, datastore.GroupQuery{
					Match:   datastore.Gt("followerUuid", lastID),
					GroupBy: []string{"followerUuid"},
					Sort:    []datastore.SortField{datastore.Asc("followerUuid")},
					Limit:   int64(batch.Limit),
				}, &followerRows); err != nil {
					return cp, false, err
				}
				var followingRows []struct {
					ID string `store:"followingUuid"`
				}
				if err := edges.AggregateGroup(ctx, datastore.GroupQuery{
					Match:   datastore.Gt("followingUuid", lastID),
					GroupBy: []string{"followingUuid"},
					Sort:    []datastore.SortField{datastore.Asc("followingUuid")},
					Limit:   int64(batch.Limit),
				}, &followingRows); err != nil {
					return cp, false, err
				}
				mergedSet := make(map[string]struct{}, len(followerRows)+len(followingRows))
				ids := make([]string, 0, len(followerRows)+len(followingRows))
				for _, r := range followerRows {
					if r.ID == "" {
						continue
					}
					if _, dup := mergedSet[r.ID]; !dup {
						mergedSet[r.ID] = struct{}{}
						ids = append(ids, r.ID)
					}
				}
				for _, r := range followingRows {
					if r.ID == "" {
						continue
					}
					if _, dup := mergedSet[r.ID]; !dup {
						mergedSet[r.ID] = struct{}{}
						ids = append(ids, r.ID)
					}
				}
				slices.Sort(ids)
				if len(ids) > batch.Limit {
					ids = ids[:batch.Limit]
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

			// Phase 1: check counter docs whose edges may have been removed out of band.
			var rows []struct {
				ID string `store:"_id"`
			}
			if err := counters.Find(ctx, datastore.Gt("_id", lastID), datastore.FindOptions{
				Projection: []string{"_id"},
				Sort:       []datastore.SortField{datastore.Asc("_id")},
				Limit:      int64(batch.Limit),
			}, &rows); err != nil {
				return cp, false, err
			}
			ids := make([]string, 0, len(rows))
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
