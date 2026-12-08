package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
)

// AssetReader scans topic cover keys owned by domains.topics for assets.uses@1.
type AssetReader struct {
	Store datastore.Store
}

// AssetUses streams bounded pages of asset reference fingerprints for topic covers.
func (r AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	if r.Store == nil {
		return errors.New("topics datastore unavailable")
	}
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		var rows []struct {
			TopicID string `store:"topicId"`
			Cover   string `store:"cover"`
		}
		if err := r.Store.Collection(topicsCollection).Find(
			ctx,
			datastore.Gt("cover", ""),
			datastore.FindOptions{
				Sort:       []datastore.SortField{datastore.Asc("_id")},
				Projection: []string{"topicId", "cover"},
			},
			&rows,
		); err != nil {
			return err
		}
		for _, row := range rows {
			if row.TopicID == "" || row.Cover == "" {
				continue
			}
			if err := emit(media.Use{
				Entity:      "topic/" + row.TopicID,
				Slot:        "cover",
				Fingerprint: media.Fingerprint(row.Cover),
			}); err != nil {
				return err
			}
		}
		return nil
	})
}
