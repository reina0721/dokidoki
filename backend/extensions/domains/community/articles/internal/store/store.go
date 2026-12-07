package store

import (
	"context"
	"errors"
	"io"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

// AssetReferences structurally matches assets.references@1 without cross-leaf Go imports.
type AssetReferences interface {
	Attach(ctx context.Context, owner, purpose, entity, slot, name string) error
	Mark(ctx context.Context, entity, stage string) error
	Detach(ctx context.Context, owner, purpose, entity, slot string) error
}

// ArticleStore implements api.Store over MongoDB collections owned by domains.articles.
type ArticleStore struct {
	DB         docconn.Connection
	Tx         transaction.Transactor
	Clock      clock.Source
	Random     io.Reader
	References AssetReferences
}

func (s *ArticleStore) database() (*mongo.Database, error) {
	if s == nil || s.DB == nil {
		return nil, errors.New("articles database unavailable")
	}
	db := docconn.Database(s.DB)
	if db == nil {
		return nil, errors.New("articles database unavailable")
	}
	return db, nil
}

func (s *ArticleStore) withTx(ctx context.Context, fn func(context.Context) error) error {
	if s.Tx != nil {
		return s.Tx.Within(ctx, fn)
	}
	return fn(ctx)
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
	db, err := s.database()
	if err != nil {
		return api.Article{}, err
	}
	now := s.nowMillis(in.Now)
	articleID, err := s.newUUID(now)
	if err != nil {
		return api.Article{}, err
	}

	doc := api.Article{
		ArticleID:          articleID,
		AuthorAccountID:    in.AuthorAccountID,
		AuthorUID:          in.AuthorUID,
		Title:              in.Title,
		Summary:            in.Summary,
		Cover:              in.Cover,
		Format:             in.Format,
		Markdown:           in.Markdown,
		ASTBlocks:          in.ASTBlocks,
		SanitizedHTML:      in.SanitizedHTML,
		WordCount:          in.WordCount,
		ReadingTimeSeconds: in.ReadingTimeSeconds,
		TOC:                in.TOC,
		Paragraphs:         in.Paragraphs,
		EmbeddedRefs:       in.EmbeddedRefs,
		ImageKeys:          in.ImageKeys,
		Tags:               in.Tags,
		Visibility:         in.Visibility,
		Status:             in.Status,
		AgeRating:          in.AgeRating,
		YouthPoolApproved:  false,
		CommentPolicy:      in.CommentPolicy,
		IPRegion:           in.IPRegion,
		CurrentRevision:    1,
		ViewCount:          0,
		CreatedAt:          now,
		UpdatedAt:          now,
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

	err = s.withTx(ctx, func(tx context.Context) error {
		if _, err := db.Collection(articlesCollection).InsertOne(tx, toArticleDoc(doc)); err != nil {
			return err
		}
		if _, err := db.Collection(revisionsCollection).InsertOne(tx, toRevisionDoc(rev)); err != nil {
			return err
		}
		return s.syncArticleAssets(tx, in.AuthorAccountID, articleID, "", doc.Cover, nil, doc.ImageKeys)
	})
	if err != nil {
		return api.Article{}, err
	}
	return doc, nil
}

// GetArticle fetches a single article by its UUIDv7 articleId.
func (s *ArticleStore) GetArticle(ctx context.Context, articleID string) (api.Article, error) {
	db, err := s.database()
	if err != nil {
		return api.Article{}, err
	}
	var doc articleDoc
	if err := db.Collection(articlesCollection).FindOne(ctx, bson.M{"articleId": articleID}).Decode(&doc); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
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
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	cursor, err := db.Collection(articlesCollection).Find(ctx, bson.M{"articleId": bson.M{"$in": articleIDs}})
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate already decoded articles.
		_ = cursor.Close(ctx)
	}()
	for cursor.Next(ctx) {
		var doc articleDoc
		if err := cursor.Decode(&doc); err != nil {
			return nil, err
		}
		art := fromArticleDoc(doc)
		normalizeArticleSlices(&art)
		out[art.ArticleID] = art
	}
	return out, cursor.Err()
}

// ListPublicArticles lists published public articles with filtering, sorting, and offset pagination.
func (s *ArticleStore) ListPublicArticles(ctx context.Context, q api.ListArticlesQuery) ([]api.Article, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	filter := bson.M{
		"status":     api.StatusPublished,
		"visibility": api.VisibilityPublic,
	}
	if q.AuthorAccountID != "" {
		filter["authorAccountId"] = q.AuthorAccountID
	}
	if q.AuthorUID > 0 {
		filter["authorUid"] = q.AuthorUID
	}
	if q.Tag != "" {
		filter["tags"] = q.Tag
	}
	if q.YouthOnly {
		filter["youthPoolApproved"] = true
	}
	if q.Query != "" {
		re := bson.Regex{Pattern: regexp.QuoteMeta(q.Query), Options: "i"}
		filter["$or"] = bson.A{
			bson.M{"title": re},
			bson.M{"summary": re},
			bson.M{"tags": re},
		}
	}

	sortField := "createdAt"
	switch q.SortBy {
	case "viewCount":
		sortField = "viewCount"
	case "updatedAt":
		sortField = "updatedAt"
	}
	sortDir := -1
	if q.SortOrder == "asc" {
		sortDir = 1
	}

	col := db.Collection(articlesCollection)
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Article{}, 0, nil
	}

	page, pageSize := clampOffsetPage(q.Page, q.PageSize)
	opts := options.Find().
		SetSort(bson.D{{Key: sortField, Value: sortDir}, {Key: "articleId", Value: sortDir}}).
		SetSkip(int64(page-1) * int64(pageSize)).
		SetLimit(int64(pageSize))
	cursor, err := col.Find(ctx, filter, opts)
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate decoded result rows.
		_ = cursor.Close(ctx)
	}()

	rows := make([]api.Article, 0, pageSize)
	for cursor.Next(ctx) {
		var doc articleDoc
		if err := cursor.Decode(&doc); err != nil {
			return nil, 0, err
		}
		art := fromArticleDoc(doc)
		normalizeArticleSlices(&art)
		rows = append(rows, art)
	}
	return rows, total, cursor.Err()
}

// ListAuthorArticles lists an author's own articles across all or one specific lifecycle status.
func (s *ArticleStore) ListAuthorArticles(ctx context.Context, authorAccountID, status string, page, pageSize int) ([]api.Article, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	filter := bson.M{"authorAccountId": authorAccountID}
	if status != "" && status != "all" {
		filter["status"] = status
	}
	col := db.Collection(articlesCollection)
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Article{}, 0, nil
	}
	page, pageSize = clampOffsetPage(page, pageSize)
	opts := options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "articleId", Value: -1}}).
		SetSkip(int64(page-1) * int64(pageSize)).
		SetLimit(int64(pageSize))
	cursor, err := col.Find(ctx, filter, opts)
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate decoded author rows.
		_ = cursor.Close(ctx)
	}()

	rows := make([]api.Article, 0, pageSize)
	for cursor.Next(ctx) {
		var doc articleDoc
		if err := cursor.Decode(&doc); err != nil {
			return nil, 0, err
		}
		art := fromArticleDoc(doc)
		normalizeArticleSlices(&art)
		rows = append(rows, art)
	}
	return rows, total, cursor.Err()
}

// UpdateArticle updates an author's article and atomically records a new revision on content edits.
func (s *ArticleStore) UpdateArticle(ctx context.Context, in api.UpdateArticleInput) (api.Article, error) {
	db, err := s.database()
	if err != nil {
		return api.Article{}, err
	}
	now := s.nowMillis(in.Now)
	var updated api.Article

	err = s.withTx(ctx, func(tx context.Context) error {
		col := db.Collection(articlesCollection, options.Collection().SetReadPreference(readpref.Primary()))
		var curDoc articleDoc
		if err := col.FindOne(tx, bson.M{"articleId": in.ArticleID}).Decode(&curDoc); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			return err
		}
		cur := fromArticleDoc(curDoc)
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
		if in.Visibility != nil {
			next.Visibility = *in.Visibility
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
			if _, err := db.Collection(revisionsCollection).InsertOne(tx, toRevisionDoc(rev)); err != nil {
				return err
			}
		}
		normalizeArticleSlices(&next)

		if _, err := col.ReplaceOne(tx, bson.M{"articleId": cur.ArticleID}, toArticleDoc(next)); err != nil {
			return err
		}
		if err := s.syncArticleAssets(tx, cur.AuthorAccountID, cur.ArticleID, cur.Cover, next.Cover, cur.ImageKeys, next.ImageKeys); err != nil {
			return err
		}
		updated = next
		return nil
	})
	if err != nil {
		return api.Article{}, err
	}
	return updated, nil
}

// DeleteArticle archives the article into removed-articles and deletes the live row atomically.
func (s *ArticleStore) DeleteArticle(ctx context.Context, articleID, actorAccountID string, isAdmin bool, now int64) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	ts := s.nowMillis(now)
	return s.withTx(ctx, func(tx context.Context) error {
		col := db.Collection(articlesCollection, options.Collection().SetReadPreference(readpref.Primary()))
		var curDoc articleDoc
		if err := col.FindOne(tx, bson.M{"articleId": articleID}).Decode(&curDoc); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			return err
		}
		if !isAdmin && curDoc.AuthorAccountID != actorAccountID {
			return api.ErrForbidden
		}
		archived := removedArticleDoc{
			Article:   curDoc,
			DeletedAt: ts,
			DeletedBy: actorAccountID,
		}
		if _, err := db.Collection(removedArticlesCollection).ReplaceOne(
			tx,
			bson.M{"articleId": articleID},
			archived,
			options.Replace().SetUpsert(true),
		); err != nil {
			return err
		}
		if _, err := col.DeleteOne(tx, bson.M{"articleId": articleID}); err != nil {
			return err
		}
		if _, err := db.Collection(anthologiesCollection).UpdateMany(
			tx,
			bson.M{"items.articleId": articleID},
			bson.M{"$pull": bson.M{"items": bson.M{"articleId": articleID}}},
		); err != nil {
			return err
		}
		if s.References != nil {
			if err := s.References.Mark(tx, "article/"+articleID, "archived"); err != nil {
				return err
			}
		}
		return nil
	})
}

func buildSpaceFilter(q api.SpaceListQuery) bson.M {
	filter := bson.M{
		"authorAccountId": q.AuthorAccountID,
		"status":          api.StatusPublished,
	}
	if !q.IncludeAllVisibles {
		if q.IncludeFollowers {
			filter["visibility"] = bson.M{"$in": bson.A{api.VisibilityPublic, api.VisibilityFollowersOnly}}
		} else {
			filter["visibility"] = api.VisibilityPublic
		}
	}
	if q.MinCreatedAt > 0 {
		filter["createdAt"] = bson.M{"$gte": q.MinCreatedAt}
	}
	if q.YouthOnly {
		filter["youthPoolApproved"] = true
	}
	var andClauses bson.A
	if q.Query != "" {
		re := bson.Regex{Pattern: regexp.QuoteMeta(q.Query), Options: "i"}
		andClauses = append(andClauses, bson.M{"$or": bson.A{
			bson.M{"title": re},
			bson.M{"summary": re},
			bson.M{"tags": re},
		}})
	}
	if q.CursorID != "" && q.CursorTime >= 0 {
		sortField := "createdAt"
		if q.Sort == "popular" {
			sortField = "viewCount"
		}
		andClauses = append(andClauses, bson.M{"$or": bson.A{
			bson.M{sortField: bson.M{"$lt": q.CursorTime}},
			bson.M{sortField: q.CursorTime, "articleId": bson.M{"$lt": q.CursorID}},
		}})
	}
	if len(andClauses) > 0 {
		filter["$and"] = andClauses
	}
	return filter
}

// ListSpaceArticles lists published articles for space.works@1 with deterministic cursor pagination.
func (s *ArticleStore) ListSpaceArticles(ctx context.Context, q api.SpaceListQuery) ([]api.Article, bool, error) {
	db, err := s.database()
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
	filter := buildSpaceFilter(q)
	cursor, err := db.Collection(articlesCollection).Find(
		ctx,
		filter,
		options.Find().
			SetSort(bson.D{{Key: sortField, Value: -1}, {Key: "articleId", Value: -1}}).
			SetLimit(int64(limit+1)),
	)
	if err != nil {
		return nil, false, err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate decoded space works.
		_ = cursor.Close(ctx)
	}()

	rows := make([]api.Article, 0, limit+1)
	for cursor.Next(ctx) {
		var doc articleDoc
		if err := cursor.Decode(&doc); err != nil {
			return nil, false, err
		}
		art := fromArticleDoc(doc)
		normalizeArticleSlices(&art)
		rows = append(rows, art)
	}
	if err := cursor.Err(); err != nil {
		return nil, false, err
	}
	hasMore := false
	if len(rows) > limit {
		hasMore = true
		rows = rows[:limit]
	}
	return rows, hasMore, nil
}

// CountSpaceArticles counts published articles matching space.works@1 filters.
func (s *ArticleStore) CountSpaceArticles(ctx context.Context, q api.SpaceListQuery) (int64, error) {
	db, err := s.database()
	if err != nil {
		return 0, err
	}
	q.CursorID = ""
	q.CursorTime = 0
	return db.Collection(articlesCollection).CountDocuments(ctx, buildSpaceFilter(q))
}

// ListFeedArticles lists published public and followers-only articles authored by q.AuthorAccountIDs
// for passive feed.sources@1 wiring with deterministic (createdAt DESC, articleId DESC) cursor pagination.
func (s *ArticleStore) ListFeedArticles(ctx context.Context, q api.FeedListQuery) ([]api.Article, bool, error) {
	if len(q.AuthorAccountIDs) == 0 {
		return []api.Article{}, false, nil
	}
	db, err := s.database()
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
	filter := bson.M{
		"authorAccountId": bson.M{"$in": q.AuthorAccountIDs},
		"status":          api.StatusPublished,
		"visibility":      bson.M{"$in": bson.A{api.VisibilityPublic, api.VisibilityFollowersOnly}},
	}
	if q.HasCursor {
		beforeID := strings.TrimSpace(q.BeforeID)
		if beforeID != "" {
			filter["$or"] = bson.A{
				bson.M{"createdAt": bson.M{"$lt": q.BeforeCreatedAt}},
				bson.M{"createdAt": q.BeforeCreatedAt, "articleId": bson.M{"$lt": beforeID}},
			}
		} else {
			filter["createdAt"] = bson.M{"$lt": q.BeforeCreatedAt}
		}
	}
	cursor, err := db.Collection(articlesCollection).Find(
		ctx,
		filter,
		options.Find().
			SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "articleId", Value: -1}}).
			SetLimit(int64(limit+1)),
	)
	if err != nil {
		return nil, false, err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate decoded feed articles.
		_ = cursor.Close(ctx)
	}()
	rows := make([]api.Article, 0, limit+1)
	for cursor.Next(ctx) {
		var doc articleDoc
		if err := cursor.Decode(&doc); err != nil {
			return nil, false, err
		}
		art := fromArticleDoc(doc)
		normalizeArticleSlices(&art)
		rows = append(rows, art)
	}
	if err := cursor.Err(); err != nil {
		return nil, false, err
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	return rows, hasMore, nil
}

// ListPendingArticles lists articles awaiting admin moderation.
func (s *ArticleStore) ListPendingArticles(ctx context.Context, page, pageSize int) ([]api.Article, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	filter := bson.M{"status": api.StatusPending}
	col := db.Collection(articlesCollection)
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Article{}, 0, nil
	}
	page, pageSize = clampOffsetPage(page, pageSize)
	cursor, err := col.Find(
		ctx,
		filter,
		options.Find().
			SetSort(bson.D{{Key: "createdAt", Value: 1}, {Key: "articleId", Value: 1}}).
			SetSkip(int64(page-1) * int64(pageSize)).
			SetLimit(int64(pageSize)),
	)
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate decoded pending items.
		_ = cursor.Close(ctx)
	}()
	rows := make([]api.Article, 0, pageSize)
	for cursor.Next(ctx) {
		var doc articleDoc
		if err := cursor.Decode(&doc); err != nil {
			return nil, 0, err
		}
		art := fromArticleDoc(doc)
		normalizeArticleSlices(&art)
		rows = append(rows, art)
	}
	return rows, total, cursor.Err()
}

// ApproveArticle publishes a pending or rejected article and marks attached media assets approved.
func (s *ArticleStore) ApproveArticle(ctx context.Context, articleID string, youthPoolApproved *bool, _ string, now int64) (api.Article, error) {
	db, err := s.database()
	if err != nil {
		return api.Article{}, err
	}
	ts := s.nowMillis(now)
	var out api.Article
	err = s.withTx(ctx, func(tx context.Context) error {
		col := db.Collection(articlesCollection, options.Collection().SetReadPreference(readpref.Primary()))
		var cur articleDoc
		if err := col.FindOne(tx, bson.M{"articleId": articleID}).Decode(&cur); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.Status == api.StatusPublished {
			return api.ErrAlreadyPublished
		}
		set := bson.M{
			"status":       api.StatusPublished,
			"rejectReason": "",
			"updatedAt":    ts,
		}
		if youthPoolApproved != nil {
			set["youthPoolApproved"] = *youthPoolApproved
		}
		var outDoc articleDoc
		if err := col.FindOneAndUpdate(
			tx,
			bson.M{"articleId": articleID},
			bson.M{"$set": set},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&outDoc); err != nil {
			return err
		}
		if s.References != nil {
			if err := s.References.Mark(tx, "article/"+articleID, "approved"); err != nil {
				return err
			}
		}
		out = fromArticleDoc(outDoc)
		normalizeArticleSlices(&out)
		return nil
	})
	return out, err
}

// RejectArticle rejects a pending article with a moderation reason.
func (s *ArticleStore) RejectArticle(ctx context.Context, articleID, reason, _ string, now int64) (api.Article, error) {
	db, err := s.database()
	if err != nil {
		return api.Article{}, err
	}
	ts := s.nowMillis(now)
	var out api.Article
	err = s.withTx(ctx, func(tx context.Context) error {
		col := db.Collection(articlesCollection, options.Collection().SetReadPreference(readpref.Primary()))
		var cur articleDoc
		if err := col.FindOne(tx, bson.M{"articleId": articleID}).Decode(&cur); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.Status == api.StatusPublished {
			return api.ErrAlreadyPublished
		}
		var outDoc articleDoc
		if err := col.FindOneAndUpdate(
			tx,
			bson.M{"articleId": articleID},
			bson.M{"$set": bson.M{
				"status":       api.StatusRejected,
				"rejectReason": reason,
				"updatedAt":    ts,
			}},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&outDoc); err != nil {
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
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	col := db.Collection(revisionsCollection)
	filter := bson.M{"articleId": articleID}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Revision{}, 0, nil
	}
	page, pageSize = clampOffsetPage(page, pageSize)
	cursor, err := col.Find(
		ctx,
		filter,
		options.Find().
			SetSort(bson.D{{Key: "revisionNumber", Value: -1}}).
			SetSkip(int64(page-1) * int64(pageSize)).
			SetLimit(int64(pageSize)),
	)
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate decoded revision items.
		_ = cursor.Close(ctx)
	}()
	rows := make([]api.Revision, 0, pageSize)
	for cursor.Next(ctx) {
		var rev revisionDoc
		if err := cursor.Decode(&rev); err != nil {
			return nil, 0, err
		}
		rows = append(rows, fromRevisionDoc(rev))
	}
	return rows, total, cursor.Err()
}

// GetRevision fetches one specific revision snapshot for an article.
func (s *ArticleStore) GetRevision(ctx context.Context, articleID string, revisionNumber int) (api.Revision, error) {
	db, err := s.database()
	if err != nil {
		return api.Revision{}, err
	}
	var rev revisionDoc
	if err := db.Collection(revisionsCollection).FindOne(
		ctx,
		bson.M{"articleId": articleID, "revisionNumber": revisionNumber},
	).Decode(&rev); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.Revision{}, api.ErrRevisionNotFound
		}
		return api.Revision{}, err
	}
	return fromRevisionDoc(rev), nil
}

// CreateErrata persists a reader-submitted errata suggestion against an article revision.
func (s *ArticleStore) CreateErrata(ctx context.Context, in api.CreateErrataInput) (api.Errata, error) {
	db, err := s.database()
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
	if _, err := db.Collection(errataCollection).InsertOne(ctx, toErrataDoc(doc)); err != nil {
		return api.Errata{}, err
	}
	return doc, nil
}

// GetErrata fetches one errata record scoped to its articleId.
func (s *ArticleStore) GetErrata(ctx context.Context, articleID, errataID string) (api.Errata, error) {
	db, err := s.database()
	if err != nil {
		return api.Errata{}, err
	}
	var doc errataDoc
	if err := db.Collection(errataCollection).FindOne(
		ctx,
		bson.M{"articleId": articleID, "errataId": errataID},
	).Decode(&doc); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.Errata{}, api.ErrErrataNotFound
		}
		return api.Errata{}, err
	}
	return fromErrataDoc(doc), nil
}

// ListErrata returns errata visible to the caller (all for author; accepted + own for readers).
func (s *ArticleStore) ListErrata(ctx context.Context, articleID, viewerAccountID string, isAuthor bool, status string, page, pageSize int) ([]api.Errata, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	filter := bson.M{"articleId": articleID}
	if isAuthor {
		if status != "" && status != "all" {
			filter["status"] = status
		}
	} else {
		if viewerAccountID != "" {
			visClause := bson.M{"$or": bson.A{
				bson.M{"status": api.ErrataStatusAccepted},
				bson.M{"proposerAccountId": viewerAccountID},
			}}
			if status != "" && status != "all" {
				filter["$and"] = bson.A{visClause, bson.M{"status": status}}
			} else {
				filter["$and"] = bson.A{visClause}
			}
		} else {
			if status != "" && status != "all" && status != api.ErrataStatusAccepted {
				return []api.Errata{}, 0, nil
			}
			filter["status"] = api.ErrataStatusAccepted
		}
	}
	col := db.Collection(errataCollection)
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Errata{}, 0, nil
	}
	page, pageSize = clampOffsetPage(page, pageSize)
	cursor, err := col.Find(
		ctx,
		filter,
		options.Find().
			SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "errataId", Value: -1}}).
			SetSkip(int64(page-1) * int64(pageSize)).
			SetLimit(int64(pageSize)),
	)
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate decoded errata entries.
		_ = cursor.Close(ctx)
	}()
	rows := make([]api.Errata, 0, pageSize)
	for cursor.Next(ctx) {
		var doc errataDoc
		if err := cursor.Decode(&doc); err != nil {
			return nil, 0, err
		}
		rows = append(rows, fromErrataDoc(doc))
	}
	return rows, total, cursor.Err()
}

// AcceptErrata marks a pending errata accepted, optionally applies the replacement to the article,
// and atomically records a new revision attributed to errataId.
func (s *ArticleStore) AcceptErrata(ctx context.Context, in api.AcceptErrataInput) (api.Errata, api.Article, *api.Revision, error) {
	db, err := s.database()
	if err != nil {
		return api.Errata{}, api.Article{}, nil, err
	}
	now := s.nowMillis(in.Now)
	var (
		outErrata  api.Errata
		outArticle api.Article
		outRev     *api.Revision
	)

	err = s.withTx(ctx, func(tx context.Context) error {
		artCol := db.Collection(articlesCollection, options.Collection().SetReadPreference(readpref.Primary()))
		errCol := db.Collection(errataCollection, options.Collection().SetReadPreference(readpref.Primary()))

		var curDoc articleDoc
		if err := artCol.FindOne(tx, bson.M{"articleId": in.ArticleID}).Decode(&curDoc); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			return err
		}
		cur := fromArticleDoc(curDoc)
		if cur.AuthorAccountID != in.ActorAccountID {
			return api.ErrForbidden
		}
		normalizeArticleSlices(&cur)

		var outErrataDoc errataDoc
		err := errCol.FindOneAndUpdate(
			tx,
			bson.M{"articleId": in.ArticleID, "errataId": in.ErrataID, "status": api.ErrataStatusPending},
			bson.M{"$set": bson.M{
				"status":     api.ErrataStatusAccepted,
				"reviewNote": in.ReviewNote,
				"reviewedBy": in.ActorAccountID,
				"reviewedAt": now,
			}},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&outErrataDoc)
		if err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				var exists errataDoc
				if lookupErr := errCol.FindOne(tx, bson.M{"articleId": in.ArticleID, "errataId": in.ErrataID}).Decode(&exists); lookupErr != nil {
					if errors.Is(lookupErr, mongo.ErrNoDocuments) {
						return api.ErrErrataNotFound
					}
					return lookupErr
				}
				return api.ErrErrataAlreadyReviewed
			}
			return err
		}
		outErrata = fromErrataDoc(outErrataDoc)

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

			if _, err := artCol.ReplaceOne(tx, bson.M{"articleId": cur.ArticleID}, toArticleDoc(next)); err != nil {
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
			if _, err := db.Collection(revisionsCollection).InsertOne(tx, toRevisionDoc(rev)); err != nil {
				return err
			}
			if err := s.syncArticleAssets(tx, cur.AuthorAccountID, cur.ArticleID, cur.Cover, next.Cover, cur.ImageKeys, next.ImageKeys); err != nil {
				return err
			}
			outRev = &rev
		}
		outArticle = next
		return nil
	})
	return outErrata, outArticle, outRev, err
}

// RejectErrata transitions a pending errata entry to rejected with an optional author note.
func (s *ArticleStore) RejectErrata(ctx context.Context, in api.RejectErrataInput) (api.Errata, error) {
	db, err := s.database()
	if err != nil {
		return api.Errata{}, err
	}
	now := s.nowMillis(in.Now)
	var out api.Errata
	err = s.withTx(ctx, func(tx context.Context) error {
		artCol := db.Collection(articlesCollection, options.Collection().SetReadPreference(readpref.Primary()))
		errCol := db.Collection(errataCollection, options.Collection().SetReadPreference(readpref.Primary()))

		var cur articleDoc
		if err := artCol.FindOne(tx, bson.M{"articleId": in.ArticleID}).Decode(&cur); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.AuthorAccountID != in.ActorAccountID {
			return api.ErrForbidden
		}

		var outDoc errataDoc
		if err := errCol.FindOneAndUpdate(
			tx,
			bson.M{"articleId": in.ArticleID, "errataId": in.ErrataID, "status": api.ErrataStatusPending},
			bson.M{"$set": bson.M{
				"status":     api.ErrataStatusRejected,
				"reviewNote": in.ReviewNote,
				"reviewedBy": in.ActorAccountID,
				"reviewedAt": now,
			}},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&outDoc); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				var exists errataDoc
				if lookupErr := errCol.FindOne(tx, bson.M{"articleId": in.ArticleID, "errataId": in.ErrataID}).Decode(&exists); lookupErr != nil {
					if errors.Is(lookupErr, mongo.ErrNoDocuments) {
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
	db, err := s.database()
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
	err = s.withTx(ctx, func(tx context.Context) error {
		if _, err := db.Collection(anthologiesCollection).InsertOne(tx, toAnthologyDoc(doc)); err != nil {
			return err
		}
		if s.References != nil && doc.Cover != "" {
			if err := s.References.Attach(tx, doc.OwnerAccountID, api.PurposeArticleCover, "anthology/"+anthologyID, "cover", doc.Cover); err != nil {
				return mapAssetRefError(err)
			}
		}
		return nil
	})
	if err != nil {
		return api.Anthology{}, err
	}
	return doc, nil
}

// GetAnthology fetches one anthology by anthologyId.
func (s *ArticleStore) GetAnthology(ctx context.Context, anthologyID string) (api.Anthology, error) {
	db, err := s.database()
	if err != nil {
		return api.Anthology{}, err
	}
	var doc anthologyDoc
	if err := db.Collection(anthologiesCollection).FindOne(ctx, bson.M{"anthologyId": anthologyID}).Decode(&doc); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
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
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	filter := bson.M{}
	if q.OwnerAccountID != "" {
		filter["ownerAccountId"] = q.OwnerAccountID
	}
	if q.OwnerUID > 0 {
		filter["ownerUid"] = q.OwnerUID
	}
	if q.Completed != nil {
		filter["completed"] = *q.Completed
	}
	if q.Query != "" {
		re := bson.Regex{Pattern: regexp.QuoteMeta(q.Query), Options: "i"}
		filter["$or"] = bson.A{
			bson.M{"title": re},
			bson.M{"description": re},
		}
	}
	col := db.Collection(anthologiesCollection)
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Anthology{}, 0, nil
	}
	page, pageSize := clampOffsetPage(q.Page, q.PageSize)
	cursor, err := col.Find(
		ctx,
		filter,
		options.Find().
			SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "anthologyId", Value: -1}}).
			SetSkip(int64(page-1) * int64(pageSize)).
			SetLimit(int64(pageSize)),
	)
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate decoded anthology rows.
		_ = cursor.Close(ctx)
	}()
	rows := make([]api.Anthology, 0, pageSize)
	for cursor.Next(ctx) {
		var doc anthologyDoc
		if err := cursor.Decode(&doc); err != nil {
			return nil, 0, err
		}
		anth := fromAnthologyDoc(doc)
		normalizeAnthologySlices(&anth)
		rows = append(rows, anth)
	}
	return rows, total, cursor.Err()
}

// UpdateAnthology updates metadata and completion flag on an owned anthology.
func (s *ArticleStore) UpdateAnthology(ctx context.Context, in api.UpdateAnthologyInput) (api.Anthology, error) {
	db, err := s.database()
	if err != nil {
		return api.Anthology{}, err
	}
	now := s.nowMillis(in.Now)
	var out api.Anthology
	err = s.withTx(ctx, func(tx context.Context) error {
		col := db.Collection(anthologiesCollection, options.Collection().SetReadPreference(readpref.Primary()))
		var cur anthologyDoc
		if err := col.FindOne(tx, bson.M{"anthologyId": in.AnthologyID}).Decode(&cur); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrAnthologyNotFound
			}
			return err
		}
		if cur.OwnerAccountID != in.ActorAccountID {
			return api.ErrForbidden
		}
		set := bson.M{"updatedAt": now}
		newCover := cur.Cover
		if in.Title != nil {
			set["title"] = *in.Title
		}
		if in.Description != nil {
			set["description"] = *in.Description
		}
		if in.Cover != nil {
			set["cover"] = *in.Cover
			newCover = *in.Cover
		}
		if in.Completed != nil {
			set["completed"] = *in.Completed
		}
		var outDoc anthologyDoc
		if err := col.FindOneAndUpdate(
			tx,
			bson.M{"anthologyId": in.AnthologyID},
			bson.M{"$set": set},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&outDoc); err != nil {
			return err
		}
		if s.References != nil && newCover != cur.Cover {
			entity := "anthology/" + in.AnthologyID
			if newCover != "" {
				if err := s.References.Attach(tx, cur.OwnerAccountID, api.PurposeArticleCover, entity, "cover", newCover); err != nil {
					return mapAssetRefError(err)
				}
			} else if cur.Cover != "" {
				if err := s.References.Detach(tx, cur.OwnerAccountID, api.PurposeArticleCover, entity, "cover"); err != nil {
					return mapAssetRefError(err)
				}
			}
		}
		out = fromAnthologyDoc(outDoc)
		normalizeAnthologySlices(&out)
		return nil
	})
	return out, err
}

// DeleteAnthology deletes an owned anthology and its subscription rows atomically.
func (s *ArticleStore) DeleteAnthology(ctx context.Context, anthologyID, actorAccountID string) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	return s.withTx(ctx, func(tx context.Context) error {
		col := db.Collection(anthologiesCollection, options.Collection().SetReadPreference(readpref.Primary()))
		var cur anthologyDoc
		if err := col.FindOne(tx, bson.M{"anthologyId": anthologyID}).Decode(&cur); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrAnthologyNotFound
			}
			return err
		}
		if cur.OwnerAccountID != actorAccountID {
			return api.ErrForbidden
		}
		if _, err := col.DeleteOne(tx, bson.M{"anthologyId": anthologyID}); err != nil {
			return err
		}
		if _, err := db.Collection(anthologySubscriptionsCollection).DeleteMany(tx, bson.M{"anthologyId": anthologyID}); err != nil {
			return err
		}
		if s.References != nil && cur.Cover != "" {
			if err := s.References.Detach(tx, cur.OwnerAccountID, api.PurposeArticleCover, "anthology/"+anthologyID, "cover"); err != nil {
				return mapAssetRefError(err)
			}
		}
		return nil
	})
}

// SetAnthologyArticles validates author ownership of every referenced article and saves ordered items.
func (s *ArticleStore) SetAnthologyArticles(ctx context.Context, anthologyID, actorAccountID string, items []api.AnthologyItem, now int64) (api.Anthology, error) {
	db, err := s.database()
	if err != nil {
		return api.Anthology{}, err
	}
	ts := s.nowMillis(now)
	var out api.Anthology
	err = s.withTx(ctx, func(tx context.Context) error {
		anthCol := db.Collection(anthologiesCollection, options.Collection().SetReadPreference(readpref.Primary()))
		var cur anthologyDoc
		if err := anthCol.FindOne(tx, bson.M{"anthologyId": anthologyID}).Decode(&cur); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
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
			artCol := db.Collection(articlesCollection, options.Collection().SetReadPreference(readpref.Primary()))
			ownedCount, err := artCol.CountDocuments(tx, bson.M{
				"articleId":       bson.M{"$in": ids},
				"authorAccountId": actorAccountID,
			})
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
			tx,
			bson.M{"anthologyId": anthologyID},
			bson.M{"$set": bson.M{"items": toAnthologyItemDocs(ordered), "updatedAt": ts}},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&outDoc); err != nil {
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
	db, err := s.database()
	if err != nil {
		return api.Anthology{}, false, err
	}
	ts := s.nowMillis(now)
	var (
		out     api.Anthology
		created bool
	)
	err = s.withTx(ctx, func(tx context.Context) error {
		anthCol := db.Collection(anthologiesCollection, options.Collection().SetReadPreference(readpref.Primary()))
		var outDoc anthologyDoc
		if err := anthCol.FindOne(tx, bson.M{"anthologyId": anthologyID}).Decode(&outDoc); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrAnthologyNotFound
			}
			return err
		}
		subCol := db.Collection(anthologySubscriptionsCollection, options.Collection().SetReadPreference(readpref.Primary()))
		res, err := subCol.UpdateOne(
			tx,
			bson.M{"anthologyId": anthologyID, "accountId": accountID},
			bson.M{"$setOnInsert": bson.M{
				"anthologyId":  anthologyID,
				"accountId":    accountID,
				"subscribedAt": ts,
			}},
			options.UpdateOne().SetUpsert(true),
		)
		if err != nil {
			return err
		}
		if res.UpsertedCount > 0 {
			created = true
			if err := anthCol.FindOneAndUpdate(
				tx,
				bson.M{"anthologyId": anthologyID},
				bson.M{"$inc": bson.M{"subscriberCount": 1}},
				options.FindOneAndUpdate().SetReturnDocument(options.After),
			).Decode(&outDoc); err != nil {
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
	db, err := s.database()
	if err != nil {
		return api.Anthology{}, false, err
	}
	var (
		out     api.Anthology
		removed bool
	)
	err = s.withTx(ctx, func(tx context.Context) error {
		anthCol := db.Collection(anthologiesCollection, options.Collection().SetReadPreference(readpref.Primary()))
		var outDoc anthologyDoc
		if err := anthCol.FindOne(tx, bson.M{"anthologyId": anthologyID}).Decode(&outDoc); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrAnthologyNotFound
			}
			return err
		}
		subCol := db.Collection(anthologySubscriptionsCollection, options.Collection().SetReadPreference(readpref.Primary()))
		res, err := subCol.DeleteOne(tx, bson.M{"anthologyId": anthologyID, "accountId": accountID})
		if err != nil {
			return err
		}
		if res.DeletedCount > 0 {
			removed = true
			if err := anthCol.FindOneAndUpdate(
				tx,
				bson.M{"anthologyId": anthologyID, "subscriberCount": bson.M{"$gt": 0}},
				bson.M{"$inc": bson.M{"subscriberCount": -1}},
				options.FindOneAndUpdate().SetReturnDocument(options.After),
			).Decode(&outDoc); err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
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
	db, err := s.database()
	if err != nil {
		return false, err
	}
	err = db.Collection(anthologySubscriptionsCollection).FindOne(
		ctx,
		bson.M{"anthologyId": anthologyID, "accountId": accountID},
		options.FindOne().SetProjection(bson.M{"_id": 1}),
	).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return false, nil
	}
	return err == nil, err
}

// ListSubscribedAnthologies lists anthologies subscribed by accountID in descending subscription order.
func (s *ArticleStore) ListSubscribedAnthologies(ctx context.Context, accountID string, page, pageSize int) ([]api.Anthology, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	subCol := db.Collection(anthologySubscriptionsCollection)
	filter := bson.M{"accountId": accountID}
	total, err := subCol.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Anthology{}, 0, nil
	}
	page, pageSize = clampOffsetPage(page, pageSize)
	cursor, err := subCol.Find(
		ctx,
		filter,
		options.Find().
			SetSort(bson.D{{Key: "subscribedAt", Value: -1}, {Key: "anthologyId", Value: -1}}).
			SetSkip(int64(page-1) * int64(pageSize)).
			SetLimit(int64(pageSize)),
	)
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate decoded subscriptions.
		_ = cursor.Close(ctx)
	}()

	ids := make([]string, 0, pageSize)
	for cursor.Next(ctx) {
		var sub anthologySubscriptionDoc
		if err := cursor.Decode(&sub); err != nil {
			return nil, 0, err
		}
		ids = append(ids, sub.AnthologyID)
	}
	if err := cursor.Err(); err != nil {
		return nil, 0, err
	}
	if len(ids) == 0 {
		return []api.Anthology{}, total, nil
	}

	anthCursor, err := db.Collection(anthologiesCollection).Find(ctx, bson.M{"anthologyId": bson.M{"$in": ids}})
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate decoded anthologies.
		_ = anthCursor.Close(ctx)
	}()
	byID := make(map[string]api.Anthology, len(ids))
	for anthCursor.Next(ctx) {
		var doc anthologyDoc
		if err := anthCursor.Decode(&doc); err != nil {
			return nil, 0, err
		}
		a := fromAnthologyDoc(doc)
		normalizeAnthologySlices(&a)
		byID[a.AnthologyID] = a
	}
	if err := anthCursor.Err(); err != nil {
		return nil, 0, err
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
	db, err := s.database()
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
	if err := decodeAll(ctx, db.Collection(articlesCollection), bson.M{"authorAccountId": accountID}, &articleDocs); err != nil {
		return api.ExportBundle{}, err
	}
	bundle.Articles = make([]api.Article, 0, len(articleDocs))
	for _, doc := range articleDocs {
		art := fromArticleDoc(doc)
		normalizeArticleSlices(&art)
		bundle.Articles = append(bundle.Articles, art)
	}

	var anthologyDocs []anthologyDoc
	if err := decodeAll(ctx, db.Collection(anthologiesCollection), bson.M{"ownerAccountId": accountID}, &anthologyDocs); err != nil {
		return api.ExportBundle{}, err
	}
	bundle.Anthologies = make([]api.Anthology, 0, len(anthologyDocs))
	for _, doc := range anthologyDocs {
		anth := fromAnthologyDoc(doc)
		normalizeAnthologySlices(&anth)
		bundle.Anthologies = append(bundle.Anthologies, anth)
	}

	var subDocs []anthologySubscriptionDoc
	if err := decodeAll(ctx, db.Collection(anthologySubscriptionsCollection), bson.M{"accountId": accountID}, &subDocs); err != nil {
		return api.ExportBundle{}, err
	}
	bundle.AnthologySubscriptions = make([]api.AnthologySubscription, 0, len(subDocs))
	for _, doc := range subDocs {
		bundle.AnthologySubscriptions = append(bundle.AnthologySubscriptions, fromAnthologySubscriptionDoc(doc))
	}

	var errataDocs []errataDoc
	if err := decodeAll(ctx, db.Collection(errataCollection), bson.M{"proposerAccountId": accountID}, &errataDocs); err != nil {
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
	db, err := s.database()
	if err != nil {
		return err
	}
	return s.withTx(ctx, func(tx context.Context) error {
		artCol := db.Collection(articlesCollection, options.Collection().SetReadPreference(readpref.Primary()))
		purgeFilter := bson.M{
			"authorAccountId": accountID,
			"$or": bson.A{
				bson.M{"visibility": api.VisibilityPrivate},
				bson.M{"status": bson.M{"$in": bson.A{api.StatusDraft, api.StatusPending, api.StatusRejected}}},
			},
		}
		cursor, err := artCol.Find(tx, purgeFilter, options.Find().SetProjection(bson.M{"articleId": 1}))
		if err != nil {
			return err
		}
		var purgeIDs []string
		for cursor.Next(tx) {
			var row struct {
				ArticleID string `bson:"articleId"`
			}
			if err := cursor.Decode(&row); err != nil {
				_ = cursor.Close(tx) // Closing cursor before returning decode error.
				return err
			}
			if row.ArticleID != "" {
				purgeIDs = append(purgeIDs, row.ArticleID)
			}
		}
		closeErr := cursor.Close(tx)
		if err := cursor.Err(); err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}

		if len(purgeIDs) > 0 {
			if _, err := artCol.DeleteMany(tx, bson.M{"articleId": bson.M{"$in": purgeIDs}}); err != nil {
				return err
			}
			if _, err := db.Collection(revisionsCollection).DeleteMany(tx, bson.M{"articleId": bson.M{"$in": purgeIDs}}); err != nil {
				return err
			}
			if _, err := db.Collection(errataCollection).DeleteMany(tx, bson.M{"articleId": bson.M{"$in": purgeIDs}}); err != nil {
				return err
			}
			if _, err := db.Collection(anthologiesCollection).UpdateMany(
				tx,
				bson.M{"items.articleId": bson.M{"$in": purgeIDs}},
				bson.M{"$pull": bson.M{"items": bson.M{"articleId": bson.M{"$in": purgeIDs}}}},
			); err != nil {
				return err
			}
		}

		subCol := db.Collection(anthologySubscriptionsCollection, options.Collection().SetReadPreference(readpref.Primary()))
		subCursor, err := subCol.Find(tx, bson.M{"accountId": accountID}, options.Find().SetProjection(bson.M{"anthologyId": 1}))
		if err != nil {
			return err
		}
		var subAnthologyIDs []string
		for subCursor.Next(tx) {
			var row struct {
				AnthologyID string `bson:"anthologyId"`
			}
			if err := subCursor.Decode(&row); err != nil {
				_ = subCursor.Close(tx) // Closing cursor before returning decode error.
				return err
			}
			if row.AnthologyID != "" {
				subAnthologyIDs = append(subAnthologyIDs, row.AnthologyID)
			}
		}
		subCloseErr := subCursor.Close(tx)
		if err := subCursor.Err(); err != nil {
			return err
		}
		if subCloseErr != nil {
			return subCloseErr
		}

		if len(subAnthologyIDs) > 0 {
			if _, err := subCol.DeleteMany(tx, bson.M{"accountId": accountID}); err != nil {
				return err
			}
			if _, err := db.Collection(anthologiesCollection).UpdateMany(
				tx,
				bson.M{"anthologyId": bson.M{"$in": subAnthologyIDs}, "subscriberCount": bson.M{"$gt": 0}},
				bson.M{"$inc": bson.M{"subscriberCount": -1}},
			); err != nil {
				return err
			}
		}
		return nil
	})
}

func decodeAll[T any](ctx context.Context, col *mongo.Collection, filter bson.M, dst *[]T) error {
	cursor, err := col.Find(ctx, filter)
	if err != nil {
		return err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate decoded export items.
		_ = cursor.Close(ctx)
	}()
	return cursor.All(ctx, dst)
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
