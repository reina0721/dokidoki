package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// NotificationStore implements api.Store on MongoDB across the six collections
// strictly owned by domains.notifications.
type NotificationStore struct {
	DB     docconn.Connection
	Tx     transaction.Transactor
	Clock  clock.Source
	Random io.Reader
}

func (s *NotificationStore) db() *mongo.Database {
	if s == nil || s.DB == nil {
		return nil
	}
	return docconn.Database(s.DB)
}

func (s *NotificationStore) nowMillis(explicit int64) int64 {
	if explicit > 0 {
		return explicit
	}
	return clock.Now(s.Clock).UnixMilli()
}

func (s *NotificationStore) newID() (string, error) {
	var b [16]byte
	src := s.Random
	if src == nil {
		src = rand.Reader
	}
	if _, err := io.ReadFull(src, b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	var out [36]byte
	hex.Encode(out[0:8], b[0:4])
	out[8] = '-'
	hex.Encode(out[9:13], b[4:6])
	out[13] = '-'
	hex.Encode(out[14:18], b[6:8])
	out[18] = '-'
	hex.Encode(out[19:23], b[8:10])
	out[23] = '-'
	hex.Encode(out[24:36], b[10:16])
	return string(out[:]), nil
}

func (s *NotificationStore) withinTx(ctx context.Context, fn func(context.Context) error) error {
	if s.Tx != nil {
		return s.Tx.Within(ctx, fn)
	}
	return fn(ctx)
}

// UpsertNotification persists a notification, folding eligible high-frequency interactions
// into an active unread record within the rolling window and updating unread counters atomically.
func (s *NotificationStore) UpsertNotification(ctx context.Context, in api.UpsertNotificationInput) (api.PersistOutcome, error) {
	db := s.db()
	if db == nil {
		return api.PersistOutcome{}, api.ErrUnavailable
	}
	now := s.nowMillis(in.Now)
	maxRecent := in.MaxRecentActors
	if maxRecent <= 0 {
		maxRecent = 5
	}
	foldWindowMs := in.FoldWindowMillis
	if foldWindowMs <= 0 {
		foldWindowMs = 900_000
	}

	var outcome api.PersistOutcome
	err := s.withinTx(ctx, func(txCtx context.Context) error {
		notifCol := db.Collection(notificationsCollection)
		if in.Foldable && in.TargetID != "" {
			foldedDoc, folded, err := s.tryFoldNotification(txCtx, notifCol, in, now, foldWindowMs, maxRecent)
			if err != nil {
				return err
			}
			if folded {
				counts, err := s.GetUnreadCounts(txCtx, in.RecipientAccountID)
				if err != nil {
					return err
				}
				outcome = api.PersistOutcome{
					Notification: foldedDoc.toAPI(),
					Folded:       true,
					Counts:       counts,
				}
				return nil
			}
		}

		id, err := s.newID()
		if err != nil {
			return err
		}
		var recent []string
		if in.ActorAccountID != "" {
			recent = []string{in.ActorAccountID}
		}
		foldEnd := int64(0)
		if in.Foldable {
			foldEnd = now + foldWindowMs
		}
		doc := notificationDoc{
			NotificationID:     id,
			RecipientAccountID: in.RecipientAccountID,
			Category:           in.Category,
			EventType:          in.EventType,
			ActorAccountID:     in.ActorAccountID,
			ActorUID:           in.ActorUID,
			RecentActorIDs:     recent,
			ActorCount:         1,
			TargetKind:         in.TargetKind,
			TargetID:           in.TargetID,
			Title:              in.Title,
			Summary:            in.Summary,
			LinkPath:           in.LinkPath,
			Priority:           in.Priority,
			ReadAt:             0,
			FoldWindowEnd:      foldEnd,
			CreatedAt:          now,
			UpdatedAt:          now,
		}
		if _, err := notifCol.InsertOne(txCtx, doc); err != nil {
			return err
		}
		counts, err := s.adjustCounter(txCtx, db, in.RecipientAccountID, in.Category, 1, now)
		if err != nil {
			return err
		}
		outcome = api.PersistOutcome{
			Notification: doc.toAPI(),
			Folded:       false,
			Counts:       counts,
		}
		return nil
	})
	return outcome, err
}

func (s *NotificationStore) tryFoldNotification(
	ctx context.Context,
	col *mongo.Collection,
	in api.UpsertNotificationInput,
	now, foldWindowMs int64,
	maxRecent int,
) (notificationDoc, bool, error) {
	baseFilter := bson.M{
		"recipientAccountId": in.RecipientAccountID,
		"eventType":          in.EventType,
		"targetKind":         in.TargetKind,
		"targetId":           in.TargetID,
		"readAt":             int64(0),
		"foldWindowEnd":      bson.M{"$gte": now},
	}

	// Atomically fold a new actor into an active unread interaction row.
	newActorFilter := bson.M{
		"recipientAccountId": in.RecipientAccountID,
		"eventType":          in.EventType,
		"targetKind":         in.TargetKind,
		"targetId":           in.TargetID,
		"readAt":             int64(0),
		"foldWindowEnd":      bson.M{"$gte": now},
	}
	if in.ActorAccountID != "" {
		newActorFilter["recentActorIds"] = bson.M{"$ne": in.ActorAccountID}
	}

	setFields := bson.M{
		"updatedAt":     now,
		"foldWindowEnd": now + foldWindowMs,
	}
	if in.ActorAccountID != "" {
		setFields["actorAccountId"] = in.ActorAccountID
	}
	if in.ActorUID > 0 {
		setFields["actorUid"] = in.ActorUID
	}
	if in.Title != "" {
		setFields["title"] = in.Title
	}
	if in.Summary != "" {
		setFields["summary"] = in.Summary
	}
	if in.LinkPath != "" {
		setFields["linkPath"] = in.LinkPath
	}

	update := bson.M{
		"$inc": bson.M{"actorCount": int64(1)},
		"$set": setFields,
	}
	if in.ActorAccountID != "" {
		update["$push"] = bson.M{
			"recentActorIds": bson.M{
				"$each":     bson.A{in.ActorAccountID},
				"$position": 0,
				"$slice":    maxRecent,
			},
		}
	}

	opts := options.FindOneAndUpdate().
		SetSort(bson.D{{Key: "updatedAt", Value: -1}}).
		SetReturnDocument(options.After)

	var doc notificationDoc
	err := col.FindOneAndUpdate(ctx, newActorFilter, update, opts).Decode(&doc)
	if err == nil {
		return doc, true, nil
	}
	if !errors.Is(err, mongo.ErrNoDocuments) {
		return notificationDoc{}, false, err
	}

	// If the same actor already triggered this folded notification within the window,
	// refresh timestamp and keep actorCount stable without creating a duplicate row.
	if in.ActorAccountID == "" {
		return notificationDoc{}, false, nil
	}
	err = col.FindOneAndUpdate(ctx, baseFilter, bson.M{"$set": setFields}, opts).Decode(&doc)
	if err == nil {
		return doc, true, nil
	}
	if errors.Is(err, mongo.ErrNoDocuments) {
		return notificationDoc{}, false, nil
	}
	return notificationDoc{}, false, err
}

func (s *NotificationStore) adjustCounter(ctx context.Context, db *mongo.Database, accountID, category string, delta, now int64) (api.UnreadCounts, error) {
	col := db.Collection(notificationCountersCollection)
	catField := "byCategory." + category

	if delta > 0 {
		var doc counterDoc
		err := col.FindOneAndUpdate(
			ctx,
			bson.M{"accountId": accountID},
			bson.M{
				"$inc": bson.M{
					"total":  delta,
					catField: delta,
				},
				"$set":         bson.M{"updatedAt": now},
				"$setOnInsert": bson.M{"accountId": accountID},
			},
			options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
		).Decode(&doc)
		if err != nil {
			return api.EmptyUnreadCounts(), err
		}
		return doc.toAPI(), nil
	}

	// Decrements clamp at zero to guard against any negative drift.
	var doc counterDoc
	err := col.FindOne(ctx, bson.M{"accountId": accountID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.EmptyUnreadCounts(), nil
	}
	if err != nil {
		return api.EmptyUnreadCounts(), err
	}
	if doc.ByCategory == nil {
		doc.ByCategory = make(map[string]int64, 6)
	}
	doc.Total += delta
	if doc.Total < 0 {
		doc.Total = 0
	}
	doc.ByCategory[category] += delta
	if doc.ByCategory[category] < 0 {
		doc.ByCategory[category] = 0
	}
	doc.UpdatedAt = now
	if _, err := col.UpdateOne(
		ctx,
		bson.M{"accountId": accountID},
		bson.M{"$set": bson.M{
			"total":      doc.Total,
			"byCategory": doc.ByCategory,
			"updatedAt":  now,
		}},
	); err != nil {
		return api.EmptyUnreadCounts(), err
	}
	return doc.toAPI(), nil
}

// ListNotifications returns cursor-paginated notifications sorted by (updatedAt DESC, notificationId DESC).
func (s *NotificationStore) ListNotifications(ctx context.Context, q api.ListQuery) ([]api.Notification, bool, error) {
	db := s.db()
	if db == nil {
		return nil, false, api.ErrUnavailable
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	filter := bson.M{"recipientAccountId": q.RecipientAccountID}
	if q.Category != "" {
		filter["category"] = q.Category
	}
	if q.UnreadOnly {
		filter["readAt"] = int64(0)
	}
	if q.HasCursor {
		filter["$or"] = bson.A{
			bson.M{"updatedAt": bson.M{"$lt": q.CursorUpdatedAt}},
			bson.M{
				"updatedAt":      q.CursorUpdatedAt,
				"notificationId": bson.M{"$lt": q.CursorID},
			},
		}
	}

	opts := options.Find().
		SetSort(bson.D{{Key: "updatedAt", Value: -1}, {Key: "notificationId", Value: -1}}).
		SetLimit(int64(limit + 1))

	cursor, err := db.Collection(notificationsCollection).Find(ctx, filter, opts)
	if err != nil {
		return nil, false, err
	}
	defer func() {
		// Cursor iteration completed; closing releases server-side cursor resources.
		_ = cursor.Close(ctx)
	}()

	rows := make([]api.Notification, 0, limit+1)
	for cursor.Next(ctx) {
		var doc notificationDoc
		if err := cursor.Decode(&doc); err != nil {
			return nil, false, err
		}
		rows = append(rows, doc.toAPI())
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

// GetUnreadCounts returns the recipient's atomic total and per-category unread counts.
func (s *NotificationStore) GetUnreadCounts(ctx context.Context, accountID string) (api.UnreadCounts, error) {
	db := s.db()
	if db == nil {
		return api.EmptyUnreadCounts(), api.ErrUnavailable
	}
	var doc counterDoc
	err := db.Collection(notificationCountersCollection).FindOne(ctx, bson.M{"accountId": accountID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.EmptyUnreadCounts(), nil
	}
	if err != nil {
		return api.EmptyUnreadCounts(), err
	}
	return doc.toAPI(), nil
}

// MarkRead marks one notification as read and decrements unread counters only if it transitioned from unread.
func (s *NotificationStore) MarkRead(ctx context.Context, accountID, notificationID string, now int64) (api.Notification, api.UnreadCounts, error) {
	db := s.db()
	if db == nil {
		return api.Notification{}, api.EmptyUnreadCounts(), api.ErrUnavailable
	}
	ts := s.nowMillis(now)

	var notif api.Notification
	var counts api.UnreadCounts
	err := s.withinTx(ctx, func(txCtx context.Context) error {
		col := db.Collection(notificationsCollection)
		var doc notificationDoc
		err := col.FindOneAndUpdate(
			txCtx,
			bson.M{
				"recipientAccountId": accountID,
				"notificationId":     notificationID,
				"readAt":             int64(0),
			},
			bson.M{"$set": bson.M{"readAt": ts}},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&doc)
		if err == nil {
			notif = doc.toAPI()
			counts, err = s.adjustCounter(txCtx, db, accountID, doc.Category, -1, ts)
			return err
		}
		if !errors.Is(err, mongo.ErrNoDocuments) {
			return err
		}

		// Already read or does not exist.
		err = col.FindOne(txCtx, bson.M{
			"recipientAccountId": accountID,
			"notificationId":     notificationID,
		}).Decode(&doc)
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.ErrNotFound
		}
		if err != nil {
			return err
		}
		notif = doc.toAPI()
		counts, err = s.GetUnreadCounts(txCtx, accountID)
		return err
	})
	return notif, counts, err
}

// MarkAllRead marks all unread notifications (or a single category) as read and reconciles unread counters.
func (s *NotificationStore) MarkAllRead(ctx context.Context, accountID, category string, now int64) (int64, api.UnreadCounts, error) {
	db := s.db()
	if db == nil {
		return 0, api.EmptyUnreadCounts(), api.ErrUnavailable
	}
	ts := s.nowMillis(now)

	var marked int64
	var counts api.UnreadCounts
	err := s.withinTx(ctx, func(txCtx context.Context) error {
		filter := bson.M{
			"recipientAccountId": accountID,
			"readAt":             int64(0),
		}
		if category != "" {
			filter["category"] = category
		}
		res, err := db.Collection(notificationsCollection).UpdateMany(
			txCtx,
			filter,
			bson.M{"$set": bson.M{"readAt": ts}},
		)
		if err != nil {
			return err
		}
		marked = res.ModifiedCount

		countersCol := db.Collection(notificationCountersCollection)
		if category == "" {
			zero := api.EmptyUnreadCounts()
			_, err = countersCol.UpdateOne(
				txCtx,
				bson.M{"accountId": accountID},
				bson.M{
					"$set": bson.M{
						"total":      int64(0),
						"byCategory": zero.ByCategory,
						"updatedAt":  ts,
					},
					"$setOnInsert": bson.M{"accountId": accountID},
				},
				options.UpdateOne().SetUpsert(true),
			)
			if err != nil {
				return err
			}
			counts = zero
			return nil
		}

		var doc counterDoc
		err = countersCol.FindOne(txCtx, bson.M{"accountId": accountID}).Decode(&doc)
		if errors.Is(err, mongo.ErrNoDocuments) {
			counts = api.EmptyUnreadCounts()
			return nil
		}
		if err != nil {
			return err
		}
		if doc.ByCategory == nil {
			doc.ByCategory = make(map[string]int64, 6)
		}
		prevCat := doc.ByCategory[category]
		delta := marked
		if prevCat > delta {
			delta = prevCat
		}
		doc.ByCategory[category] = 0
		doc.Total -= delta
		if doc.Total < 0 {
			doc.Total = 0
		}
		// Keep total consistent with remaining categories if any drifted.
		var sum int64
		for _, c := range api.AllCategories() {
			if v := doc.ByCategory[c]; v > 0 {
				sum += v
			} else {
				doc.ByCategory[c] = 0
			}
		}
		doc.Total = sum
		if _, err := countersCol.UpdateOne(
			txCtx,
			bson.M{"accountId": accountID},
			bson.M{"$set": bson.M{
				"total":      doc.Total,
				"byCategory": doc.ByCategory,
				"updatedAt":  ts,
			}},
		); err != nil {
			return err
		}
		counts = doc.toAPI()
		return nil
	})
	return marked, counts, err
}

// DeleteNotification removes one owned notification and decrements counters if it was unread.
func (s *NotificationStore) DeleteNotification(ctx context.Context, accountID, notificationID string, now int64) (api.UnreadCounts, error) {
	db := s.db()
	if db == nil {
		return api.EmptyUnreadCounts(), api.ErrUnavailable
	}
	ts := s.nowMillis(now)

	var counts api.UnreadCounts
	err := s.withinTx(ctx, func(txCtx context.Context) error {
		var doc notificationDoc
		err := db.Collection(notificationsCollection).FindOneAndDelete(
			txCtx,
			bson.M{
				"recipientAccountId": accountID,
				"notificationId":     notificationID,
			},
		).Decode(&doc)
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.ErrNotFound
		}
		if err != nil {
			return err
		}
		if doc.ReadAt == 0 {
			counts, err = s.adjustCounter(txCtx, db, accountID, doc.Category, -1, ts)
			return err
		}
		counts, err = s.GetUnreadCounts(txCtx, accountID)
		return err
	})
	return counts, err
}

// GetSettings loads the user's Type x Channel matrix, digest schedule, and DND settings.
func (s *NotificationStore) GetSettings(ctx context.Context, accountID string) (api.NotificationSettings, error) {
	db := s.db()
	if db == nil {
		return api.DefaultSettings(accountID), api.ErrUnavailable
	}
	var doc settingsDoc
	err := db.Collection(notificationPrefsCollection).FindOne(ctx, bson.M{"accountId": accountID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.DefaultSettings(accountID), nil
	}
	if err != nil {
		return api.DefaultSettings(accountID), err
	}
	return doc.toAPI(), nil
}

// PutSettings persists normalized notification settings for accountID.
func (s *NotificationStore) PutSettings(ctx context.Context, settings api.NotificationSettings, now int64) (api.NotificationSettings, error) {
	db := s.db()
	if db == nil {
		return api.NotificationSettings{}, api.ErrUnavailable
	}
	settings.UpdatedAt = s.nowMillis(now)
	norm := api.NormalizeSettings(settings)
	doc := settingsDocFromAPI(norm)

	_, err := db.Collection(notificationPrefsCollection).ReplaceOne(
		ctx,
		bson.M{"accountId": norm.AccountID},
		doc,
		options.Replace().SetUpsert(true),
	)
	if err != nil {
		return api.NotificationSettings{}, err
	}
	return norm, nil
}

// ListDigestEnabledSettings scans accounts with daily or weekly email digests enabled in bounded keyset batches.
func (s *NotificationStore) ListDigestEnabledSettings(ctx context.Context, afterAccountID string, limit int) ([]api.NotificationSettings, error) {
	db := s.db()
	if db == nil {
		return nil, api.ErrUnavailable
	}
	if limit <= 0 {
		limit = 200
	}
	filter := bson.M{
		"digestFrequency": bson.M{"$in": bson.A{api.DigestDaily, api.DigestWeekly}},
	}
	if afterAccountID != "" {
		filter["accountId"] = bson.M{"$gt": afterAccountID}
	}
	opts := options.Find().
		SetSort(bson.D{{Key: "accountId", Value: 1}}).
		SetLimit(int64(limit))

	cursor, err := db.Collection(notificationPrefsCollection).Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor iteration completed; closing releases server-side cursor resources.
		_ = cursor.Close(ctx)
	}()

	var out []api.NotificationSettings
	for cursor.Next(ctx) {
		var doc settingsDoc
		if err := cursor.Decode(&doc); err != nil {
			return nil, err
		}
		out = append(out, doc.toAPI())
	}
	return out, cursor.Err()
}

// ListKnownAccountIDs scans accounts known to the notifications domain (from prefs and counters)
// in sorted keyset batches for system broadcasts.
func (s *NotificationStore) ListKnownAccountIDs(ctx context.Context, afterAccountID string, limit int) ([]string, error) {
	db := s.db()
	if db == nil {
		return nil, api.ErrUnavailable
	}
	if limit <= 0 {
		limit = 200
	}
	seen := make(map[string]struct{}, limit)
	collect := func(colName string) error {
		filter := bson.M{}
		if afterAccountID != "" {
			filter["accountId"] = bson.M{"$gt": afterAccountID}
		}
		opts := options.Find().
			SetProjection(bson.M{"accountId": 1}).
			SetSort(bson.D{{Key: "accountId", Value: 1}}).
			SetLimit(int64(limit))
		cur, err := db.Collection(colName).Find(ctx, filter, opts)
		if err != nil {
			return err
		}
		defer func() {
			// Cursor iteration completed; closing releases server-side cursor resources.
			_ = cur.Close(ctx)
		}()
		for cur.Next(ctx) {
			var row struct {
				AccountID string `bson:"accountId"`
			}
			if err := cur.Decode(&row); err != nil {
				return err
			}
			if row.AccountID != "" {
				seen[row.AccountID] = struct{}{}
			}
		}
		return cur.Err()
	}
	if err := collect(notificationPrefsCollection); err != nil {
		return nil, err
	}
	if err := collect(notificationCountersCollection); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(seen))
	for id := range seen {
		out = append(out, id)
	}
	slices.Sort(out)
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// UpsertWebPushSubscription creates or updates one browser PushSubscription keyed by (accountId, endpoint).
func (s *NotificationStore) UpsertWebPushSubscription(ctx context.Context, sub api.WebPushSubscription, now int64) (api.WebPushSubscription, error) {
	db := s.db()
	if db == nil {
		return api.WebPushSubscription{}, api.ErrUnavailable
	}
	ts := s.nowMillis(now)
	subID := sub.SubscriptionID
	if subID == "" {
		var err error
		subID, err = s.newID()
		if err != nil {
			return api.WebPushSubscription{}, err
		}
	}

	var doc webPushSubDoc
	err := db.Collection(webPushSubscriptionsCollection).FindOneAndUpdate(
		ctx,
		bson.M{
			"accountId": sub.AccountID,
			"endpoint":  sub.Endpoint,
		},
		bson.M{
			"$set": bson.M{
				"p256dh":    sub.P256dh,
				"auth":      sub.Auth,
				"userAgent": sub.UserAgent,
				"updatedAt": ts,
			},
			"$setOnInsert": bson.M{
				"subscriptionId": subID,
				"accountId":      sub.AccountID,
				"endpoint":       sub.Endpoint,
				"createdAt":      ts,
			},
		},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&doc)
	if err != nil {
		return api.WebPushSubscription{}, err
	}
	return doc.toAPI(), nil
}

// ListWebPushSubscriptions returns all browser push subscriptions owned by accountID.
func (s *NotificationStore) ListWebPushSubscriptions(ctx context.Context, accountID string) ([]api.WebPushSubscription, error) {
	db := s.db()
	if db == nil {
		return nil, api.ErrUnavailable
	}
	cursor, err := db.Collection(webPushSubscriptionsCollection).Find(
		ctx,
		bson.M{"accountId": accountID},
		options.Find().SetSort(bson.D{{Key: "updatedAt", Value: -1}}),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor iteration completed; closing releases server-side cursor resources.
		_ = cursor.Close(ctx)
	}()
	var out []api.WebPushSubscription
	for cursor.Next(ctx) {
		var doc webPushSubDoc
		if err := cursor.Decode(&doc); err != nil {
			return nil, err
		}
		out = append(out, doc.toAPI())
	}
	return out, cursor.Err()
}

// DeleteWebPushSubscription deletes a browser push subscription by subscriptionId or endpoint.
func (s *NotificationStore) DeleteWebPushSubscription(ctx context.Context, accountID, subscriptionID, endpoint string) (bool, error) {
	db := s.db()
	if db == nil {
		return false, api.ErrUnavailable
	}
	filter := bson.M{"accountId": accountID}
	switch {
	case strings.TrimSpace(subscriptionID) != "":
		filter["subscriptionId"] = strings.TrimSpace(subscriptionID)
	case strings.TrimSpace(endpoint) != "":
		filter["endpoint"] = strings.TrimSpace(endpoint)
	default:
		return false, api.ErrInvalidSubscription
	}
	res, err := db.Collection(webPushSubscriptionsCollection).DeleteOne(ctx, filter)
	if err != nil {
		return false, err
	}
	return res.DeletedCount > 0, nil
}

// UpsertDevicePushToken creates or updates a mobile APNs/FCM token keyed by (accountId, platform, token).
func (s *NotificationStore) UpsertDevicePushToken(ctx context.Context, dev api.DevicePushToken, now int64) (api.DevicePushToken, error) {
	db := s.db()
	if db == nil {
		return api.DevicePushToken{}, api.ErrUnavailable
	}
	ts := s.nowMillis(now)
	devID := dev.DeviceID
	if devID == "" {
		var err error
		devID, err = s.newID()
		if err != nil {
			return api.DevicePushToken{}, err
		}
	}

	var doc devicePushTokenDoc
	err := db.Collection(devicePushTokensCollection).FindOneAndUpdate(
		ctx,
		bson.M{
			"accountId": dev.AccountID,
			"platform":  dev.Platform,
			"token":     dev.Token,
		},
		bson.M{
			"$set": bson.M{
				"deviceName": dev.DeviceName,
				"updatedAt":  ts,
			},
			"$setOnInsert": bson.M{
				"deviceId":  devID,
				"accountId": dev.AccountID,
				"platform":  dev.Platform,
				"token":     dev.Token,
				"createdAt": ts,
			},
		},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&doc)
	if err != nil {
		return api.DevicePushToken{}, err
	}
	return doc.toAPI(), nil
}

// ListDevicePushTokens lists all mobile push device tokens owned by accountID.
func (s *NotificationStore) ListDevicePushTokens(ctx context.Context, accountID string) ([]api.DevicePushToken, error) {
	db := s.db()
	if db == nil {
		return nil, api.ErrUnavailable
	}
	cursor, err := db.Collection(devicePushTokensCollection).Find(
		ctx,
		bson.M{"accountId": accountID},
		options.Find().SetSort(bson.D{{Key: "updatedAt", Value: -1}}),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor iteration completed; closing releases server-side cursor resources.
		_ = cursor.Close(ctx)
	}()
	var out []api.DevicePushToken
	for cursor.Next(ctx) {
		var doc devicePushTokenDoc
		if err := cursor.Decode(&doc); err != nil {
			return nil, err
		}
		out = append(out, doc.toAPI())
	}
	return out, cursor.Err()
}

// DeleteDevicePushToken removes a mobile push token by deviceId or token.
func (s *NotificationStore) DeleteDevicePushToken(ctx context.Context, accountID, deviceID, token string) (bool, error) {
	db := s.db()
	if db == nil {
		return false, api.ErrUnavailable
	}
	filter := bson.M{"accountId": accountID}
	switch {
	case strings.TrimSpace(deviceID) != "":
		filter["deviceId"] = strings.TrimSpace(deviceID)
	case strings.TrimSpace(token) != "":
		filter["token"] = strings.TrimSpace(token)
	default:
		return false, api.ErrInvalidSubscription
	}
	res, err := db.Collection(devicePushTokensCollection).DeleteOne(ctx, filter)
	if err != nil {
		return false, err
	}
	return res.DeletedCount > 0, nil
}

// GetDigestState returns the recipient's last delivered email digest checkpoint.
func (s *NotificationStore) GetDigestState(ctx context.Context, accountID string) (api.DigestState, bool, error) {
	db := s.db()
	if db == nil {
		return api.DigestState{}, false, api.ErrUnavailable
	}
	var doc digestStateDoc
	err := db.Collection(digestStateCollection).FindOne(ctx, bson.M{"accountId": accountID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.DigestState{AccountID: accountID}, false, nil
	}
	if err != nil {
		return api.DigestState{}, false, err
	}
	return doc.toAPI(), true, nil
}

// SaveDigestState upserts the recipient's email digest delivery checkpoint.
func (s *NotificationStore) SaveDigestState(ctx context.Context, state api.DigestState) error {
	db := s.db()
	if db == nil {
		return api.ErrUnavailable
	}
	doc := digestStateDoc{
		AccountID:           state.AccountID,
		LastDigestAt:        state.LastDigestAt,
		LastDigestLocalDate: state.LastDigestLocalDate,
		LastDigestCount:     state.LastDigestCount,
		UpdatedAt:           s.nowMillis(state.UpdatedAt),
	}
	_, err := db.Collection(digestStateCollection).ReplaceOne(
		ctx,
		bson.M{"accountId": doc.AccountID},
		doc,
		options.Replace().SetUpsert(true),
	)
	return err
}

// ListUnreadForDigest fetches unread notifications updated after sinceMillis within the allowed categories.
func (s *NotificationStore) ListUnreadForDigest(ctx context.Context, accountID string, sinceMillis int64, categories []string, limit int) ([]api.Notification, error) {
	db := s.db()
	if db == nil {
		return nil, api.ErrUnavailable
	}
	if len(categories) == 0 {
		return nil, nil
	}
	if limit <= 0 {
		limit = 20
	}
	filter := bson.M{
		"recipientAccountId": accountID,
		"readAt":             int64(0),
		"category":           bson.M{"$in": categories},
	}
	if sinceMillis > 0 {
		filter["updatedAt"] = bson.M{"$gt": sinceMillis}
	}
	opts := options.Find().
		SetSort(bson.D{{Key: "updatedAt", Value: -1}, {Key: "notificationId", Value: -1}}).
		SetLimit(int64(limit))
	cursor, err := db.Collection(notificationsCollection).Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor iteration completed; closing releases server-side cursor resources.
		_ = cursor.Close(ctx)
	}()
	var out []api.Notification
	for cursor.Next(ctx) {
		var doc notificationDoc
		if err := cursor.Decode(&doc); err != nil {
			return nil, err
		}
		out = append(out, doc.toAPI())
	}
	return out, cursor.Err()
}

// ExportAccountData collects all notification records, settings, push endpoints, and digest state for accountID.
func (s *NotificationStore) ExportAccountData(ctx context.Context, accountID string) (api.ExportBundle, error) {
	db := s.db()
	if db == nil {
		return api.ExportBundle{}, api.ErrUnavailable
	}

	cursor, err := db.Collection(notificationsCollection).Find(
		ctx,
		bson.M{"recipientAccountId": accountID},
		options.Find().SetSort(bson.D{{Key: "updatedAt", Value: -1}}).SetLimit(5000),
	)
	if err != nil {
		return api.ExportBundle{}, err
	}
	defer func() {
		// Cursor iteration completed; closing releases server-side cursor resources.
		_ = cursor.Close(ctx)
	}()
	var notifs []api.Notification
	for cursor.Next(ctx) {
		var doc notificationDoc
		if err := cursor.Decode(&doc); err != nil {
			return api.ExportBundle{}, err
		}
		notifs = append(notifs, doc.toAPI())
	}
	if err := cursor.Err(); err != nil {
		return api.ExportBundle{}, err
	}

	settings, err := s.GetSettings(ctx, accountID)
	if err != nil {
		return api.ExportBundle{}, err
	}
	webSubs, err := s.ListWebPushSubscriptions(ctx, accountID)
	if err != nil {
		return api.ExportBundle{}, err
	}
	devTokens, err := s.ListDevicePushTokens(ctx, accountID)
	if err != nil {
		return api.ExportBundle{}, err
	}
	digestState, found, err := s.GetDigestState(ctx, accountID)
	if err != nil {
		return api.ExportBundle{}, err
	}
	var statePtr *api.DigestState
	if found {
		statePtr = &digestState
	}
	return api.ExportBundle{
		Notifications:        notifs,
		Settings:             settings,
		WebPushSubscriptions: webSubs,
		DevicePushTokens:     devTokens,
		DigestState:          statePtr,
	}, nil
}

// CleanupAccountData deletes all private notification state, preferences, push subscriptions,
// device tokens, counters, and digest checkpoints for an anonymized/deleted account.
func (s *NotificationStore) CleanupAccountData(ctx context.Context, accountID string) error {
	db := s.db()
	if db == nil {
		return api.ErrUnavailable
	}
	if _, err := db.Collection(notificationsCollection).DeleteMany(ctx, bson.M{"recipientAccountId": accountID}); err != nil {
		return err
	}
	if _, err := db.Collection(notificationCountersCollection).DeleteMany(ctx, bson.M{"accountId": accountID}); err != nil {
		return err
	}
	if _, err := db.Collection(notificationPrefsCollection).DeleteMany(ctx, bson.M{"accountId": accountID}); err != nil {
		return err
	}
	if _, err := db.Collection(webPushSubscriptionsCollection).DeleteMany(ctx, bson.M{"accountId": accountID}); err != nil {
		return err
	}
	if _, err := db.Collection(devicePushTokensCollection).DeleteMany(ctx, bson.M{"accountId": accountID}); err != nil {
		return err
	}
	if _, err := db.Collection(digestStateCollection).DeleteMany(ctx, bson.M{"accountId": accountID}); err != nil {
		return err
	}
	return nil
}
