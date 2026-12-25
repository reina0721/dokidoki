package engine_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/push"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/internal/engine"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/internal/mailcopy"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type fakeClock struct {
	mu  sync.RWMutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.now
}

func (c *fakeClock) Set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = t
}

type fakeRuntimeCfg struct {
	raw []byte
}

func (f fakeRuntimeCfg) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	if ns != "notifications" || len(f.raw) == 0 {
		return nil, 0, false, nil
	}
	return f.raw, 1, true, nil
}

type fakeBlocking struct {
	rules map[string][3]bool // key: viewer + "|" + target
}

func (f fakeBlocking) BlockRelations(_ context.Context, viewer, target string, _ int64) (bool, bool, bool, error) {
	r := f.rules[viewer+"|"+target]
	return r[0], r[1], r[2], nil
}

type fakePrivacy struct {
	byAccount map[string]string
}

func (f fakePrivacy) InteractionPrivacy(_ context.Context, accountID string) (engine.InteractionPrivacy, error) {
	return engine.InteractionPrivacy{AllowMention: f.byAccount[accountID]}, nil
}

type fakeFollowing struct {
	edges map[string]bool // key: follower + "->" + target
}

func (f fakeFollowing) IsFollowing(_ context.Context, follower, target string) (bool, error) {
	return f.edges[follower+"->"+target], nil
}

type fakeMutual struct {
	pairs map[string]bool
}

func (f fakeMutual) IsMutual(_ context.Context, a, b string) (bool, error) {
	return f.pairs[a+"<->"+b] || f.pairs[b+"<->"+a], nil
}

func (f fakeMutual) FollowedSince(_ context.Context, _, _ string) (int64, bool, error) {
	return 0, false, nil
}

type fakeSpecialFollowers struct {
	byCreator map[string][]string
}

func (f fakeSpecialFollowers) ListSpecialFollowerIDs(_ context.Context, targetAccountID, afterFollowerID string, limit int) ([]string, error) {
	all := slices.Clone(f.byCreator[targetAccountID])
	slices.Sort(all)
	var out []string
	for _, id := range all {
		if afterFollowerID != "" && id <= afterFollowerID {
			continue
		}
		out = append(out, id)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

type fakeProfilePrefs struct {
	byAccount map[string]engine.UserPreferences
}

func (f fakeProfilePrefs) PreferencesByAccountID(_ context.Context, accountID string) (engine.UserPreferences, bool, error) {
	p, ok := f.byAccount[accountID]
	return p, ok, nil
}

type fakeAccounts struct {
	byAccount map[string]engine.AccountSummary
}

func (f fakeAccounts) ByAccountID(_ context.Context, accountID string) (engine.AccountSummary, bool, error) {
	a, ok := f.byAccount[accountID]
	return a, ok, nil
}
func (f fakeAccounts) ByUID(_ context.Context, _ int64) (engine.AccountSummary, bool, error) {
	return engine.AccountSummary{}, false, nil
}
func (f fakeAccounts) BatchByAccountIDs(_ context.Context, _ []string) (map[string]engine.AccountSummary, error) {
	return f.byAccount, nil
}
func (f fakeAccounts) BatchByUIDs(_ context.Context, _ []int64) (map[int64]engine.AccountSummary, error) {
	return nil, nil
}

type publishedFrame struct {
	accountID string
	event     string
	payload   []byte
}

type spyRealtime struct {
	mu     sync.Mutex
	frames []publishedFrame
}

func (s *spyRealtime) PublishRoom(_ context.Context, _, _ string, _ []byte) error { return nil }
func (s *spyRealtime) PublishUser(_ context.Context, accountID, event string, payload []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.frames = append(s.frames, publishedFrame{accountID: accountID, event: event, payload: slices.Clone(payload)})
	return nil
}

type spyPush struct {
	mu          sync.Mutex
	goneWebURLs map[string]bool
	goneTokens  map[string]bool
	webSent     []struct {
		sub push.WebSubscription
		msg push.WebMessage
	}
	devSent []push.DeviceMessage
}

func (s *spyPush) VAPIDPublicKey() string { return "test-vapid-pub" }
func (s *spyPush) Channels() push.ChannelStatus {
	return push.ChannelStatus{WebPush: true, APNs: true, FCM: true}
}
func (s *spyPush) SendWeb(_ context.Context, sub push.WebSubscription, msg push.WebMessage) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.goneWebURLs[sub.Endpoint] {
		return push.ErrSubscriptionGone
	}
	s.webSent = append(s.webSent, struct {
		sub push.WebSubscription
		msg push.WebMessage
	}{sub: sub, msg: msg})
	return nil
}
func (s *spyPush) SendDevice(_ context.Context, msg push.DeviceMessage) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.goneTokens[msg.Token] {
		return push.ErrSubscriptionGone
	}
	s.devSent = append(s.devSent, msg)
	return nil
}

type spyMailer struct {
	mu   sync.Mutex
	sent []engine.MailMessage
}

func (s *spyMailer) Deliver(_ context.Context, msg engine.MailMessage) (engine.MailReceipt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sent = append(s.sent, msg)
	return engine.MailReceipt{Stage: "accepted"}, nil
}

type spyJobs struct {
	mu   sync.Mutex
	reqs []jobs.Request
}

func (s *spyJobs) Enqueue(_ context.Context, req jobs.Request) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reqs = append(s.reqs, req)
	return fmt.Sprintf("job-%d", len(s.reqs)), nil
}
func (s *spyJobs) CancelByDedupe(_ context.Context, _ string) error { return nil }
func (s *spyJobs) GetStatus(_ context.Context, _ string) (jobs.Record, bool, error) {
	return jobs.Record{}, false, nil
}

// engineMemStore is an in-memory api.Store tailored for deterministic engine tests.
type engineMemStore struct {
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

func newEngineMemStore() *engineMemStore {
	return &engineMemStore{
		notifs:       make(map[string]api.Notification),
		counters:     make(map[string]api.UnreadCounts),
		settings:     make(map[string]api.NotificationSettings),
		webSubs:      make(map[string][]api.WebPushSubscription),
		deviceTokens: make(map[string][]api.DevicePushToken),
		digestState:  make(map[string]api.DigestState),
		broadcasts:   make(map[string]api.SystemBroadcast),
	}
}

func (m *engineMemStore) ensureCounterLocked(accountID string) api.UnreadCounts {
	c, ok := m.counters[accountID]
	if !ok {
		c = api.EmptyUnreadCounts()
		m.counters[accountID] = c
	}
	return c
}

func cloneCounts(c api.UnreadCounts) api.UnreadCounts {
	out := api.EmptyUnreadCounts()
	out.Total = c.Total
	for k, v := range c.ByCategory {
		out.ByCategory[k] = v
	}
	return out
}

func (m *engineMemStore) UpsertNotification(_ context.Context, in api.UpsertNotificationInput) (api.PersistOutcome, error) {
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
		var bestKey string
		var best api.Notification
		for k, n := range m.notifs {
			if n.RecipientAccountID == in.RecipientAccountID &&
				n.EventType == in.EventType &&
				n.TargetKind == in.TargetKind &&
				n.TargetID == in.TargetID &&
				n.ReadAt == 0 &&
				n.FoldWindowEnd >= in.Now {
				if bestKey == "" || n.UpdatedAt > best.UpdatedAt {
					bestKey = k
					best = n
				}
			}
		}
		if bestKey != "" {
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
			if in.Title != "" {
				best.Title = in.Title
			}
			m.notifs[bestKey] = best
			return api.PersistOutcome{
				Notification: best,
				Folded:       true,
				Counts:       cloneCounts(m.ensureCounterLocked(in.RecipientAccountID)),
			}, nil
		}
	}

	m.seq++
	id := fmt.Sprintf("notif-%06d", m.seq)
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
		CreatedAt:          in.Now,
		UpdatedAt:          in.Now,
	}
	m.notifs[id] = n
	c := m.ensureCounterLocked(in.RecipientAccountID)
	c.Total++
	c.ByCategory[in.Category]++
	m.counters[in.RecipientAccountID] = c
	return api.PersistOutcome{
		Notification: n,
		Folded:       false,
		Counts:       cloneCounts(c),
	}, nil
}

func (m *engineMemStore) ListNotifications(_ context.Context, q api.ListQuery) ([]api.Notification, bool, error) {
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

func (m *engineMemStore) GetUnreadCounts(_ context.Context, accountID string) (api.UnreadCounts, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return cloneCounts(m.ensureCounterLocked(accountID)), nil
}

func (m *engineMemStore) MarkRead(_ context.Context, accountID, notificationID string, now int64) (api.Notification, api.UnreadCounts, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n, ok := m.notifs[notificationID]
	if !ok || n.RecipientAccountID != accountID {
		return api.Notification{}, api.EmptyUnreadCounts(), api.ErrNotFound
	}
	c := m.ensureCounterLocked(accountID)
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
	return n, cloneCounts(c), nil
}

func (m *engineMemStore) MarkAllRead(_ context.Context, accountID, category string, now int64) (int64, api.UnreadCounts, error) {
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
	c := m.ensureCounterLocked(accountID)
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
	return marked, cloneCounts(c), nil
}

func (m *engineMemStore) DeleteNotification(_ context.Context, accountID, notificationID string, _ int64) (api.UnreadCounts, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n, ok := m.notifs[notificationID]
	if !ok || n.RecipientAccountID != accountID {
		return api.EmptyUnreadCounts(), api.ErrNotFound
	}
	delete(m.notifs, notificationID)
	c := m.ensureCounterLocked(accountID)
	if n.ReadAt == 0 {
		if c.Total > 0 {
			c.Total--
		}
		if c.ByCategory[n.Category] > 0 {
			c.ByCategory[n.Category]--
		}
		m.counters[accountID] = c
	}
	return cloneCounts(c), nil
}

func (m *engineMemStore) GetSettings(_ context.Context, accountID string) (api.NotificationSettings, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.settings[accountID]; ok {
		return api.NormalizeSettings(s), nil
	}
	return api.DefaultSettings(accountID), nil
}

func (m *engineMemStore) PutSettings(_ context.Context, settings api.NotificationSettings, now int64) (api.NotificationSettings, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	settings.UpdatedAt = now
	norm := api.NormalizeSettings(settings)
	m.settings[norm.AccountID] = norm
	return norm, nil
}

func (m *engineMemStore) ListDigestEnabledSettings(_ context.Context, afterAccountID string, limit int) ([]api.NotificationSettings, error) {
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

func (m *engineMemStore) ListKnownAccountIDs(_ context.Context, afterAccountID string, limit int) ([]string, error) {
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

func (m *engineMemStore) UpsertWebPushSubscription(_ context.Context, sub api.WebPushSubscription, now int64) (api.WebPushSubscription, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if sub.SubscriptionID == "" {
		m.seq++
		sub.SubscriptionID = fmt.Sprintf("wsub-%d", m.seq)
	}
	sub.CreatedAt = now
	sub.UpdatedAt = now
	m.webSubs[sub.AccountID] = append(m.webSubs[sub.AccountID], sub)
	return sub, nil
}

func (m *engineMemStore) ListWebPushSubscriptions(_ context.Context, accountID string) ([]api.WebPushSubscription, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.webSubs[accountID]), nil
}

func (m *engineMemStore) DeleteWebPushSubscription(_ context.Context, accountID, subID, endpoint string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur := m.webSubs[accountID]
	next := make([]api.WebPushSubscription, 0, len(cur))
	deleted := false
	for _, s := range cur {
		if (subID != "" && s.SubscriptionID == subID) || (endpoint != "" && s.Endpoint == endpoint) {
			deleted = true
			continue
		}
		next = append(next, s)
	}
	m.webSubs[accountID] = next
	return deleted, nil
}

func (m *engineMemStore) UpsertDevicePushToken(_ context.Context, dev api.DevicePushToken, now int64) (api.DevicePushToken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if dev.DeviceID == "" {
		m.seq++
		dev.DeviceID = fmt.Sprintf("dev-%d", m.seq)
	}
	dev.CreatedAt = now
	dev.UpdatedAt = now
	m.deviceTokens[dev.AccountID] = append(m.deviceTokens[dev.AccountID], dev)
	return dev, nil
}

func (m *engineMemStore) ListDevicePushTokens(_ context.Context, accountID string) ([]api.DevicePushToken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.deviceTokens[accountID]), nil
}

func (m *engineMemStore) DeleteDevicePushToken(_ context.Context, accountID, devID, token string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur := m.deviceTokens[accountID]
	next := make([]api.DevicePushToken, 0, len(cur))
	deleted := false
	for _, d := range cur {
		if (devID != "" && d.DeviceID == devID) || (token != "" && d.Token == token) {
			deleted = true
			continue
		}
		next = append(next, d)
	}
	m.deviceTokens[accountID] = next
	return deleted, nil
}

func (m *engineMemStore) GetDigestState(_ context.Context, accountID string) (api.DigestState, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.digestState[accountID]
	return st, ok, nil
}

func (m *engineMemStore) SaveDigestState(_ context.Context, state api.DigestState) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.digestState[state.AccountID] = state
	return nil
}

func (m *engineMemStore) ListUnreadForDigest(_ context.Context, accountID string, sinceMillis int64, categories []string, limit int) ([]api.Notification, error) {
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

func (m *engineMemStore) SaveSystemBroadcast(_ context.Context, rec api.SystemBroadcast) (api.SystemBroadcast, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if rec.BroadcastID == "" {
		m.seq++
		rec.BroadcastID = fmt.Sprintf("b-%06d", m.seq)
	}
	m.broadcasts[rec.BroadcastID] = rec
	return rec, nil
}
func (m *engineMemStore) ListSystemBroadcasts(_ context.Context, _, _ int) ([]api.SystemBroadcast, int64, error) {
	return nil, 0, nil
}
func (m *engineMemStore) RecallSystemBroadcast(_ context.Context, broadcastID, _ string, _ int64) (api.SystemBroadcast, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.broadcasts[broadcastID]
	if !ok {
		return api.SystemBroadcast{}, api.ErrNotFound
	}
	return b, nil
}

func (m *engineMemStore) ExportAccountData(_ context.Context, _ string) (api.ExportBundle, error) {
	return api.ExportBundle{}, nil
}
func (m *engineMemStore) CleanupAccountData(_ context.Context, _ string) error { return nil }

func TestFoldingWindowCollapseAndWindowExpiry(t *testing.T) {
	st := newEngineMemStore()
	clk := &fakeClock{now: time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)}
	eng := engine.New(engine.Options{
		Store:      st,
		RuntimeCfg: fakeRuntimeCfg{raw: []byte(`{"foldWindowSeconds":600,"foldRecentActors":3}`)},
		Clock:      clk,
	})

	// 5 distinct actors like the same video inside the 600s window -> 1 folded unread record, actorCount=5, recentActorIds capped at 3.
	for i := 1; i <= 5; i++ {
		clk.Set(clk.Now().Add(10 * time.Second))
		out, delivered, err := eng.DeliverImmediate(t.Context(), api.NoticeEvent{
			RecipientAccountID: "creator-1",
			EventType:          api.EventLike,
			ActorAccountID:     fmt.Sprintf("fan-%d", i),
			ActorUID:           int64(100 + i),
			TargetKind:         "video",
			TargetID:           "vid-42",
			Title:              "New likes on your video",
			LinkPath:           "/video/vid-42",
		})
		if err != nil || !delivered {
			t.Fatalf("like %d failed: err=%v delivered=%v", i, err, delivered)
		}
		if i == 1 && out.Folded {
			t.Fatal("first like should not be folded")
		}
		if i > 1 && !out.Folded {
			t.Fatalf("like %d should fold into existing unread record", i)
		}
	}

	// Duplicate actor inside window does NOT inflate actorCount.
	_, _, err := eng.DeliverImmediate(t.Context(), api.NoticeEvent{
		RecipientAccountID: "creator-1",
		EventType:          api.EventLike,
		ActorAccountID:     "fan-5",
		ActorUID:           105,
		TargetKind:         "video",
		TargetID:           "vid-42",
		Title:              "New likes on your video",
	})
	if err != nil {
		t.Fatal(err)
	}

	rows, _, err := st.ListNotifications(t.Context(), api.ListQuery{RecipientAccountID: "creator-1", Limit: 10})
	if err != nil || len(rows) != 1 {
		t.Fatalf("expected 1 folded notification, got %d err=%v", len(rows), err)
	}
	if rows[0].ActorCount != 5 || !slices.Equal(rows[0].RecentActorIDs, []string{"fan-5", "fan-4", "fan-3"}) {
		t.Fatalf("unexpected folded state: actorCount=%d recent=%v", rows[0].ActorCount, rows[0].RecentActorIDs)
	}
	counts, _ := st.GetUnreadCounts(t.Context(), "creator-1")
	if counts.Total != 1 || counts.ByCategory[api.CategoryInteraction] != 1 {
		t.Fatalf("expected unread total=1 interaction=1 after folding, got %+v", counts)
	}

	// Advance past the 600s rolling window -> creates a fresh notification row.
	clk.Set(clk.Now().Add(601 * time.Second))
	out2, delivered, err := eng.DeliverImmediate(t.Context(), api.NoticeEvent{
		RecipientAccountID: "creator-1",
		EventType:          api.EventLike,
		ActorAccountID:     "fan-6",
		ActorUID:           106,
		TargetKind:         "video",
		TargetID:           "vid-42",
		Title:              "New likes on your video",
	})
	if err != nil || !delivered || out2.Folded {
		t.Fatalf("expected fresh notification after window expiry: out=%+v delivered=%v err=%v", out2, delivered, err)
	}
	counts, _ = st.GetUnreadCounts(t.Context(), "creator-1")
	if counts.Total != 2 {
		t.Fatalf("expected unread total=2 after second window, got %+v", counts)
	}
}

func TestPrivacyBlockMuteAndSelfFiltering(t *testing.T) {
	st := newEngineMemStore()
	eng := engine.New(engine.Options{
		Store: st,
		Blocking: fakeBlocking{rules: map[string][3]bool{
			"rec-blocked|actor-1": {true, false, false},  // recipient blocked actor
			"rec-byother|actor-1": {false, true, false},  // actor blocked recipient
			"rec-muted|actor-1":   {false, false, true},  // recipient hid/muted actor
		}},
		Privacy: fakePrivacy{byAccount: map[string]string{
			"m-everyone":  "everyone",
			"m-followers": "followers",
			"m-mutual":    "mutual",
			"m-nobody":    "nobody",
			"m-none":      "none",
		}},
		Following: fakeFollowing{edges: map[string]bool{
			"actor-follower->m-followers": true,
		}},
		Mutual: fakeMutual{pairs: map[string]bool{
			"actor-mutual<->m-mutual": true,
		}},
	})

	cases := []struct {
		name string
		ev   api.NoticeEvent
		want bool
	}{
		{"self skipped", api.NoticeEvent{RecipientAccountID: "u1", ActorAccountID: "u1", EventType: api.EventCommentReply, Title: "self"}, false},
		{"recipient blocked actor", api.NoticeEvent{RecipientAccountID: "rec-blocked", ActorAccountID: "actor-1", EventType: api.EventCommentReply, Title: "hi"}, false},
		{"actor blocked recipient", api.NoticeEvent{RecipientAccountID: "rec-byother", ActorAccountID: "actor-1", EventType: api.EventCommentReply, Title: "hi"}, false},
		{"recipient muted actor", api.NoticeEvent{RecipientAccountID: "rec-muted", ActorAccountID: "actor-1", EventType: api.EventCommentReply, Title: "hi"}, false},
		{"mention everyone allowed", api.NoticeEvent{RecipientAccountID: "m-everyone", ActorAccountID: "stranger", EventType: api.EventMention, Title: "@you"}, true},
		{"mention followers allowed for follower", api.NoticeEvent{RecipientAccountID: "m-followers", ActorAccountID: "actor-follower", EventType: api.EventMention, Title: "@you"}, true},
		{"mention followers denied for stranger", api.NoticeEvent{RecipientAccountID: "m-followers", ActorAccountID: "stranger", EventType: api.EventMention, Title: "@you"}, false},
		{"mention mutual allowed for mutual", api.NoticeEvent{RecipientAccountID: "m-mutual", ActorAccountID: "actor-mutual", EventType: api.EventMention, Title: "@you"}, true},
		{"mention mutual denied for non-mutual", api.NoticeEvent{RecipientAccountID: "m-mutual", ActorAccountID: "stranger", EventType: api.EventMention, Title: "@you"}, false},
		{"mention nobody denied", api.NoticeEvent{RecipientAccountID: "m-nobody", ActorAccountID: "actor-mutual", EventType: api.EventMention, Title: "@you"}, false},
		{"mention none denied", api.NoticeEvent{RecipientAccountID: "m-none", ActorAccountID: "actor-mutual", EventType: api.EventMention, Title: "@you"}, false},
		{"critical system notice bypasses block", api.NoticeEvent{RecipientAccountID: "rec-blocked", ActorAccountID: "actor-1", EventType: api.EventPenalty, Title: "Account warning", Priority: api.PriorityCritical}, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, delivered, err := eng.DeliverImmediate(t.Context(), tc.ev)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if delivered != tc.want {
				t.Fatalf("delivered = %v, want %v", delivered, tc.want)
			}
		})
	}
}

func TestDNDOvernightWrapTimezoneChannelMatrixAndPushRouting(t *testing.T) {
	// Direct unit check of overnight wrap (23:00 -> 07:00) in Asia/Tokyo (UTC+9).
	dnd := api.NotificationSettings{
		DNDEnabled:   true,
		DNDStartHour: 23,
		DNDEndHour:   7,
	}
	checkDND := []struct {
		utc  time.Time // Asia/Tokyo is UTC+9
		want bool
	}{
		{time.Date(2026, 12, 6, 13, 59, 0, 0, time.UTC), false}, // 22:59 JST -> outside
		{time.Date(2026, 12, 6, 14, 0, 0, 0, time.UTC), true},   // 23:00 JST -> inside
		{time.Date(2026, 12, 6, 15, 30, 0, 0, time.UTC), true},  // 00:30 JST -> inside (post-midnight wrap)
		{time.Date(2026, 12, 6, 21, 59, 0, 0, time.UTC), true},  // 06:59 JST -> inside
		{time.Date(2026, 12, 6, 22, 0, 0, 0, time.UTC), false},  // 07:00 JST -> outside
	}
	for _, tc := range checkDND {
		if got := engine.IsInQuietHours(tc.utc, "Asia/Tokyo", dnd); got != tc.want {
			t.Errorf("IsInQuietHours(%s Asia/Tokyo) = %v, want %v", tc.utc, got, tc.want)
		}
	}

	// Same-day range (13:00 -> 17:00).
	sameDay := api.NotificationSettings{DNDEnabled: true, DNDStartHour: 13, DNDEndHour: 17}
	if !engine.IsInQuietHours(time.Date(2026, 12, 6, 14, 0, 0, 0, time.UTC), "UTC", sameDay) {
		t.Fatal("expected 14:00 inside 13->17 same-day DND")
	}
	if engine.IsInQuietHours(time.Date(2026, 12, 6, 17, 0, 0, 0, time.UTC), "UTC", sameDay) {
		t.Fatal("expected 17:00 outside 13->17 same-day DND")
	}

	// End-to-end delivery verifying DND suppresses realtime/webPush/mobilePush while persisting in-app,
	// and outside DND dispatches realtime + VAPID web push + APNs/FCM mobile push according to matrix!
	st := newEngineMemStore()
	rt := &spyRealtime{}
	ps := &spyPush{}
	clk := &fakeClock{now: time.Date(2026, 12, 6, 15, 0, 0, 0, time.UTC)} // 00:00 JST (in DND!)

	prefs := api.DefaultSettings("u-tokyo")
	prefs.DNDEnabled = true
	prefs.DNDStartHour = 23
	prefs.DNDEndHour = 7
	prefs.Matrix[api.CategoryFollow] = api.ChannelPrefs{InApp: false, Realtime: true, WebPush: true, MobilePush: true}
	_, _ = st.PutSettings(t.Context(), prefs, clk.Now().UnixMilli())
	_, _ = st.UpsertWebPushSubscription(t.Context(), api.WebPushSubscription{
		AccountID: "u-tokyo", Endpoint: "https://push.example/tokyo", P256dh: "p256", Auth: "auth",
	}, clk.Now().UnixMilli())
	_, _ = st.UpsertDevicePushToken(t.Context(), api.DevicePushToken{
		AccountID: "u-tokyo", Platform: api.PlatformIOS, Token: "apns-tok",
	}, clk.Now().UnixMilli())
	_, _ = st.UpsertDevicePushToken(t.Context(), api.DevicePushToken{
		AccountID: "u-tokyo", Platform: api.PlatformAndroid, Token: "fcm-tok",
	}, clk.Now().UnixMilli())

	eng := engine.New(engine.Options{
		Store: st,
		Preferences: fakeProfilePrefs{byAccount: map[string]engine.UserPreferences{
			"u-tokyo": {Locale: "ja", Timezone: "Asia/Tokyo"},
		}},
		Realtime: rt,
		Push:     ps,
		Clock:    clk,
	})

	// Follow category has InApp=false -> skipped completely.
	_, delivered, err := eng.DeliverImmediate(t.Context(), api.NoticeEvent{
		RecipientAccountID: "u-tokyo", ActorAccountID: "other", EventType: api.EventNewFollower, Title: "New follower",
	})
	if err != nil || delivered {
		t.Fatalf("expected muted inApp follow skipped: delivered=%v err=%v", delivered, err)
	}

	// Reply during DND (00:00 JST) -> persisted in-app, NO realtime/web/mobile push!
	_, delivered, err = eng.DeliverImmediate(t.Context(), api.NoticeEvent{
		RecipientAccountID: "u-tokyo", ActorAccountID: "other", EventType: api.EventCommentReply, Title: "Late night reply",
	})
	if err != nil || !delivered {
		t.Fatalf("expected in-app persistence during DND: delivered=%v err=%v", delivered, err)
	}
	if len(rt.frames) != 0 || len(ps.webSent) != 0 || len(ps.devSent) != 0 {
		t.Fatalf("expected DND to suppress push/realtime, got rt=%d web=%d dev=%d", len(rt.frames), len(ps.webSent), len(ps.devSent))
	}

	// Critical security alert during DND -> bypasses DND!
	_, delivered, err = eng.DeliverImmediate(t.Context(), api.NoticeEvent{
		RecipientAccountID: "u-tokyo", EventType: api.EventSecurityAlert, Title: "New login detected", Priority: api.PriorityCritical,
	})
	if err != nil || !delivered {
		t.Fatalf("critical security alert failed: %v", err)
	}
	if len(rt.frames) != 1 || len(ps.webSent) != 1 || len(ps.devSent) != 2 {
		t.Fatalf("expected critical alert to bypass DND and dispatch to realtime+web+ios+android, got rt=%d web=%d dev=%d", len(rt.frames), len(ps.webSent), len(ps.devSent))
	}

	// Move clock to 09:00 JST (outside DND) -> normal reply dispatches realtime + web + iOS + Android!
	clk.Set(time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC))
	_, delivered, err = eng.DeliverImmediate(t.Context(), api.NoticeEvent{
		RecipientAccountID: "u-tokyo", ActorAccountID: "other", EventType: api.EventCommentReply, Title: "Morning reply", LinkPath: "/video/1",
	})
	if err != nil || !delivered {
		t.Fatalf("morning reply failed: %v", err)
	}
	if len(rt.frames) != 2 || len(ps.webSent) != 2 || len(ps.devSent) != 4 {
		t.Fatalf("expected morning reply dispatched to all enabled channels, got rt=%d web=%d dev=%d", len(rt.frames), len(ps.webSent), len(ps.devSent))
	}
	if rt.frames[1].event != "notification.new" {
		t.Fatalf("unexpected realtime event name: %q", rt.frames[1].event)
	}
	var frame map[string]any
	if err := json.Unmarshal(rt.frames[1].payload, &frame); err != nil {
		t.Fatal(err)
	}
	if frame["unreadTotal"].(float64) != 3 {
		t.Fatalf("expected unreadTotal=3 in realtime frame, got %+v", frame)
	}
}

func TestAsyncBufferQuiesceZeroDropDrain(t *testing.T) {
	st := newEngineMemStore()
	ps := &spyPush{}
	_, _ = st.UpsertWebPushSubscription(t.Context(), api.WebPushSubscription{
		AccountID: "u-drain", Endpoint: "https://push.example/drain", P256dh: "k", Auth: "a",
	}, 1000)

	eng := engine.New(engine.Options{
		Store:           st,
		Push:            ps,
		AsyncBufferSize: 128,
	})

	var storageClosed atomic.Bool
	app, err := host.New(host.Plan{
		Units: []host.Unit{
			{
				ID: "fake.storage",
				Init: func(_ context.Context, res host.ResourceScope, _ host.TaskScope) error {
					return res.Defer("db", func(context.Context) error {
						storageClosed.Store(true)
						return nil
					})
				},
			},
			eng.Unit("domains.notifications.engine"),
		},
		Edges: []host.Edge{{From: "domains.notifications.engine", To: "fake.storage", Reason: "persists to store"}},
	}, host.Options{ShutdownTimeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatal(err)
	}

	const burst = 50
	for i := range burst {
		if err := eng.Notify(t.Context(), api.NoticeEvent{
			RecipientAccountID: "u-drain",
			ActorAccountID:     fmt.Sprintf("actor-%d", i),
			EventType:          api.EventCommentReply,
			TargetKind:         "video",
			TargetID:           fmt.Sprintf("vid-%d", i),
			Title:              fmt.Sprintf("Reply #%d", i),
		}); err != nil {
			t.Fatalf("Notify(%d): %v", i, err)
		}
	}

	// Stop triggers Quiesce -> must flush every buffered social event and push task before returning!
	if err := app.Stop(context.Background()); err != nil {
		t.Fatalf("app.Stop: %v", err)
	}
	if !storageClosed.Load() {
		t.Fatal("expected storage closed after Quiesce drain")
	}

	counts, err := st.GetUnreadCounts(t.Context(), "u-drain")
	if err != nil || counts.Total != burst {
		t.Fatalf("expected all %d buffered notifications persisted on Quiesce, got %d (err=%v)", burst, counts.Total, err)
	}
	ps.mu.Lock()
	webCount := len(ps.webSent)
	ps.mu.Unlock()
	if webCount != burst {
		t.Fatalf("expected all %d queued web push tasks drained on Quiesce, got %d", burst, webCount)
	}

	// Post-Quiesce admission must reject new normal events cleanly with ErrClosed.
	if err := eng.Notify(t.Context(), api.NoticeEvent{
		RecipientAccountID: "u-drain",
		ActorAccountID:     "late-actor",
		EventType:          api.EventCommentReply,
		Title:              "Too late",
	}); !errors.Is(err, api.ErrClosed) {
		t.Fatalf("expected api.ErrClosed after Quiesce, got %v", err)
	}
}

func TestFanoutEnqueueAndChunkedProcessing(t *testing.T) {
	st := newEngineMemStore()
	jq := &spyJobs{}
	sf := fakeSpecialFollowers{byCreator: map[string][]string{
		"creator-1": {"sub-1", "sub-2", "sub-3", "sub-4", "sub-5"},
	}}
	eng := engine.New(engine.Options{
		Store:            st,
		RuntimeCfg:       fakeRuntimeCfg{raw: []byte(`{"fanoutChunkSize":2}`)},
		SpecialFollowers: sf,
		Jobs:             jq,
	})

	ev := api.FanoutEvent{
		AuthorAccountID:       "creator-1",
		AuthorUID:             10,
		EventType:             api.EventSpecialPublish,
		TargetKind:            "video",
		TargetID:              "vid-new",
		Title:                 "Creator uploaded a new video",
		LinkPath:              "/video/vid-new",
		ExplicitSubscriberIDs: []string{"sub-3", "sub-6", "creator-1"}, // sub-3 dup, creator-1 self
		UseSpecialFollowers:   true,
	}
	if err := eng.EnqueueFanout(t.Context(), ev); err != nil {
		t.Fatalf("EnqueueFanout: %v", err)
	}
	if len(jq.reqs) != 1 || jq.reqs[0].Queue != jobs.QueueGeneral || jq.reqs[0].Kind != api.JobKindFanout {
		t.Fatalf("unexpected enqueued job: %+v", jq.reqs)
	}

	var beats int
	delivered, err := eng.ProcessFanout(t.Context(), ev, func(context.Context, int, string) error {
		beats++
		return nil
	})
	if err != nil {
		t.Fatalf("ProcessFanout: %v", err)
	}
	if delivered != 6 { // sub-1..sub-6, deduping sub-3 and skipping self creator-1
		t.Fatalf("expected 6 unique fanout deliveries, got %d", delivered)
	}
	if beats == 0 {
		t.Fatal("expected chunked heartbeat calls")
	}
}

func TestHourlyTimezoneEmailDigestAndPreview(t *testing.T) {
	st := newEngineMemStore()
	mailer := &spyMailer{}
	// Monday 2026-12-07 00:00 UTC = 09:00 Asia/Tokyo (Monday), 19:00 Sunday America/New_York!
	clk := &fakeClock{now: time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)}

	// User 1: Asia/Tokyo, ja, daily @ 09:00 -> DUE!
	sTokyo := api.DefaultSettings("u-tokyo")
	sTokyo.DigestFrequency = api.DigestDaily
	sTokyo.DigestLocalHour = 9
	_, _ = st.PutSettings(t.Context(), sTokyo, clk.Now().UnixMilli())

	// User 2: America/New_York, en, daily @ 09:00 -> local hour is 19:00 -> SKIP!
	sNY := api.DefaultSettings("u-ny")
	sNY.DigestFrequency = api.DigestDaily
	sNY.DigestLocalHour = 9
	_, _ = st.PutSettings(t.Context(), sNY, clk.Now().UnixMilli())

	// User 3: Asia/Seoul, ko, weekly @ 09:00 -> Monday 09:00 KST -> DUE!
	sSeoul := api.DefaultSettings("u-seoul")
	sSeoul.DigestFrequency = api.DigestWeekly
	sSeoul.DigestLocalHour = 9
	_, _ = st.PutSettings(t.Context(), sSeoul, clk.Now().UnixMilli())

	eng := engine.New(engine.Options{
		Store: st,
		Preferences: fakeProfilePrefs{byAccount: map[string]engine.UserPreferences{
			"u-tokyo": {Locale: "ja", Timezone: "Asia/Tokyo"},
			"u-ny":    {Locale: "en", Timezone: "America/New_York"},
			"u-seoul": {Locale: "ko", Timezone: "Asia/Seoul"},
		}},
		Accounts: fakeAccounts{byAccount: map[string]engine.AccountSummary{
			"u-tokyo": {AccountID: "u-tokyo", Email: "tokyo@example.test"},
			"u-ny":    {AccountID: "u-ny", Email: "ny@example.test"},
			"u-seoul": {AccountID: "u-seoul", Email: "seoul@example.test"},
		}},
		Mailer:         mailer,
		DigestRenderer: mailcopy.Renderer{},
		Clock:          clk,
	})

	// Seed unread replies for all 3 users.
	for _, uid := range []string{"u-tokyo", "u-ny", "u-seoul"} {
		_, _, err := eng.DeliverImmediate(t.Context(), api.NoticeEvent{
			RecipientAccountID: uid,
			ActorAccountID:     "alice",
			EventType:          api.EventCommentReply,
			Title:              "Alice replied",
			Summary:            "Check this out!",
			LinkPath:           "/video/99",
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	// Preview digest for u-tokyo without sending email or mutating state.
	prev, err := eng.PreviewDigest(t.Context(), "u-tokyo", "", "", false, 10)
	if err != nil || prev.Locale != "ja" || prev.Timezone != "Asia/Tokyo" || prev.UnreadCount != 1 || !strings.Contains(prev.Subject, "新着 1 件") {
		t.Fatalf("unexpected digest preview: %+v err=%v", prev, err)
	}
	if len(mailer.sent) != 0 {
		t.Fatal("preview must not send emails")
	}

	// Run hourly digest at 00:00 UTC -> only u-tokyo (ja) and u-seoul (ko) receive emails!
	stats, err := eng.RunHourlyDigest(t.Context())
	if err != nil {
		t.Fatalf("RunHourlyDigest: %v", err)
	}
	if stats.Scanned != 3 || stats.Sent != 2 || stats.Skipped != 1 || stats.Failed != 0 {
		t.Fatalf("unexpected digest stats: %+v", stats)
	}
	if len(mailer.sent) != 2 {
		t.Fatalf("expected 2 emails sent, got %d", len(mailer.sent))
	}

	// Re-running within the same local hour/date must be idempotent (0 new emails).
	stats2, err := eng.RunHourlyDigest(t.Context())
	if err != nil || stats2.Sent != 0 {
		t.Fatalf("expected idempotent second run Sent=0, got %+v err=%v", stats2, err)
	}
}

func TestPushSubscriptionGoneAutoCleanupAndDesktopPlatform(t *testing.T) {
	st := newEngineMemStore()
	ps := &spyPush{
		goneWebURLs: map[string]bool{"https://push.example/dead": true},
		goneTokens:  map[string]bool{"dead-desktop-tok": true},
	}
	_, _ = st.UpsertWebPushSubscription(t.Context(), api.WebPushSubscription{
		AccountID: "u-clean", Endpoint: "https://push.example/dead", P256dh: "k", Auth: "a",
	}, 1000)
	_, _ = st.UpsertWebPushSubscription(t.Context(), api.WebPushSubscription{
		AccountID: "u-clean", Endpoint: "https://push.example/alive", P256dh: "k", Auth: "a",
	}, 1001)
	_, _ = st.UpsertDevicePushToken(t.Context(), api.DevicePushToken{
		AccountID: "u-clean", Platform: api.PlatformDesktop, Token: "dead-desktop-tok",
	}, 1000)
	_, _ = st.UpsertDevicePushToken(t.Context(), api.DevicePushToken{
		AccountID: "u-clean", Platform: api.PlatformDesktop, Token: "alive-desktop-tok",
	}, 1001)

	eng := engine.New(engine.Options{
		Store: st,
		Push:  ps,
	})
	if _, delivered, err := eng.DeliverImmediate(t.Context(), api.NoticeEvent{
		RecipientAccountID: "u-clean",
		ActorAccountID:     "alice",
		EventType:          api.EventCommentReply,
		Title:              "New reply",
	}); err != nil || !delivered {
		t.Fatalf("DeliverImmediate: delivered=%v err=%v", delivered, err)
	}

	webRemaining, _ := st.ListWebPushSubscriptions(t.Context(), "u-clean")
	if len(webRemaining) != 1 || webRemaining[0].Endpoint != "https://push.example/alive" {
		t.Fatalf("expected dead web subscription pruned, remaining=%+v", webRemaining)
	}
	devRemaining, _ := st.ListDevicePushTokens(t.Context(), "u-clean")
	if len(devRemaining) != 1 || devRemaining[0].Token != "alive-desktop-tok" || devRemaining[0].Platform != api.PlatformDesktop {
		t.Fatalf("expected dead desktop token pruned and alive desktop token preserved, remaining=%+v", devRemaining)
	}
}
