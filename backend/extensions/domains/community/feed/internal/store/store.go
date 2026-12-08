package store

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/api"
)

type inboxDoc struct {
	RecipientAccountID string         `store:"recipientAccountId"`
	Kind               string         `store:"kind"`
	ItemID             string         `store:"itemId"`
	MergeID            string         `store:"mergeId"`
	ShortCode          string         `store:"shortCode,omitempty"`
	Title              string         `store:"title,omitempty"`
	Summary            string         `store:"summary,omitempty"`
	CoverURL           string         `store:"coverUrl,omitempty"`
	AuthorAccountID    string         `store:"authorAccountId"`
	AuthorUID          int64          `store:"authorUid,omitempty"`
	Partition          string         `store:"partition,omitempty"`
	Tags               []string       `store:"tags,omitempty"`
	CreatedAt          int64          `store:"createdAt"`
	Extra              map[string]any `store:"extra,omitempty"`
	ExpiresAt          time.Time      `store:"expiresAt"`
}

type watermarkDoc struct {
	AccountID  string `store:"accountId"`
	Kind       string `store:"kind"`
	LastReadAt int64  `store:"lastReadAt"`
	LastItemID string `store:"lastItemId,omitempty"`
	UpdatedAt  int64  `store:"updatedAt"`
}

// FeedStore implements api.Store over private feed-inbox and feed-watermarks collections.
type FeedStore struct {
	Store datastore.Store
	Clock clock.Source
}

func (s *FeedStore) store() (datastore.Store, error) {
	if s.Store == nil {
		return nil, api.ErrUnavailable
	}
	return s.Store, nil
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
// Duplicate (recipientAccountId, kind, itemId) conflicts are ignored via unordered BulkWrite.
func (s *FeedStore) BatchInsertInbox(ctx context.Context, item content.FeedItem, recipientAccountIDs []string, expiresAt int64) (int, error) {
	if len(recipientAccountIDs) == 0 {
		return 0, nil
	}
	ds, err := s.store()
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

	ops := make([]datastore.BulkOp, 0, len(recipientAccountIDs))
	for _, recipient := range recipientAccountIDs {
		recipient = strings.TrimSpace(recipient)
		if recipient == "" {
			continue
		}
		ops = append(ops, datastore.BulkOp{
			Kind: datastore.BulkInsert,
			Doc: inboxDoc{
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
			},
		})
	}
	if len(ops) == 0 {
		return 0, nil
	}
	res, err := ds.Collection(inboxCollection).BulkWrite(ctx, ops, false)
	if err != nil {
		if errors.Is(err, datastore.ErrDuplicateKey) {
			return int(res.Inserted), nil
		}
		return 0, err
	}
	return int(res.Inserted), nil
}

func buildInboxFilter(q api.InboxQuery, now time.Time) datastore.Filter {
	clauses := []datastore.Filter{
		datastore.Eq("recipientAccountId", q.RecipientAccountID),
		datastore.Gt("expiresAt", now),
	}
	if len(q.AuthorAccountIDs) > 0 {
		clauses = append(clauses, datastore.In("authorAccountId", q.AuthorAccountIDs))
	}
	if q.Kind != "" && q.Kind != api.KindAll {
		clauses = append(clauses, datastore.Eq("kind", q.Kind))
	}
	if q.AfterCreatedAt > 0 {
		clauses = append(clauses, datastore.Gt("createdAt", q.AfterCreatedAt))
	}
	if q.HasCursor {
		if q.BeforeMergeID != "" {
			clauses = append(clauses, datastore.Or(
				datastore.Lt("createdAt", q.BeforeCreatedAt),
				datastore.And(
					datastore.Eq("createdAt", q.BeforeCreatedAt),
					datastore.Lt("mergeId", q.BeforeMergeID),
				),
			))
		} else {
			clauses = append(clauses, datastore.Lt("createdAt", q.BeforeCreatedAt))
		}
	}
	return datastore.And(clauses...)
}

// ListInbox retrieves write-fanout feed-inbox items sorted by (createdAt DESC, mergeId DESC, itemId DESC).
func (s *FeedStore) ListInbox(ctx context.Context, q api.InboxQuery) ([]content.FeedItem, bool, error) {
	if strings.TrimSpace(q.RecipientAccountID) == "" || len(q.AuthorAccountIDs) == 0 {
		return []content.FeedItem{}, false, nil
	}
	ds, err := s.store()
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
	var docs []inboxDoc
	if err := ds.Collection(inboxCollection).Find(
		ctx,
		buildInboxFilter(q, now),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("mergeId"), datastore.Desc("itemId")},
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
	ds, err := s.store()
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
	var rows []struct {
		ID string `store:"_id"`
	}
	if err := ds.Collection(inboxCollection).Find(
		ctx,
		filter,
		datastore.FindOptions{
			Projection: []string{"_id"},
			Limit:      int64(capLimit + 1),
		},
		&rows,
	); err != nil {
		return 0, false, err
	}
	if len(rows) > capLimit {
		return capLimit, true, nil
	}
	return len(rows), false, nil
}

// UpsertWatermark inserts or updates the viewer's reading watermark for a canonical kind.
func (s *FeedStore) UpsertWatermark(ctx context.Context, accountID, kind string, lastReadAt int64, lastItemID string, now int64) (api.Watermark, error) {
	ds, err := s.store()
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
	var updated watermarkDoc
	err = ds.Collection(watermarkCollection).FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("accountId", accountID),
			datastore.Eq("kind", normKind),
		),
		datastore.NewMutation().
			Set("lastReadAt", lastReadAt).
			Set("lastItemId", strings.TrimSpace(lastItemID)).
			Set("updatedAt", now),
		datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
		&updated,
	)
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
	ds, err := s.store()
	if err != nil {
		return api.Watermark{}, false, err
	}
	normKind, ok := api.NormalizeKind(kind)
	if !ok {
		return api.Watermark{}, false, api.ErrInvalidKind
	}
	var doc watermarkDoc
	err = ds.Collection(watermarkCollection).FindOne(
		ctx,
		datastore.And(
			datastore.Eq("accountId", accountID),
			datastore.Eq("kind", normKind),
		),
		datastore.FindOneOptions{},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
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
