package store

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/api"
)

// ListAdminArticles lists articles across all statuses (including archived) for console moderation and search.
func (s *ArticleStore) ListAdminArticles(ctx context.Context, q api.ListArticlesQuery) ([]api.Article, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	status := strings.ToLower(strings.TrimSpace(q.Status))
	page, pageSize := clampOffsetPage(q.Page, q.PageSize)

	if status == api.StatusArchived {
		var clauses []datastore.Filter
		if q.AuthorUID > 0 {
			clauses = append(clauses, datastore.Eq("authorUid", q.AuthorUID))
		}
		if kw := strings.TrimSpace(q.Query); kw != "" {
			clauses = append(clauses, datastore.Or(
				datastore.Contains("title", kw, true),
				datastore.Contains("summary", kw, true),
				datastore.Contains("tags", kw, true),
			))
		}
		var filter datastore.Filter
		if len(clauses) > 0 {
			filter = datastore.And(clauses...)
		}
		col := ds.Collection(removedArticlesCollection)
		total, err := col.Count(ctx, filter)
		if err != nil {
			return nil, 0, err
		}
		if total == 0 {
			return []api.Article{}, 0, nil
		}
		var docs []removedArticleDoc
		if err := col.Find(ctx, filter, datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("deletedAt"), datastore.Desc("articleId")},
			Skip:  int64(page-1) * int64(pageSize),
			Limit: int64(pageSize),
		}, &docs); err != nil {
			return nil, 0, err
		}
		rows := make([]api.Article, 0, len(docs))
		for _, doc := range docs {
			art := fromArticleDoc(doc.Article)
			art.Status = api.StatusArchived
			normalizeArticleSlices(&art)
			rows = append(rows, art)
		}
		return rows, total, nil
	}

	var clauses []datastore.Filter
	if status != "" && status != "all" {
		clauses = append(clauses, datastore.Eq("status", status))
	}
	if q.AuthorUID > 0 {
		clauses = append(clauses, datastore.Eq("authorUid", q.AuthorUID))
	}
	if q.Tag != "" {
		clauses = append(clauses, datastore.Eq("tags", q.Tag))
	}
	if kw := strings.TrimSpace(q.Query); kw != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Contains("title", kw, true),
			datastore.Contains("summary", kw, true),
			datastore.Contains("tags", kw, true),
		))
	}
	var filter datastore.Filter
	if len(clauses) > 0 {
		filter = datastore.And(clauses...)
	}

	col := ds.Collection(articlesCollection)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Article{}, 0, nil
	}
	var docs []articleDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("articleId")},
		Skip:  int64(page-1) * int64(pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	rows := make([]api.Article, 0, len(docs))
	for _, doc := range docs {
		art := fromArticleDoc(doc)
		normalizeArticleSlices(&art)
		rows = append(rows, art)
	}
	return rows, total, nil
}

// GetAdminArticle fetches an article regardless of status, falling back to removed-articles if archived.
func (s *ArticleStore) GetAdminArticle(ctx context.Context, articleID string) (api.Article, error) {
	art, err := s.GetArticle(ctx, articleID)
	if err == nil {
		return art, nil
	}
	if !errors.Is(err, api.ErrNotFound) {
		return api.Article{}, err
	}
	ds, dsErr := s.store()
	if dsErr != nil {
		return api.Article{}, dsErr
	}
	var removed removedArticleDoc
	if rErr := ds.Collection(removedArticlesCollection).FindOne(ctx, datastore.Eq("articleId", articleID), datastore.FindOneOptions{}, &removed); rErr != nil {
		if errors.Is(rErr, datastore.ErrNotFound) {
			return api.Article{}, api.ErrNotFound
		}
		return api.Article{}, rErr
	}
	art = fromArticleDoc(removed.Article)
	art.Status = api.StatusArchived
	normalizeArticleSlices(&art)
	return art, nil
}
