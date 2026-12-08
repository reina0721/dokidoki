package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
)

type AssetReader struct {
	Store datastore.Store
}

func (r AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	if r.Store == nil {
		return errors.New("collections store unavailable")
	}
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		var rows []struct {
			CollectionID string `store:"collectionId"`
			Cover        string `store:"cover"`
		}
		if err := r.Store.Collection(CollectionsCollection).Find(
			ctx,
			datastore.And(
				datastore.Exists("cover", true),
				datastore.NinAny("cover", "", nil),
			),
			datastore.FindOptions{
				Sort:       []datastore.SortField{datastore.Asc("_id")},
				Projection: []string{"collectionId", "cover"},
			},
			&rows,
		); err != nil {
			return err
		}
		for _, row := range rows {
			if row.CollectionID == "" || row.Cover == "" {
				continue
			}
			if err := emit(media.Use{
				Entity:      "collection/" + row.CollectionID,
				Slot:        "cover",
				Fingerprint: media.Fingerprint(row.Cover),
			}); err != nil {
				return err
			}
		}
		return nil
	})
}
