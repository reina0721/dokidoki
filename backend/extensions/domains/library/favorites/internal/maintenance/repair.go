package maintenance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
)

const repairDefinition = "favorites.subscribers.v1:reconcile-favorite-subscriptions-into-favorites-subscriber-count"

func Repair(store datastore.Store) (port.Repair, error) {
	sum := sha256.Sum256([]byte(repairDefinition))
	def := hex.EncodeToString(sum[:])
	return port.NewRepair(
		"favorites.subscribers",
		1,
		def,
		func(cp port.Checkpoint) bool { return cp.Phase == 0 },
		func(ctx context.Context, cp port.Checkpoint, batch port.Batch) (port.Checkpoint, bool, error) {
			if store == nil {
				return cp, false, errors.New("favorites datastore unavailable")
			}
			folders := store.Collection("favorites")
			subs := store.Collection("favorite-subscriptions")
			var lastID int64
			if len(cp.Token) > 0 {
				parsed, err := strconv.ParseInt(string(cp.Token), 10, 64)
				if err != nil || parsed < 0 {
					return cp, false, errors.New("invalid favorites repair checkpoint token")
				}
				lastID = parsed
			}

			var rows []struct {
				FavoriteID      int64 `store:"favoritesId"`
				SubscriberCount int64 `store:"subscriberCount"`
			}
			if err := folders.Find(
				ctx,
				datastore.Gt("favoritesId", lastID),
				datastore.FindOptions{
					Projection: []string{"favoritesId", "subscriberCount"},
					Sort:       []datastore.SortField{datastore.Asc("favoritesId")},
					Limit:      int64(batch.Limit),
				},
				&rows,
			); err != nil {
				return cp, false, err
			}

			for _, row := range rows {
				if row.FavoriteID <= 0 {
					continue
				}
				actual, err := subs.Count(ctx, datastore.Eq("favoriteId", row.FavoriteID))
				if err != nil {
					return cp, false, err
				}
				cp.Checked++
				if row.SubscriberCount != actual {
					cp.Pending++
					if batch.Apply {
						if _, err := folders.UpdateOne(
							ctx,
							datastore.Eq("favoritesId", row.FavoriteID),
							datastore.NewMutation().Set("subscriberCount", actual),
							false,
						); err != nil {
							return cp, false, err
						}
						cp.Changed++
					}
				}
				cp.Cursor++
				lastID = row.FavoriteID
			}

			if lastID > 0 && batch.Apply {
				if _, err := store.EnsureSequenceAtLeast(ctx, "favorites", lastID); err != nil {
					return cp, false, err
				}
			}
			if lastID > 0 {
				cp.Token = []byte(strconv.FormatInt(lastID, 10))
			}
			return cp, len(rows) < batch.Limit, nil
		},
	)
}
