package store

import (
	"context"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
)

// AssetReader scans cocreate-owned media references (poll option images,
// form submission file keys, and exported CSV artifacts) for assets.uses@1.
type AssetReader struct {
	Store datastore.Store
}

// AssetUses streams bounded pages of asset reference fingerprints owned by domains.cocreate.
func (r AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		if err := r.scanPollImages(ctx, emit); err != nil {
			return err
		}
		if err := r.scanFormSubmissionFiles(ctx, emit); err != nil {
			return err
		}
		return r.scanFormExports(ctx, emit)
	})
}

func (r AssetReader) scanPollImages(ctx context.Context, emit func(media.Use) error) error {
	if r.Store == nil {
		return nil
	}
	var rows []struct {
		PollID  string          `store:"pollId"`
		Options []pollOptionDoc `store:"options"`
	}
	if err := r.Store.Collection(colPolls).Find(
		ctx,
		datastore.ElemMatch("options", datastore.Gt("imageKey", "")),
		datastore.FindOptions{
			Sort:       []datastore.SortField{datastore.Asc("_id")},
			Projection: []string{"pollId", "options"},
		},
		&rows,
	); err != nil {
		return err
	}
	for _, row := range rows {
		if row.PollID == "" {
			continue
		}
		entity := "poll/" + row.PollID
		for _, opt := range row.Options {
			if opt.ImageKey == "" || opt.OptionID == "" {
				continue
			}
			if err := emit(media.Use{
				Entity:      entity,
				Slot:        "option/" + opt.OptionID,
				Fingerprint: media.Fingerprint(opt.ImageKey),
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r AssetReader) scanFormSubmissionFiles(ctx context.Context, emit func(media.Use) error) error {
	if r.Store == nil {
		return nil
	}
	var rows []struct {
		SubmissionID string   `store:"submissionId"`
		FileKeys     []string `store:"fileKeys"`
	}
	if err := r.Store.Collection(colFormSubmissions).Find(
		ctx,
		datastore.Exists("fileKeys", true),
		datastore.FindOptions{
			Sort:       []datastore.SortField{datastore.Asc("_id")},
			Projection: []string{"submissionId", "fileKeys"},
		},
		&rows,
	); err != nil {
		return err
	}
	for _, row := range rows {
		if row.SubmissionID == "" || len(row.FileKeys) == 0 {
			continue
		}
		entity := "form-submission/" + row.SubmissionID
		for i, k := range row.FileKeys {
			if k == "" {
				continue
			}
			if err := emit(media.Use{
				Entity:      entity,
				Slot:        "file/" + strconv.Itoa(i),
				Fingerprint: media.Fingerprint(k),
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r AssetReader) scanFormExports(ctx context.Context, emit func(media.Use) error) error {
	if r.Store == nil {
		return nil
	}
	var rows []struct {
		ExportID  string `store:"exportId"`
		ObjectKey string `store:"objectKey"`
	}
	if err := r.Store.Collection(colFormExports).Find(
		ctx,
		datastore.Gt("objectKey", ""),
		datastore.FindOptions{
			Sort:       []datastore.SortField{datastore.Asc("_id")},
			Projection: []string{"exportId", "objectKey"},
		},
		&rows,
	); err != nil {
		return err
	}
	for _, row := range rows {
		if row.ExportID == "" || row.ObjectKey == "" {
			continue
		}
		if err := emit(media.Use{
			Entity:      "cocreate-form-export/" + row.ExportID,
			Slot:        "csv-export",
			Fingerprint: media.Fingerprint(row.ObjectKey),
		}); err != nil {
			return err
		}
	}
	return nil
}
