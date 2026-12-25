package dispatcher

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/openplatform/api"
)

type testClock struct {
	mu  sync.RWMutex
	now time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.now
}

type fakeJobs struct {
	mu       sync.Mutex
	enqueued []jobs.Request
}

func (f *fakeJobs) Enqueue(_ context.Context, req jobs.Request) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.enqueued = append(f.enqueued, req)
	return fmt.Sprintf("job-%d", len(f.enqueued)), nil
}

func (f *fakeJobs) CancelByDedupe(context.Context, string) error { return nil }
func (f *fakeJobs) GetStatus(context.Context, string) (jobs.Record, bool, error) {
	return jobs.Record{}, false, nil
}

type memStore struct {
	mu          sync.Mutex
	seq         int
	webhooks    map[string]api.WebhookRecord
	deliveries  map[string]api.WebhookDelivery
	bots        map[string]api.BotRecord
	invocations []api.BotCommandInvocation
	items       map[string]api.SyndicationRecord
}

func newMemStore() *memStore {
	return &memStore{
		webhooks:   make(map[string]api.WebhookRecord),
		deliveries: make(map[string]api.WebhookDelivery),
		bots:       make(map[string]api.BotRecord),
		items:      make(map[string]api.SyndicationRecord),
	}
}

func (s *memStore) nextID(prefix string) string {
	s.seq++
	return fmt.Sprintf("%s-%d", prefix, s.seq)
}

func (s *memStore) CreateWebhook(_ context.Context, in api.CreateWebhookInput) (api.WebhookRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec := api.WebhookRecord{
		WebhookID:        s.nextID("wh"),
		OwnerType:        in.OwnerType,
		OwnerID:          in.OwnerID,
		CreatorAccountID: in.CreatorAccountID,
		Name:             in.Name,
		TargetURL:        in.TargetURL,
		Events:           slices.Clone(in.Events),
		SigningSecret:    in.SigningSecret,
		Enabled:          in.Enabled,
		CreatedAt:        in.Now,
		UpdatedAt:        in.Now,
	}
	s.webhooks[rec.WebhookID] = rec
	return rec, nil
}
func (s *memStore) ListWebhooks(_ context.Context, ownerType, ownerID string) ([]api.WebhookRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.WebhookRecord
	for _, w := range s.webhooks {
		if w.OwnerType == ownerType && w.OwnerID == ownerID {
			out = append(out, w)
		}
	}
	return out, nil
}
func (s *memStore) ListAdminWebhooks(_ context.Context, _ api.AdminListWebhooksQuery) ([]api.WebhookRecord, int64, error) {
	return nil, 0, nil
}
func (s *memStore) AdminUpdateWebhookEnabled(_ context.Context, _ string, _ bool, _ int64) (api.WebhookRecord, error) {
	return api.WebhookRecord{}, api.ErrNotFound
}
func (s *memStore) GetWebhook(_ context.Context, webhookID string) (api.WebhookRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.webhooks[webhookID]
	return w, ok, nil
}
func (s *memStore) UpdateWebhook(_ context.Context, webhookID, _, _ string, in api.UpdateWebhookInput) (api.WebhookRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.webhooks[webhookID]
	if !ok {
		return api.WebhookRecord{}, api.ErrNotFound
	}
	if in.Enabled != nil {
		w.Enabled = *in.Enabled
	}
	s.webhooks[webhookID] = w
	return w, nil
}
func (s *memStore) DeleteWebhook(_ context.Context, webhookID, _, _ string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.webhooks, webhookID)
	return nil
}
func (s *memStore) CreateDelivery(_ context.Context, d api.WebhookDelivery) (api.WebhookDelivery, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d.DeliveryID == "" {
		d.DeliveryID = s.nextID("del")
	}
	s.deliveries[d.DeliveryID] = d
	return d, nil
}
func (s *memStore) GetDelivery(_ context.Context, deliveryID string) (api.WebhookDelivery, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.deliveries[deliveryID]
	return d, ok, nil
}
func (s *memStore) UpdateDeliveryAttempt(_ context.Context, deliveryID, status string, attempts, statusCode int, latencyMs int64, outcomeCode string, nextRetryAt, deliveredAt *int64, now int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.deliveries[deliveryID]
	d.Status = status
	d.Attempts = attempts
	d.StatusCode = statusCode
	d.LatencyMs = latencyMs
	d.OutcomeCode = outcomeCode
	d.NextRetryAt = nextRetryAt
	d.DeliveredAt = deliveredAt
	d.UpdatedAt = now
	s.deliveries[deliveryID] = d
	return nil
}
func (s *memStore) ListDeliveries(_ context.Context, webhookID string, _ int) ([]api.WebhookDelivery, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.WebhookDelivery
	for _, d := range s.deliveries {
		if d.WebhookID == webhookID {
			out = append(out, d)
		}
	}
	return out, nil
}
func (s *memStore) CreateBot(_ context.Context, in api.CreateBotInput) (api.BotRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec := api.BotRecord{
		BotID:           s.nextID("bot"),
		Handle:          in.Handle,
		Name:            in.Name,
		Summary:         in.Summary,
		CallbackURL:     in.CallbackURL,
		SigningSecret:   in.SigningSecret,
		AllowedCommands: slices.Clone(in.AllowedCommands),
		Active:          in.Active,
		CreatedAt:       in.Now,
		UpdatedAt:       in.Now,
	}
	s.bots[rec.BotID] = rec
	return rec, nil
}
func (s *memStore) ListBots(_ context.Context, activeOnly bool) ([]api.BotRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.BotRecord
	for _, b := range s.bots {
		if !activeOnly || b.Active {
			out = append(out, b)
		}
	}
	return out, nil
}
func (s *memStore) GetBot(_ context.Context, botID string) (api.BotRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.bots[botID]
	return b, ok, nil
}
func (s *memStore) UpdateBot(context.Context, string, api.UpdateBotInput) (api.BotRecord, error) {
	return api.BotRecord{}, api.ErrNotFound
}
func (s *memStore) DeleteBot(context.Context, string) error { return nil }
func (s *memStore) RecordBotInvocation(_ context.Context, inv api.BotCommandInvocation) (api.BotCommandInvocation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if inv.InvocationID == "" {
		inv.InvocationID = s.nextID("inv")
	}
	s.invocations = append(s.invocations, inv)
	return inv, nil
}
func (s *memStore) UpsertSyndicationItem(_ context.Context, rec api.SyndicationRecord) (api.SyndicationRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if rec.ItemID == "" {
		rec.ItemID = s.nextID("item")
	}
	s.items[rec.ItemID] = rec
	return rec, nil
}
func (s *memStore) ListSyndicationItems(_ context.Context, scope, scopeRef string, _ int) ([]api.SyndicationRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.SyndicationRecord
	for _, it := range s.items {
		if it.Scope == scope && it.ScopeRef == scopeRef {
			out = append(out, it)
		}
	}
	return out, nil
}
func (s *memStore) ListAdminSyndicationItems(_ context.Context, _ api.AdminListFeedItemsQuery) ([]api.SyndicationRecord, int64, error) {
	return nil, 0, nil
}
func (s *memStore) DeleteSyndicationItem(_ context.Context, _ string) error {
	return api.ErrNotFound
}
func (s *memStore) ExportAccountData(context.Context, string) (api.ExportBundle, error) {
	return api.ExportBundle{}, nil
}
func (s *memStore) CleanupAccountData(context.Context, string) error { return nil }

type fakeProfiles struct{}

func (fakeProfiles) BatchByAccountIDs(context.Context, []string) (map[string]api.ProfileCard, error) {
	return nil, nil
}
func (fakeProfiles) BatchByUIDs(_ context.Context, uids []int64) (map[int64]api.ProfileCard, error) {
	out := make(map[int64]api.ProfileCard)
	for _, uid := range uids {
		if uid == 42 {
			out[uid] = api.ProfileCard{UID: 42, Username: "alice", Nickname: "Alice Creator"}
		}
	}
	return out, nil
}

type fakeVideos struct{}

func (fakeVideos) BatchByRefs(_ context.Context, refs []string) (map[string]api.VideoCard, error) {
	out := make(map[string]api.VideoCard)
	for _, ref := range refs {
		if ref == "vid-100" {
			out[ref] = api.VideoCard{VideoUUID: "vid-100", VideoID: 100, Title: "Resolved Video Title"}
		}
	}
	return out, nil
}

func TestHMACSignatureAndBackoffSchedule(t *testing.T) {
	body := []byte(`{"event":"video.published","id":"kv100"}`)
	sig := SignPayload("whsec_test_secret", body)
	if !strings.HasPrefix(sig, "sha256=") {
		t.Fatalf("expected sha256= prefix, got %q", sig)
	}
	if !VerifySignature("whsec_test_secret", body, sig) {
		t.Fatal("VerifySignature failed on valid signature")
	}
	if VerifySignature("whsec_wrong", body, sig) {
		t.Fatal("VerifySignature accepted wrong secret")
	}
	if VerifySignature("whsec_test_secret", []byte(`{"tampered":true}`), sig) {
		t.Fatal("VerifySignature accepted tampered body")
	}

	wantBackoffs := []time.Duration{
		10 * time.Second,
		30 * time.Second,
		120 * time.Second,
		600 * time.Second,
		1800 * time.Second,
		1800 * time.Second,
	}
	for i, want := range wantBackoffs {
		if got := BackoffDelay(i + 1); got != want {
			t.Fatalf("BackoffDelay(%d) = %v, want %v", i+1, got, want)
		}
	}
}

func TestWebhookSignedDeliveryAndExponentialBackoffRetries(t *testing.T) {
	base := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	clk := &testClock{now: base}
	st := newMemStore()
	jq := &fakeJobs{}

	hook, _ := st.CreateWebhook(t.Context(), api.CreateWebhookInput{
		OwnerType:        api.OwnerCreator,
		OwnerID:          "acct-1",
		CreatorAccountID: "acct-1",
		Name:             "deploy-hook",
		TargetURL:        "https://hooks.example.com/dokidoki",
		Events:           []string{"video.published", "ping"},
		SigningSecret:    "whsec_abc123",
		Enabled:          true,
		Now:              base.UnixMilli(),
	})

	var seenHeaders map[string]string
	var seenBody []byte
	failNext := true

	svc := New(Options{
		Store: st,
		Jobs:  jq,
		Clock: clk,
		Poster: func(_ context.Context, _ string, headers map[string]string, body []byte, _ time.Duration) (int, string, error) {
			seenHeaders = headers
			seenBody = body
			if failNext {
				return 502, "bad gateway", nil
			}
			return 200, "ok", nil
		},
	})

	del, err := svc.TriggerPing(t.Context(), hook)
	if err != nil {
		t.Fatalf("TriggerPing: %v", err)
	}
	if len(jq.enqueued) != 1 || jq.enqueued[0].Kind != JobKindWebhookDeliver {
		t.Fatalf("expected 1 enqueued webhook job, got %+v", jq.enqueued)
	}

	// Attempt 1 fails with 502 -> schedules retry with 10s delay
	if err := svc.DeliverAttempt(t.Context(), del.DeliveryID); err != nil {
		t.Fatalf("DeliverAttempt 1: %v", err)
	}
	if !VerifySignature("whsec_abc123", seenBody, seenHeaders[HeaderSignature256]) {
		t.Fatalf("outbound signature header invalid: %q", seenHeaders[HeaderSignature256])
	}
	if seenHeaders[HeaderEvent] != "ping" || seenHeaders[HeaderDelivery] != del.DeliveryID {
		t.Fatalf("unexpected webhook headers: %+v", seenHeaders)
	}
	d1, _, _ := st.GetDelivery(t.Context(), del.DeliveryID)
	if d1.Status != api.DeliveryStatusRetrying || d1.Attempts != 1 || d1.StatusCode != 502 || d1.NextRetryAt == nil {
		t.Fatalf("expected retrying state after attempt 1, got %+v", d1)
	}
	if *d1.NextRetryAt != base.Add(10*time.Second).UnixMilli() {
		t.Fatalf("expected +10s backoff, got %d vs %d", *d1.NextRetryAt, base.Add(10*time.Second).UnixMilli())
	}
	if len(jq.enqueued) != 2 {
		t.Fatalf("expected retry job enqueued, total=%d", len(jq.enqueued))
	}

	// Attempt 2 succeeds -> status=succeeded, nextRetryAt cleared
	failNext = false
	if err := svc.DeliverAttempt(t.Context(), del.DeliveryID); err != nil {
		t.Fatalf("DeliverAttempt 2: %v", err)
	}
	d2, _, _ := st.GetDelivery(t.Context(), del.DeliveryID)
	if d2.Status != api.DeliveryStatusSucceeded || d2.Attempts != 2 || d2.DeliveredAt == nil || d2.NextRetryAt != nil {
		t.Fatalf("expected succeeded state after attempt 2, got %+v", d2)
	}
}

func TestRSSAtomJSONFeedsAndPassiveSources(t *testing.T) {
	base := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	st := newMemStore()
	_, _ = st.UpsertSyndicationItem(t.Context(), api.SyndicationRecord{
		ItemID:      "persisted-1",
		Scope:       api.FeedScopeUser,
		ScopeRef:    "42",
		Summary:     "Uploaded new episode",
		VideoRef:    "vid-100",
		PublishedAt: base.UnixMilli(),
		UpdatedAt:   base.UnixMilli(),
	})

	sources := NewSyndicationSources()
	if err := sources.AddSyndicationSource(content.SyndicationSource{
		Scope: api.FeedScopeUser,
		Fetch: func(_ context.Context, ref string, _ int) (content.SyndicationFeedMeta, []content.SyndicationItem, bool, error) {
			return content.SyndicationFeedMeta{
				Description: "Creator updates",
				LinkPath:    "/users/" + ref,
			}, []content.SyndicationItem{
				{
					ID:        "passive-1",
					Title:     "Passive Moment",
					Summary:   "From passive slot",
					LinkPath:  "/moments/m1",
					CreatedAt: base.Add(-time.Hour).UnixMilli(),
				},
			}, true, nil
		},
	}); err != nil {
		t.Fatalf("AddSyndicationSource: %v", err)
	}

	svc := New(Options{
		Store:              st,
		SyndicationSources: sources.Seal(),
		ProfileCards:       fakeProfiles{},
		VideoCards:         fakeVideos{},
	})

	rss, err := svc.RenderFeed(t.Context(), api.FeedScopeUser, "42", api.FeedFormatRSS)
	if err != nil {
		t.Fatalf("RenderFeed rss: %v", err)
	}
	if !strings.Contains(rss.ContentType, "application/rss+xml") || !strings.Contains(string(rss.Body), "<rss") || !strings.Contains(string(rss.Body), "Resolved Video Title") || !strings.Contains(string(rss.Body), "Passive Moment") || !strings.Contains(string(rss.Body), "Alice Creator") {
		t.Fatalf("unexpected RSS output (%s): %s", rss.ContentType, string(rss.Body))
	}

	atom, err := svc.RenderFeed(t.Context(), api.FeedScopeUser, "42", api.FeedFormatAtom)
	if err != nil {
		t.Fatalf("RenderFeed atom: %v", err)
	}
	if !strings.Contains(atom.ContentType, "application/atom+xml") || !strings.Contains(string(atom.Body), "<feed") {
		t.Fatalf("unexpected Atom output (%s): %s", atom.ContentType, string(atom.Body))
	}

	jf, err := svc.RenderFeed(t.Context(), api.FeedScopeUser, "42", api.FeedFormatJSON)
	if err != nil {
		t.Fatalf("RenderFeed json: %v", err)
	}
	if !strings.Contains(jf.ContentType, "application/feed+json") {
		t.Fatalf("unexpected JSON Feed content type: %s", jf.ContentType)
	}
	var parsed map[string]any
	if err := json.Unmarshal(jf.Body, &parsed); err != nil {
		t.Fatalf("invalid JSON Feed output: %v", err)
	}
	if parsed["version"] != "https://jsonfeed.org/version/1.1" {
		t.Fatalf("expected JSON Feed 1.1 version, got %v", parsed["version"])
	}
}

func TestBotCommandDispatchAndURLValidation(t *testing.T) {
	if err := ValidatePublicHTTPSURL("http://example.com/hook"); !errors.Is(err, api.ErrInvalidWebhookURL) {
		t.Fatalf("expected http:// rejected, got %v", err)
	}
	if err := ValidatePublicHTTPSURL("https://127.0.0.1/hook"); !errors.Is(err, api.ErrInvalidWebhookURL) {
		t.Fatalf("expected loopback rejected, got %v", err)
	}
	if err := ValidatePublicHTTPSURL("https://hooks.example.com/path"); err != nil {
		t.Fatalf("expected public https accepted, got %v", err)
	}

	st := newMemStore()
	bot, _ := st.CreateBot(t.Context(), api.CreateBotInput{
		Handle:          "helperbot",
		Name:            "Helper Bot",
		CallbackURL:     "https://bots.example.com/cmd",
		SigningSecret:   "whsec_bot_secret",
		AllowedCommands: []string{"ping", "stats"},
		Active:          true,
	})

	var capturedSig string
	var capturedBody []byte
	svc := New(Options{
		Store: st,
		Poster: func(_ context.Context, _ string, headers map[string]string, body []byte, _ time.Duration) (int, string, error) {
			capturedSig = headers[HeaderSignature256]
			capturedBody = body
			return 200, "pong:42", nil
		},
	})

	inv, err := svc.InvokeBotCommand(t.Context(), api.InvokeBotCommandInput{
		BotID:          bot.BotID,
		ActorAccountID: "acct-9",
		ActorUID:       9,
		Command:        "/ping",
		Args:           "hello",
		ContextType:    "circle",
		ContextID:      "c-1",
	})
	if err != nil {
		t.Fatalf("InvokeBotCommand: %v", err)
	}
	if inv.Status != "succeeded" || inv.OutputText != "pong:42" {
		t.Fatalf("unexpected bot invocation: %+v", inv)
	}
	if !VerifySignature("whsec_bot_secret", capturedBody, capturedSig) {
		t.Fatalf("bot callback signature verification failed")
	}

	if _, err := svc.InvokeBotCommand(t.Context(), api.InvokeBotCommandInput{
		BotID:   bot.BotID,
		Command: "forbidden",
	}); !errors.Is(err, api.ErrUnsupportedCommand) {
		t.Fatalf("expected ErrUnsupportedCommand, got %v", err)
	}
}

func TestCircleWebhookDeliveryWithoutAuthority(t *testing.T) {
	st := newMemStore()
	hook := api.WebhookRecord{WebhookID: "w", OwnerType: api.OwnerCircle, OwnerID: "c", CreatorAccountID: "former-admin", Enabled: true, Events: []string{"circle.post.created"}}
	st.webhooks["w"] = hook
	st.deliveries["queued"] = api.WebhookDelivery{DeliveryID: "queued", WebhookID: "w", Event: "circle.post.created", Status: api.DeliveryStatusPending}
	calls := 0
	d := New(Options{Store: st, Poster: func(context.Context, string, map[string]string, []byte, time.Duration) (int, string, error) {
		calls++
		return 200, "", nil
	}})
	if _, err := d.DispatchEvent(t.Context(), api.OwnerCircle, "c", "circle.post.created", []byte("{}")); err == nil {
		t.Error("missing authority did not fail closed")
	}
	if err := d.DeliverAttempt(t.Context(), "queued"); err == nil {
		t.Error("queued delivery lacked authority")
	}
	if calls != 0 || len(st.deliveries) != 1 {
		t.Errorf("posts=%d deliveries=%d", calls, len(st.deliveries))
	}
}

type circleRoles struct{ admin bool }

func (c *circleRoles) CheckCircleAdmin(_ context.Context, circleID, accountID string) (bool, bool, error) {
	return circleID == "c", accountID == "owner" && c.admin, nil
}
func TestCircleWebhookRechecksBeforeRetry(t *testing.T) {
	ctx := t.Context()
	st := newMemStore()
	roles := &circleRoles{admin: true}
	st.webhooks["w"] = api.WebhookRecord{WebhookID: "w", OwnerType: api.OwnerCircle, OwnerID: "c", CreatorAccountID: "owner", Enabled: true, Events: []string{"circle.post.created"}}
	posts := 0
	d := New(Options{Circles: roles, Store: st, Jobs: &fakeJobs{}, Poster: func(context.Context, string, map[string]string, []byte, time.Duration) (int, string, error) {
		posts++
		return 500, "", nil
	}})
	queued, err := d.DispatchEvent(ctx, api.OwnerCircle, "c", "circle.post.created", []byte("{}"))
	if err != nil || len(queued) != 1 {
		t.Fatalf("enqueue=%v err=%v", queued, err)
	}
	id := queued[0].DeliveryID
	if err := d.DeliverAttempt(ctx, id); err != nil {
		t.Fatal(err)
	}
	if posts != 1 || st.deliveries[id].Status != api.DeliveryStatusRetrying {
		t.Fatal("first attempt did not schedule a retry")
	}
	roles.admin = false
	if err := d.DeliverAttempt(ctx, id); err != nil {
		t.Fatal(err)
	}
	if posts != 1 || st.deliveries[id].Status != api.DeliveryStatusFailed || st.deliveries[id].OutcomeCode != "webhook_forbidden" {
		t.Errorf("revoked admin posts=%d state=%+v", posts, st.deliveries[id])
	}
	if next, err := d.DispatchEvent(ctx, api.OwnerCircle, "c", "circle.post.created", []byte("{}")); err != nil || len(next) != 0 {
		t.Errorf("revoked enqueue=%v err=%v", next, err)
	}
}
