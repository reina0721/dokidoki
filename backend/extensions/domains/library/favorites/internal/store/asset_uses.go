package store

import (
	"context"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
)

// AssetReader scans favorite folder cover keys for the multi-provider assets.uses@1 slot.
type AssetReader struct {
	Store datastore.Store
}

// AssetUses streams bounded pages of favorite cover fingerprints to protect them from orphan GC.
func (r AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		if r.Store == nil {
			return nil
		}
		var rows []struct {
			FavoriteID int64  `store:"favoritesId"`
			Cover      string `store:"cover"`
		}
		err := r.Store.Collection(collectionFavorites).Find(
			ctx,
			datastore.And(datastore.Exists("cover", true), datastore.Ne("cover", "")),
			datastore.FindOptions{
				Sort:       []datastore.SortField{datastore.Asc("favoritesId")},
				Projection: []string{"favoritesId", "cover"},
			},
			&rows,
		)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if row.FavoriteID <= 0 || row.Cover == "" {
				continue
			}
			if err := emit(media.Use{
				Entity:      "favorite/" + strconv.FormatInt(row.FavoriteID, 10),
				Slot:        "cover",
				Fingerprint: media.Fingerprint(row.Cover),
			}); err != nil {
				return err
			}
		}
		return nil
	})
}
