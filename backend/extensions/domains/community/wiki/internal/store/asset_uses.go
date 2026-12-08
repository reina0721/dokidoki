package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
)

// AssetReader scans wiki entry covers and inline images for assets.uses@1.
type AssetReader struct {
	Store datastore.Store
}

// AssetUses streams bounded pages of asset reference fingerprints owned by domains.wiki.
func (r AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	if r.Store == nil {
		return errors.New("wiki datastore unavailable")
	}
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		var rows []struct {
			EntryID   string   `store:"entryId"`
			CoverKey  string   `store:"coverKey"`
			ImageKeys []string `store:"imageKeys"`
		}
		if err := r.Store.Collection(entriesCollection).Find(
			ctx,
			datastore.All(),
			datastore.FindOptions{
				Sort:       []datastore.SortField{datastore.Asc("_id")},
				Projection: []string{"entryId", "coverKey", "imageKeys"},
			},
			&rows,
		); err != nil {
			return err
		}

		for _, row := range rows {
			if row.EntryID == "" {
				continue
			}
			entity := "wiki-entry/" + row.EntryID
			if row.CoverKey != "" {
				if err := emit(media.Use{
					Entity:      entity,
					Slot:        "cover",
					Fingerprint: media.Fingerprint(row.CoverKey),
				}); err != nil {
					return err
				}
			}
			seen := make(map[string]struct{}, len(row.ImageKeys))
			for _, key := range row.ImageKeys {
				if key == "" {
					continue
				}
				if _, dup := seen[key]; dup {
					continue
				}
				seen[key] = struct{}{}
				if err := emit(media.Use{
					Entity:      entity,
					Slot:        imageSlotName(key),
					Fingerprint: media.Fingerprint(key),
				}); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
