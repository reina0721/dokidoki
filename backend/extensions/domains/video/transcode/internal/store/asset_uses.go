package store

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
)

// AssetReader streams live source videos, transcoded rendition subtrees, candidate covers,
// and timeline sprite sheets owned by domains.transcode for assets.uses@1.
type AssetReader struct {
	Store datastore.Store
}

// AssetUses emits bounded pages of asset reference fingerprints owned by domains.transcode.
func (r AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		if r.Store == nil {
			return nil
		}
		pageSize := int64(limit)
		if pageSize <= 0 {
			pageSize = 128
		}

		jobsCol := r.Store.Collection(collectionJobs)
		for skip := int64(0); ; skip += pageSize {
			var jobs []struct {
				JobID           string `store:"jobId"`
				VideoUUID       string `store:"videoUuid"`
				PartID          string `store:"partId"`
				SourceObjectKey string `store:"sourceObjectKey"`
			}
			if err := jobsCol.Find(ctx, datastore.All(), datastore.FindOptions{
				Sort:       []datastore.SortField{datastore.Asc("_id")},
				Skip:       skip,
				Limit:      pageSize,
				Projection: []string{"jobId", "videoUuid", "partId", "sourceObjectKey"},
			}, &jobs); err != nil {
				return err
			}
			for _, row := range jobs {
				entity := "transcode-job/" + row.JobID
				if src := strings.TrimSpace(row.SourceObjectKey); src != "" {
					if err := emit(media.Use{Entity: entity, Slot: "source", Fingerprint: media.Fingerprint(src)}); err != nil {
						return err
					}
				}
				if vid := strings.TrimSpace(row.VideoUUID); vid != "" {
					if err := emit(media.Use{Entity: entity, Slot: "renditions_prefix", Fingerprint: media.Fingerprint("renditions/" + vid + "/")}); err != nil {
						return err
					}
					if err := emit(media.Use{Entity: entity, Slot: "sprites_prefix", Fingerprint: media.Fingerprint("sprites/" + vid + "/")}); err != nil {
						return err
					}
					if err := emit(media.Use{Entity: entity, Slot: "covers_prefix", Fingerprint: media.Fingerprint("covers/" + vid + "/")}); err != nil {
						return err
					}
				}
			}
			if int64(len(jobs)) < pageSize {
				break
			}
		}

		rendsCol := r.Store.Collection(collectionRenditions)
		for skip := int64(0); ; skip += pageSize {
			var docs []videoRenditionsDoc
			if err := rendsCol.Find(ctx, datastore.All(), datastore.FindOptions{
				Sort:  []datastore.SortField{datastore.Asc("_id")},
				Skip:  skip,
				Limit: pageSize,
			}, &docs); err != nil {
				return err
			}
			for _, d := range docs {
				vid := strings.TrimSpace(d.VideoUUID)
				if vid == "" {
					continue
				}
				entity := "renditions/" + vid + "/" + d.PartID
				for _, prefix := range []string{"renditions/" + vid + "/", "sprites/" + vid + "/", "covers/" + vid + "/"} {
					if err := emit(media.Use{Entity: entity, Slot: "prefix:" + prefix, Fingerprint: media.Fingerprint(prefix)}); err != nil {
						return err
					}
				}
				for _, key := range []string{d.HLSMasterKey, d.DASHManifestKey, d.AudioOnlyHLSKey, d.Sprites.WebVTTKey} {
					if trimmed := strings.TrimSpace(key); trimmed != "" {
						if err := emit(media.Use{Entity: entity, Slot: "manifest:" + trimmed, Fingerprint: media.Fingerprint(trimmed)}); err != nil {
							return err
						}
					}
				}
				for _, c := range d.CandidateCovers {
					if trimmed := strings.TrimSpace(c.AssetKey); trimmed != "" {
						if err := emit(media.Use{Entity: entity, Slot: "cover:" + trimmed, Fingerprint: media.Fingerprint(trimmed)}); err != nil {
							return err
						}
					}
				}
				for _, sk := range d.Sprites.SpriteKeys {
					if trimmed := strings.TrimSpace(sk); trimmed != "" {
						if err := emit(media.Use{Entity: entity, Slot: "sprite:" + trimmed, Fingerprint: media.Fingerprint(trimmed)}); err != nil {
							return err
						}
					}
				}
			}
			if int64(len(docs)) < pageSize {
				break
			}
		}
		return nil
	})
}
