// Package maintenance contains this owner's native read-only maintenance plans.
package maintenance

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
)

type indexPlan struct {
	id         string
	collection string
	keys       []string
	unique     bool
}

var plans = []indexPlan{
	{id: "favorites.id", collection: "favorites", keys: []string{"favoritesId"}, unique: true},
	{id: "favorites.owner", collection: "favorites", keys: []string{"creator"}},
	{id: "favorites.account", collection: "favorites", keys: []string{"ownerAccountId", "createdAt"}},
	{id: "favorites.updated", collection: "favorites", keys: []string{"ownerAccountId", "updatedAt", "favoritesId"}},
	{id: "favorites.item.unique", collection: "favorite-items", keys: []string{"favoriteId", "videoUuid"}, unique: true},
	{id: "favorites.item.list", collection: "favorite-items", keys: []string{"favoriteId", "addedAt", "videoUuid"}},
	{id: "favorites.item.weight", collection: "favorite-items", keys: []string{"favoriteId", "sortWeight", "addedAt"}},
	{id: "favorites.sub.unique", collection: "favorite-subscriptions", keys: []string{"favoriteId", "subscriberAccountId"}, unique: true},
	{id: "favorites.sub.list", collection: "favorite-subscriptions", keys: []string{"subscriberAccountId", "createdAt"}},
	{id: "favorites.collab.unique", collection: "favorite-collaborators", keys: []string{"favoriteId", "collaboratorAccountId"}, unique: true},
	{id: "favorites.collab.member", collection: "favorite-collaborators", keys: []string{"collaboratorAccountId", "createdAt"}},
	{id: "favorites.collab.logs", collection: "favorite-collab-logs", keys: []string{"favoriteId", "createdAt"}},
}

func Inspection(store datastore.Store) port.Inspection {
	return port.Inspection{
		ID:      "favorites",
		Version: 1,
		Inspect: func(ctx context.Context) ([]port.Finding, error) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if store == nil {
				return nil, errors.New("datastore unavailable")
			}
			statsByCol := make(map[string]datastore.CollectionStats)
			out := make([]port.Finding, 0, len(plans)*3)
			for _, p := range plans {
				stats, ok := statsByCol[p.collection]
				if !ok {
					var err error
					stats, err = store.Inspect(ctx, p.collection)
					if err != nil {
						return nil, err
					}
					statsByCol[p.collection] = stats
				}
				out = append(out, port.Finding{ID: p.id, Class: "data.documents", Count: stats.Count})
				if hasIndex(stats.Indexes, p.keys, p.unique) {
					out = append(out, port.Finding{ID: p.id, Class: "index.present", Count: 1})
					if p.unique {
						out = append(out, port.Finding{ID: p.id, Class: "data.unique-enforced", Count: 1})
					}
				} else {
					out = append(out, port.Finding{ID: p.id, Class: "index.missing", Count: 1})
				}
			}
			slices.SortFunc(out, func(a, b port.Finding) int {
				return cmp.Or(
					cmp.Compare(a.ID, b.ID),
					cmp.Compare(a.Class, b.Class),
					cmp.Compare(a.Dimension, b.Dimension),
					cmp.Compare(a.Representation, b.Representation),
				)
			})
			return out, nil
		},
	}
}

func hasIndex(indexes []datastore.IndexInfo, wantKeys []string, wantUnique bool) bool {
	for _, idx := range indexes {
		if wantUnique && !idx.Unique {
			continue
		}
		if len(idx.Keys) != len(wantKeys) {
			continue
		}
		match := true
		for i, k := range idx.Keys {
			field, _, _ := strings.Cut(k, ":")
			if field != wantKeys[i] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}
