package store

import (
	"context"
	"errors"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/bookmarks/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const collectionBookmarks = "user-bookmarks"

type bookmarkDoc struct {
	BookmarkID    string   `bson:"bookmarkId"`
	AccountID     string   `bson:"accountId"`
	UID           int64    `bson:"uid"`
	Kind          string   `bson:"kind"`
	TargetType    string   `bson:"targetType"`
	TargetID      string   `bson:"targetId"`
	WorkTitle     string   `bson:"workTitle,omitempty"`
	TimeSeconds   *float64 `bson:"timeSeconds,omitempty"`
	PartID        string   `bson:"partId,omitempty"`
	ParagraphHash string   `bson:"paragraphHash,omitempty"`
	QuoteText     string   `bson:"quoteText,omitempty"`
	StartOffset   *int     `bson:"startOffset,omitempty"`
	EndOffset     *int     `bson:"endOffset,omitempty"`
	Note          string   `bson:"note,omitempty"`
	Tags          []string `bson:"tags"`
	Color         string   `bson:"color,omitempty"`
	CreatedAt     int64    `bson:"createdAt"`
	UpdatedAt     int64    `bson:"updatedAt"`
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
	conn   docconn.Connection
	clock  clock.Source
	random io.Reader
}

func New(conn docconn.Connection, clk clock.Source, rnd io.Reader) Store {
	return Store{conn: conn, clock: clk, random: rnd}
}

func database(conn docconn.Connection) (*mongo.Database, error) {
	db := docconn.Database(conn)
	if db == nil {
		return nil, errors.New("bookmarks database unavailable")
	}
	return db, nil
}

func (s Store) Create(ctx context.Context, in api.CreateInput) (api.Bookmark, error) {
	db, err := database(s.conn)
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
	if _, err := db.Collection(collectionBookmarks).InsertOne(ctx, doc); err != nil {
		return api.Bookmark{}, err
	}
	return toAPIBookmark(doc), nil
}

func (s Store) List(ctx context.Context, q api.ListQuery) ([]api.Bookmark, int64, error) {
	db, err := database(s.conn)
	if err != nil {
		return nil, 0, err
	}
	col := db.Collection(collectionBookmarks)
	filter := bson.M{"accountId": q.AccountID}
	if q.TargetType != "" {
		filter["targetType"] = q.TargetType
	}
	if q.TargetID != "" {
		filter["targetId"] = q.TargetID
	}
	if q.Tag != "" {
		filter["tags"] = q.Tag
	}
	if term := strings.TrimSpace(q.Query); term != "" {
		re := bson.Regex{Pattern: regexp.QuoteMeta(term), Options: "i"}
		filter["$or"] = bson.A{
			bson.M{"workTitle": re},
			bson.M{"quoteText": re},
			bson.M{"note": re},
			bson.M{"tags": re},
		}
	}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Bookmark{}, 0, nil
	}
	skip := int64((q.Page - 1) * q.PageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "bookmarkId", Value: -1}}).
		SetSkip(skip).
		SetLimit(int64(q.PageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		_ = cur.Close(ctx) // Bookmark list cursor drained or errored; close error cannot alter decoded rows.
	}()
	var docs []bookmarkDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Bookmark, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIBookmark(d))
	}
	return out, total, nil
}

func (s Store) Update(ctx context.Context, in api.UpdateInput) (api.Bookmark, error) {
	db, err := database(s.conn)
	if err != nil {
		return api.Bookmark{}, err
	}
	col := db.Collection(collectionBookmarks)
	var existing bookmarkDoc
	err = col.FindOne(ctx, bson.M{"bookmarkId": in.BookmarkID}).Decode(&existing)
	if errors.Is(err, mongo.ErrNoDocuments) {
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
		bson.M{"bookmarkId": in.BookmarkID, "accountId": in.AccountID},
		next,
		options.FindOneAndReplace().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.Bookmark{}, api.ErrNotFound
	}
	if err != nil {
		return api.Bookmark{}, err
	}
	return toAPIBookmark(updated), nil
}

func (s Store) Delete(ctx context.Context, accountID, bookmarkID string) error {
	db, err := database(s.conn)
	if err != nil {
		return err
	}
	col := db.Collection(collectionBookmarks)
	var existing bookmarkDoc
	err = col.FindOne(ctx, bson.M{"bookmarkId": bookmarkID}).Decode(&existing)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.ErrNotFound
	}
	if err != nil {
		return err
	}
	if existing.AccountID != accountID {
		return api.ErrForbidden
	}
	res, err := col.DeleteOne(ctx, bson.M{"bookmarkId": bookmarkID, "accountId": accountID})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return api.ErrNotFound
	}
	return nil
}

func (s Store) ListTags(ctx context.Context, accountID string) ([]api.TagCount, error) {
	db, err := database(s.conn)
	if err != nil {
		return nil, err
	}
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"accountId": accountID}}},
		{{Key: "$unwind", Value: "$tags"}},
		{{Key: "$group", Value: bson.M{"_id": "$tags", "count": bson.M{"$sum": int64(1)}}}},
		{{Key: "$sort", Value: bson.D{{Key: "count", Value: -1}, {Key: "_id", Value: 1}}}},
	}
	cur, err := db.Collection(collectionBookmarks).Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = cur.Close(ctx) // Tag aggregation cursor drained or errored; close error cannot alter decoded tag counts.
	}()
	var rows []struct {
		Tag   string `bson:"_id"`
		Count int64  `bson:"count"`
	}
	if err := cur.All(ctx, &rows); err != nil {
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
	db, err := database(s.conn)
	if err != nil {
		return nil, err
	}
	filter := bson.M{"accountId": q.AccountID}
	if q.Tag != "" {
		filter["tags"] = q.Tag
	}
	if q.TargetType != "" {
		filter["targetType"] = q.TargetType
	}
	opts := options.Find().SetSort(bson.D{{Key: "createdAt", Value: 1}, {Key: "bookmarkId", Value: 1}})
	if q.Limit > 0 {
		opts.SetLimit(int64(q.Limit))
	}
	cur, err := db.Collection(collectionBookmarks).Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = cur.Close(ctx) // Export query cursor drained or errored; close error cannot alter decoded bookmarks.
	}()
	var docs []bookmarkDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]api.Bookmark, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIBookmark(d))
	}
	return out, nil
}
