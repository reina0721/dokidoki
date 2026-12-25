package store

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moments/api"
)

// ListAdmin returns paginated moments across all statuses (including archived) for moderation and governance.
func (s *MomentStore) ListAdmin(ctx context.Context, q api.AdminListQuery) ([]api.Moment, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	page := q.Page
	if page < 1 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}

	status := strings.ToLower(strings.TrimSpace(q.Status))
	colName := colMoments
	var clauses []datastore.Filter
	if status == api.StatusArchived {
		colName = colRemovedMoments
	} else if status != "" && status != "all" {
		clauses = append(clauses, datastore.Eq("status", status))
	}
	if kind := strings.ToLower(strings.TrimSpace(q.Kind)); kind != "" {
		clauses = append(clauses, datastore.Eq("kind", kind))
	}
	if q.AuthorUID > 0 {
		clauses = append(clauses, datastore.Eq("authorUid", q.AuthorUID))
	}
	if kw := strings.TrimSpace(q.Query); kw != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Contains("title", kw, true),
			datastore.Contains("body", kw, true),
			datastore.Contains("topics", kw, true),
		))
	}
	var filter datastore.Filter
	if len(clauses) > 0 {
		filter = datastore.And(clauses...)
	}

	col := ds.Collection(colName)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Moment{}, 0, nil
	}
	var docs []momentDoc
	if err := col.Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("momentId")},
			Skip:  int64(page-1) * int64(pageSize),
			Limit: int64(pageSize),
		},
		&docs,
	); err != nil {
		return nil, 0, err
	}
	out := make([]api.Moment, 0, len(docs))
	for _, d := range docs {
		if status == api.StatusArchived && d.Status == "" {
			d.Status = api.StatusArchived
		}
		out = append(out, toAPIMoment(d))
	}
	return out, total, nil
}
