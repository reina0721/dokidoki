package store

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/api"
)

// ListAdminFolders returns a paginated global directory of favorite folders for moderation patrol.
func (s Store) ListAdminFolders(ctx context.Context, visibility, query string, ownerUID *int64, page, pageSize int) ([]api.Folder, int64, error) {
	if s.store == nil {
		return nil, 0, errors.New("favorites datastore unavailable")
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	var conds []datastore.Filter
	if vis := strings.ToLower(strings.TrimSpace(visibility)); vis != "" && vis != "all" {
		conds = append(conds, datastore.Eq("visibility", vis))
	}
	if ownerUID != nil && *ownerUID > 0 {
		conds = append(conds, datastore.Eq("creator", *ownerUID))
	}
	if kw := strings.TrimSpace(query); kw != "" {
		conds = append(conds, datastore.Or(
			datastore.Contains("title", kw, true),
			datastore.Contains("description", kw, true),
		))
	}
	filter := datastore.And(conds...)
	col := s.store.Collection(collectionFavorites)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Folder{}, 0, nil
	}
	var docs []folderDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("updatedAt"), datastore.Desc("favoritesId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Folder, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIFolder(d))
	}
	return out, total, nil
}

// AdminUpdateFolder allows moderators to force a public folder private or clear violating title/cover.
func (s Store) AdminUpdateFolder(ctx context.Context, favoriteID int64, visibility, title, cover *string, now int64) (api.Folder, error) {
	if s.store == nil {
		return api.Folder{}, errors.New("favorites datastore unavailable")
	}
	var updated folderDoc
	err := s.store.WithinTx(ctx, func(tx context.Context) error {
		col := s.store.Collection(collectionFavorites)
		var cur folderDoc
		if err := col.FindOne(tx, datastore.Eq("favoritesId", favoriteID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		mut := datastore.NewMutation().Set("updatedAt", now)
		if visibility != nil {
			mut = mut.Set("visibility", *visibility)
		}
		if title != nil {
			mut = mut.Set("title", *title)
		}
		if cover != nil {
			mut = mut.Set("cover", *cover)
		}
		if err := col.FindOneAndUpdate(
			tx,
			datastore.Eq("favoritesId", favoriteID),
			mut,
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		); err != nil {
			return err
		}
		if cover != nil && *cover == "" && cur.Cover != "" {
			_ = s.syncCoverAsset(tx, cur.OwnerAccountID, favoriteID, cur.Cover, "")
		}
		return nil
	})
	if err != nil {
		return api.Folder{}, err
	}
	return toAPIFolder(updated), nil
}
