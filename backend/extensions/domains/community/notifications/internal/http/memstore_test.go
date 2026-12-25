package httpapi

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/api"
)

type memStore struct {
	mu           sync.Mutex
	seq          int64
	notifs       map[string]api.Notification
	counters     map[string]api.UnreadCounts
	settings     map[string]api.NotificationSettings
	webSubs      map[string][]api.WebPushSubscription
	deviceTokens map[string][]api.DevicePushToken
	digestState  map[string]api.DigestState
	broadcasts   map[string]api.SystemBroadcast
}

func newMemStore() *memStore {
	return &memStore{
		notifs:       make(map[string]api.Notification),
		counters:     make(map[string]api.UnreadCounts),
		settings:     make(map[string]api.NotificationSettings),
		webSubs:      make(map[string][]api.WebPushSubscription),
		deviceTokens: make(map[string][]api.DevicePushToken),
		digestState:  make(map[string]api.DigestState),
		broadcasts:   make(map[string]api.SystemBroadcast),
	}
}

func (m *memStore) counterLocked(accountID string) api.UnreadCounts {
	c, ok := m.counters[accountID]
	if !ok {
		c = api.EmptyUnreadCounts()
		m.counters[accountID] = c
	}
	return c
}

func cloneUnread(c api.UnreadCounts) api.UnreadCounts {
	out := api.EmptyUnreadCounts()
	out.Total = c.Total
	for k, v := range c.ByCategory {
		out.ByCategory[k] = v
	}
	return out
}

func (m *memStore) UpsertNotification(_ context.Context, in api.UpsertNotificationInput) (api.PersistOutcome, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	maxRecent := in.MaxRecentActors
	if maxRecent <= 0 {
		maxRecent = 5
	}
	foldWindow := in.FoldWindowMillis
	if foldWindow <= 0 {
		foldWindow = 900_000
	}

	if in.Foldable && in.TargetID != "" {
		var bestID string
		var best api.Notification
		for id, n := range m.notifs {
			if n.RecipientAccountID == in.RecipientAccountID &&
				n.EventType == in.EventType &&
				n.TargetKind == in.TargetKind &&
				n.TargetID == in.TargetID &&
				n.ReadAt == 0 &&
				n.FoldWindowEnd >= in.Now {
				if bestID == "" || n.UpdatedAt > best.UpdatedAt {
					bestID = id
					best = n
				}
			}
		}
		if bestID != "" {
			if in.ActorAccountID != "" && !slices.Contains(best.RecentActorIDs, in.ActorAccountID) {
				best.ActorCount++
				best.RecentActorIDs = append([]string{in.ActorAccountID}, best.RecentActorIDs...)
				if len(best.RecentActorIDs) > maxRecent {
					best.RecentActorIDs = best.RecentActorIDs[:maxRecent]
				}
			}
			best.ActorAccountID = in.ActorAccountID
			best.ActorUID = in.ActorUID
			best.UpdatedAt = in.Now
			best.FoldWindowEnd = in.Now + foldWindow
			m.notifs[bestID] = best
			return api.PersistOutcome{
				Notification: best,
				Folded:       true,
				Counts:       cloneUnread(m.counterLocked(in.RecipientAccountID)),
			}, nil
		}
	}

	m.seq++
	id := fmt.Sprintf("n-%06d", m.seq)
	var recent []string
	if in.ActorAccountID != "" {
		recent = []string{in.ActorAccountID}
	}
	var foldEnd int64
	if in.Foldable {
		foldEnd = in.Now + foldWindow
	}
	n := api.Notification{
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
		CreatedAt:          in.Now,
		UpdatedAt:          in.Now,
	}
	m.notifs[id] = n
	c := m.counterLocked(in.RecipientAccountID)
	c.Total++
	c.ByCategory[in.Category]++
	m.counters[in.RecipientAccountID] = c
	return api.PersistOutcome{
		Notification: n,
		Folded:       false,
		Counts:       cloneUnread(c),
	}, nil
}

func (m *memStore) ListNotifications(_ context.Context, q api.ListQuery) ([]api.Notification, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var rows []api.Notification
	for _, n := range m.notifs {
		if n.RecipientAccountID != q.RecipientAccountID {
			continue
		}
		if q.Category != "" && n.Category != q.Category {
			continue
		}
		if q.UnreadOnly && n.ReadAt > 0 {
			continue
		}
		if q.HasCursor {
			if n.UpdatedAt > q.CursorUpdatedAt || (n.UpdatedAt == q.CursorUpdatedAt && n.NotificationID >= q.CursorID) {
				continue
			}
		}
		rows = append(rows, n)
	}
	slices.SortFunc(rows, func(a, b api.Notification) int {
		if a.UpdatedAt != b.UpdatedAt {
			if a.UpdatedAt > b.UpdatedAt {
				return -1
			}
			return 1
		}
		return strings.Compare(b.NotificationID, a.NotificationID)
	})
	limit := q.Limit
	if limit <= 0 {
		limit = 20
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	return rows, hasMore, nil
}

func (m *memStore) GetUnreadCounts(_ context.Context, accountID string) (api.UnreadCounts, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return cloneUnread(m.counterLocked(accountID)), nil
}

func (m *memStore) MarkRead(_ context.Context, accountID, notificationID string, now int64) (api.Notification, api.UnreadCounts, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n, ok := m.notifs[notificationID]
	if !ok || n.RecipientAccountID != accountID {
		return api.Notification{}, api.EmptyUnreadCounts(), api.ErrNotFound
	}
	c := m.counterLocked(accountID)
	if n.ReadAt == 0 {
		n.ReadAt = now
		m.notifs[notificationID] = n
		if c.Total > 0 {
			c.Total--
		}
		if c.ByCategory[n.Category] > 0 {
			c.ByCategory[n.Category]--
		}
		m.counters[accountID] = c
	}
	return n, cloneUnread(c), nil
}

func (m *memStore) MarkAllRead(_ context.Context, accountID, category string, now int64) (int64, api.UnreadCounts, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var marked int64
	for id, n := range m.notifs {
		if n.RecipientAccountID != accountID || n.ReadAt > 0 {
			continue
		}
		if category != "" && n.Category != category {
			continue
		}
		n.ReadAt = now
		m.notifs[id] = n
		marked++
	}
	c := m.counterLocked(accountID)
	if category == "" {
		c = api.EmptyUnreadCounts()
	} else {
		c.ByCategory[category] = 0
		var sum int64
		for _, cat := range api.AllCategories() {
			sum += c.ByCategory[cat]
		}
		c.Total = sum
	}
	m.counters[accountID] = c
	return marked, cloneUnread(c), nil
}

func (m *memStore) DeleteNotification(_ context.Context, accountID, notificationID string, _ int64) (api.UnreadCounts, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n, ok := m.notifs[notificationID]
	if !ok || n.RecipientAccountID != accountID {
		return api.EmptyUnreadCounts(), api.ErrNotFound
	}
	delete(m.notifs, notificationID)
	c := m.counterLocked(accountID)
	if n.ReadAt == 0 {
		if c.Total > 0 {
			c.Total--
		}
		if c.ByCategory[n.Category] > 0 {
			c.ByCategory[n.Category]--
		}
		m.counters[accountID] = c
	}
	return cloneUnread(c), nil
}

func (m *memStore) GetSettings(_ context.Context, accountID string) (api.NotificationSettings, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.settings[accountID]; ok {
		return api.NormalizeSettings(s), nil
	}
	return api.DefaultSettings(accountID), nil
}

func (m *memStore) PutSettings(_ context.Context, settings api.NotificationSettings, now int64) (api.NotificationSettings, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	settings.UpdatedAt = now
	norm := api.NormalizeSettings(settings)
	m.settings[norm.AccountID] = norm
	return norm, nil
}

func (m *memStore) ListDigestEnabledSettings(_ context.Context, afterAccountID string, limit int) ([]api.NotificationSettings, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var ids []string
	for id, s := range m.settings {
		if s.DigestFrequency == api.DigestDaily || s.DigestFrequency == api.DigestWeekly {
			if afterAccountID == "" || id > afterAccountID {
				ids = append(ids, id)
			}
		}
	}
	slices.Sort(ids)
	if len(ids) > limit {
		ids = ids[:limit]
	}
	out := make([]api.NotificationSettings, 0, len(ids))
	for _, id := range ids {
		out = append(out, api.NormalizeSettings(m.settings[id]))
	}
	return out, nil
}

func (m *memStore) ListKnownAccountIDs(_ context.Context, afterAccountID string, limit int) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	seen := make(map[string]struct{})
	for id := range m.settings {
		seen[id] = struct{}{}
	}
	for id := range m.counters {
		seen[id] = struct{}{}
	}
	var ids []string
	for id := range seen {
		if afterAccountID == "" || id > afterAccountID {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	if len(ids) > limit {
		ids = ids[:limit]
	}
	return ids, nil
}

func (m *memStore) UpsertWebPushSubscription(_ context.Context, sub api.WebPushSubscription, now int64) (api.WebPushSubscription, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	list := m.webSubs[sub.AccountID]
	for i := range list {
		if list[i].Endpoint == sub.Endpoint {
			list[i].P256dh = sub.P256dh
			list[i].Auth = sub.Auth
			list[i].UserAgent = sub.UserAgent
			list[i].UpdatedAt = now
			m.webSubs[sub.AccountID] = list
			return list[i], nil
		}
	}
	m.seq++
	sub.SubscriptionID = fmt.Sprintf("wsub-%06d", m.seq)
	sub.CreatedAt = now
	sub.UpdatedAt = now
	m.webSubs[sub.AccountID] = append(list, sub)
	return sub, nil
}

func (m *memStore) ListWebPushSubscriptions(_ context.Context, accountID string) ([]api.WebPushSubscription, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.webSubs[accountID]), nil
}

func (m *memStore) DeleteWebPushSubscription(_ context.Context, accountID, subscriptionID, endpoint string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	list := m.webSubs[accountID]
	for i, sub := range list {
		if (subscriptionID != "" && sub.SubscriptionID == subscriptionID) ||
			(endpoint != "" && sub.Endpoint == endpoint) {
			m.webSubs[accountID] = append(list[:i], list[i+1:]...)
			return true, nil
		}
	}
	return false, nil
}

func (m *memStore) UpsertDevicePushToken(_ context.Context, dev api.DevicePushToken, now int64) (api.DevicePushToken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	list := m.deviceTokens[dev.AccountID]
	for i := range list {
		if list[i].Platform == dev.Platform && list[i].Token == dev.Token {
			list[i].DeviceName = dev.DeviceName
			list[i].UpdatedAt = now
			m.deviceTokens[dev.AccountID] = list
			return list[i], nil
		}
	}
	m.seq++
	dev.DeviceID = fmt.Sprintf("dev-%06d", m.seq)
	dev.CreatedAt = now
	dev.UpdatedAt = now
	m.deviceTokens[dev.AccountID] = append(list, dev)
	return dev, nil
}

func (m *memStore) ListDevicePushTokens(_ context.Context, accountID string) ([]api.DevicePushToken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.deviceTokens[accountID]), nil
}

func (m *memStore) DeleteDevicePushToken(_ context.Context, accountID, deviceID, token string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	list := m.deviceTokens[accountID]
	for i, dev := range list {
		if (deviceID != "" && dev.DeviceID == deviceID) ||
			(token != "" && dev.Token == token) {
			m.deviceTokens[accountID] = append(list[:i], list[i+1:]...)
			return true, nil
		}
	}
	return false, nil
}

func (m *memStore) GetDigestState(_ context.Context, accountID string) (api.DigestState, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.digestState[accountID]
	return st, ok, nil
}

func (m *memStore) SaveDigestState(_ context.Context, state api.DigestState) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.digestState[state.AccountID] = state
	return nil
}

func (m *memStore) ListUnreadForDigest(_ context.Context, accountID string, sinceMillis int64, categories []string, limit int) ([]api.Notification, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var rows []api.Notification
	for _, n := range m.notifs {
		if n.RecipientAccountID != accountID || n.ReadAt > 0 {
			continue
		}
		if !slices.Contains(categories, n.Category) {
			continue
		}
		if sinceMillis > 0 && n.UpdatedAt <= sinceMillis {
			continue
		}
		rows = append(rows, n)
	}
	slices.SortFunc(rows, func(a, b api.Notification) int {
		if a.UpdatedAt != b.UpdatedAt {
			if a.UpdatedAt > b.UpdatedAt {
				return -1
			}
			return 1
		}
		return strings.Compare(b.NotificationID, a.NotificationID)
	})
	if len(rows) > limit {
		rows = rows[:limit]
	}
	return rows, nil
}

func (m *memStore) SaveSystemBroadcast(_ context.Context, rec api.SystemBroadcast) (api.SystemBroadcast, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if rec.BroadcastID == "" {
		m.seq++
		rec.BroadcastID = fmt.Sprintf("b-%06d", m.seq)
	}
	m.broadcasts[rec.BroadcastID] = rec
	return rec, nil
}

func (m *memStore) ListSystemBroadcasts(_ context.Context, page, pageSize int) ([]api.SystemBroadcast, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rows := make([]api.SystemBroadcast, 0, len(m.broadcasts))
	for _, b := range m.broadcasts {
		rows = append(rows, b)
	}
	slices.SortFunc(rows, func(a, b api.SystemBroadcast) int {
		if a.CreatedAt != b.CreatedAt {
			if a.CreatedAt > b.CreatedAt {
				return -1
			}
			return 1
		}
		return strings.Compare(b.BroadcastID, a.BroadcastID)
	})
	total := int64(len(rows))
	start := (page - 1) * pageSize
	if start > len(rows) {
		start = len(rows)
	}
	end := min(start+pageSize, len(rows))
	return rows[start:end], total, nil
}

func (m *memStore) RecallSystemBroadcast(_ context.Context, broadcastID, actorAccountID string, now int64) (api.SystemBroadcast, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.broadcasts[broadcastID]
	if !ok {
		return api.SystemBroadcast{}, api.ErrNotFound
	}
	if b.RecalledAt > 0 {
		return b, nil
	}
	var deleted int64
	for id, n := range m.notifs {
		if n.BroadcastID == broadcastID {
			delete(m.notifs, id)
			deleted++
			if n.ReadAt == 0 {
				c := m.counterLocked(n.RecipientAccountID)
				if c.Total > 0 {
					c.Total--
				}
				if c.ByCategory[n.Category] > 0 {
					c.ByCategory[n.Category]--
				}
				m.counters[n.RecipientAccountID] = c
			}
		}
	}
	b.RecalledAt = now
	b.RecalledBy = actorAccountID
	b.RecalledCount = deleted
	m.broadcasts[broadcastID] = b
	return b, nil
}

func (m *memStore) ExportAccountData(_ context.Context, accountID string) (api.ExportBundle, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var notifs []api.Notification
	for _, n := range m.notifs {
		if n.RecipientAccountID == accountID {
			notifs = append(notifs, n)
		}
	}
	return api.ExportBundle{
		Notifications:        notifs,
		Settings:             api.DefaultSettings(accountID),
		WebPushSubscriptions: slices.Clone(m.webSubs[accountID]),
		DevicePushTokens:     slices.Clone(m.deviceTokens[accountID]),
	}, nil
}

func (m *memStore) CleanupAccountData(_ context.Context, accountID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, n := range m.notifs {
		if n.RecipientAccountID == accountID {
			delete(m.notifs, id)
		}
	}
	delete(m.counters, accountID)
	delete(m.settings, accountID)
	delete(m.webSubs, accountID)
	delete(m.deviceTokens, accountID)
	delete(m.digestState, accountID)
	return nil
}
