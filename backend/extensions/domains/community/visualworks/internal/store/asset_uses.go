package store

import (
	"context"
	"errors"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
)

// AssetReader implements contracts/infra/media.Reader for assets.uses@1,
// scanning cover, original page, and EXIF-scrubbed page slots across visual-works,
// removed-visual-works, and manga-series.
type AssetReader struct {
	Store datastore.Store
}

func (r AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	if r.Store == nil {
		return errors.New("visualworks datastore unavailable")
	}
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		for _, colName := range []string{colVisualWorks, colRemovedVisualWorks} {
			if err := r.scanWorksCollection(ctx, colName, emit); err != nil {
				return err
			}
		}
		return r.scanSeriesCollection(ctx, emit)
	})
}

func (r AssetReader) scanWorksCollection(ctx context.Context, colName string, emit func(media.Use) error) error {
	var rows []struct {
		WorkID   string `store:"workId"`
		CoverKey string `store:"coverKey"`
		Pages    []struct {
			AssetKey    string `store:"assetKey"`
			ScrubbedKey string `store:"scrubbedKey"`
		} `store:"pages"`
	}
	if err := r.Store.Collection(colName).Find(
		ctx,
		datastore.All(),
		datastore.FindOptions{
			Sort:       []datastore.SortField{datastore.Asc("_id")},
			Projection: []string{"workId", "coverKey", "pages"},
		},
		&rows,
	); err != nil {
		return err
	}
	for _, row := range rows {
		if row.WorkID == "" {
			continue
		}
		entity := "visual_work/" + row.WorkID
		if row.CoverKey != "" {
			if err := emit(media.Use{
				Entity:      entity,
				Slot:        "cover",
				Fingerprint: media.Fingerprint(row.CoverKey),
			}); err != nil {
				return err
			}
		}
		for i, p := range row.Pages {
			idx := strconv.Itoa(i)
			if p.AssetKey != "" {
				if err := emit(media.Use{
					Entity:      entity,
					Slot:        "page/" + idx,
					Fingerprint: media.Fingerprint(p.AssetKey),
				}); err != nil {
					return err
				}
			}
			if p.ScrubbedKey != "" {
				if err := emit(media.Use{
					Entity:      entity,
					Slot:        "page/" + idx + "/scrubbed",
					Fingerprint: media.Fingerprint(p.ScrubbedKey),
				}); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (r AssetReader) scanSeriesCollection(ctx context.Context, emit func(media.Use) error) error {
	var rows []struct {
		SeriesID string `store:"seriesId"`
		CoverKey string `store:"coverKey"`
	}
	if err := r.Store.Collection(colMangaSeries).Find(
		ctx,
		datastore.And(datastore.Exists("coverKey", true), datastore.Ne("coverKey", "")),
		datastore.FindOptions{
			Sort:       []datastore.SortField{datastore.Asc("_id")},
			Projection: []string{"seriesId", "coverKey"},
		},
		&rows,
	); err != nil {
		return err
	}
	for _, row := range rows {
		if row.SeriesID == "" || row.CoverKey == "" {
			continue
		}
		if err := emit(media.Use{
			Entity:      "manga_series/" + row.SeriesID,
			Slot:        "cover",
			Fingerprint: media.Fingerprint(row.CoverKey),
		}); err != nil {
			return err
		}
	}
	return nil
}
