package store

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/api"
)

// ListAdminQuestions returns paginated questions across all statuses (including deleted) with keyword search.
func (s *QAStore) ListAdminQuestions(ctx context.Context, q api.ListQuestionsQuery, keyword string) ([]api.Question, int64, error) {
	ds, err := s.requireStore()
	if err != nil {
		return nil, 0, err
	}
	page := max(q.Page, 1)
	pageSize := q.PageSize
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	var andFilters []datastore.Filter
	status := strings.ToLower(strings.TrimSpace(q.Status))
	if status != "" && status != "all" {
		andFilters = append(andFilters, datastore.Eq("status", status))
	}
	if topic := strings.TrimSpace(q.Topic); topic != "" {
		andFilters = append(andFilters, datastore.Eq("topics", topic))
	}
	if q.BountyOnly {
		andFilters = append(andFilters, datastore.Gt("bountyCoins", int64(0)))
	}
	if q.AuthorUID != nil && *q.AuthorUID > 0 {
		andFilters = append(andFilters, datastore.Eq("authorUid", *q.AuthorUID))
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		andFilters = append(andFilters, datastore.Or(
			datastore.Contains("title", kw, true),
			datastore.Contains("bodyMarkdown", kw, true),
			datastore.Contains("topics", kw, true),
		))
	}
	var filter datastore.Filter
	if len(andFilters) > 0 {
		filter = datastore.And(andFilters...)
	}

	col := ds.Collection(questionsCollection)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Question{}, 0, nil
	}

	var rows []questionDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("questionId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &rows); err != nil {
		return nil, 0, err
	}
	items := make([]api.Question, 0, len(rows))
	for _, doc := range rows {
		items = append(items, toQuestion(doc))
	}
	return items, total, nil
}
