package store

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
)

// ListAdmin returns a global paginated cross-genre comment patrol stream across all targets.
func (s *CommentStore) ListAdmin(ctx context.Context, q api.AdminListQuery) ([]api.Comment, int64, error) {
	st, err := s.requireStore()
	if err != nil {
		return nil, 0, err
	}
	var clauses []datastore.Filter
	if tt := strings.ToLower(strings.TrimSpace(q.TargetType)); tt != "" && tt != "all" {
		if tt == api.DefaultTargetType {
			clauses = append(clauses, datastore.Or(
				datastore.Eq("targetType", api.DefaultTargetType),
				datastore.Exists("targetType", false),
				datastore.Eq("targetType", ""),
			))
		} else {
			clauses = append(clauses, datastore.Eq("targetType", tt))
		}
	}
	if tid := strings.TrimSpace(q.TargetID); tid != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Eq("targetId", tid),
			datastore.Eq("videoUuid", tid),
		))
	}
	if q.AuthorUID != nil && *q.AuthorUID > 0 {
		clauses = append(clauses, datastore.Eq("uid", *q.AuthorUID))
	}
	switch strings.ToLower(strings.TrimSpace(q.Status)) {
	case "", "all":
	case api.ModerationApproved:
		clauses = append(clauses, datastore.Or(
			datastore.Exists("moderationStatus", false),
			datastore.InAny("moderationStatus", api.ModerationApproved, "", nil),
		))
	case api.ModerationPending:
		clauses = append(clauses, datastore.Eq("moderationStatus", api.ModerationPending))
	case api.ModerationRejected:
		clauses = append(clauses, datastore.Eq("moderationStatus", api.ModerationRejected))
	}
	if !q.IncludeTombstoned {
		clauses = append(clauses, datastore.Or(
			datastore.Exists("tombstoned", false),
			datastore.Eq("tombstoned", false),
		))
	}
	if kw := strings.TrimSpace(q.Query); kw != "" {
		clauses = append(clauses, datastore.Contains("text", kw, true))
	}

	var filter datastore.Filter
	if len(clauses) > 0 {
		filter = datastore.And(clauses...)
	}

	col := st.Collection("video-comments")
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Comment{}, 0, nil
	}

	page := max(q.Page, 1)
	pageSize := q.PageSize
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	var docs []commentDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("commentId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Comment, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIComment(d))
	}
	s.hydrateComments(ctx, st, out, "")
	return out, total, nil
}

// BatchDeleteAdmin deletes or tombstones up to 100 comments in moderator context.
func (s *CommentStore) BatchDeleteAdmin(ctx context.Context, ids []string, actorAccountID string, now int64) (api.AdminBatchDeleteResult, error) {
	seen := make(map[string]struct{}, len(ids))
	unique := make([]string, 0, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	res := api.AdminBatchDeleteResult{
		RequestedCount: len(unique),
		NotFoundIDs:    make([]string, 0),
	}
	for _, id := range unique {
		err := s.Delete(ctx, id, actorAccountID, true, now)
		if err == nil {
			res.DeletedCount++
			continue
		}
		if errors.Is(err, api.ErrNotFound) {
			res.NotFoundIDs = append(res.NotFoundIDs, id)
			continue
		}
		return res, err
	}
	return res, nil
}
