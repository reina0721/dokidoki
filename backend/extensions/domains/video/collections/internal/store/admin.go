package store

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/collections/api"
)

// ListAdmin returns a paginated global directory of video collections for moderation patrol.
func (s *CollectionStore) ListAdmin(ctx context.Context, visibility, kind, query string, ownerUID *int64, page, pageSize int) ([]api.Collection, int64, error) {
	st, err := s.requireStore()
	if err != nil {
		return nil, 0, err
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
	if k := strings.ToLower(strings.TrimSpace(kind)); k != "" && k != "all" {
		conds = append(conds, datastore.Eq("kind", k))
	}
	if ownerUID != nil && *ownerUID > 0 {
		conds = append(conds, datastore.Eq("ownerUid", *ownerUID))
	}
	if kw := strings.TrimSpace(query); kw != "" {
		conds = append(conds, datastore.Or(
			datastore.Contains("title", kw, true),
			datastore.Contains("description", kw, true),
			datastore.Contains("collectionId", kw, true),
		))
	}
	filter := datastore.And(conds...)
	col := st.Collection(CollectionsCollection)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Collection{}, 0, nil
	}
	var docs []collectionDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("updatedAt"), datastore.Desc("collectionId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Collection, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPICollection(d))
	}
	return out, total, nil
}

// AdminDelete removes any video collection, its subscriptions, and archives its cover reference.
func (s *CollectionStore) AdminDelete(ctx context.Context, collectionID string) error {
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	lowerID := strings.ToLower(strings.TrimSpace(collectionID))
	return st.WithinTx(ctx, func(tx context.Context) error {
		col := st.Collection(CollectionsCollection)
		var cur collectionDoc
		if err := col.FindOne(tx, datastore.Eq("collectionId", lowerID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if _, err := col.DeleteOne(tx, datastore.Eq("collectionId", lowerID)); err != nil {
			return err
		}
		if _, err := st.Collection(SubscriptionsCollection).DeleteMany(tx, datastore.Eq("collectionId", lowerID)); err != nil {
			return err
		}
		if s.References != nil && cur.Cover != "" {
			_ = s.References.Mark(tx, "collection/"+lowerID, "archived")
		}
		return nil
	})
}
