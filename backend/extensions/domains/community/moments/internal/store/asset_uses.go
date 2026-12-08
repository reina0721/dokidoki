package store

import (
	"context"
	"errors"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
)

// AssetReader implements contracts/infra/media.Reader for assets.uses@1,
// scanning all image and motion-video slots across community-moments and removed-moments.
type AssetReader struct {
	Store datastore.Store
}

func (r AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		for _, colName := range []string{colMoments, colRemovedMoments} {
			if err := r.scanCollection(ctx, colName, emit); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r AssetReader) scanCollection(ctx context.Context, colName string, emit func(media.Use) error) error {
	if r.Store == nil {
		return errors.New("moments datastore unavailable")
	}
	var rows []struct {
		MomentID string `store:"momentId"`
		Media    []struct {
			ImageKey       string `store:"imageKey"`
			MotionVideoKey string `store:"motionVideoKey"`
		} `store:"media"`
	}
	if err := r.Store.Collection(colName).Find(
		ctx,
		datastore.Or(
			datastore.Gt("media.imageKey", ""),
			datastore.Gt("media.motionVideoKey", ""),
		),
		datastore.FindOptions{
			Sort:       []datastore.SortField{datastore.Asc("_id")},
			Projection: []string{"momentId", "media"},
		},
		&rows,
	); err != nil {
		return err
	}
	for _, row := range rows {
		if row.MomentID == "" {
			continue
		}
		entity := "moment/" + row.MomentID
		for i, m := range row.Media {
			idx := strconv.Itoa(i)
			if m.ImageKey != "" {
				if err := emit(media.Use{
					Entity:      entity,
					Slot:        "media/" + idx + "/image",
					Fingerprint: media.Fingerprint(m.ImageKey),
				}); err != nil {
					return err
				}
			}
			if m.MotionVideoKey != "" {
				if err := emit(media.Use{
					Entity:      entity,
					Slot:        "media/" + idx + "/motion",
					Fingerprint: media.Fingerprint(m.MotionVideoKey),
				}); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
