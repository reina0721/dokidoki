package store

import (
	"context"
	"errors"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
)

// AssetReader scans article covers, inline/gallery images, working drafts, controlled attachments,
// and anthology covers for assets.uses@1 so orphan GC never reclaims active or draft assets.
type AssetReader struct {
	Store datastore.Store
}

// AssetUses streams bounded pages of asset reference fingerprints owned by domains.articles.
func (r AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		for _, colName := range []string{articlesCollection, removedArticlesCollection, workingDraftsCollection} {
			if err := r.scanArticlesOrDrafts(ctx, colName, emit); err != nil {
				return err
			}
		}
		if err := r.scanAttachments(ctx, emit); err != nil {
			return err
		}
		return r.scanAnthologies(ctx, emit)
	})
}

func (r AssetReader) scanArticlesOrDrafts(ctx context.Context, colName string, emit func(media.Use) error) error {
	if r.Store == nil {
		return errors.New("articles datastore unavailable")
	}
	var rows []struct {
		ArticleID string   `store:"articleId"`
		Cover     string   `store:"cover"`
		ImageKeys []string `store:"imageKeys"`
		ASTBlocks []struct {
			ImageKey string `store:"imageKey"`
			Images   []struct {
				ImageKey string `store:"imageKey"`
			} `store:"images"`
		} `store:"astBlocks"`
	}
	if err := r.Store.Collection(colName).Find(
		ctx,
		datastore.All(),
		datastore.FindOptions{
			Sort:       []datastore.SortField{datastore.Asc("_id")},
			Projection: []string{"articleId", "cover", "imageKeys", "astBlocks"},
		},
		&rows,
	); err != nil {
		return err
	}
	slotPrefix := ""
	if colName == workingDraftsCollection {
		slotPrefix = "draft-"
	}
	for _, row := range rows {
		if row.ArticleID == "" {
			continue
		}
		entity := "article/" + row.ArticleID
		if row.Cover != "" {
			if err := emit(media.Use{Entity: entity, Slot: slotPrefix + "cover", Fingerprint: media.Fingerprint(row.Cover)}); err != nil {
				return err
			}
		}
		seen := make(map[string]struct{}, len(row.ImageKeys)+len(row.ASTBlocks))
		idx := 0
		emitImg := func(key string) error {
			if key == "" {
				return nil
			}
			if _, dup := seen[key]; dup {
				return nil
			}
			seen[key] = struct{}{}
			err := emit(media.Use{Entity: entity, Slot: slotPrefix + "image/" + strconv.Itoa(idx), Fingerprint: media.Fingerprint(key)})
			idx++
			return err
		}
		for _, key := range row.ImageKeys {
			if err := emitImg(key); err != nil {
				return err
			}
		}
		for _, blk := range row.ASTBlocks {
			if err := emitImg(blk.ImageKey); err != nil {
				return err
			}
			for _, gi := range blk.Images {
				if err := emitImg(gi.ImageKey); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (r AssetReader) scanAttachments(ctx context.Context, emit func(media.Use) error) error {
	if r.Store == nil {
		return errors.New("articles datastore unavailable")
	}
	var rows []struct {
		AttachmentID string `store:"attachmentId"`
		ArticleID    string `store:"articleId"`
		AssetKey     string `store:"assetKey"`
	}
	if err := r.Store.Collection(attachmentsCollection).Find(
		ctx,
		datastore.All(),
		datastore.FindOptions{
			Sort:       []datastore.SortField{datastore.Asc("_id")},
			Projection: []string{"attachmentId", "articleId", "assetKey"},
		},
		&rows,
	); err != nil {
		return err
	}
	for _, row := range rows {
		if row.ArticleID == "" || row.AttachmentID == "" || row.AssetKey == "" {
			continue
		}
		if err := emit(media.Use{
			Entity:      "article/" + row.ArticleID,
			Slot:        "attachment/" + row.AttachmentID,
			Fingerprint: media.Fingerprint(row.AssetKey),
		}); err != nil {
			return err
		}
	}
	return nil
}

func (r AssetReader) scanAnthologies(ctx context.Context, emit func(media.Use) error) error {
	if r.Store == nil {
		return errors.New("articles datastore unavailable")
	}
	var rows []struct {
		AnthologyID string `store:"anthologyId"`
		Cover       string `store:"cover"`
	}
	if err := r.Store.Collection(anthologiesCollection).Find(
		ctx,
		datastore.Gt("cover", ""),
		datastore.FindOptions{
			Sort:       []datastore.SortField{datastore.Asc("_id")},
			Projection: []string{"anthologyId", "cover"},
		},
		&rows,
	); err != nil {
		return err
	}
	for _, row := range rows {
		if row.AnthologyID == "" || row.Cover == "" {
			continue
		}
		if err := emit(media.Use{
			Entity:      "anthology/" + row.AnthologyID,
			Slot:        "cover",
			Fingerprint: media.Fingerprint(row.Cover),
		}); err != nil {
			return err
		}
	}
	return nil
}
