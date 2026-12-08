package store

import (
	"context"
	"fmt"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
)

type AssetReader struct {
	Store datastore.Store
}

func NewAssetReader(st datastore.Store) AssetReader {
	return AssetReader{Store: st}
}

func (r AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		if r.Store == nil {
			return nil
		}
		var rows []struct {
			CommentID string   `store:"commentId"`
			Images    []string `store:"images"`
		}
		err := r.Store.Collection("video-comments").Find(
			ctx,
			datastore.And(
				datastore.Ne("tombstoned", true),
				datastore.Exists("images", true),
			),
			datastore.FindOptions{
				Projection: []string{"commentId", "images"},
				Sort:       []datastore.SortField{datastore.Asc("_id")},
			},
			&rows,
		)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if len(row.Images) == 0 {
				continue
			}
			entity := "comment/" + row.CommentID
			for idx, key := range row.Images {
				if key == "" {
					continue
				}
				if err := emit(media.Use{
					Entity:      entity,
					Slot:        fmt.Sprintf("image/%d", idx),
					Fingerprint: media.Fingerprint(key),
				}); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
