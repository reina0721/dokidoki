package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
)

// AssetReader scans video-subtitles and video-subtitle-submissions for the assets.uses@1 inventory slot.
type AssetReader struct {
	Store datastore.Store
}

func (r AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		if err := r.scanSubtitles(ctx, emit); err != nil {
			return err
		}
		return r.scanSubmissions(ctx, emit)
	})
}

func (r AssetReader) scanSubtitles(ctx context.Context, emit func(media.Use) error) error {
	if r.Store == nil {
		return nil
	}
	var rows []struct {
		SubtitleID   string `store:"subtitleId"`
		RawObjectKey string `store:"rawObjectKey"`
		VTTObjectKey string `store:"vttObjectKey"`
	}
	if err := r.Store.Collection(collectionSubtitles).Find(
		ctx,
		datastore.All(),
		datastore.FindOptions{
			Sort:       []datastore.SortField{datastore.Asc("_id")},
			Projection: []string{"subtitleId", "rawObjectKey", "vttObjectKey"},
		},
		&rows,
	); err != nil {
		return err
	}
	for _, row := range rows {
		entity := "subtitle/" + row.SubtitleID
		if row.RawObjectKey != "" {
			if err := emit(media.Use{Entity: entity, Slot: "raw", Fingerprint: media.Fingerprint(row.RawObjectKey)}); err != nil {
				return err
			}
		}
		if row.VTTObjectKey != "" && row.VTTObjectKey != row.RawObjectKey {
			if err := emit(media.Use{Entity: entity, Slot: "vtt", Fingerprint: media.Fingerprint(row.VTTObjectKey)}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r AssetReader) scanSubmissions(ctx context.Context, emit func(media.Use) error) error {
	if r.Store == nil {
		return nil
	}
	var rows []struct {
		SubmissionID string `store:"submissionId"`
		RawObjectKey string `store:"rawObjectKey"`
		VTTObjectKey string `store:"vttObjectKey"`
	}
	if err := r.Store.Collection(collectionSubmissions).Find(
		ctx,
		datastore.In("status", []string{"pending", "approved"}),
		datastore.FindOptions{
			Sort:       []datastore.SortField{datastore.Asc("_id")},
			Projection: []string{"submissionId", "rawObjectKey", "vttObjectKey"},
		},
		&rows,
	); err != nil {
		return err
	}
	for _, row := range rows {
		entity := "subtitle-submission/" + row.SubmissionID
		if row.RawObjectKey != "" {
			if err := emit(media.Use{Entity: entity, Slot: "raw", Fingerprint: media.Fingerprint(row.RawObjectKey)}); err != nil {
				return err
			}
		}
		if row.VTTObjectKey != "" && row.VTTObjectKey != row.RawObjectKey {
			if err := emit(media.Use{Entity: entity, Slot: "vtt", Fingerprint: media.Fingerprint(row.VTTObjectKey)}); err != nil {
				return err
			}
		}
	}
	return nil
}
