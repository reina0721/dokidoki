package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
)

type AssetReader struct{ Store datastore.Store }

func (s AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	if s.Store == nil {
		return errors.New("profiles datastore unavailable")
	}
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		filter := datastore.Or(
			datastore.Gt("avatar", ""),
			datastore.Gt("userBannerImage", ""),
		)
		var rows []struct {
			ID     string `store:"UUID"`
			Avatar string `store:"avatar"`
			Banner string `store:"userBannerImage"`
		}
		if err := s.Store.Collection("user-infos").Find(
			ctx,
			filter,
			datastore.FindOptions{
				Projection: []string{"UUID", "avatar", "userBannerImage"},
				Sort:       []datastore.SortField{datastore.Asc("_id")},
			},
			&rows,
		); err != nil {
			return err
		}
		for _, row := range rows {
			if row.Avatar != "" {
				if err := emit(media.Use{Entity: "profile/" + row.ID, Slot: "avatar", Fingerprint: media.Fingerprint(row.Avatar)}); err != nil {
					return err
				}
			}
			if row.Banner != "" {
				if err := emit(media.Use{Entity: "profile/" + row.ID, Slot: "banner", Fingerprint: media.Fingerprint(row.Banner)}); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
