package store

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

type inboxDoc struct {
	RecipientAccountID string         `bson:"recipientAccountId"`
	Kind               string         `bson:"kind"`
	ItemID             string         `bson:"itemId"`
	MergeID            string         `bson:"mergeId"`
	ShortCode          string         `bson:"shortCode,omitempty"`
	Title              string         `bson:"title,omitempty"`
	Summary            string         `bson:"summary,omitempty"`
	CoverURL           string         `bson:"coverUrl,omitempty"`
	AuthorAccountID    string         `bson:"authorAccountId"`
	AuthorUID          int64          `bson:"authorUid,omitempty"`
	Partition          string         `bson:"partition,omitempty"`
	Tags               []string       `bson:"tags,omitempty"`
	CreatedAt          int64          `bson:"createdAt"`
	Extra              map[string]any `bson:"extra,omitempty"`
	ExpiresAt          time.Time      `bson:"expiresAt"`
}

type watermarkDoc struct {
	AccountID  string `bson:"accountId"`
	Kind       string `bson:"kind"`
	LastReadAt int64  `bson:"lastReadAt"`
	LastItemID string `bson:"lastItemId,omitempty"`
	UpdatedAt  int64  `bson:"updatedAt"`
}

// FeedStore implements api.Store over private feed-inbox and feed-watermarks collections.
type FeedStore struct {
	DB    docconn.Connection
	Clock clock.Source
}

func (s *FeedStore) database() (*mongo.Database, error) {
	db := docconn.Database(s.DB)
	if db == nil {
		return nil, api.ErrUnavailable
	}
	return db, nil
}

func fromInboxDoc(d inboxDoc) content.FeedItem {
	var extra map[string]any
	if len(d.Extra) > 0 {
		extra = make(map[string]any, len(d.Extra))
		for k, v := range d.Extra {
			extra[k] = v
		}
	}
	return content.FeedItem{
		Kind:            d.Kind,
		ID:              d.ItemID,
		ShortCode:       d.ShortCode,
		Title:           d.Title,
		Summary:         d.Summary,
		CoverURL:        d.CoverURL,
		AuthorAccountID: d.AuthorAccountID,
		AuthorUID:       d.AuthorUID,
		Partition:       d.Partition,
		Tags:            slices.Clone(d.Tags),
		CreatedAt:       d.CreatedAt,
		Extra:           extra,
	}
}

// BatchInsertInbox idempotently writes feed-inbox pointers for a batch of recipients.
// Duplicate (recipientAccountId, kind, itemId) conflicts are ignored via unordered InsertMany.
func (s *FeedStore) BatchInsertInbox(ctx context.Context, item content.FeedItem, recipientAccountIDs []string, expiresAt int64) (int, error) {
	if len(recipientAccountIDs) == 0 {
		return 0, nil
	}
	db, err := s.database()
	if err != nil {
		return 0, err
	}
	normKind, ok := api.NormalizeKind(item.Kind)
	if !ok || normKind == api.KindAll {
		return 0, api.ErrInvalidKind
	}
	item.Kind = normKind
	item.ID = strings.TrimSpace(item.ID)
	if item.ID == "" {
		return 0, nil
	}
	if item.CreatedAt <= 0 {
		item.CreatedAt = clock.Now(s.Clock).UnixMilli()
	}
	expTime := time.UnixMilli(expiresAt).UTC()
	if expiresAt <= 0 {
		expTime = clock.Now(s.Clock).UTC().Add(30 * 24 * time.Hour)
	}
	mergeID := api.MergeID(item)

	docs := make([]any, 0, len(recipientAccountIDs))
	for _, recipient := range recipientAccountIDs {
		recipient = strings.TrimSpace(recipient)
		if recipient == "" {
			continue
		}
		docs = append(docs, inboxDoc{
			RecipientAccountID: recipient,
			Kind:               item.Kind,
			ItemID:             item.ID,
			MergeID:            mergeID,
			ShortCode:          item.ShortCode,
			Title:              item.Title,
			Summary:            item.Summary,
			CoverURL:           item.CoverURL,
			AuthorAccountID:    item.AuthorAccountID,
			AuthorUID:          item.AuthorUID,
			Partition:          item.Partition,
			Tags:               slices.Clone(item.Tags),
			CreatedAt:          item.CreatedAt,
			Extra:              item.Extra,
			ExpiresAt:          expTime,
		})
	}
	if len(docs) == 0 {
		return 0, nil
	}
	res, err := db.Collection(inboxCollection).InsertMany(ctx, docs, options.InsertMany().SetOrdered(false))
	if err != nil {
		var bwe mongo.BulkWriteException
		if errors.As(err, &bwe) {
			for _, we := range bwe.WriteErrors {
				if we.Code != 11000 {
					return 0, err
				}
			}
			if res != nil {
				return len(res.InsertedIDs), nil
			}
			return len(docs) - len(bwe.WriteErrors), nil
		}
		if mongo.IsDuplicateKeyError(err) {
			return 0, nil
		}
		return 0, err
	}
	if res == nil {
		return len(docs), nil
	}
	return len(res.InsertedIDs), nil
}

func buildInboxFilter(q api.InboxQuery, now time.Time) bson.M {
	clauses := bson.A{
		bson.M{"recipientAccountId": q.RecipientAccountID},
		bson.M{"expiresAt": bson.M{"$gt": now}},
	}
	if len(q.AuthorAccountIDs) > 0 {
		clauses = append(clauses, bson.M{"authorAccountId": bson.M{"$in": q.AuthorAccountIDs}})
	}
	if q.Kind != "" && q.Kind != api.KindAll {
		clauses = append(clauses, bson.M{"kind": q.Kind})
	}
	if q.AfterCreatedAt > 0 {
		clauses = append(clauses, bson.M{"createdAt": bson.M{"$gt": q.AfterCreatedAt}})
	}
	if q.HasCursor {
		if q.BeforeMergeID != "" {
			clauses = append(clauses, bson.M{"$or": bson.A{
				bson.M{"createdAt": bson.M{"$lt": q.BeforeCreatedAt}},
				bson.M{"createdAt": q.BeforeCreatedAt, "mergeId": bson.M{"$lt": q.BeforeMergeID}},
			}})
		} else {
			clauses = append(clauses, bson.M{"createdAt": bson.M{"$lt": q.BeforeCreatedAt}})
		}
	}
	return bson.M{"$and": clauses}
}

// ListInbox retrieves write-fanout feed-inbox items sorted by (createdAt DESC, mergeId DESC, itemId DESC).
func (s *FeedStore) ListInbox(ctx context.Context, q api.InboxQuery) ([]content.FeedItem, bool, error) {
	if strings.TrimSpace(q.RecipientAccountID) == "" || len(q.AuthorAccountIDs) == 0 {
		return []content.FeedItem{}, false, nil
	}
	db, err := s.database()
	if err != nil {
		return nil, false, err
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 200 {
		limit = 200
	}
	now := clock.Now(s.Clock).UTC()
	if q.Now > 0 {
		now = time.UnixMilli(q.Now).UTC()
	}
	col := db.Collection(inboxCollection, options.Collection().SetReadPreference(readpref.SecondaryPreferred()))
	cur, err := col.Find(
		ctx,
		buildInboxFilter(q, now),
		options.Find().
			SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "mergeId", Value: -1}, {Key: "itemId", Value: -1}}).
			SetLimit(int64(limit+1)),
	)
	if err != nil {
		return nil, false, err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate decoded inbox entries.
		_ = cur.Close(ctx)
	}()
	var docs []inboxDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, false, err
	}
	hasMore := len(docs) > limit
	if hasMore {
		docs = docs[:limit]
	}
	out := make([]content.FeedItem, 0, len(docs))
	for _, d := range docs {
		out = append(out, fromInboxDoc(d))
	}
	return out, hasMore, nil
}

// CountInboxUnread counts unexpired inbox entries strictly newer than afterCreatedAt, bounded by capLimit+1.
func (s *FeedStore) CountInboxUnread(ctx context.Context, recipientAccountID string, authorAccountIDs []string, kind string, afterCreatedAt int64, capLimit int, nowMs int64) (int, bool, error) {
	if strings.TrimSpace(recipientAccountID) == "" || len(authorAccountIDs) == 0 || capLimit <= 0 {
		return 0, false, nil
	}
	db, err := s.database()
	if err != nil {
		return 0, false, err
	}
	now := clock.Now(s.Clock).UTC()
	if nowMs > 0 {
		now = time.UnixMilli(nowMs).UTC()
	}
	filter := buildInboxFilter(api.InboxQuery{
		RecipientAccountID: recipientAccountID,
		AuthorAccountIDs:   authorAccountIDs,
		Kind:               kind,
		AfterCreatedAt:     afterCreatedAt,
	}, now)
	col := db.Collection(inboxCollection, options.Collection().SetReadPreference(readpref.SecondaryPreferred()))
	n, err := col.CountDocuments(ctx, filter, options.Count().SetLimit(int64(capLimit+1)))
	if err != nil {
		return 0, false, err
	}
	if int(n) > capLimit {
		return capLimit, true, nil
	}
	return int(n), false, nil
}

// UpsertWatermark inserts or updates the viewer's reading watermark for a canonical kind.
func (s *FeedStore) UpsertWatermark(ctx context.Context, accountID, kind string, lastReadAt int64, lastItemID string, now int64) (api.Watermark, error) {
	db, err := s.database()
	if err != nil {
		return api.Watermark{}, err
	}
	normKind, ok := api.NormalizeKind(kind)
	if !ok {
		return api.Watermark{}, api.ErrInvalidKind
	}
	if now <= 0 {
		now = clock.Now(s.Clock).UnixMilli()
	}
	col := db.Collection(watermarkCollection, options.Collection().SetReadPreference(readpref.Primary()))
	var updated watermarkDoc
	err = col.FindOneAndUpdate(
		ctx,
		bson.M{"accountId": accountID, "kind": normKind},
		bson.M{"$set": bson.M{
			"lastReadAt": lastReadAt,
			"lastItemId": strings.TrimSpace(lastItemID),
			"updatedAt":  now,
		}},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&updated)
	if err != nil {
		return api.Watermark{}, err
	}
	return api.Watermark{
		AccountID:  updated.AccountID,
		Kind:       updated.Kind,
		LastReadAt: updated.LastReadAt,
		LastItemID: updated.LastItemID,
		UpdatedAt:  updated.UpdatedAt,
	}, nil
}

// GetWatermark fetches the viewer's reading watermark for a canonical kind.
func (s *FeedStore) GetWatermark(ctx context.Context, accountID, kind string) (api.Watermark, bool, error) {
	db, err := s.database()
	if err != nil {
		return api.Watermark{}, false, err
	}
	normKind, ok := api.NormalizeKind(kind)
	if !ok {
		return api.Watermark{}, false, api.ErrInvalidKind
	}
	col := db.Collection(watermarkCollection, options.Collection().SetReadPreference(readpref.Primary()))
	var doc watermarkDoc
	err = col.FindOne(ctx, bson.M{"accountId": accountID, "kind": normKind}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.Watermark{}, false, nil
	}
	if err != nil {
		return api.Watermark{}, false, err
	}
	return api.Watermark{
		AccountID:  doc.AccountID,
		Kind:       doc.Kind,
		LastReadAt: doc.LastReadAt,
		LastItemID: doc.LastItemID,
		UpdatedAt:  doc.UpdatedAt,
	}, true, nil
}
