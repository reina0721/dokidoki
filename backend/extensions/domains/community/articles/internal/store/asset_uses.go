package store

import (
	"context"
	"errors"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
)

// AssetReader scans article covers, inline article images, and anthology covers for assets.uses@1.
type AssetReader struct {
	Store datastore.Store
}

// AssetUses streams bounded pages of asset reference fingerprints owned by domains.articles.
func (r AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		for _, colName := range []string{articlesCollection, removedArticlesCollection} {
			if err := r.scanArticles(ctx, colName, emit); err != nil {
				return err
			}
		}
		return r.scanAnthologies(ctx, emit)
	})
}

func (r AssetReader) scanArticles(ctx context.Context, colName string, emit func(media.Use) error) error {
	if r.Store == nil {
		return errors.New("articles datastore unavailable")
	}
	var rows []struct {
		ArticleID string   `store:"articleId"`
		Cover     string   `store:"cover"`
		ImageKeys []string `store:"imageKeys"`
		ASTBlocks []struct {
			ImageKey string `store:"imageKey"`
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
	for _, row := range rows {
		if row.ArticleID == "" {
			continue
		}
		entity := "article/" + row.ArticleID
		if row.Cover != "" {
			if err := emit(media.Use{Entity: entity, Slot: "cover", Fingerprint: media.Fingerprint(row.Cover)}); err != nil {
				return err
			}
		}
		seen := make(map[string]struct{}, len(row.ImageKeys)+len(row.ASTBlocks))
		idx := 0
		for _, key := range row.ImageKeys {
			if key == "" {
				continue
			}
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			if err := emit(media.Use{Entity: entity, Slot: "image/" + strconv.Itoa(idx), Fingerprint: media.Fingerprint(key)}); err != nil {
				return err
			}
			idx++
		}
		for _, blk := range row.ASTBlocks {
			if blk.ImageKey == "" {
				continue
			}
			if _, dup := seen[blk.ImageKey]; dup {
				continue
			}
			seen[blk.ImageKey] = struct{}{}
			if err := emit(media.Use{Entity: entity, Slot: "image/" + strconv.Itoa(idx), Fingerprint: media.Fingerprint(blk.ImageKey)}); err != nil {
				return err
			}
			idx++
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
