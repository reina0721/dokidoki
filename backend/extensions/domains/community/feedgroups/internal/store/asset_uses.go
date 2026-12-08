package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
)

type AssetReader struct{ Store datastore.Store }

func NewAssetReader(ds datastore.Store) AssetReader { return AssetReader{Store: ds} }

func (s AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	if s.Store == nil {
		return errors.New("feedgroups datastore unavailable")
	}
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		var rows []struct {
			ID   string `store:"feedGroupUuid"`
			Name string `store:"customCover"`
		}
		if err := s.Store.Collection("feed-groups").Find(
			ctx,
			datastore.Gt("customCover", ""),
			datastore.FindOptions{
				Projection: []string{"feedGroupUuid", "customCover"},
				Sort:       []datastore.SortField{datastore.Asc("_id")},
			},
			&rows,
		); err != nil {
			return err
		}
		for _, row := range rows {
			if row.Name == "" {
				continue
			}
			if err := emit(media.Use{Entity: "group/" + row.ID, Slot: "cover", Fingerprint: media.Fingerprint(row.Name)}); err != nil {
				return err
			}
		}
		return nil
	})
}
