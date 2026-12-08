package store

import (
	"context"
	"errors"
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/api"
)

// AssetReferences structurally matches assets.references@1 without cross-leaf Go imports.
type AssetReferences interface {
	Attach(ctx context.Context, owner, purpose, entity, slot, name string) error
	Mark(ctx context.Context, entity, stage string) error
	Detach(ctx context.Context, owner, purpose, entity, slot string) error
}

// ArticleStore implements api.Store over engine-agnostic datastore collections owned by domains.articles.
type ArticleStore struct {
	Store      datastore.Store
	Clock      clock.Source
	Random     io.Reader
	References AssetReferences
}

func (s *ArticleStore) store() (datastore.Store, error) {
	if s == nil || s.Store == nil {
		return nil, errors.New("articles datastore unavailable")
	}
	return s.Store, nil
}

func (s *ArticleStore) nowMillis(explicit int64) int64 {
	if explicit > 0 {
		return explicit
	}
	return clock.Now(s.Clock).UnixMilli()
}

func (s *ArticleStore) newUUID(nowMillis int64) (string, error) {
	return entropy.UUIDv7At(entropy.Reader(s.Random), time.UnixMilli(nowMillis))
}

func normalizeArticleSlices(a *api.Article) {
	if a.TOC == nil {
		a.TOC = []api.TOCEntry{}
	}
	if a.Paragraphs == nil {
		a.Paragraphs = []api.ParagraphAnchor{}
	}
	if a.EmbeddedRefs == nil {
		a.EmbeddedRefs = []api.EmbedRef{}
	}
	if a.Tags == nil {
		a.Tags = []string{}
	}
	if a.TagIDs == nil {
		a.TagIDs = []int64{}
	}
	if a.ImageKeys == nil {
		a.ImageKeys = []string{}
	}
	if a.CommentPolicy.Mode == "" {
		a.CommentPolicy.Mode = api.CommentPolicyOpen
	}
	if a.AgeRating == "" {
		a.AgeRating = "all"
	}
}

func normalizeAnthologySlices(a *api.Anthology) {
	if a.Items == nil {
		a.Items = []api.AnthologyItem{}
	}
}

func mapAssetRefError(err error) error {
	if err == nil {
		return nil
	}
	if strings.Contains(strings.ToLower(err.Error()), "ownership mismatch") {
		return api.ErrAssetOwnershipMismatch
	}
	return err
}

func (s *ArticleStore) syncArticleAssets(ctx context.Context, owner, articleID, oldCover, newCover string, oldImages, newImages []string) error {
	if s.References == nil {
		return nil
	}
	entity := "article/" + articleID
	if newCover != oldCover {
		if newCover != "" {
			if err := s.References.Attach(ctx, owner, api.PurposeArticleCover, entity, "cover", newCover); err != nil {
				return mapAssetRefError(err)
			}
		} else if oldCover != "" {
			if err := s.References.Detach(ctx, owner, api.PurposeArticleCover, entity, "cover"); err != nil {
				return mapAssetRefError(err)
			}
		}
	}
	for i, key := range newImages {
		if key == "" {
			continue
		}
		if err := s.References.Attach(ctx, owner, api.PurposeArticleImage, entity, "image/"+strconv.Itoa(i), key); err != nil {
			return mapAssetRefError(err)
		}
	}
	for i := len(newImages); i < len(oldImages); i++ {
		if err := s.References.Detach(ctx, owner, api.PurposeArticleImage, entity, "image/"+strconv.Itoa(i)); err != nil {
			return mapAssetRefError(err)
		}
	}
	return nil
}

// CreateArticle persists a new article and its initial revision snapshot #1 atomically.
func (s *ArticleStore) CreateArticle(ctx context.Context, in api.CreateArticleInput) (api.Article, error) {
	ds, err := s.store()
	if err != nil {
		return api.Article{}, err
	}
	now := s.nowMillis(in.Now)
	articleID, err := s.newUUID(now)
	if err != nil {
		return api.Article{}, err
	}

	doc := api.Article{
		ArticleID:                   articleID,
		AuthorAccountID:             in.AuthorAccountID,
		AuthorUID:                   in.AuthorUID,
		Title:                       in.Title,
		Summary:                     in.Summary,
		Cover:                       in.Cover,
		Format:                      in.Format,
		Markdown:                    in.Markdown,
		ASTBlocks:                   in.ASTBlocks,
		SanitizedHTML:               in.SanitizedHTML,
		WordCount:                   in.WordCount,
		ReadingTimeSeconds:          in.ReadingTimeSeconds,
		TOC:                         in.TOC,
		Paragraphs:                  in.Paragraphs,
		EmbeddedRefs:                in.EmbeddedRefs,
		ImageKeys:                   in.ImageKeys,
		Tags:                        in.Tags,
		TagIDs:                      slices.Clone(in.TagIDs),
		Visibility:                  in.Visibility,
		RequiredTierID:              in.RequiredTierID,
		IsTrialPreview:              in.IsTrialPreview,
		ContainsCommercialPromotion: in.ContainsCommercialPromotion,
		DisclosureLabel:             in.DisclosureLabel,
		Status:                      in.Status,
		AgeRating:                   in.AgeRating,
		YouthPoolApproved:           false,
		CommentPolicy:               in.CommentPolicy,
		IPRegion:                    in.IPRegion,
		CurrentRevision:             1,
		ViewCount:                   0,
		CreatedAt:                   now,
		UpdatedAt:                   now,
	}
	normalizeArticleSlices(&doc)

	rev := api.Revision{
		ArticleID:       articleID,
		RevisionNumber:  1,
		Title:           doc.Title,
		Summary:         doc.Summary,
		Format:          doc.Format,
		Markdown:        doc.Markdown,
		ASTBlocks:       doc.ASTBlocks,
		ChangeSummary:   in.ChangeSummary,
		EditorAccountID: in.AuthorAccountID,
		CreatedAt:       now,
	}

	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		if err := ds.Collection(articlesCollection).InsertOne(txCtx, toArticleDoc(doc)); err != nil {
			return err
		}
		return ds.Collection(revisionsCollection).InsertOne(txCtx, toRevisionDoc(rev))
	})
	if err != nil {
		return api.Article{}, err
	}

	if s.References != nil && (doc.Cover != "" || len(doc.ImageKeys) > 0) {
		detached := ds.DetachTx(ctx)
		if err := s.syncArticleAssets(detached, in.AuthorAccountID, articleID, "", doc.Cover, nil, doc.ImageKeys); err != nil {
			_ = ds.WithinTx(detached, func(txCtx context.Context) error {
				_, _ = ds.Collection(articlesCollection).DeleteOne(txCtx, datastore.Eq("articleId", articleID))
				_, _ = ds.Collection(revisionsCollection).DeleteMany(txCtx, datastore.Eq("articleId", articleID))
				return nil
			})
			return api.Article{}, err
		}
	}
	return doc, nil
}

// GetArticle fetches a single article by its UUIDv7 articleId.
func (s *ArticleStore) GetArticle(ctx context.Context, articleID string) (api.Article, error) {
	ds, err := s.store()
	if err != nil {
		return api.Article{}, err
	}
	var doc articleDoc
	if err := ds.Collection(articlesCollection).FindOne(ctx, datastore.Eq("articleId", articleID), datastore.FindOneOptions{}, &doc); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.Article{}, api.ErrNotFound
		}
		return api.Article{}, err
	}
	art := fromArticleDoc(doc)
	normalizeArticleSlices(&art)
	return art, nil
}

// BatchGetArticles fetches articles keyed by articleId in one query.
func (s *ArticleStore) BatchGetArticles(ctx context.Context, articleIDs []string) (map[string]api.Article, error) {
	out := make(map[string]api.Article, len(articleIDs))
	if len(articleIDs) == 0 {
		return out, nil
	}
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	var docs []articleDoc
	if err := ds.Collection(articlesCollection).Find(ctx, datastore.In("articleId", articleIDs), datastore.FindOptions{}, &docs); err != nil {
		return nil, err
	}
	for _, doc := range docs {
		art := fromArticleDoc(doc)
		normalizeArticleSlices(&art)
		out[art.ArticleID] = art
	}
	return out, nil
}

// ListPublicArticles lists published public articles with filtering, sorting, and offset pagination.
func (s *ArticleStore) ListPublicArticles(ctx context.Context, q api.ListArticlesQuery) ([]api.Article, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	clauses := []datastore.Filter{
		datastore.Eq("status", api.StatusPublished),
		datastore.Eq("visibility", api.VisibilityPublic),
	}
	if q.AuthorAccountID != "" {
		clauses = append(clauses, datastore.Eq("authorAccountId", q.AuthorAccountID))
	}
	if q.AuthorUID > 0 {
		clauses = append(clauses, datastore.Eq("authorUid", q.AuthorUID))
	}
	if q.Tag != "" {
		clauses = append(clauses, datastore.Eq("tags", q.Tag))
	}
	if q.YouthOnly {
		clauses = append(clauses, datastore.Eq("youthPoolApproved", true))
	}
	if len(q.ExcludedAuthors) > 0 {
		clauses = append(clauses, datastore.Nin("authorAccountId", q.ExcludedAuthors))
	}
	if len(q.ExcludedTagIDs) > 0 {
		clauses = append(clauses, datastore.Nin("tagIds", q.ExcludedTagIDs))
	}
	if q.Query != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Contains("title", q.Query, true),
			datastore.Contains("summary", q.Query, true),
			datastore.Contains("tags", q.Query, true),
		))
	}
	filter := datastore.And(clauses...)

	sortField := "createdAt"
	switch q.SortBy {
	case "viewCount":
		sortField = "viewCount"
	case "updatedAt":
		sortField = "updatedAt"
	}
	sortDesc := q.SortOrder != "asc"

	col := ds.Collection(articlesCollection)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Article{}, 0, nil
	}

	page, pageSize := clampOffsetPage(q.Page, q.PageSize)
	var docs []articleDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort: []datastore.SortField{
			{Field: sortField, Desc: sortDesc},
			{Field: "articleId", Desc: sortDesc},
		},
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

// ListAuthorArticles lists an author's own articles across all or one specific lifecycle status.
func (s *ArticleStore) ListAuthorArticles(ctx context.Context, authorAccountID, status string, page, pageSize int) ([]api.Article, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	filters := []datastore.Filter{datastore.Eq("authorAccountId", authorAccountID)}
	if status != "" && status != "all" {
		filters = append(filters, datastore.Eq("status", status))
	}
	filter := datastore.And(filters...)
	col := ds.Collection(articlesCollection)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Article{}, 0, nil
	}
	page, pageSize = clampOffsetPage(page, pageSize)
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

// UpdateArticle updates an author's article and atomically records a new revision on content edits.
func (s *ArticleStore) UpdateArticle(ctx context.Context, in api.UpdateArticleInput) (api.Article, error) {
	ds, err := s.store()
	if err != nil {
		return api.Article{}, err
	}
	now := s.nowMillis(in.Now)
	var (
		prevDoc        articleDoc
		cur            api.Article
		updated        api.Article
		recordedRevNum int
	)

	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		col := ds.Collection(articlesCollection)
		if err := col.FindOne(txCtx, datastore.Eq("articleId", in.ArticleID), datastore.FindOneOptions{}, &prevDoc); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		cur = fromArticleDoc(prevDoc)
		if cur.AuthorAccountID != in.ActorAccountID {
			return api.ErrForbidden
		}
		normalizeArticleSlices(&cur)

		next := cur
		next.UpdatedAt = now
		recordRevision := in.ContentUpdated

		if in.Title != nil && *in.Title != cur.Title {
			next.Title = *in.Title
			recordRevision = true
		}
		if in.Summary != nil && *in.Summary != cur.Summary {
			next.Summary = *in.Summary
			recordRevision = true
		}
		if in.Cover != nil {
			next.Cover = *in.Cover
		}
		if in.ContentUpdated {
			if in.Format != nil {
				next.Format = *in.Format
			}
			if in.Markdown != nil {
				next.Markdown = *in.Markdown
			}
			if in.ASTBlocksSet {
				next.ASTBlocks = in.ASTBlocks
			} else if next.Format == api.FormatMarkdown {
				next.ASTBlocks = nil
			}
			if in.SanitizedHTML != nil {
				next.SanitizedHTML = *in.SanitizedHTML
			}
			if in.WordCount != nil {
				next.WordCount = *in.WordCount
			}
			if in.ReadingTimeSeconds != nil {
				next.ReadingTimeSeconds = *in.ReadingTimeSeconds
			}
			next.TOC = in.TOC
			next.Paragraphs = in.Paragraphs
			next.EmbeddedRefs = in.EmbeddedRefs
			next.ImageKeys = in.ImageKeys
		}
		if in.TagsSet {
			next.Tags = in.Tags
		}
		if in.TagIDsSet {
			next.TagIDs = slices.Clone(in.TagIDs)
		}
		if in.Visibility != nil {
			next.Visibility = *in.Visibility
		}
		if in.RequiredTierID != nil {
			next.RequiredTierID = *in.RequiredTierID
		}
		if in.IsTrialPreview != nil {
			next.IsTrialPreview = *in.IsTrialPreview
		}
		if in.ContainsCommercialPromotion != nil {
			next.ContainsCommercialPromotion = *in.ContainsCommercialPromotion
		}
		if in.DisclosureLabel != nil {
			next.DisclosureLabel = *in.DisclosureLabel
		}
		if in.Status != nil {
			if cur.Status == api.StatusRejected && *in.Status == api.StatusPublished {
				return api.ErrForbidden
			}
			next.Status = *in.Status
			if *in.Status == api.StatusPending || *in.Status == api.StatusDraft {
				next.RejectReason = ""
			}
		}
		if in.AgeRating != nil {
			next.AgeRating = *in.AgeRating
		}
		if in.CommentPolicy != nil {
			next.CommentPolicy = *in.CommentPolicy
		}
		if in.IPRegion != nil {
			next.IPRegion = in.IPRegion
		}

		if recordRevision {
			next.CurrentRevision = cur.CurrentRevision + 1
			recordedRevNum = next.CurrentRevision
			rev := api.Revision{
				ArticleID:       cur.ArticleID,
				RevisionNumber:  next.CurrentRevision,
				Title:           next.Title,
				Summary:         next.Summary,
				Format:          next.Format,
				Markdown:        next.Markdown,
				ASTBlocks:       next.ASTBlocks,
				ChangeSummary:   in.ChangeSummary,
				EditorAccountID: in.ActorAccountID,
				CreatedAt:       now,
			}
			if err := ds.Collection(revisionsCollection).InsertOne(txCtx, toRevisionDoc(rev)); err != nil {
				return err
			}
		}
		normalizeArticleSlices(&next)

		if _, err := col.ReplaceOne(txCtx, datastore.Eq("articleId", cur.ArticleID), toArticleDoc(next), false); err != nil {
			return err
		}
		updated = next
		return nil
	})
	if err != nil {
		return api.Article{}, err
	}

	if s.References != nil {
		detached := ds.DetachTx(ctx)
		if err := s.syncArticleAssets(detached, cur.AuthorAccountID, cur.ArticleID, cur.Cover, updated.Cover, cur.ImageKeys, updated.ImageKeys); err != nil {
			_ = ds.WithinTx(detached, func(txCtx context.Context) error {
				_, _ = ds.Collection(articlesCollection).ReplaceOne(txCtx, datastore.Eq("articleId", cur.ArticleID), prevDoc, false)
				if recordedRevNum > 0 {
					_, _ = ds.Collection(revisionsCollection).DeleteOne(txCtx, datastore.And(
						datastore.Eq("articleId", cur.ArticleID),
						datastore.Eq("revisionNumber", recordedRevNum),
					))
				}
				return nil
			})
			return api.Article{}, err
		}
	}
	return updated, nil
}

// DeleteArticle archives the article into removed-articles and deletes the live row atomically.
func (s *ArticleStore) DeleteArticle(ctx context.Context, articleID, actorAccountID string, isAdmin bool, now int64) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	ts := s.nowMillis(now)
	var prevDoc articleDoc
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		col := ds.Collection(articlesCollection)
		if err := col.FindOne(txCtx, datastore.Eq("articleId", articleID), datastore.FindOneOptions{}, &prevDoc); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if !isAdmin && prevDoc.AuthorAccountID != actorAccountID {
			return api.ErrForbidden
		}
		archived := removedArticleDoc{
			Article:   prevDoc,
			DeletedAt: ts,
			DeletedBy: actorAccountID,
		}
		if _, err := ds.Collection(removedArticlesCollection).ReplaceOne(txCtx, datastore.Eq("articleId", articleID), archived, true); err != nil {
			return err
		}
		if _, err := col.DeleteOne(txCtx, datastore.Eq("articleId", articleID)); err != nil {
			return err
		}
		_, err := ds.Collection(anthologiesCollection).UpdateMany(
			txCtx,
			datastore.Eq("items.articleId", articleID),
			datastore.NewMutation().PullFilter("items", datastore.Eq("articleId", articleID)),
		)
		return err
	})
	if err != nil {
		return err
	}

	if s.References != nil {
		detached := ds.DetachTx(ctx)
		if err := s.References.Mark(detached, "article/"+articleID, "archived"); err != nil {
			_ = ds.WithinTx(detached, func(txCtx context.Context) error {
				_, _ = ds.Collection(articlesCollection).ReplaceOne(txCtx, datastore.Eq("articleId", articleID), prevDoc, true)
				_, _ = ds.Collection(removedArticlesCollection).DeleteOne(txCtx, datastore.Eq("articleId", articleID))
				return nil
			})
			return err
		}
	}
	return nil
}

func buildSpaceFilter(q api.SpaceListQuery) datastore.Filter {
	clauses := []datastore.Filter{
		datastore.Eq("authorAccountId", q.AuthorAccountID),
		datastore.Eq("status", api.StatusPublished),
	}
	if !q.IncludeAllVisibles {
		if q.IncludeFollowers {
			clauses = append(clauses, datastore.In("visibility", []string{api.VisibilityPublic, api.VisibilityFollowersOnly}))
		} else {
			clauses = append(clauses, datastore.Eq("visibility", api.VisibilityPublic))
		}
	}
	if q.MinCreatedAt > 0 {
		clauses = append(clauses, datastore.Gte("createdAt", q.MinCreatedAt))
	}
	if q.YouthOnly {
		clauses = append(clauses, datastore.Eq("youthPoolApproved", true))
	}
	if q.Query != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Contains("title", q.Query, true),
			datastore.Contains("summary", q.Query, true),
			datastore.Contains("tags", q.Query, true),
		))
	}
	if q.CursorID != "" && q.CursorTime >= 0 {
		sortField := "createdAt"
		if q.Sort == "popular" {
			sortField = "viewCount"
		}
		clauses = append(clauses, datastore.Or(
			datastore.Lt(sortField, q.CursorTime),
			datastore.And(
				datastore.Eq(sortField, q.CursorTime),
				datastore.Lt("articleId", q.CursorID),
			),
		))
	}
	return datastore.And(clauses...)
}

// ListSpaceArticles lists published articles for space.works@1 with deterministic cursor pagination.
func (s *ArticleStore) ListSpaceArticles(ctx context.Context, q api.SpaceListQuery) ([]api.Article, bool, error) {
	ds, err := s.store()
	if err != nil {
		return nil, false, err
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 101 {
		limit = 101
	}
	sortField := "createdAt"
	if q.Sort == "popular" {
		sortField = "viewCount"
	}
	var docs []articleDoc
	if err := ds.Collection(articlesCollection).Find(
		ctx,
		buildSpaceFilter(q),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc(sortField), datastore.Desc("articleId")},
			Limit: int64(limit + 1),
		},
		&docs,
	); err != nil {
		return nil, false, err
	}
	hasMore := false
	if len(docs) > limit {
		hasMore = true
		docs = docs[:limit]
	}
	rows := make([]api.Article, 0, len(docs))
	for _, doc := range docs {
		art := fromArticleDoc(doc)
		normalizeArticleSlices(&art)
		rows = append(rows, art)
	}
	return rows, hasMore, nil
}

// CountSpaceArticles counts published articles matching space.works@1 filters.
func (s *ArticleStore) CountSpaceArticles(ctx context.Context, q api.SpaceListQuery) (int64, error) {
	ds, err := s.store()
	if err != nil {
		return 0, err
	}
	q.CursorID = ""
	q.CursorTime = 0
	return ds.Collection(articlesCollection).Count(ctx, buildSpaceFilter(q))
}

// ListFeedArticles lists published public and followers-only articles authored by q.AuthorAccountIDs
// for passive feed.sources@1 wiring with deterministic (createdAt DESC, articleId DESC) cursor pagination.
func (s *ArticleStore) ListFeedArticles(ctx context.Context, q api.FeedListQuery) ([]api.Article, bool, error) {
	if len(q.AuthorAccountIDs) == 0 {
		return []api.Article{}, false, nil
	}
	ds, err := s.store()
	if err != nil {
		return nil, false, err
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	clauses := []datastore.Filter{
		datastore.In("authorAccountId", q.AuthorAccountIDs),
		datastore.Eq("status", api.StatusPublished),
		datastore.In("visibility", []string{api.VisibilityPublic, api.VisibilityFollowersOnly}),
	}
	if q.HasCursor {
		beforeID := strings.TrimSpace(q.BeforeID)
		if beforeID != "" {
			clauses = append(clauses, datastore.Or(
				datastore.Lt("createdAt", q.BeforeCreatedAt),
				datastore.And(
					datastore.Eq("createdAt", q.BeforeCreatedAt),
					datastore.Lt("articleId", beforeID),
				),
			))
		} else {
			clauses = append(clauses, datastore.Lt("createdAt", q.BeforeCreatedAt))
		}
	}
	var docs []articleDoc
	if err := ds.Collection(articlesCollection).Find(
		ctx,
		datastore.And(clauses...),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("articleId")},
			Limit: int64(limit + 1),
		},
		&docs,
	); err != nil {
		return nil, false, err
	}
	hasMore := len(docs) > limit
	if hasMore {
		docs = docs[:limit]
	}
	rows := make([]api.Article, 0, len(docs))
	for _, doc := range docs {
		art := fromArticleDoc(doc)
		normalizeArticleSlices(&art)
		rows = append(rows, art)
	}
	return rows, hasMore, nil
}

// ListArticlesByTagIDs lists public published articles tagged with any of q.TagIDs for tags.content-sources@1.
func (s *ArticleStore) ListArticlesByTagIDs(ctx context.Context, q content.TagContentQuery) ([]api.Article, bool, error) {
	if len(q.TagIDs) == 0 {
		return []api.Article{}, false, nil
	}
	ds, err := s.store()
	if err != nil {
		return nil, false, err
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	clauses := []datastore.Filter{
		datastore.Eq("status", api.StatusPublished),
		datastore.Eq("visibility", api.VisibilityPublic),
		datastore.In("tagIds", q.TagIDs),
	}
	if q.YouthOnly {
		clauses = append(clauses, datastore.Eq("youthPoolApproved", true))
	}
	if len(q.BlockedAuthors) > 0 {
		clauses = append(clauses, datastore.Nin("authorAccountId", q.BlockedAuthors))
	}
	if len(q.BlockedTagIDs) > 0 {
		clauses = append(clauses, datastore.Nin("tagIds", q.BlockedTagIDs))
	}
	if q.HasCursor && q.BeforeTime > 0 {
		clauses = append(clauses, datastore.Or(
			datastore.Lt("publishedAt", q.BeforeTime),
			datastore.And(
				datastore.Eq("publishedAt", q.BeforeTime),
				datastore.Lt("articleId", q.BeforeID),
			),
		))
	}
	sortSpec := []datastore.SortField{datastore.Desc("publishedAt"), datastore.Desc("createdAt"), datastore.Desc("articleId")}
	if q.Sort == "hot" {
		sortSpec = []datastore.SortField{datastore.Desc("viewCount"), datastore.Desc("publishedAt"), datastore.Desc("articleId")}
	}
	var docs []articleDoc
	if err := ds.Collection(articlesCollection).Find(
		ctx,
		datastore.And(clauses...),
		datastore.FindOptions{
			Sort:  sortSpec,
			Limit: int64(limit) + 1,
		},
		&docs,
	); err != nil {
		return nil, false, err
	}
	hasMore := len(docs) > limit
	if hasMore {
		docs = docs[:limit]
	}
	rows := make([]api.Article, 0, len(docs))
	for _, doc := range docs {
		art := fromArticleDoc(doc)
		normalizeArticleSlices(&art)
		rows = append(rows, art)
	}
	return rows, hasMore, nil
}

// CountArticlesByTagIDs counts public published articles tagged with any of tagIDs for tags.content-sources@1.
func (s *ArticleStore) CountArticlesByTagIDs(ctx context.Context, tagIDs []int64) (int64, error) {
	if len(tagIDs) == 0 {
		return 0, nil
	}
	ds, err := s.store()
	if err != nil {
		return 0, err
	}
	return ds.Collection(articlesCollection).Count(ctx, datastore.And(
		datastore.Eq("status", api.StatusPublished),
		datastore.Eq("visibility", api.VisibilityPublic),
		datastore.In("tagIds", tagIDs),
	))
}

// ListPendingArticles lists articles awaiting admin moderation.
func (s *ArticleStore) ListPendingArticles(ctx context.Context, page, pageSize int) ([]api.Article, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	filter := datastore.Eq("status", api.StatusPending)
	col := ds.Collection(articlesCollection)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Article{}, 0, nil
	}
	page, pageSize = clampOffsetPage(page, pageSize)
	var docs []articleDoc
	if err := col.Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Asc("createdAt"), datastore.Asc("articleId")},
			Skip:  int64(page-1) * int64(pageSize),
			Limit: int64(pageSize),
		},
		&docs,
	); err != nil {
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

// ApproveArticle publishes a pending or rejected article and marks attached media assets approved.
func (s *ArticleStore) ApproveArticle(ctx context.Context, articleID string, youthPoolApproved *bool, _ string, now int64) (api.Article, error) {
	ds, err := s.store()
	if err != nil {
		return api.Article{}, err
	}
	ts := s.nowMillis(now)
	var (
		prevDoc articleDoc
		out     api.Article
	)
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		col := ds.Collection(articlesCollection)
		if err := col.FindOne(txCtx, datastore.Eq("articleId", articleID), datastore.FindOneOptions{}, &prevDoc); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if prevDoc.Status == api.StatusPublished {
			return api.ErrAlreadyPublished
		}
		mut := datastore.NewMutation().
			Set("status", api.StatusPublished).
			Set("rejectReason", "").
			Set("updatedAt", ts)
		if prevDoc.PublishedAt == 0 {
			mut = mut.Set("publishedAt", ts)
		}
		if youthPoolApproved != nil {
			mut = mut.Set("youthPoolApproved", *youthPoolApproved)
		}
		var outDoc articleDoc
		if err := col.FindOneAndUpdate(
			txCtx,
			datastore.Eq("articleId", articleID),
			mut,
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&outDoc,
		); err != nil {
			return err
		}
		out = fromArticleDoc(outDoc)
		normalizeArticleSlices(&out)
		return nil
	})
	if err != nil {
		return api.Article{}, err
	}
	if s.References != nil {
		detached := ds.DetachTx(ctx)
		if err := s.References.Mark(detached, "article/"+articleID, "approved"); err != nil {
			_, _ = ds.Collection(articlesCollection).ReplaceOne(detached, datastore.Eq("articleId", articleID), prevDoc, false)
			return api.Article{}, err
		}
	}
	return out, nil
}

// RejectArticle rejects a pending article with a moderation reason.
func (s *ArticleStore) RejectArticle(ctx context.Context, articleID, reason, _ string, now int64) (api.Article, error) {
	ds, err := s.store()
	if err != nil {
		return api.Article{}, err
	}
	ts := s.nowMillis(now)
	var out api.Article
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		col := ds.Collection(articlesCollection)
		var cur articleDoc
		if err := col.FindOne(txCtx, datastore.Eq("articleId", articleID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.Status == api.StatusPublished {
			return api.ErrAlreadyPublished
		}
		var outDoc articleDoc
		if err := col.FindOneAndUpdate(
			txCtx,
			datastore.Eq("articleId", articleID),
			datastore.NewMutation().
				Set("status", api.StatusRejected).
				Set("rejectReason", reason).
				Set("updatedAt", ts),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&outDoc,
		); err != nil {
			return err
		}
		out = fromArticleDoc(outDoc)
		normalizeArticleSlices(&out)
		return nil
	})
	return out, err
}

// ListRevisions returns immutable revision snapshots for an article in descending revision order.
func (s *ArticleStore) ListRevisions(ctx context.Context, articleID string, page, pageSize int) ([]api.Revision, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	col := ds.Collection(revisionsCollection)
	filter := datastore.Eq("articleId", articleID)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Revision{}, 0, nil
	}
	page, pageSize = clampOffsetPage(page, pageSize)
	var docs []revisionDoc
	if err := col.Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("revisionNumber")},
			Skip:  int64(page-1) * int64(pageSize),
			Limit: int64(pageSize),
		},
		&docs,
	); err != nil {
		return nil, 0, err
	}
	rows := make([]api.Revision, 0, len(docs))
	for _, rev := range docs {
		rows = append(rows, fromRevisionDoc(rev))
	}
	return rows, total, nil
}

// GetRevision fetches one specific revision snapshot for an article.
func (s *ArticleStore) GetRevision(ctx context.Context, articleID string, revisionNumber int) (api.Revision, error) {
	ds, err := s.store()
	if err != nil {
		return api.Revision{}, err
	}
	var rev revisionDoc
	if err := ds.Collection(revisionsCollection).FindOne(
		ctx,
		datastore.And(
			datastore.Eq("articleId", articleID),
			datastore.Eq("revisionNumber", revisionNumber),
		),
		datastore.FindOneOptions{},
		&rev,
	); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.Revision{}, api.ErrRevisionNotFound
		}
		return api.Revision{}, err
	}
	return fromRevisionDoc(rev), nil
}

// CreateErrata persists a reader-submitted errata suggestion against an article revision.
func (s *ArticleStore) CreateErrata(ctx context.Context, in api.CreateErrataInput) (api.Errata, error) {
	ds, err := s.store()
	if err != nil {
		return api.Errata{}, err
	}
	now := s.nowMillis(in.Now)
	errataID, err := s.newUUID(now)
	if err != nil {
		return api.Errata{}, err
	}
	doc := api.Errata{
		ErrataID:          errataID,
		ArticleID:         in.ArticleID,
		RevisionNumber:    in.RevisionNumber,
		ProposerAccountID: in.ProposerAccountID,
		ProposerUID:       in.ProposerUID,
		ParagraphHash:     in.ParagraphHash,
		OriginalExcerpt:   in.OriginalExcerpt,
		SuggestedExcerpt:  in.SuggestedExcerpt,
		Reason:            in.Reason,
		Status:            api.ErrataStatusPending,
		CreatedAt:         now,
	}
	if err := ds.Collection(errataCollection).InsertOne(ctx, toErrataDoc(doc)); err != nil {
		return api.Errata{}, err
	}
	return doc, nil
}

// GetErrata fetches one errata record scoped to its articleId.
func (s *ArticleStore) GetErrata(ctx context.Context, articleID, errataID string) (api.Errata, error) {
	ds, err := s.store()
	if err != nil {
		return api.Errata{}, err
	}
	var doc errataDoc
	if err := ds.Collection(errataCollection).FindOne(
		ctx,
		datastore.And(
			datastore.Eq("articleId", articleID),
			datastore.Eq("errataId", errataID),
		),
		datastore.FindOneOptions{},
		&doc,
	); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.Errata{}, api.ErrErrataNotFound
		}
		return api.Errata{}, err
	}
	return fromErrataDoc(doc), nil
}

// ListErrata returns errata visible to the caller (all for author; accepted + own for readers).
func (s *ArticleStore) ListErrata(ctx context.Context, articleID, viewerAccountID string, isAuthor bool, status string, page, pageSize int) ([]api.Errata, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	clauses := []datastore.Filter{datastore.Eq("articleId", articleID)}
	if isAuthor {
		if status != "" && status != "all" {
			clauses = append(clauses, datastore.Eq("status", status))
		}
	} else {
		if viewerAccountID != "" {
			visClause := datastore.Or(
				datastore.Eq("status", api.ErrataStatusAccepted),
				datastore.Eq("proposerAccountId", viewerAccountID),
			)
			clauses = append(clauses, visClause)
			if status != "" && status != "all" {
				clauses = append(clauses, datastore.Eq("status", status))
			}
		} else {
			if status != "" && status != "all" && status != api.ErrataStatusAccepted {
				return []api.Errata{}, 0, nil
			}
			clauses = append(clauses, datastore.Eq("status", api.ErrataStatusAccepted))
		}
	}
	filter := datastore.And(clauses...)
	col := ds.Collection(errataCollection)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Errata{}, 0, nil
	}
	page, pageSize = clampOffsetPage(page, pageSize)
	var docs []errataDoc
	if err := col.Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("errataId")},
			Skip:  int64(page-1) * int64(pageSize),
			Limit: int64(pageSize),
		},
		&docs,
	); err != nil {
		return nil, 0, err
	}
	rows := make([]api.Errata, 0, len(docs))
	for _, doc := range docs {
		rows = append(rows, fromErrataDoc(doc))
	}
	return rows, total, nil
}

// AcceptErrata marks a pending errata accepted, optionally applies the replacement to the article,
// and atomically records a new revision attributed to errataId.
func (s *ArticleStore) AcceptErrata(ctx context.Context, in api.AcceptErrataInput) (api.Errata, api.Article, *api.Revision, error) {
	ds, err := s.store()
	if err != nil {
		return api.Errata{}, api.Article{}, nil, err
	}
	now := s.nowMillis(in.Now)
	var (
		prevArtDoc    articleDoc
		prevErrataDoc errataDoc
		cur           api.Article
		outErrata     api.Errata
		outArticle    api.Article
		outRev        *api.Revision
	)

	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		artCol := ds.Collection(articlesCollection)
		errCol := ds.Collection(errataCollection)

		if err := artCol.FindOne(txCtx, datastore.Eq("articleId", in.ArticleID), datastore.FindOneOptions{}, &prevArtDoc); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		cur = fromArticleDoc(prevArtDoc)
		if cur.AuthorAccountID != in.ActorAccountID {
			return api.ErrForbidden
		}
		normalizeArticleSlices(&cur)

		if err := errCol.FindOneAndUpdate(
			txCtx,
			datastore.And(
				datastore.Eq("articleId", in.ArticleID),
				datastore.Eq("errataId", in.ErrataID),
				datastore.Eq("status", api.ErrataStatusPending),
			),
			datastore.NewMutation().
				Set("status", api.ErrataStatusAccepted).
				Set("reviewNote", in.ReviewNote).
				Set("reviewedBy", in.ActorAccountID).
				Set("reviewedAt", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: false},
			&prevErrataDoc,
		); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				var exists errataDoc
				if lookupErr := errCol.FindOne(
					txCtx,
					datastore.And(datastore.Eq("articleId", in.ArticleID), datastore.Eq("errataId", in.ErrataID)),
					datastore.FindOneOptions{},
					&exists,
				); lookupErr != nil {
					if errors.Is(lookupErr, datastore.ErrNotFound) {
						return api.ErrErrataNotFound
					}
					return lookupErr
				}
				return api.ErrErrataAlreadyReviewed
			}
			return err
		}
		acceptedDoc := prevErrataDoc
		acceptedDoc.Status = api.ErrataStatusAccepted
		acceptedDoc.ReviewNote = in.ReviewNote
		acceptedDoc.ReviewedBy = in.ActorAccountID
		acceptedDoc.ReviewedAt = now
		outErrata = fromErrataDoc(acceptedDoc)

		next := cur
		if in.ApplyReplacement {
			next.Format = in.NewFormat
			next.Markdown = in.NewMarkdown
			next.ASTBlocks = in.NewASTBlocks
			next.SanitizedHTML = in.NewSanitizedHTML
			next.WordCount = in.NewWordCount
			next.ReadingTimeSeconds = in.NewReadingTime
			next.TOC = in.NewTOC
			next.Paragraphs = in.NewParagraphs
			next.EmbeddedRefs = in.NewEmbeddedRefs
			next.ImageKeys = in.NewImageKeys
			next.CurrentRevision = cur.CurrentRevision + 1
			next.UpdatedAt = now
			normalizeArticleSlices(&next)

			if _, err := artCol.ReplaceOne(txCtx, datastore.Eq("articleId", cur.ArticleID), toArticleDoc(next), false); err != nil {
				return err
			}
			rev := api.Revision{
				ArticleID:       cur.ArticleID,
				RevisionNumber:  next.CurrentRevision,
				Title:           next.Title,
				Summary:         next.Summary,
				Format:          next.Format,
				Markdown:        next.Markdown,
				ASTBlocks:       next.ASTBlocks,
				ChangeSummary:   in.ChangeSummary,
				EditorAccountID: in.ActorAccountID,
				ErrataID:        in.ErrataID,
				CreatedAt:       now,
			}
			if err := ds.Collection(revisionsCollection).InsertOne(txCtx, toRevisionDoc(rev)); err != nil {
				return err
			}
			outRev = &rev
		}
		outArticle = next
		return nil
	})
	if err != nil {
		return api.Errata{}, api.Article{}, nil, err
	}

	if in.ApplyReplacement && s.References != nil {
		detached := ds.DetachTx(ctx)
		if err := s.syncArticleAssets(detached, cur.AuthorAccountID, cur.ArticleID, cur.Cover, outArticle.Cover, cur.ImageKeys, outArticle.ImageKeys); err != nil {
			_ = ds.WithinTx(detached, func(txCtx context.Context) error {
				_, _ = ds.Collection(articlesCollection).ReplaceOne(txCtx, datastore.Eq("articleId", cur.ArticleID), prevArtDoc, false)
				if outRev != nil {
					_, _ = ds.Collection(revisionsCollection).DeleteOne(txCtx, datastore.And(
						datastore.Eq("articleId", cur.ArticleID),
						datastore.Eq("revisionNumber", outRev.RevisionNumber),
					))
				}
				_, _ = ds.Collection(errataCollection).ReplaceOne(txCtx, datastore.And(
					datastore.Eq("articleId", in.ArticleID),
					datastore.Eq("errataId", in.ErrataID),
				), prevErrataDoc, false)
				return nil
			})
			return api.Errata{}, api.Article{}, nil, err
		}
	}
	return outErrata, outArticle, outRev, nil
}

// RejectErrata transitions a pending errata entry to rejected with an optional author note.
func (s *ArticleStore) RejectErrata(ctx context.Context, in api.RejectErrataInput) (api.Errata, error) {
	ds, err := s.store()
	if err != nil {
		return api.Errata{}, err
	}
	now := s.nowMillis(in.Now)
	var out api.Errata
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		artCol := ds.Collection(articlesCollection)
		errCol := ds.Collection(errataCollection)

		var cur articleDoc
		if err := artCol.FindOne(txCtx, datastore.Eq("articleId", in.ArticleID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.AuthorAccountID != in.ActorAccountID {
			return api.ErrForbidden
		}

		var outDoc errataDoc
		if err := errCol.FindOneAndUpdate(
			txCtx,
			datastore.And(
				datastore.Eq("articleId", in.ArticleID),
				datastore.Eq("errataId", in.ErrataID),
				datastore.Eq("status", api.ErrataStatusPending),
			),
			datastore.NewMutation().
				Set("status", api.ErrataStatusRejected).
				Set("reviewNote", in.ReviewNote).
				Set("reviewedBy", in.ActorAccountID).
				Set("reviewedAt", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&outDoc,
		); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				var exists errataDoc
				if lookupErr := errCol.FindOne(
					txCtx,
					datastore.And(datastore.Eq("articleId", in.ArticleID), datastore.Eq("errataId", in.ErrataID)),
					datastore.FindOneOptions{},
					&exists,
				); lookupErr != nil {
					if errors.Is(lookupErr, datastore.ErrNotFound) {
						return api.ErrErrataNotFound
					}
					return lookupErr
				}
				return api.ErrErrataAlreadyReviewed
			}
			return err
		}
		out = fromErrataDoc(outDoc)
		return nil
	})
	return out, err
}

// CreateAnthology creates a new creator anthology series.
func (s *ArticleStore) CreateAnthology(ctx context.Context, in api.CreateAnthologyInput) (api.Anthology, error) {
	ds, err := s.store()
	if err != nil {
		return api.Anthology{}, err
	}
	now := s.nowMillis(in.Now)
	anthologyID, err := s.newUUID(now)
	if err != nil {
		return api.Anthology{}, err
	}
	doc := api.Anthology{
		AnthologyID:     anthologyID,
		OwnerAccountID:  in.OwnerAccountID,
		OwnerUID:        in.OwnerUID,
		Title:           in.Title,
		Description:     in.Description,
		Cover:           in.Cover,
		Completed:       in.Completed,
		Items:           []api.AnthologyItem{},
		SubscriberCount: 0,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := ds.Collection(anthologiesCollection).InsertOne(ctx, toAnthologyDoc(doc)); err != nil {
		return api.Anthology{}, err
	}
	if s.References != nil && doc.Cover != "" {
		detached := ds.DetachTx(ctx)
		if err := s.References.Attach(detached, doc.OwnerAccountID, api.PurposeArticleCover, "anthology/"+anthologyID, "cover", doc.Cover); err != nil {
			_, _ = ds.Collection(anthologiesCollection).DeleteOne(detached, datastore.Eq("anthologyId", anthologyID))
			return api.Anthology{}, mapAssetRefError(err)
		}
	}
	return doc, nil
}

// GetAnthology fetches one anthology by anthologyId.
func (s *ArticleStore) GetAnthology(ctx context.Context, anthologyID string) (api.Anthology, error) {
	ds, err := s.store()
	if err != nil {
		return api.Anthology{}, err
	}
	var doc anthologyDoc
	if err := ds.Collection(anthologiesCollection).FindOne(ctx, datastore.Eq("anthologyId", anthologyID), datastore.FindOneOptions{}, &doc); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.Anthology{}, api.ErrAnthologyNotFound
		}
		return api.Anthology{}, err
	}
	anth := fromAnthologyDoc(doc)
	normalizeAnthologySlices(&anth)
	return anth, nil
}

// ListAnthologies lists anthologies filtered by owner, completion status, or search text.
func (s *ArticleStore) ListAnthologies(ctx context.Context, q api.ListAnthologiesQuery) ([]api.Anthology, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	var clauses []datastore.Filter
	if q.OwnerAccountID != "" {
		clauses = append(clauses, datastore.Eq("ownerAccountId", q.OwnerAccountID))
	}
	if q.OwnerUID > 0 {
		clauses = append(clauses, datastore.Eq("ownerUid", q.OwnerUID))
	}
	if q.Completed != nil {
		clauses = append(clauses, datastore.Eq("completed", *q.Completed))
	}
	if q.Query != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Contains("title", q.Query, true),
			datastore.Contains("description", q.Query, true),
		))
	}
	filter := datastore.And(clauses...)
	col := ds.Collection(anthologiesCollection)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Anthology{}, 0, nil
	}
	page, pageSize := clampOffsetPage(q.Page, q.PageSize)
	var docs []anthologyDoc
	if err := col.Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("anthologyId")},
			Skip:  int64(page-1) * int64(pageSize),
			Limit: int64(pageSize),
		},
		&docs,
	); err != nil {
		return nil, 0, err
	}
	rows := make([]api.Anthology, 0, len(docs))
	for _, doc := range docs {
		anth := fromAnthologyDoc(doc)
		normalizeAnthologySlices(&anth)
		rows = append(rows, anth)
	}
	return rows, total, nil
}

// UpdateAnthology updates metadata and completion flag on an owned anthology.
func (s *ArticleStore) UpdateAnthology(ctx context.Context, in api.UpdateAnthologyInput) (api.Anthology, error) {
	ds, err := s.store()
	if err != nil {
		return api.Anthology{}, err
	}
	now := s.nowMillis(in.Now)
	var (
		prevDoc  anthologyDoc
		newCover string
		out      api.Anthology
	)
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		col := ds.Collection(anthologiesCollection)
		if err := col.FindOne(txCtx, datastore.Eq("anthologyId", in.AnthologyID), datastore.FindOneOptions{}, &prevDoc); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrAnthologyNotFound
			}
			return err
		}
		if prevDoc.OwnerAccountID != in.ActorAccountID {
			return api.ErrForbidden
		}
		mut := datastore.NewMutation().Set("updatedAt", now)
		newCover = prevDoc.Cover
		if in.Title != nil {
			mut = mut.Set("title", *in.Title)
		}
		if in.Description != nil {
			mut = mut.Set("description", *in.Description)
		}
		if in.Cover != nil {
			mut = mut.Set("cover", *in.Cover)
			newCover = *in.Cover
		}
		if in.Completed != nil {
			mut = mut.Set("completed", *in.Completed)
		}
		var outDoc anthologyDoc
		if err := col.FindOneAndUpdate(
			txCtx,
			datastore.Eq("anthologyId", in.AnthologyID),
			mut,
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&outDoc,
		); err != nil {
			return err
		}
		out = fromAnthologyDoc(outDoc)
		normalizeAnthologySlices(&out)
		return nil
	})
	if err != nil {
		return api.Anthology{}, err
	}

	if s.References != nil && newCover != prevDoc.Cover {
		detached := ds.DetachTx(ctx)
		entity := "anthology/" + in.AnthologyID
		var refErr error
		if newCover != "" {
			refErr = s.References.Attach(detached, prevDoc.OwnerAccountID, api.PurposeArticleCover, entity, "cover", newCover)
		} else if prevDoc.Cover != "" {
			refErr = s.References.Detach(detached, prevDoc.OwnerAccountID, api.PurposeArticleCover, entity, "cover")
		}
		if refErr != nil {
			_, _ = ds.Collection(anthologiesCollection).ReplaceOne(detached, datastore.Eq("anthologyId", in.AnthologyID), prevDoc, false)
			return api.Anthology{}, mapAssetRefError(refErr)
		}
	}
	return out, nil
}

// DeleteAnthology deletes an owned anthology and its subscription rows atomically.
func (s *ArticleStore) DeleteAnthology(ctx context.Context, anthologyID, actorAccountID string) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	var (
		prevDoc anthologyDoc
		subs    []anthologySubscriptionDoc
	)
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		col := ds.Collection(anthologiesCollection)
		if err := col.FindOne(txCtx, datastore.Eq("anthologyId", anthologyID), datastore.FindOneOptions{}, &prevDoc); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrAnthologyNotFound
			}
			return err
		}
		if prevDoc.OwnerAccountID != actorAccountID {
			return api.ErrForbidden
		}
		if s.References != nil && prevDoc.Cover != "" {
			_ = ds.Collection(anthologySubscriptionsCollection).Find(txCtx, datastore.Eq("anthologyId", anthologyID), datastore.FindOptions{}, &subs)
		}
		if _, err := col.DeleteOne(txCtx, datastore.Eq("anthologyId", anthologyID)); err != nil {
			return err
		}
		_, err := ds.Collection(anthologySubscriptionsCollection).DeleteMany(txCtx, datastore.Eq("anthologyId", anthologyID))
		return err
	})
	if err != nil {
		return err
	}

	if s.References != nil && prevDoc.Cover != "" {
		detached := ds.DetachTx(ctx)
		if err := s.References.Detach(detached, prevDoc.OwnerAccountID, api.PurposeArticleCover, "anthology/"+anthologyID, "cover"); err != nil {
			_ = ds.WithinTx(detached, func(txCtx context.Context) error {
				_, _ = ds.Collection(anthologiesCollection).ReplaceOne(txCtx, datastore.Eq("anthologyId", anthologyID), prevDoc, true)
				if len(subs) > 0 {
					docs := make([]any, len(subs))
					for i, sub := range subs {
						docs[i] = sub
					}
					_ = ds.Collection(anthologySubscriptionsCollection).InsertMany(txCtx, docs, false)
				}
				return nil
			})
			return mapAssetRefError(err)
		}
	}
	return nil
}

// SetAnthologyArticles validates author ownership of every referenced article and saves ordered items.
func (s *ArticleStore) SetAnthologyArticles(ctx context.Context, anthologyID, actorAccountID string, items []api.AnthologyItem, now int64) (api.Anthology, error) {
	ds, err := s.store()
	if err != nil {
		return api.Anthology{}, err
	}
	ts := s.nowMillis(now)
	var out api.Anthology
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		anthCol := ds.Collection(anthologiesCollection)
		var cur anthologyDoc
		if err := anthCol.FindOne(txCtx, datastore.Eq("anthologyId", anthologyID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrAnthologyNotFound
			}
			return err
		}
		if cur.OwnerAccountID != actorAccountID {
			return api.ErrForbidden
		}

		ordered := slices.Clone(items)
		if ordered == nil {
			ordered = []api.AnthologyItem{}
		}
		if len(ordered) > 0 {
			ids := make([]string, 0, len(ordered))
			for _, it := range ordered {
				ids = append(ids, it.ArticleID)
			}
			ownedCount, err := ds.Collection(articlesCollection).Count(txCtx, datastore.And(
				datastore.In("articleId", ids),
				datastore.Eq("authorAccountId", actorAccountID),
			))
			if err != nil {
				return err
			}
			if int(ownedCount) != len(ids) {
				return api.ErrAnthologyArticleAccess
			}
			sort.SliceStable(ordered, func(i, j int) bool {
				return ordered[i].Order < ordered[j].Order
			})
		}

		var outDoc anthologyDoc
		if err := anthCol.FindOneAndUpdate(
			txCtx,
			datastore.Eq("anthologyId", anthologyID),
			datastore.NewMutation().
				Set("items", toAnthologyItemDocs(ordered)).
				Set("updatedAt", ts),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&outDoc,
		); err != nil {
			return err
		}
		out = fromAnthologyDoc(outDoc)
		normalizeAnthologySlices(&out)
		return nil
	})
	return out, err
}

// SubscribeAnthology idempotently subscribes accountID and atomically increments subscriberCount when newly created.
func (s *ArticleStore) SubscribeAnthology(ctx context.Context, anthologyID, accountID string, now int64) (api.Anthology, bool, error) {
	ds, err := s.store()
	if err != nil {
		return api.Anthology{}, false, err
	}
	ts := s.nowMillis(now)
	var (
		out     api.Anthology
		created bool
	)
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		anthCol := ds.Collection(anthologiesCollection)
		var outDoc anthologyDoc
		if err := anthCol.FindOne(txCtx, datastore.Eq("anthologyId", anthologyID), datastore.FindOneOptions{}, &outDoc); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrAnthologyNotFound
			}
			return err
		}
		res, err := ds.Collection(anthologySubscriptionsCollection).UpdateOne(
			txCtx,
			datastore.And(
				datastore.Eq("anthologyId", anthologyID),
				datastore.Eq("accountId", accountID),
			),
			datastore.NewMutation().
				SetOnInsert("anthologyId", anthologyID).
				SetOnInsert("accountId", accountID).
				SetOnInsert("subscribedAt", ts),
			true,
		)
		if err != nil {
			return err
		}
		if res.Upserted > 0 {
			created = true
			if err := anthCol.FindOneAndUpdate(
				txCtx,
				datastore.Eq("anthologyId", anthologyID),
				datastore.NewMutation().Inc("subscriberCount", int64(1)),
				datastore.FindOneAndUpdateOptions{ReturnAfter: true},
				&outDoc,
			); err != nil {
				return err
			}
		}
		out = fromAnthologyDoc(outDoc)
		normalizeAnthologySlices(&out)
		return nil
	})
	return out, created, err
}

// UnsubscribeAnthology idempotently removes a subscription and atomically decrements subscriberCount when present.
func (s *ArticleStore) UnsubscribeAnthology(ctx context.Context, anthologyID, accountID string) (api.Anthology, bool, error) {
	ds, err := s.store()
	if err != nil {
		return api.Anthology{}, false, err
	}
	var (
		out     api.Anthology
		removed bool
	)
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		anthCol := ds.Collection(anthologiesCollection)
		var outDoc anthologyDoc
		if err := anthCol.FindOne(txCtx, datastore.Eq("anthologyId", anthologyID), datastore.FindOneOptions{}, &outDoc); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrAnthologyNotFound
			}
			return err
		}
		deleted, err := ds.Collection(anthologySubscriptionsCollection).DeleteOne(
			txCtx,
			datastore.And(
				datastore.Eq("anthologyId", anthologyID),
				datastore.Eq("accountId", accountID),
			),
		)
		if err != nil {
			return err
		}
		if deleted > 0 {
			removed = true
			if err := anthCol.FindOneAndUpdate(
				txCtx,
				datastore.And(
					datastore.Eq("anthologyId", anthologyID),
					datastore.Gt("subscriberCount", int64(0)),
				),
				datastore.NewMutation().Inc("subscriberCount", int64(-1)),
				datastore.FindOneAndUpdateOptions{ReturnAfter: true},
				&outDoc,
			); err != nil && !errors.Is(err, datastore.ErrNotFound) {
				return err
			}
		}
		out = fromAnthologyDoc(outDoc)
		normalizeAnthologySlices(&out)
		return nil
	})
	return out, removed, err
}

// IsSubscribedAnthology checks whether accountID currently subscribes to anthologyID.
func (s *ArticleStore) IsSubscribedAnthology(ctx context.Context, anthologyID, accountID string) (bool, error) {
	if accountID == "" {
		return false, nil
	}
	ds, err := s.store()
	if err != nil {
		return false, err
	}
	var row struct {
		ID string `store:"_id"`
	}
	err = ds.Collection(anthologySubscriptionsCollection).FindOne(
		ctx,
		datastore.And(
			datastore.Eq("anthologyId", anthologyID),
			datastore.Eq("accountId", accountID),
		),
		datastore.FindOneOptions{Projection: []string{"_id"}},
		&row,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// ListSubscribedAnthologies lists anthologies subscribed by accountID in descending subscription order.
func (s *ArticleStore) ListSubscribedAnthologies(ctx context.Context, accountID string, page, pageSize int) ([]api.Anthology, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	subCol := ds.Collection(anthologySubscriptionsCollection)
	filter := datastore.Eq("accountId", accountID)
	total, err := subCol.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Anthology{}, 0, nil
	}
	page, pageSize = clampOffsetPage(page, pageSize)
	var subs []anthologySubscriptionDoc
	if err := subCol.Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("subscribedAt"), datastore.Desc("anthologyId")},
			Skip:  int64(page-1) * int64(pageSize),
			Limit: int64(pageSize),
		},
		&subs,
	); err != nil {
		return nil, 0, err
	}
	ids := make([]string, 0, len(subs))
	for _, sub := range subs {
		ids = append(ids, sub.AnthologyID)
	}
	if len(ids) == 0 {
		return []api.Anthology{}, total, nil
	}

	var anthDocs []anthologyDoc
	if err := ds.Collection(anthologiesCollection).Find(ctx, datastore.In("anthologyId", ids), datastore.FindOptions{}, &anthDocs); err != nil {
		return nil, 0, err
	}
	byID := make(map[string]api.Anthology, len(anthDocs))
	for _, doc := range anthDocs {
		a := fromAnthologyDoc(doc)
		normalizeAnthologySlices(&a)
		byID[a.AnthologyID] = a
	}
	ordered := make([]api.Anthology, 0, len(ids))
	for _, id := range ids {
		if a, ok := byID[id]; ok {
			ordered = append(ordered, a)
		}
	}
	return ordered, total, nil
}

// ExportAccountData exports an account's authored articles, anthologies, subscriptions, and proposed errata.
func (s *ArticleStore) ExportAccountData(ctx context.Context, accountID string) (api.ExportBundle, error) {
	ds, err := s.store()
	if err != nil {
		return api.ExportBundle{}, err
	}
	bundle := api.ExportBundle{
		Articles:               []api.Article{},
		Anthologies:            []api.Anthology{},
		AnthologySubscriptions: []api.AnthologySubscription{},
		Errata:                 []api.Errata{},
	}

	var articleDocs []articleDoc
	if err := ds.Collection(articlesCollection).Find(ctx, datastore.Eq("authorAccountId", accountID), datastore.FindOptions{}, &articleDocs); err != nil {
		return api.ExportBundle{}, err
	}
	bundle.Articles = make([]api.Article, 0, len(articleDocs))
	for _, doc := range articleDocs {
		art := fromArticleDoc(doc)
		normalizeArticleSlices(&art)
		bundle.Articles = append(bundle.Articles, art)
	}

	var anthologyDocs []anthologyDoc
	if err := ds.Collection(anthologiesCollection).Find(ctx, datastore.Eq("ownerAccountId", accountID), datastore.FindOptions{}, &anthologyDocs); err != nil {
		return api.ExportBundle{}, err
	}
	bundle.Anthologies = make([]api.Anthology, 0, len(anthologyDocs))
	for _, doc := range anthologyDocs {
		anth := fromAnthologyDoc(doc)
		normalizeAnthologySlices(&anth)
		bundle.Anthologies = append(bundle.Anthologies, anth)
	}

	var subDocs []anthologySubscriptionDoc
	if err := ds.Collection(anthologySubscriptionsCollection).Find(ctx, datastore.Eq("accountId", accountID), datastore.FindOptions{}, &subDocs); err != nil {
		return api.ExportBundle{}, err
	}
	bundle.AnthologySubscriptions = make([]api.AnthologySubscription, 0, len(subDocs))
	for _, doc := range subDocs {
		bundle.AnthologySubscriptions = append(bundle.AnthologySubscriptions, fromAnthologySubscriptionDoc(doc))
	}

	var errataDocs []errataDoc
	if err := ds.Collection(errataCollection).Find(ctx, datastore.Eq("proposerAccountId", accountID), datastore.FindOptions{}, &errataDocs); err != nil {
		return api.ExportBundle{}, err
	}
	bundle.Errata = make([]api.Errata, 0, len(errataDocs))
	for _, doc := range errataDocs {
		bundle.Errata = append(bundle.Errata, fromErrataDoc(doc))
	}

	return bundle, nil
}

// CleanupAccountData deletes private and unpublished draft/pending/rejected articles, their revisions/errata,
// and removes the account's anthology subscriptions while adjusting subscriber counters.
func (s *ArticleStore) CleanupAccountData(ctx context.Context, accountID string) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	return ds.WithinTx(ctx, func(txCtx context.Context) error {
		artCol := ds.Collection(articlesCollection)
		purgeFilter := datastore.And(
			datastore.Eq("authorAccountId", accountID),
			datastore.Or(
				datastore.Eq("visibility", api.VisibilityPrivate),
				datastore.In("status", []string{api.StatusDraft, api.StatusPending, api.StatusRejected}),
			),
		)
		var artRows []struct {
			ArticleID string `store:"articleId"`
		}
		if err := artCol.Find(txCtx, purgeFilter, datastore.FindOptions{Projection: []string{"articleId"}}, &artRows); err != nil {
			return err
		}
		var purgeIDs []string
		for _, row := range artRows {
			if row.ArticleID != "" {
				purgeIDs = append(purgeIDs, row.ArticleID)
			}
		}

		if len(purgeIDs) > 0 {
			if _, err := artCol.DeleteMany(txCtx, datastore.In("articleId", purgeIDs)); err != nil {
				return err
			}
			if _, err := ds.Collection(revisionsCollection).DeleteMany(txCtx, datastore.In("articleId", purgeIDs)); err != nil {
				return err
			}
			if _, err := ds.Collection(errataCollection).DeleteMany(txCtx, datastore.In("articleId", purgeIDs)); err != nil {
				return err
			}
			if _, err := ds.Collection(anthologiesCollection).UpdateMany(
				txCtx,
				datastore.In("items.articleId", purgeIDs),
				datastore.NewMutation().PullFilter("items", datastore.In("articleId", purgeIDs)),
			); err != nil {
				return err
			}
		}

		subCol := ds.Collection(anthologySubscriptionsCollection)
		var subRows []struct {
			AnthologyID string `store:"anthologyId"`
		}
		if err := subCol.Find(txCtx, datastore.Eq("accountId", accountID), datastore.FindOptions{Projection: []string{"anthologyId"}}, &subRows); err != nil {
			return err
		}
		var subAnthologyIDs []string
		for _, row := range subRows {
			if row.AnthologyID != "" {
				subAnthologyIDs = append(subAnthologyIDs, row.AnthologyID)
			}
		}

		if len(subAnthologyIDs) > 0 {
			if _, err := subCol.DeleteMany(txCtx, datastore.Eq("accountId", accountID)); err != nil {
				return err
			}
			if _, err := ds.Collection(anthologiesCollection).UpdateMany(
				txCtx,
				datastore.And(
					datastore.In("anthologyId", subAnthologyIDs),
					datastore.Gt("subscriberCount", int64(0)),
				),
				datastore.NewMutation().Inc("subscriberCount", int64(-1)),
			); err != nil {
				return err
			}
		}
		return nil
	})
}

func clampOffsetPage(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	return page, pageSize
}
