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
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/api"
)

// NotificationStore implements api.Store on datastore across the six collections
// strictly owned by domains.notifications.
type NotificationStore struct {
	Store  datastore.Store
	Clock  clock.Source
	Random io.Reader
}

func (s *NotificationStore) ds() datastore.Store {
	if s == nil {
		return nil
	}
	return s.Store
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
	if s != nil && s.Store != nil {
		return s.Store.WithinTx(ctx, fn)
	}
	return fn(ctx)
}

// UpsertNotification persists a notification, folding eligible high-frequency interactions
// into an active unread record within the rolling window and updating unread counters atomically.
func (s *NotificationStore) UpsertNotification(ctx context.Context, in api.UpsertNotificationInput) (api.PersistOutcome, error) {
	ds := s.ds()
	if ds == nil {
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
		notifCol := ds.Collection(notificationsCollection)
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
			BroadcastID:        in.BroadcastID,
			CreatedAt:          now,
			UpdatedAt:          now,
		}
		if err := notifCol.InsertOne(txCtx, doc); err != nil {
			return err
		}
		counts, err := s.adjustCounter(txCtx, ds, in.RecipientAccountID, in.Category, 1, now)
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
	col datastore.Collection,
	in api.UpsertNotificationInput,
	now, foldWindowMs int64,
	maxRecent int,
) (notificationDoc, bool, error) {
	baseFilter := datastore.And(
		datastore.Eq("recipientAccountId", in.RecipientAccountID),
		datastore.Eq("eventType", in.EventType),
		datastore.Eq("targetKind", in.TargetKind),
		datastore.Eq("targetId", in.TargetID),
		datastore.Eq("readAt", int64(0)),
		datastore.Gte("foldWindowEnd", now),
	)

	var existing notificationDoc
	err := col.FindOne(ctx, baseFilter, datastore.FindOneOptions{
		Sort: []datastore.SortField{datastore.Desc("updatedAt")},
	}, &existing)
	if errors.Is(err, datastore.ErrNotFound) {
		return notificationDoc{}, false, nil
	}
	if err != nil {
		return notificationDoc{}, false, err
	}

	mut := datastore.NewMutation().
		Set("updatedAt", now).
		Set("foldWindowEnd", now+foldWindowMs)
	if in.ActorAccountID != "" {
		mut = mut.Set("actorAccountId", in.ActorAccountID)
	}
	if in.ActorUID > 0 {
		mut = mut.Set("actorUid", in.ActorUID)
	}
	if in.Title != "" {
		mut = mut.Set("title", in.Title)
	}
	if in.Summary != "" {
		mut = mut.Set("summary", in.Summary)
	}
	if in.LinkPath != "" {
		mut = mut.Set("linkPath", in.LinkPath)
	}

	alreadySeen := in.ActorAccountID != "" && slices.Contains(existing.RecentActorIDs, in.ActorAccountID)
	if !alreadySeen {
		mut = mut.Inc("actorCount", int64(1))
		if in.ActorAccountID != "" {
			nextRecent := make([]string, 0, min(len(existing.RecentActorIDs)+1, maxRecent))
			nextRecent = append(nextRecent, in.ActorAccountID)
			for _, id := range existing.RecentActorIDs {
				if len(nextRecent) >= maxRecent {
					break
				}
				nextRecent = append(nextRecent, id)
			}
			mut = mut.Set("recentActorIds", nextRecent)
		}
	}

	var updated notificationDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("notificationId", existing.NotificationID),
			datastore.Eq("readAt", int64(0)),
		),
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return notificationDoc{}, false, nil
	}
	if err != nil {
		return notificationDoc{}, false, err
	}
	return updated, true, nil
}

func (s *NotificationStore) adjustCounter(ctx context.Context, ds datastore.Store, accountID, category string, delta, now int64) (api.UnreadCounts, error) {
	col := ds.Collection(notificationCountersCollection)
	catField := "byCategory." + category

	if delta > 0 {
		var doc counterDoc
		err := col.FindOneAndUpdate(
			ctx,
			datastore.Eq("accountId", accountID),
			datastore.NewMutation().
				Inc("total", delta).
				Inc(catField, delta).
				Set("updatedAt", now).
				SetOnInsert("accountId", accountID),
			datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
			&doc,
		)
		if err != nil {
			return api.EmptyUnreadCounts(), err
		}
		return doc.toAPI(), nil
	}

	// Decrements clamp at zero to guard against any negative drift.
	var doc counterDoc
	err := col.FindOne(ctx, datastore.Eq("accountId", accountID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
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
		datastore.Eq("accountId", accountID),
		datastore.NewMutation().
			Set("total", doc.Total).
			Set("byCategory", doc.ByCategory).
			Set("updatedAt", now),
		false,
	); err != nil {
		return api.EmptyUnreadCounts(), err
	}
	return doc.toAPI(), nil
}

// ListNotifications returns cursor-paginated notifications sorted by (updatedAt DESC, notificationId DESC).
func (s *NotificationStore) ListNotifications(ctx context.Context, q api.ListQuery) ([]api.Notification, bool, error) {
	ds := s.ds()
	if ds == nil {
		return nil, false, api.ErrUnavailable
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	clauses := []datastore.Filter{datastore.Eq("recipientAccountId", q.RecipientAccountID)}
	if q.Category != "" {
		clauses = append(clauses, datastore.Eq("category", q.Category))
	}
	if q.UnreadOnly {
		clauses = append(clauses, datastore.Eq("readAt", int64(0)))
	}
	if q.HasCursor {
		clauses = append(clauses, datastore.Or(
			datastore.Lt("updatedAt", q.CursorUpdatedAt),
			datastore.And(
				datastore.Eq("updatedAt", q.CursorUpdatedAt),
				datastore.Lt("notificationId", q.CursorID),
			),
		))
	}

	var docs []notificationDoc
	if err := ds.Collection(notificationsCollection).Find(ctx, datastore.And(clauses...), datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("updatedAt"), datastore.Desc("notificationId")},
		Limit: int64(limit + 1),
	}, &docs); err != nil {
		return nil, false, err
	}

	rows := make([]api.Notification, 0, len(docs))
	for _, doc := range docs {
		rows = append(rows, doc.toAPI())
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	return rows, hasMore, nil
}

// GetUnreadCounts returns the recipient's atomic total and per-category unread counts.
func (s *NotificationStore) GetUnreadCounts(ctx context.Context, accountID string) (api.UnreadCounts, error) {
	ds := s.ds()
	if ds == nil {
		return api.EmptyUnreadCounts(), api.ErrUnavailable
	}
	var doc counterDoc
	err := ds.Collection(notificationCountersCollection).FindOne(ctx, datastore.Eq("accountId", accountID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.EmptyUnreadCounts(), nil
	}
	if err != nil {
		return api.EmptyUnreadCounts(), err
	}
	return doc.toAPI(), nil
}

// MarkRead marks one notification as read and decrements unread counters only if it transitioned from unread.
func (s *NotificationStore) MarkRead(ctx context.Context, accountID, notificationID string, now int64) (api.Notification, api.UnreadCounts, error) {
	ds := s.ds()
	if ds == nil {
		return api.Notification{}, api.EmptyUnreadCounts(), api.ErrUnavailable
	}
	ts := s.nowMillis(now)

	var notif api.Notification
	var counts api.UnreadCounts
	err := s.withinTx(ctx, func(txCtx context.Context) error {
		col := ds.Collection(notificationsCollection)
		var doc notificationDoc
		err := col.FindOneAndUpdate(
			txCtx,
			datastore.And(
				datastore.Eq("recipientAccountId", accountID),
				datastore.Eq("notificationId", notificationID),
				datastore.Eq("readAt", int64(0)),
			),
			datastore.NewMutation().Set("readAt", ts),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&doc,
		)
		if err == nil {
			notif = doc.toAPI()
			counts, err = s.adjustCounter(txCtx, ds, accountID, doc.Category, -1, ts)
			return err
		}
		if !errors.Is(err, datastore.ErrNotFound) {
			return err
		}

		// Already read or does not exist.
		err = col.FindOne(txCtx, datastore.And(
			datastore.Eq("recipientAccountId", accountID),
			datastore.Eq("notificationId", notificationID),
		), datastore.FindOneOptions{}, &doc)
		if errors.Is(err, datastore.ErrNotFound) {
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
	ds := s.ds()
	if ds == nil {
		return 0, api.EmptyUnreadCounts(), api.ErrUnavailable
	}
	ts := s.nowMillis(now)

	var marked int64
	var counts api.UnreadCounts
	err := s.withinTx(ctx, func(txCtx context.Context) error {
		clauses := []datastore.Filter{
			datastore.Eq("recipientAccountId", accountID),
			datastore.Eq("readAt", int64(0)),
		}
		if category != "" {
			clauses = append(clauses, datastore.Eq("category", category))
		}
		res, err := ds.Collection(notificationsCollection).UpdateMany(
			txCtx,
			datastore.And(clauses...),
			datastore.NewMutation().Set("readAt", ts),
		)
		if err != nil {
			return err
		}
		marked = res.Modified

		countersCol := ds.Collection(notificationCountersCollection)
		if category == "" {
			zero := api.EmptyUnreadCounts()
			_, err = countersCol.UpdateOne(
				txCtx,
				datastore.Eq("accountId", accountID),
				datastore.NewMutation().
					Set("total", int64(0)).
					Set("byCategory", zero.ByCategory).
					Set("updatedAt", ts).
					SetOnInsert("accountId", accountID),
				true,
			)
			if err != nil {
				return err
			}
			counts = zero
			return nil
		}

		var doc counterDoc
		err = countersCol.FindOne(txCtx, datastore.Eq("accountId", accountID), datastore.FindOneOptions{}, &doc)
		if errors.Is(err, datastore.ErrNotFound) {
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
			datastore.Eq("accountId", accountID),
			datastore.NewMutation().
				Set("total", doc.Total).
				Set("byCategory", doc.ByCategory).
				Set("updatedAt", ts),
			false,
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
	ds := s.ds()
	if ds == nil {
		return api.EmptyUnreadCounts(), api.ErrUnavailable
	}
	ts := s.nowMillis(now)

	var counts api.UnreadCounts
	err := s.withinTx(ctx, func(txCtx context.Context) error {
		var doc notificationDoc
		err := ds.Collection(notificationsCollection).FindOneAndDelete(
			txCtx,
			datastore.And(
				datastore.Eq("recipientAccountId", accountID),
				datastore.Eq("notificationId", notificationID),
			),
			datastore.FindOneOptions{},
			&doc,
		)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ErrNotFound
		}
		if err != nil {
			return err
		}
		if doc.ReadAt == 0 {
			counts, err = s.adjustCounter(txCtx, ds, accountID, doc.Category, -1, ts)
			return err
		}
		counts, err = s.GetUnreadCounts(txCtx, accountID)
		return err
	})
	return counts, err
}

// GetSettings loads the user's Type x Channel matrix, digest schedule, and DND settings.
func (s *NotificationStore) GetSettings(ctx context.Context, accountID string) (api.NotificationSettings, error) {
	ds := s.ds()
	if ds == nil {
		return api.DefaultSettings(accountID), api.ErrUnavailable
	}
	var doc settingsDoc
	err := ds.Collection(notificationPrefsCollection).FindOne(ctx, datastore.Eq("accountId", accountID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.DefaultSettings(accountID), nil
	}
	if err != nil {
		return api.DefaultSettings(accountID), err
	}
	return doc.toAPI(), nil
}

// PutSettings persists normalized notification settings for accountID.
func (s *NotificationStore) PutSettings(ctx context.Context, settings api.NotificationSettings, now int64) (api.NotificationSettings, error) {
	ds := s.ds()
	if ds == nil {
		return api.NotificationSettings{}, api.ErrUnavailable
	}
	settings.UpdatedAt = s.nowMillis(now)
	norm := api.NormalizeSettings(settings)
	doc := settingsDocFromAPI(norm)

	if _, err := ds.Collection(notificationPrefsCollection).ReplaceOne(ctx, datastore.Eq("accountId", norm.AccountID), doc, true); err != nil {
		return api.NotificationSettings{}, err
	}
	return norm, nil
}

// ListDigestEnabledSettings scans accounts with daily or weekly email digests enabled in bounded keyset batches.
func (s *NotificationStore) ListDigestEnabledSettings(ctx context.Context, afterAccountID string, limit int) ([]api.NotificationSettings, error) {
	ds := s.ds()
	if ds == nil {
		return nil, api.ErrUnavailable
	}
	if limit <= 0 {
		limit = 200
	}
	clauses := []datastore.Filter{
		datastore.In("digestFrequency", []string{api.DigestDaily, api.DigestWeekly}),
	}
	if afterAccountID != "" {
		clauses = append(clauses, datastore.Gt("accountId", afterAccountID))
	}
	var docs []settingsDoc
	if err := ds.Collection(notificationPrefsCollection).Find(ctx, datastore.And(clauses...), datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Asc("accountId")},
		Limit: int64(limit),
	}, &docs); err != nil {
		return nil, err
	}
	out := make([]api.NotificationSettings, 0, len(docs))
	for _, doc := range docs {
		out = append(out, doc.toAPI())
	}
	return out, nil
}

// ListKnownAccountIDs scans accounts known to the notifications domain (from prefs and counters)
// in sorted keyset batches for system broadcasts.
func (s *NotificationStore) ListKnownAccountIDs(ctx context.Context, afterAccountID string, limit int) ([]string, error) {
	ds := s.ds()
	if ds == nil {
		return nil, api.ErrUnavailable
	}
	if limit <= 0 {
		limit = 200
	}
	seen := make(map[string]struct{}, limit)
	collect := func(colName string) error {
		filter := datastore.All()
		if afterAccountID != "" {
			filter = datastore.Gt("accountId", afterAccountID)
		}
		var rows []struct {
			AccountID string `store:"accountId"`
		}
		if err := ds.Collection(colName).Find(ctx, filter, datastore.FindOptions{
			Projection: []string{"accountId"},
			Sort:       []datastore.SortField{datastore.Asc("accountId")},
			Limit:      int64(limit),
		}, &rows); err != nil {
			return err
		}
		for _, row := range rows {
			if row.AccountID != "" {
				seen[row.AccountID] = struct{}{}
			}
		}
		return nil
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
	ds := s.ds()
	if ds == nil {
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
	err := ds.Collection(webPushSubscriptionsCollection).FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("accountId", sub.AccountID),
			datastore.Eq("endpoint", sub.Endpoint),
		),
		datastore.NewMutation().
			Set("p256dh", sub.P256dh).
			Set("auth", sub.Auth).
			Set("userAgent", sub.UserAgent).
			Set("updatedAt", ts).
			SetOnInsert("subscriptionId", subID).
			SetOnInsert("accountId", sub.AccountID).
			SetOnInsert("endpoint", sub.Endpoint).
			SetOnInsert("createdAt", ts),
		datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
		&doc,
	)
	if err != nil {
		return api.WebPushSubscription{}, err
	}
	return doc.toAPI(), nil
}

// ListWebPushSubscriptions returns all browser push subscriptions owned by accountID.
func (s *NotificationStore) ListWebPushSubscriptions(ctx context.Context, accountID string) ([]api.WebPushSubscription, error) {
	ds := s.ds()
	if ds == nil {
		return nil, api.ErrUnavailable
	}
	var docs []webPushSubDoc
	if err := ds.Collection(webPushSubscriptionsCollection).Find(
		ctx,
		datastore.Eq("accountId", accountID),
		datastore.FindOptions{
			Sort: []datastore.SortField{datastore.Desc("updatedAt")},
		},
		&docs,
	); err != nil {
		return nil, err
	}
	out := make([]api.WebPushSubscription, 0, len(docs))
	for _, doc := range docs {
		out = append(out, doc.toAPI())
	}
	return out, nil
}

// DeleteWebPushSubscription deletes a browser push subscription by subscriptionId or endpoint.
func (s *NotificationStore) DeleteWebPushSubscription(ctx context.Context, accountID, subscriptionID, endpoint string) (bool, error) {
	ds := s.ds()
	if ds == nil {
		return false, api.ErrUnavailable
	}
	clauses := []datastore.Filter{datastore.Eq("accountId", accountID)}
	switch {
	case strings.TrimSpace(subscriptionID) != "":
		clauses = append(clauses, datastore.Eq("subscriptionId", strings.TrimSpace(subscriptionID)))
	case strings.TrimSpace(endpoint) != "":
		clauses = append(clauses, datastore.Eq("endpoint", strings.TrimSpace(endpoint)))
	default:
		return false, api.ErrInvalidSubscription
	}
	deleted, err := ds.Collection(webPushSubscriptionsCollection).DeleteOne(ctx, datastore.And(clauses...))
	if err != nil {
		return false, err
	}
	return deleted > 0, nil
}

// UpsertDevicePushToken creates or updates a mobile APNs/FCM token keyed by (accountId, platform, token).
func (s *NotificationStore) UpsertDevicePushToken(ctx context.Context, dev api.DevicePushToken, now int64) (api.DevicePushToken, error) {
	ds := s.ds()
	if ds == nil {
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
	err := ds.Collection(devicePushTokensCollection).FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("accountId", dev.AccountID),
			datastore.Eq("platform", dev.Platform),
			datastore.Eq("token", dev.Token),
		),
		datastore.NewMutation().
			Set("deviceName", dev.DeviceName).
			Set("updatedAt", ts).
			SetOnInsert("deviceId", devID).
			SetOnInsert("accountId", dev.AccountID).
			SetOnInsert("platform", dev.Platform).
			SetOnInsert("token", dev.Token).
			SetOnInsert("createdAt", ts),
		datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
		&doc,
	)
	if err != nil {
		return api.DevicePushToken{}, err
	}
	return doc.toAPI(), nil
}

// ListDevicePushTokens lists all mobile push device tokens owned by accountID.
func (s *NotificationStore) ListDevicePushTokens(ctx context.Context, accountID string) ([]api.DevicePushToken, error) {
	ds := s.ds()
	if ds == nil {
		return nil, api.ErrUnavailable
	}
	var docs []devicePushTokenDoc
	if err := ds.Collection(devicePushTokensCollection).Find(
		ctx,
		datastore.Eq("accountId", accountID),
		datastore.FindOptions{
			Sort: []datastore.SortField{datastore.Desc("updatedAt")},
		},
		&docs,
	); err != nil {
		return nil, err
	}
	out := make([]api.DevicePushToken, 0, len(docs))
	for _, doc := range docs {
		out = append(out, doc.toAPI())
	}
	return out, nil
}

// DeleteDevicePushToken removes a mobile push token by deviceId or token.
func (s *NotificationStore) DeleteDevicePushToken(ctx context.Context, accountID, deviceID, token string) (bool, error) {
	ds := s.ds()
	if ds == nil {
		return false, api.ErrUnavailable
	}
	clauses := []datastore.Filter{datastore.Eq("accountId", accountID)}
	switch {
	case strings.TrimSpace(deviceID) != "":
		clauses = append(clauses, datastore.Eq("deviceId", strings.TrimSpace(deviceID)))
	case strings.TrimSpace(token) != "":
		clauses = append(clauses, datastore.Eq("token", strings.TrimSpace(token)))
	default:
		return false, api.ErrInvalidSubscription
	}
	deleted, err := ds.Collection(devicePushTokensCollection).DeleteOne(ctx, datastore.And(clauses...))
	if err != nil {
		return false, err
	}
	return deleted > 0, nil
}

// GetDigestState returns the recipient's last delivered email digest checkpoint.
func (s *NotificationStore) GetDigestState(ctx context.Context, accountID string) (api.DigestState, bool, error) {
	ds := s.ds()
	if ds == nil {
		return api.DigestState{}, false, api.ErrUnavailable
	}
	var doc digestStateDoc
	err := ds.Collection(digestStateCollection).FindOne(ctx, datastore.Eq("accountId", accountID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.DigestState{AccountID: accountID}, false, nil
	}
	if err != nil {
		return api.DigestState{}, false, err
	}
	return doc.toAPI(), true, nil
}

// SaveDigestState upserts the recipient's email digest delivery checkpoint.
func (s *NotificationStore) SaveDigestState(ctx context.Context, state api.DigestState) error {
	ds := s.ds()
	if ds == nil {
		return api.ErrUnavailable
	}
	doc := digestStateDoc{
		AccountID:           state.AccountID,
		LastDigestAt:        state.LastDigestAt,
		LastDigestLocalDate: state.LastDigestLocalDate,
		LastDigestCount:     state.LastDigestCount,
		UpdatedAt:           s.nowMillis(state.UpdatedAt),
	}
	_, err := ds.Collection(digestStateCollection).ReplaceOne(ctx, datastore.Eq("accountId", doc.AccountID), doc, true)
	return err
}

// ListUnreadForDigest fetches unread notifications updated after sinceMillis within the allowed categories.
func (s *NotificationStore) ListUnreadForDigest(ctx context.Context, accountID string, sinceMillis int64, categories []string, limit int) ([]api.Notification, error) {
	ds := s.ds()
	if ds == nil {
		return nil, api.ErrUnavailable
	}
	if len(categories) == 0 {
		return nil, nil
	}
	if limit <= 0 {
		limit = 20
	}
	clauses := []datastore.Filter{
		datastore.Eq("recipientAccountId", accountID),
		datastore.Eq("readAt", int64(0)),
		datastore.In("category", categories),
	}
	if sinceMillis > 0 {
		clauses = append(clauses, datastore.Gt("updatedAt", sinceMillis))
	}
	var docs []notificationDoc
	if err := ds.Collection(notificationsCollection).Find(ctx, datastore.And(clauses...), datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("updatedAt"), datastore.Desc("notificationId")},
		Limit: int64(limit),
	}, &docs); err != nil {
		return nil, err
	}
	out := make([]api.Notification, 0, len(docs))
	for _, doc := range docs {
		out = append(out, doc.toAPI())
	}
	return out, nil
}

// SaveSystemBroadcast upserts an admin system notice or site-wide broadcast audit record.
func (s *NotificationStore) SaveSystemBroadcast(ctx context.Context, rec api.SystemBroadcast) (api.SystemBroadcast, error) {
	ds := s.ds()
	if ds == nil {
		return api.SystemBroadcast{}, api.ErrUnavailable
	}
	if strings.TrimSpace(rec.BroadcastID) == "" {
		id, err := s.newID()
		if err != nil {
			return api.SystemBroadcast{}, err
		}
		rec.BroadcastID = id
	}
	if rec.CreatedAt <= 0 {
		rec.CreatedAt = s.nowMillis(0)
	}
	doc := systemBroadcastDocFromAPI(rec)
	if _, err := ds.Collection(systemBroadcastsCollection).ReplaceOne(ctx, datastore.Eq("broadcastId", doc.BroadcastID), doc, true); err != nil {
		return api.SystemBroadcast{}, err
	}
	return rec, nil
}

// ListSystemBroadcasts returns paginated administrative system broadcasts ordered newest first.
func (s *NotificationStore) ListSystemBroadcasts(ctx context.Context, page, pageSize int) ([]api.SystemBroadcast, int64, error) {
	ds := s.ds()
	if ds == nil {
		return nil, 0, api.ErrUnavailable
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	col := ds.Collection(systemBroadcastsCollection)
	total, err := col.Count(ctx, datastore.All())
	if err != nil {
		return nil, 0, err
	}
	var docs []systemBroadcastDoc
	if err := col.Find(ctx, datastore.All(), datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("broadcastId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.SystemBroadcast, 0, len(docs))
	for _, d := range docs {
		out = append(out, d.toAPI())
	}
	return out, total, nil
}

// RecallSystemBroadcast deletes all delivered inbox records tagged with broadcastID,
// decrements unread counts for affected recipients, and stamps recall metadata on the ledger row.
func (s *NotificationStore) RecallSystemBroadcast(ctx context.Context, broadcastID, actorAccountID string, now int64) (api.SystemBroadcast, error) {
	ds := s.ds()
	if ds == nil {
		return api.SystemBroadcast{}, api.ErrUnavailable
	}
	bid := strings.TrimSpace(broadcastID)
	if bid == "" {
		return api.SystemBroadcast{}, api.ErrNotFound
	}
	ts := s.nowMillis(now)

	var updated api.SystemBroadcast
	err := s.withinTx(ctx, func(txCtx context.Context) error {
		bCol := ds.Collection(systemBroadcastsCollection)
		var bDoc systemBroadcastDoc
		if err := bCol.FindOne(txCtx, datastore.Eq("broadcastId", bid), datastore.FindOneOptions{}, &bDoc); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if bDoc.RecalledAt > 0 {
			updated = bDoc.toAPI()
			return nil
		}

		nCol := ds.Collection(notificationsCollection)
		var delivered []notificationDoc
		if err := nCol.Find(txCtx, datastore.Eq("broadcastId", bid), datastore.FindOptions{
			Projection: []string{"recipientAccountId", "category", "readAt"},
			Limit:      50000,
		}, &delivered); err != nil {
			return err
		}
		deleted, err := nCol.DeleteMany(txCtx, datastore.Eq("broadcastId", bid))
		if err != nil {
			return err
		}
		unreadByRecipient := make(map[string]int64)
		for _, n := range delivered {
			if n.ReadAt == 0 && n.RecipientAccountID != "" {
				unreadByRecipient[n.RecipientAccountID]++
			}
		}
		for acctID, cnt := range unreadByRecipient {
			if _, cErr := s.adjustCounter(txCtx, ds, acctID, api.CategorySystem, -cnt, ts); cErr != nil {
				return cErr
			}
		}

		bDoc.RecalledAt = ts
		bDoc.RecalledBy = strings.TrimSpace(actorAccountID)
		bDoc.RecalledCount = deleted
		if _, err := bCol.UpdateOne(
			txCtx,
			datastore.Eq("broadcastId", bid),
			datastore.NewMutation().
				Set("recalledAt", bDoc.RecalledAt).
				Set("recalledBy", bDoc.RecalledBy).
				Set("recalledCount", bDoc.RecalledCount),
			false,
		); err != nil {
			return err
		}
		updated = bDoc.toAPI()
		return nil
	})
	return updated, err
}

// ExportAccountData collects all notification records, settings, push endpoints, and digest state for accountID.
func (s *NotificationStore) ExportAccountData(ctx context.Context, accountID string) (api.ExportBundle, error) {
	ds := s.ds()
	if ds == nil {
		return api.ExportBundle{}, api.ErrUnavailable
	}

	var docs []notificationDoc
	if err := ds.Collection(notificationsCollection).Find(
		ctx,
		datastore.Eq("recipientAccountId", accountID),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("updatedAt")},
			Limit: 5000,
		},
		&docs,
	); err != nil {
		return api.ExportBundle{}, err
	}
	notifs := make([]api.Notification, 0, len(docs))
	for _, doc := range docs {
		notifs = append(notifs, doc.toAPI())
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
	ds := s.ds()
	if ds == nil {
		return api.ErrUnavailable
	}
	if _, err := ds.Collection(notificationsCollection).DeleteMany(ctx, datastore.Eq("recipientAccountId", accountID)); err != nil {
		return err
	}
	if _, err := ds.Collection(notificationCountersCollection).DeleteMany(ctx, datastore.Eq("accountId", accountID)); err != nil {
		return err
	}
	if _, err := ds.Collection(notificationPrefsCollection).DeleteMany(ctx, datastore.Eq("accountId", accountID)); err != nil {
		return err
	}
	if _, err := ds.Collection(webPushSubscriptionsCollection).DeleteMany(ctx, datastore.Eq("accountId", accountID)); err != nil {
		return err
	}
	if _, err := ds.Collection(devicePushTokensCollection).DeleteMany(ctx, datastore.Eq("accountId", accountID)); err != nil {
		return err
	}
	if _, err := ds.Collection(digestStateCollection).DeleteMany(ctx, datastore.Eq("accountId", accountID)); err != nil {
		return err
	}
	return nil
}
