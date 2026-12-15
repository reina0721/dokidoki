package store

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/dataexport/api"
)

// AssetReader streams live non-expired user data export ZIP archive keys for assets.uses@1.
type AssetReader struct {
	Store datastore.Store
}

// AssetUses emits bounded pages of active export archive fingerprints owned by domains.dataexport.
func (r AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		if r.Store == nil {
			return nil
		}
		pageSize := int64(limit)
		if pageSize <= 0 {
			pageSize = 128
		}
		col := r.Store.Collection(collectionName)
		for skip := int64(0); ; skip += pageSize {
			var rows []struct {
				ExportID  string `store:"exportId"`
				Status    string `store:"status"`
				ObjectKey string `store:"objectKey"`
			}
			if err := col.Find(
				ctx,
				datastore.In("status", []string{api.StatusQueued, api.StatusProcessing, api.StatusReady}),
				datastore.FindOptions{
					Sort:       []datastore.SortField{datastore.Asc("_id")},
					Skip:       skip,
					Limit:      pageSize,
					Projection: []string{"exportId", "status", "objectKey"},
				},
				&rows,
			); err != nil {
				return err
			}
			for _, row := range rows {
				key := strings.TrimSpace(row.ObjectKey)
				if row.ExportID == "" || key == "" {
					continue
				}
				if err := emit(media.Use{
					Entity:      "dataexport/" + row.ExportID,
					Slot:        "archive",
					Fingerprint: media.Fingerprint(key),
				}); err != nil {
					return err
				}
			}
			if int64(len(rows)) < pageSize {
				break
			}
		}
		return nil
	})
}
