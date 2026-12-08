package store

import (
	"context"
	"errors"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
)

type AssetReader struct{ Store datastore.Store }

func (s AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		if s.Store == nil {
			return errors.New("videos datastore unavailable")
		}
		for _, name := range []string{"videos", "removed-videos"} {
			if err := s.scanAssetSlots(ctx, name, limit, emit); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s AssetReader) scanAssetSlots(ctx context.Context, name string, limit int, emit func(media.Use) error) error {
	batchSize := limit
	if batchSize <= 0 {
		batchSize = 128
	}
	return s.Store.ScanCollection(ctx, name, batchSize, func(batch []datastore.RawDoc) error {
		for _, raw := range batch {
			var row struct {
				UUID  string `store:"videoUuid"`
				ID    int64  `store:"videoId"`
				Image string `store:"image"`
				Parts []struct {
					Link string `store:"link"`
				} `store:"videoPart"`
			}
			if err := datastore.DecodeDoc(raw.Doc, &row); err != nil {
				return err
			}
			entity := "video/" + row.UUID
			if row.UUID == "" {
				entity = "video/" + strconv.FormatInt(row.ID, 10)
			}
			if row.Image != "" {
				if err := emit(media.Use{Entity: entity, Slot: "cover", Fingerprint: media.Fingerprint(row.Image)}); err != nil {
					return err
				}
			}
			for idx, part := range row.Parts {
				if part.Link == "" {
					continue
				}
				if err := emit(media.Use{Entity: entity, Slot: "part/" + strconv.Itoa(idx), Fingerprint: media.Fingerprint(part.Link)}); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
