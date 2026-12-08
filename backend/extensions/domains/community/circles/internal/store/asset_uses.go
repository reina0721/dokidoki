package store

import (
	"context"
	"errors"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
)

// AssetReader scans circle icons, circle banners, and post media keys for assets.uses@1.
type AssetReader struct {
	Store datastore.Store
}

// AssetUses streams bounded pages of asset reference fingerprints owned by domains.circles.
func (r AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	if r.Store == nil {
		return errors.New("circles datastore unavailable")
	}
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		if err := r.scanCircles(ctx, emit); err != nil {
			return err
		}
		for _, colName := range []string{circlePostsCollection, removedPostsCollection} {
			if err := r.scanPosts(ctx, colName, emit); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r AssetReader) scanCircles(ctx context.Context, emit func(media.Use) error) error {
	var rows []struct {
		CircleID string `store:"circleId"`
		Icon     string `store:"icon"`
		Banner   string `store:"banner"`
	}
	if err := r.Store.Collection(circlesCollection).Find(
		ctx,
		datastore.All(),
		datastore.FindOptions{
			Sort:       []datastore.SortField{datastore.Asc("_id")},
			Projection: []string{"circleId", "icon", "banner"},
		},
		&rows,
	); err != nil {
		return err
	}
	for _, row := range rows {
		if row.CircleID == "" {
			continue
		}
		entity := "circle/" + row.CircleID
		if row.Icon != "" {
			if err := emit(media.Use{Entity: entity, Slot: "icon", Fingerprint: media.Fingerprint(row.Icon)}); err != nil {
				return err
			}
		}
		if row.Banner != "" {
			if err := emit(media.Use{Entity: entity, Slot: "banner", Fingerprint: media.Fingerprint(row.Banner)}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r AssetReader) scanPosts(ctx context.Context, colName string, emit func(media.Use) error) error {
	var rows []struct {
		PostID    string   `store:"postId"`
		MediaKeys []string `store:"mediaKeys"`
	}
	if err := r.Store.Collection(colName).Find(
		ctx,
		datastore.All(),
		datastore.FindOptions{
			Sort:       []datastore.SortField{datastore.Asc("_id")},
			Projection: []string{"postId", "mediaKeys"},
		},
		&rows,
	); err != nil {
		return err
	}
	for _, row := range rows {
		if row.PostID == "" {
			continue
		}
		entity := "circle-post/" + row.PostID
		seen := make(map[string]struct{}, len(row.MediaKeys))
		idx := 0
		for _, key := range row.MediaKeys {
			if key == "" {
				continue
			}
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			if err := emit(media.Use{Entity: entity, Slot: "media/" + strconv.Itoa(idx), Fingerprint: media.Fingerprint(key)}); err != nil {
				return err
			}
			idx++
		}
	}
	return nil
}
