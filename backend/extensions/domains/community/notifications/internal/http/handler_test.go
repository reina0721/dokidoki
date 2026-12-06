package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/push"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/internal/engine"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/internal/mailcopy"
)

type fakeRoutes map[string]transport.Route

func (f fakeRoutes) AddRoute(r transport.Route) error { f[r.ID] = r; return nil }

type fakeGuard struct {
	mu     sync.RWMutex
	viewer *access.Principal
	permOK bool
}

func (g *fakeGuard) setViewer(p *access.Principal) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.viewer = p
}

func (g *fakeGuard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g.mu.RLock()
		v := g.viewer
		g.mu.RUnlock()
		next(w, r, v)
	}
}

func (g *fakeGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g.mu.RLock()
		v := g.viewer
		g.mu.RUnlock()
		if v == nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next(w, r, *v)
	}
}

func (g *fakeGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return g.RequireSession(next)
}

func (g *fakeGuard) RequirePermission(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g.mu.RLock()
		v := g.viewer
		ok := g.permOK
		g.mu.RUnlock()
		if v == nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if !ok {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		next(w, r, *v)
	}
}

type stubResponder struct{}

func (stubResponder) OK(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	// Test recorder write never requires retry handling.
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m})
}

func (stubResponder) Created(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	// Test recorder write never requires retry handling.
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data})
}

func (stubResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func (stubResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(spec.Status)
	// Test recorder write never requires retry handling.
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{
		Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message, Details: spec.Details},
	})
}

func (stubResponder) Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}

type stubProfiles struct {
	cards map[string]ProfileCard
}

func (s stubProfiles) BatchByAccountIDs(_ context.Context, ids []string) (map[string]ProfileCard, error) {
	out := make(map[string]ProfileCard, len(ids))
	for _, id := range ids {
		if c, ok := s.cards[id]; ok {
			out[id] = c
		}
	}
	return out, nil
}
func (s stubProfiles) BatchByUIDs(_ context.Context, _ []int64) (map[int64]ProfileCard, error) {
	return nil, nil
}

type stubPrefs struct {
	byAccount map[string]UserPreferences
}

func (s stubPrefs) PreferencesByAccountID(_ context.Context, accountID string) (UserPreferences, bool, error) {
	p, ok := s.byAccount[accountID]
	return p, ok, nil
}

type stubAccounts struct {
	byUID map[int64]AccountSummary
}

func (s stubAccounts) ByAccountID(_ context.Context, _ string) (AccountSummary, bool, error) {
	return AccountSummary{}, false, nil
}
func (s stubAccounts) ByUID(_ context.Context, uid int64) (AccountSummary, bool, error) {
	a, ok := s.byUID[uid]
	return a, ok, nil
}
func (s stubAccounts) BatchByAccountIDs(_ context.Context, _ []string) (map[string]AccountSummary, error) {
	return nil, nil
}
func (s stubAccounts) BatchByUIDs(_ context.Context, uids []int64) (map[int64]AccountSummary, error) {
	out := make(map[int64]AccountSummary, len(uids))
	for _, uid := range uids {
		if a, ok := s.byUID[uid]; ok {
			out[uid] = a
		}
	}
	return out, nil
}

type stubPush struct{}

func (stubPush) VAPIDPublicKey() string { return "BEl62iUYgUivxIkv69yViEuiBIa-Ib9-SkvMeAtA3LFg" }
func (stubPush) Channels() push.ChannelStatus {
	return push.ChannelStatus{WebPush: true, APNs: true, FCM: false}
}
func (stubPush) SendWeb(context.Context, push.WebSubscription, push.WebMessage) error { return nil }
func (stubPush) SendDevice(context.Context, push.DeviceMessage) error                 { return nil }

type spyAudit struct {
	mu     sync.Mutex
	events []audit.Event
}

func (s *spyAudit) Record(_ context.Context, ev audit.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, ev)
	return nil
}

type denyAdmission struct{}

func (denyAdmission) Begin(context.Context, admission.Class, admission.Subject) (func(), bool) {
	return func() {}, false
}
func (denyAdmission) AllowOrigin(context.Context, admission.Class) bool { return true }

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

func newTestMux(t *testing.T, h Handlers) *http.ServeMux {
	t.Helper()
	routes := fakeRoutes{}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	for _, rt := range routes {
		mux.Handle(rt.Method+" "+rt.Path, rt.Handle)
	}
	return mux
}

func doReq(t *testing.T, mux *http.ServeMux, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestAllNotificationHTTPRoutesEndToEnd(t *testing.T) {
	st := newMemStore()
	clk := fixedClock{now: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)}
	eng := engine.New(engine.Options{
		Store: st,
		Preferences: stubPrefs{byAccount: map[string]UserPreferences{
			"acct-me": {Locale: "zh-Hans", Timezone: "Asia/Shanghai"},
		}},
		DigestRenderer: mailcopy.Renderer{},
		Clock:          clk,
	})
	guard := &fakeGuard{
		viewer: &access.Principal{AccountID: "acct-me", UID: 1001},
		permOK: true,
	}
	aud := &spyAudit{}
	mux := newTestMux(t, Handlers{
		Store:      st,
		Dispatcher: eng,
		Guard:      guard,
		Responder:  stubResponder{},
		Profiles: stubProfiles{cards: map[string]ProfileCard{
			"fan-1": {AccountID: "fan-1", UID: 201, Username: "alice", Nickname: "Alice", Avatar: "av-1"},
			"fan-2": {AccountID: "fan-2", UID: 202, Username: "bob", Nickname: "Bob", Avatar: "av-2"},
		}},
		Preferences: stubPrefs{byAccount: map[string]UserPreferences{
			"acct-me": {Locale: "zh-Hans", Timezone: "Asia/Shanghai"},
		}},
		Accounts: stubAccounts{byUID: map[int64]AccountSummary{
			1001: {AccountID: "acct-me", UID: 1001, Email: "me@example.test"},
		}},
		Push:  stubPush{},
		Audit: aud,
		Clock: clk,
	})

	// Seed 3 distinct notifications (including one folded interaction with 2 actors).
	base := clk.now.UnixMilli()
	_, _ = st.UpsertNotification(t.Context(), api.UpsertNotificationInput{
		RecipientAccountID: "acct-me", Category: api.CategoryInteraction, EventType: api.EventLike,
		ActorAccountID: "fan-1", ActorUID: 201, TargetKind: "video", TargetID: "v1", Title: "Liked your video",
		Priority: api.PriorityNormal, Foldable: true, FoldWindowMillis: 900_000, MaxRecentActors: 5, Now: base,
	})
	_, _ = st.UpsertNotification(t.Context(), api.UpsertNotificationInput{
		RecipientAccountID: "acct-me", Category: api.CategoryInteraction, EventType: api.EventLike,
		ActorAccountID: "fan-2", ActorUID: 202, TargetKind: "video", TargetID: "v1", Title: "Liked your video",
		Priority: api.PriorityNormal, Foldable: true, FoldWindowMillis: 900_000, MaxRecentActors: 5, Now: base + 1000,
	})
	nReply, _ := st.UpsertNotification(t.Context(), api.UpsertNotificationInput{
		RecipientAccountID: "acct-me", Category: api.CategoryReply, EventType: api.EventCommentReply,
		ActorAccountID: "fan-1", ActorUID: 201, TargetKind: "comment", TargetID: "c1", Title: "Alice replied",
		Priority: api.PriorityNormal, Now: base + 2000,
	})
	nFollow, _ := st.UpsertNotification(t.Context(), api.UpsertNotificationInput{
		RecipientAccountID: "acct-me", Category: api.CategoryFollow, EventType: api.EventNewFollower,
		ActorAccountID: "fan-2", ActorUID: 202, TargetKind: "user", TargetID: "acct-me", Title: "Bob followed you",
		Priority: api.PriorityNormal, Now: base + 3000,
	})

	// 1. GET /api/v1/me/notifications/unread-count
	rec := doReq(t, mux, http.MethodGet, "/api/v1/me/notifications/unread-count", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("unread-count status=%d body=%s", rec.Code, rec.Body.String())
	}
	var unreadEnv transport.Envelope[UnreadCountsDTO]
	if err := json.Unmarshal(rec.Body.Bytes(), &unreadEnv); err != nil {
		t.Fatal(err)
	}
	if unreadEnv.Data.Total != 3 || unreadEnv.Data.ByCategory[api.CategoryInteraction] != 1 || unreadEnv.Data.ByCategory[api.CategoryReply] != 1 {
		t.Fatalf("unexpected unread counts: %+v", unreadEnv.Data)
	}

	// 2. GET /api/v1/me/notifications cursor pagination (limit=2 -> page 1 + page 2) + actor hydration.
	rec = doReq(t, mux, http.MethodGet, "/api/v1/me/notifications?limit=2&unreadOnly=true", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list page1 status=%d body=%s", rec.Code, rec.Body.String())
	}
	var page1 transport.Envelope[[]NotificationDTO]
	if err := json.Unmarshal(rec.Body.Bytes(), &page1); err != nil {
		t.Fatal(err)
	}
	if len(page1.Data) != 2 || page1.Meta == nil || page1.Meta.Page == nil || !page1.Meta.Page.HasMore || page1.Meta.Page.NextCursor == "" {
		t.Fatalf("unexpected page1: %+v meta=%+v", page1.Data, page1.Meta)
	}

	rec = doReq(t, mux, http.MethodGet, "/api/v1/me/notifications?limit=2&cursor="+page1.Meta.Page.NextCursor, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list page2 status=%d body=%s", rec.Code, rec.Body.String())
	}
	var page2 transport.Envelope[[]NotificationDTO]
	if err := json.Unmarshal(rec.Body.Bytes(), &page2); err != nil {
		t.Fatal(err)
	}
	if len(page2.Data) != 1 || page2.Data[0].ActorCount != 2 || len(page2.Data[0].RecentActors) != 2 || page2.Data[0].RecentActors[0].Nickname != "Bob" {
		t.Fatalf("expected hydrated folded interaction on page2, got %+v", page2.Data)
	}

	// Invalid category / cursor / pagination / unreadOnly return 422.
	for _, badURL := range []string{
		"/api/v1/me/notifications?category=invalid",
		"/api/v1/me/notifications?cursor=not-base64!!!",
		"/api/v1/me/notifications?limit=999",
		"/api/v1/me/notifications?unreadOnly=maybe",
	} {
		if r := doReq(t, mux, http.MethodGet, badURL, nil); r.Code != http.StatusUnprocessableEntity {
			t.Errorf("expected 422 for %s, got %d", badURL, r.Code)
		}
	}

	// 3. POST /api/v1/me/notifications/{id}/read (idempotent second call)
	rec = doReq(t, mux, http.MethodPost, "/api/v1/me/notifications/"+nReply.Notification.NotificationID+"/read", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("markRead status=%d body=%s", rec.Code, rec.Body.String())
	}
	var markEnv transport.Envelope[MarkReadDTO]
	_ = json.Unmarshal(rec.Body.Bytes(), &markEnv)
	if !markEnv.Data.Notification.Read || markEnv.Data.UnreadCounts.Total != 2 {
		t.Fatalf("unexpected markRead result: %+v", markEnv.Data)
	}
	// Second read is idempotent.
	rec = doReq(t, mux, http.MethodPost, "/api/v1/me/notifications/"+nReply.Notification.NotificationID+"/read", nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &markEnv)
	if markEnv.Data.UnreadCounts.Total != 2 {
		t.Fatalf("idempotent markRead should keep total=2, got %+v", markEnv.Data.UnreadCounts)
	}
	if r := doReq(t, mux, http.MethodPost, "/api/v1/me/notifications/missing-id/read", nil); r.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on missing notification read, got %d", r.Code)
	}

	// 4. POST /api/v1/me/notifications/read-all (single category then all)
	rec = doReq(t, mux, http.MethodPost, "/api/v1/me/notifications/read-all", map[string]any{"category": "interaction"})
	if rec.Code != http.StatusOK {
		t.Fatalf("read-all category status=%d", rec.Code)
	}
	var readAllEnv transport.Envelope[ReadAllDTO]
	_ = json.Unmarshal(rec.Body.Bytes(), &readAllEnv)
	if readAllEnv.Data.MarkedCount != 1 || readAllEnv.Data.UnreadCounts.Total != 1 {
		t.Fatalf("unexpected single-category read-all: %+v", readAllEnv.Data)
	}
	rec = doReq(t, mux, http.MethodPost, "/api/v1/me/notifications/read-all", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("read-all empty body status=%d", rec.Code)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &readAllEnv)
	if readAllEnv.Data.MarkedCount != 1 || readAllEnv.Data.UnreadCounts.Total != 0 {
		t.Fatalf("unexpected full read-all: %+v", readAllEnv.Data)
	}

	// 5. DELETE /api/v1/me/notifications/{id}
	if r := doReq(t, mux, http.MethodDelete, "/api/v1/me/notifications/"+nFollow.Notification.NotificationID, nil); r.Code != http.StatusNoContent {
		t.Fatalf("deleteNotification status=%d", r.Code)
	}
	if r := doReq(t, mux, http.MethodDelete, "/api/v1/me/notifications/missing-id", nil); r.Code != http.StatusNotFound {
		t.Fatalf("delete missing expected 404, got %d", r.Code)
	}

	// 6. GET & PUT /api/v1/me/notification-settings
	rec = doReq(t, mux, http.MethodGet, "/api/v1/me/notification-settings", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("getSettings status=%d", rec.Code)
	}
	var settingsEnv transport.Envelope[NotificationSettingsDTO]
	_ = json.Unmarshal(rec.Body.Bytes(), &settingsEnv)
	if settingsEnv.Data.Timezone != "Asia/Shanghai" || settingsEnv.Data.DigestFrequency != api.DigestDaily {
		t.Fatalf("unexpected default settings: %+v", settingsEnv.Data)
	}

	// Reject disabling system.inApp!
	rec = doReq(t, mux, http.MethodPut, "/api/v1/me/notification-settings", map[string]any{
		"matrix": map[string]any{
			"system": map[string]any{"inApp": false, "realtime": true},
		},
	})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "notifications.system_inapp_required") {
		t.Fatalf("expected 422 system_inapp_required, got %d %s", rec.Code, rec.Body.String())
	}

	// Valid settings update with overnight DND 23 -> 7 and weekly digest at 8:00.
	rec = doReq(t, mux, http.MethodPut, "/api/v1/me/notification-settings", map[string]any{
		"matrix": map[string]any{
			"interaction": map[string]any{"inApp": true, "realtime": false, "webPush": false, "mobilePush": false, "emailDigest": false},
		},
		"digestFrequency": "weekly",
		"digestLocalHour": 8,
		"dndEnabled":      true,
		"dndStartHour":    23,
		"dndEndHour":      7,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("putSettings status=%d body=%s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &settingsEnv)
	if !settingsEnv.Data.DNDEnabled || settingsEnv.Data.DNDStartHour != 23 || settingsEnv.Data.DNDEndHour != 7 || settingsEnv.Data.DigestFrequency != "weekly" {
		t.Fatalf("unexpected saved settings: %+v", settingsEnv.Data)
	}

	// 7. POST /api/v1/me/notifications/digest/preview
	rec = doReq(t, mux, http.MethodPost, "/api/v1/me/notifications/digest/preview", map[string]any{
		"locale":   "zh-Hans",
		"timezone": "Asia/Shanghai",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("digest preview status=%d body=%s", rec.Code, rec.Body.String())
	}
	if r := doReq(t, mux, http.MethodPost, "/api/v1/me/notifications/digest/preview", map[string]any{"timezone": "Not/A_Zone"}); r.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid timezone preview expected 422, got %d", r.Code)
	}

	// 8. GET /api/v1/push/vapid-public-key
	rec = doReq(t, mux, http.MethodGet, "/api/v1/push/vapid-public-key", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("vapid-public-key status=%d", rec.Code)
	}
	var vapidEnv transport.Envelope[VAPIDPublicKeyDTO]
	_ = json.Unmarshal(rec.Body.Bytes(), &vapidEnv)
	if vapidEnv.Data.PublicKey == "" || !vapidEnv.Data.Channels.WebPush || !vapidEnv.Data.Channels.APNs || vapidEnv.Data.Channels.FCM {
		t.Fatalf("unexpected vapid response: %+v", vapidEnv.Data)
	}

	// 9. Web Push CRUD (/api/v1/me/push-subscriptions/web)
	if r := doReq(t, mux, http.MethodPost, "/api/v1/me/push-subscriptions/web", map[string]any{
		"endpoint": "http://insecure.example/sub", "p256dh": "k", "auth": "a",
	}); r.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for non-HTTPS web push endpoint, got %d", r.Code)
	}
	rec = doReq(t, mux, http.MethodPost, "/api/v1/me/push-subscriptions/web", map[string]any{
		"endpoint": "https://fcm.googleapis.com/fcm/send/abc",
		"keys":     map[string]any{"p256dh": "p256-key", "auth": "auth-secret"},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("register web push status=%d body=%s", rec.Code, rec.Body.String())
	}
	var wsubEnv transport.Envelope[WebPushSubscriptionDTO]
	_ = json.Unmarshal(rec.Body.Bytes(), &wsubEnv)
	rec = doReq(t, mux, http.MethodGet, "/api/v1/me/push-subscriptions/web", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), wsubEnv.Data.SubscriptionID) {
		t.Fatalf("list web push unexpected: %d %s", rec.Code, rec.Body.String())
	}
	if r := doReq(t, mux, http.MethodDelete, "/api/v1/me/push-subscriptions/web?subscriptionId="+wsubEnv.Data.SubscriptionID, nil); r.Code != http.StatusNoContent {
		t.Fatalf("delete web push expected 204, got %d", r.Code)
	}
	if r := doReq(t, mux, http.MethodDelete, "/api/v1/me/push-subscriptions/web?subscriptionId="+wsubEnv.Data.SubscriptionID, nil); r.Code != http.StatusNotFound {
		t.Fatalf("delete missing web push expected 404, got %d", r.Code)
	}

	// 10. Device Push CRUD (/api/v1/me/push-subscriptions/device)
	if r := doReq(t, mux, http.MethodPost, "/api/v1/me/push-subscriptions/device", map[string]any{
		"platform": "windowsphone", "token": "tok-bad",
	}); r.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for invalid platform, got %d", r.Code)
	}
	rec = doReq(t, mux, http.MethodPost, "/api/v1/me/push-subscriptions/device", map[string]any{
		"platform": "ios", "token": "apns-token-1", "deviceName": "iPhone 17",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("register device push status=%d body=%s", rec.Code, rec.Body.String())
	}
	var devEnv transport.Envelope[DevicePushTokenDTO]
	_ = json.Unmarshal(rec.Body.Bytes(), &devEnv)
	rec = doReq(t, mux, http.MethodGet, "/api/v1/me/push-subscriptions/device", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), devEnv.Data.DeviceID) {
		t.Fatalf("list device push unexpected: %d %s", rec.Code, rec.Body.String())
	}
	if r := doReq(t, mux, http.MethodDelete, "/api/v1/me/push-subscriptions/device", map[string]any{"token": "apns-token-1"}); r.Code != http.StatusNoContent {
		t.Fatalf("delete device push expected 204, got %d", r.Code)
	}
	if r := doReq(t, mux, http.MethodDelete, "/api/v1/me/push-subscriptions/device", map[string]any{"token": "apns-token-1"}); r.Code != http.StatusNotFound {
		t.Fatalf("delete missing device push expected 404, got %d", r.Code)
	}

	// 11. POST /api/v1/admin/notifications/system (targeted by UID + broadcast + audit + permission + rate limit)
	rec = doReq(t, mux, http.MethodPost, "/api/v1/admin/notifications/system", map[string]any{
		"eventType":     api.EventBadgeGrant,
		"title":         "Creator badge granted",
		"summary":       "Congratulations!",
		"recipientUids": []int64{1001},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("admin targeted system notice status=%d body=%s", rec.Code, rec.Body.String())
	}
	var sysEnv transport.Envelope[AdminSendSystemNoticeDTO]
	_ = json.Unmarshal(rec.Body.Bytes(), &sysEnv)
	if sysEnv.Data.Delivered != 1 || sysEnv.Data.Broadcast {
		t.Fatalf("unexpected admin targeted result: %+v", sysEnv.Data)
	}
	if len(aud.events) != 1 || aud.events[0].Action != audit.Define("notifications.system.send") || aud.events[0].Outcome != audit.Succeeded {
		t.Fatalf("expected static audit event notifications.system.send, got %+v", aud.events)
	}

	// Broadcast to known accounts.
	rec = doReq(t, mux, http.MethodPost, "/api/v1/admin/notifications/system", map[string]any{
		"eventType": api.EventSystemNotice,
		"title":     "Scheduled maintenance",
		"broadcast": true,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("admin broadcast status=%d body=%s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &sysEnv)
	if !sysEnv.Data.Broadcast || sysEnv.Data.Delivered != 1 {
		t.Fatalf("unexpected admin broadcast result: %+v", sysEnv.Data)
	}

	// Permission denied -> 403.
	guard.mu.Lock()
	guard.permOK = false
	guard.mu.Unlock()
	if r := doReq(t, mux, http.MethodPost, "/api/v1/admin/notifications/system", map[string]any{"title": "Nope", "broadcast": true}); r.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when admin permission missing, got %d", r.Code)
	}

	// Rate limited -> 429.
	guard.mu.Lock()
	guard.permOK = true
	guard.mu.Unlock()
	rlMux := newTestMux(t, Handlers{
		Store:      st,
		Dispatcher: eng,
		Guard:      guard,
		Responder:  stubResponder{},
		Admission:  denyAdmission{},
		Clock:      clk,
	})
	if r := doReq(t, rlMux, http.MethodPost, "/api/v1/admin/notifications/system", map[string]any{"title": "Throttled", "broadcast": true}); r.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 when admission denies, got %d", r.Code)
	}
}
