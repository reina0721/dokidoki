package store

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
)

// SearchAdmin returns a global paginated danmaku patrol stream across all videos
// including sender UID for moderator enforcement.
func (s *DanmakuStore) SearchAdmin(ctx context.Context, q api.AdminSearchQuery) ([]api.Item, int64, error) {
	st, err := s.requireStore()
	if err != nil {
		return nil, 0, err
	}
	var clauses []datastore.Filter
	if ref := strings.TrimSpace(q.VideoRef); ref != "" {
		v, vErr := s.resolveAnyVideo(ctx, ref)
		if vErr != nil {
			if errors.Is(vErr, api.ErrVideoNotFound) {
				return []api.Item{}, 0, nil
			}
			return nil, 0, vErr
		}
		clauses = append(clauses, datastore.Eq("videoUuid", v.VideoUUID))
	}
	if q.PartID > 0 {
		clauses = append(clauses, partFilterClause(q.PartID))
	}
	if q.Pool != "" {
		clauses = append(clauses, poolFilterClause(q.Pool))
	}
	if q.AuthorUID != nil && *q.AuthorUID > 0 {
		clauses = append(clauses, datastore.Eq("uid", *q.AuthorUID))
	}
	if kw := strings.TrimSpace(q.Query); kw != "" {
		clauses = append(clauses, datastore.Contains("text", kw, true))
	}

	var filter datastore.Filter
	if len(clauses) > 0 {
		filter = datastore.And(clauses...)
	}

	col := st.Collection(DanmakuCollection)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Item{}, 0, nil
	}

	page := max(q.Page, 1)
	pageSize := q.PageSize
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	var docs []danmakuDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("danmakuId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Item, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIItem(d, q.HighUpvoteThreshold))
	}
	return out, total, nil
}

// AdminBatchDelete atomically deletes up to 100 danmaku records across any videos
// and archives copies to removed-danmakus.
func (s *DanmakuStore) AdminBatchDelete(ctx context.Context, actorAccountID string, rawIDs []string, now int64) (api.BatchActionReport, error) {
	ids := dedupeNonEmptyIDs(rawIDs)
	if len(ids) == 0 || len(ids) > maxBatchActionIDs {
		return api.BatchActionReport{}, api.ErrInvalidInput
	}
	st, err := s.requireStore()
	if err != nil {
		return api.BatchActionReport{}, err
	}
	col := st.Collection(DanmakuCollection)
	var docs []danmakuDoc
	if err := col.Find(ctx, datastore.In("danmakuId", ids), datastore.FindOptions{}, &docs); err != nil {
		return api.BatchActionReport{}, err
	}
	foundIDs := make(map[string]bool, len(docs))
	matchedIDs := make([]string, 0, len(docs))
	for _, d := range docs {
		foundIDs[d.DanmakuID] = true
		matchedIDs = append(matchedIDs, d.DanmakuID)
	}
	notFound := make([]string, 0)
	for _, id := range ids {
		if !foundIDs[id] {
			notFound = append(notFound, id)
		}
	}
	report := api.BatchActionReport{
		Action:         api.BatchActionDelete,
		RequestedCount: len(ids),
		NotFoundIDs:    notFound,
	}
	if len(matchedIDs) == 0 {
		return report, nil
	}
	err = st.WithinTx(ctx, func(tx context.Context) error {
		deleted, dErr := col.DeleteMany(tx, datastore.In("danmakuId", matchedIDs))
		if dErr != nil {
			return dErr
		}
		report.AffectedCount = deleted
		removedCol := st.Collection(RemovedDanmakuCollection)
		for _, doc := range docs {
			insErr := removedCol.InsertOne(tx, toRemovedDoc(doc, actorAccountID, now))
			if insErr != nil && !errors.Is(insErr, datastore.ErrDuplicateKey) {
				return insErr
			}
		}
		return nil
	})
	return report, err
}
