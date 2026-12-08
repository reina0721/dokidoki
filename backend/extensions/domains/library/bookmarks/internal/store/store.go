package store

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/bookmarks/api"
)

const collectionBookmarks = "user-bookmarks"

type bookmarkDoc struct {
	BookmarkID    string   `store:"bookmarkId"`
	AccountID     string   `store:"accountId"`
	UID           int64    `store:"uid"`
	Kind          string   `store:"kind"`
	TargetType    string   `store:"targetType"`
	TargetID      string   `store:"targetId"`
	WorkTitle     string   `store:"workTitle,omitempty"`
	TimeSeconds   *float64 `store:"timeSeconds,omitempty"`
	PartID        string   `store:"partId,omitempty"`
	ParagraphHash string   `store:"paragraphHash,omitempty"`
	QuoteText     string   `store:"quoteText,omitempty"`
	StartOffset   *int     `store:"startOffset,omitempty"`
	EndOffset     *int     `store:"endOffset,omitempty"`
	Note          string   `store:"note,omitempty"`
	Tags          []string `store:"tags"`
	Color         string   `store:"color,omitempty"`
	CreatedAt     int64    `store:"createdAt"`
	UpdatedAt     int64    `store:"updatedAt"`
}

func deriveKind(timeSeconds *float64, paragraphHash, quoteText string) string {
	if timeSeconds != nil && paragraphHash == "" && quoteText == "" {
		return api.KindTimestamp
	}
	if paragraphHash != "" || quoteText != "" {
		return api.KindHighlight
	}
	return api.KindTimestamp
}

func toAPIBookmark(d bookmarkDoc) api.Bookmark {
	tags := d.Tags
	if tags == nil {
		tags = []string{}
	}
	kind := d.Kind
	if kind == "" {
		kind = deriveKind(d.TimeSeconds, d.ParagraphHash, d.QuoteText)
	}
	return api.Bookmark{
		BookmarkID:    d.BookmarkID,
		AccountID:     d.AccountID,
		UID:           d.UID,
		Kind:          kind,
		TargetType:    d.TargetType,
		TargetID:      d.TargetID,
		WorkTitle:     d.WorkTitle,
		TimeSeconds:   d.TimeSeconds,
		PartID:        d.PartID,
		ParagraphHash: d.ParagraphHash,
		QuoteText:     d.QuoteText,
		StartOffset:   d.StartOffset,
		EndOffset:     d.EndOffset,
		Note:          d.Note,
		Tags:          tags,
		Color:         d.Color,
		CreatedAt:     d.CreatedAt,
		UpdatedAt:     d.UpdatedAt,
	}
}

type Store struct {
	store  datastore.Store
	clock  clock.Source
	random io.Reader
}

func New(store datastore.Store, clk clock.Source, rnd io.Reader) Store {
	return Store{store: store, clock: clk, random: rnd}
}

func bookmarksCollection(ds datastore.Store) (datastore.Collection, error) {
	if ds == nil {
		return nil, errors.New("bookmarks datastore unavailable")
	}
	return ds.Collection(collectionBookmarks), nil
}

func (s Store) Create(ctx context.Context, in api.CreateInput) (api.Bookmark, error) {
	col, err := bookmarksCollection(s.store)
	if err != nil {
		return api.Bookmark{}, err
	}
	now := in.Now
	if now <= 0 {
		now = clock.Now(s.clock).UnixMilli()
	}
	id, err := entropy.UUIDv7At(entropy.Reader(s.random), time.UnixMilli(now))
	if err != nil {
		return api.Bookmark{}, err
	}
	tags := in.Tags
	if tags == nil {
		tags = []string{}
	}
	doc := bookmarkDoc{
		BookmarkID:    id,
		AccountID:     in.AccountID,
		UID:           in.UID,
		Kind:          deriveKind(in.TimeSeconds, in.ParagraphHash, in.QuoteText),
		TargetType:    in.TargetType,
		TargetID:      in.TargetID,
		WorkTitle:     in.WorkTitle,
		TimeSeconds:   in.TimeSeconds,
		PartID:        in.PartID,
		ParagraphHash: in.ParagraphHash,
		QuoteText:     in.QuoteText,
		StartOffset:   in.StartOffset,
		EndOffset:     in.EndOffset,
		Note:          in.Note,
		Tags:          tags,
		Color:         in.Color,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := col.InsertOne(ctx, doc); err != nil {
		return api.Bookmark{}, err
	}
	return toAPIBookmark(doc), nil
}

func (s Store) List(ctx context.Context, q api.ListQuery) ([]api.Bookmark, int64, error) {
	col, err := bookmarksCollection(s.store)
	if err != nil {
		return nil, 0, err
	}
	conds := []datastore.Filter{datastore.Eq("accountId", q.AccountID)}
	if q.TargetType != "" {
		conds = append(conds, datastore.Eq("targetType", q.TargetType))
	}
	if q.TargetID != "" {
		conds = append(conds, datastore.Eq("targetId", q.TargetID))
	}
	if q.Tag != "" {
		conds = append(conds, datastore.Eq("tags", q.Tag))
	}
	if term := strings.TrimSpace(q.Query); term != "" {
		conds = append(conds, datastore.Or(
			datastore.Contains("workTitle", term, true),
			datastore.Contains("quoteText", term, true),
			datastore.Contains("note", term, true),
			datastore.Contains("tags", term, true),
		))
	}
	filter := datastore.And(conds...)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Bookmark{}, 0, nil
	}
	skip := int64((q.Page - 1) * q.PageSize)
	var docs []bookmarkDoc
	err = col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("bookmarkId")},
		Skip:  skip,
		Limit: int64(q.PageSize),
	}, &docs)
	if err != nil {
		return nil, 0, err
	}
	out := make([]api.Bookmark, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIBookmark(d))
	}
	return out, total, nil
}

func (s Store) Update(ctx context.Context, in api.UpdateInput) (api.Bookmark, error) {
	col, err := bookmarksCollection(s.store)
	if err != nil {
		return api.Bookmark{}, err
	}
	var existing bookmarkDoc
	err = col.FindOne(ctx, datastore.Eq("bookmarkId", in.BookmarkID), datastore.FindOneOptions{}, &existing)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Bookmark{}, api.ErrNotFound
	}
	if err != nil {
		return api.Bookmark{}, err
	}
	if existing.AccountID != in.AccountID {
		return api.Bookmark{}, api.ErrForbidden
	}

	next := existing
	next.UpdatedAt = in.Now
	if next.UpdatedAt <= 0 {
		next.UpdatedAt = clock.Now(s.clock).UnixMilli()
	}
	if in.WorkTitle != nil {
		next.WorkTitle = *in.WorkTitle
	}
	if in.TimeSecondsSet {
		next.TimeSeconds = in.TimeSeconds
	}
	if in.PartID != nil {
		next.PartID = *in.PartID
	}
	if in.ParagraphHash != nil {
		next.ParagraphHash = *in.ParagraphHash
	}
	if in.QuoteText != nil {
		next.QuoteText = *in.QuoteText
	}
	if in.StartOffsetSet {
		next.StartOffset = in.StartOffset
	}
	if in.EndOffsetSet {
		next.EndOffset = in.EndOffset
	}
	if in.Note != nil {
		next.Note = *in.Note
	}
	if in.TagsSet {
		tags := in.Tags
		if tags == nil {
			tags = []string{}
		}
		next.Tags = tags
	}
	if in.Color != nil {
		next.Color = *in.Color
	}
	next.Kind = deriveKind(next.TimeSeconds, next.ParagraphHash, next.QuoteText)

	var updated bookmarkDoc
	err = col.FindOneAndReplace(
		ctx,
		datastore.And(datastore.Eq("bookmarkId", in.BookmarkID), datastore.Eq("accountId", in.AccountID)),
		next,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Bookmark{}, api.ErrNotFound
	}
	if err != nil {
		return api.Bookmark{}, err
	}
	return toAPIBookmark(updated), nil
}

func (s Store) Delete(ctx context.Context, accountID, bookmarkID string) error {
	col, err := bookmarksCollection(s.store)
	if err != nil {
		return err
	}
	var existing bookmarkDoc
	err = col.FindOne(ctx, datastore.Eq("bookmarkId", bookmarkID), datastore.FindOneOptions{}, &existing)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.ErrNotFound
	}
	if err != nil {
		return err
	}
	if existing.AccountID != accountID {
		return api.ErrForbidden
	}
	deleted, err := col.DeleteOne(ctx, datastore.And(datastore.Eq("bookmarkId", bookmarkID), datastore.Eq("accountId", accountID)))
	if err != nil {
		return err
	}
	if deleted == 0 {
		return api.ErrNotFound
	}
	return nil
}

func (s Store) ListTags(ctx context.Context, accountID string) ([]api.TagCount, error) {
	col, err := bookmarksCollection(s.store)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Tag   string `store:"tags"`
		Count int64  `store:"count"`
	}
	err = col.AggregateGroup(ctx, datastore.GroupQuery{
		Match:      datastore.Eq("accountId", accountID),
		UnwindPath: "tags",
		GroupBy:    []string{"tags"},
		Metrics:    []datastore.GroupMetric{{As: "count", Func: datastore.AggCount}},
		Sort:       []datastore.SortField{datastore.Desc("count"), datastore.Asc("tags")},
	}, &rows)
	if err != nil {
		return nil, err
	}
	out := make([]api.TagCount, 0, len(rows))
	for _, row := range rows {
		if row.Tag == "" {
			continue
		}
		out = append(out, api.TagCount{Tag: row.Tag, Count: row.Count})
	}
	return out, nil
}

func (s Store) ListForExport(ctx context.Context, q api.ExportQuery) ([]api.Bookmark, error) {
	col, err := bookmarksCollection(s.store)
	if err != nil {
		return nil, err
	}
	conds := []datastore.Filter{datastore.Eq("accountId", q.AccountID)}
	if q.Tag != "" {
		conds = append(conds, datastore.Eq("tags", q.Tag))
	}
	if q.TargetType != "" {
		conds = append(conds, datastore.Eq("targetType", q.TargetType))
	}
	opts := datastore.FindOptions{
		Sort: []datastore.SortField{datastore.Asc("createdAt"), datastore.Asc("bookmarkId")},
	}
	if q.Limit > 0 {
		opts.Limit = int64(q.Limit)
	}
	var docs []bookmarkDoc
	if err := col.Find(ctx, datastore.And(conds...), opts, &docs); err != nil {
		return nil, err
	}
	out := make([]api.Bookmark, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIBookmark(d))
	}
	return out, nil
}
