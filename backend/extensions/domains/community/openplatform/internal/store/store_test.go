package store

import (
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/openplatform/api"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestOpenPlatformStoreRoundTrip(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.openplatform", Schema())
	st := &OpenPlatformStore{Store: ds}

	wh, err := st.CreateWebhook(ctx, api.CreateWebhookInput{
		OwnerType:        api.OwnerCreator,
		OwnerID:          "u-1",
		CreatorAccountID: "u-1",
		Name:             "CI Hook",
		TargetURL:        "https://example.invalid/hook",
		Events:           []string{"work.published"},
		SigningSecret:    "sec-1",
		Enabled:          true,
		MaxAllowed:       1,
		Now:              1000,
	})
	if err != nil {
		t.Fatalf("CreateWebhook: %v", err)
	}
	if _, err := st.CreateWebhook(ctx, api.CreateWebhookInput{
		OwnerType:        api.OwnerCreator,
		OwnerID:          "u-1",
		CreatorAccountID: "u-1",
		Name:             "Second Hook",
		TargetURL:        "https://example.invalid/hook2",
		Events:           []string{"work.published"},
		SigningSecret:    "sec-2",
		Enabled:          true,
		MaxAllowed:       1,
		Now:              1001,
	}); !errors.Is(err, api.ErrLimitReached) {
		t.Fatalf("expected ErrLimitReached, got %v", err)
	}
	listed, err := st.ListWebhooks(ctx, api.OwnerCreator, "u-1")
	if err != nil || len(listed) != 1 || listed[0].WebhookID != wh.WebhookID {
		t.Fatalf("ListWebhooks: %+v err=%v", listed, err)
	}

	deliv, err := st.CreateDelivery(ctx, api.WebhookDelivery{
		WebhookID: wh.WebhookID,
		Event:     "work.published",
		Payload:   []byte(`{"id":"w1"}`),
		Status:    "pending",
		Attempts:  0,
		CreatedAt: 1002,
		UpdatedAt: 1002,
	})
	if err != nil {
		t.Fatalf("CreateDelivery: %v", err)
	}
	deliveredAt := int64(1005)
	if err := st.UpdateDeliveryAttempt(ctx, deliv.DeliveryID, "delivered", 1, 200, 12, "ok", nil, &deliveredAt, 1005); err != nil {
		t.Fatalf("UpdateDeliveryAttempt: %v", err)
	}
	gotDeliv, ok, err := st.GetDelivery(ctx, deliv.DeliveryID)
	if err != nil || !ok || gotDeliv.Status != "delivered" || gotDeliv.DeliveredAt == nil || *gotDeliv.DeliveredAt != deliveredAt {
		t.Fatalf("GetDelivery: %+v ok=%v err=%v", gotDeliv, ok, err)
	}

	bot, err := st.CreateBot(ctx, api.CreateBotInput{
		Handle:          "HelperBot",
		Name:            "Helper",
		CallbackURL:     "https://example.invalid/bot",
		SigningSecret:   "bot-sec",
		AllowedCommands: []string{"ping"},
		Active:          true,
		CreatedBy:       "u-1",
		Now:             1010,
	})
	if err != nil {
		t.Fatalf("CreateBot: %v", err)
	}
	if _, err := st.CreateBot(ctx, api.CreateBotInput{
		Handle:      "helperbot",
		Name:        "Dup",
		CallbackURL: "https://example.invalid/bot2",
		Active:      true,
		CreatedBy:   "u-2",
		Now:         1011,
	}); !errors.Is(err, api.ErrDuplicate) {
		t.Fatalf("expected ErrDuplicate on case-insensitive bot handle, got %v", err)
	}
	if _, err := st.RecordBotInvocation(ctx, api.BotCommandInvocation{
		BotID:          bot.BotID,
		Command:        "ping",
		ActorAccountID: "u-1",
		Status:         "ok",
		CreatedAt:      1012,
	}); err != nil {
		t.Fatalf("RecordBotInvocation: %v", err)
	}

	if _, err := st.UpsertSyndicationItem(ctx, api.SyndicationRecord{
		ItemID:      "item-1",
		Scope:       "site",
		ScopeRef:    "global",
		Title:       "Hello",
		PublishedAt: 1020,
		UpdatedAt:   1020,
	}); err != nil {
		t.Fatalf("UpsertSyndicationItem: %v", err)
	}
	items, err := st.ListSyndicationItems(ctx, "site", "global", 10)
	if err != nil || len(items) != 1 || items[0].ItemID != "item-1" {
		t.Fatalf("ListSyndicationItems: %+v err=%v", items, err)
	}

	bundle, err := st.ExportAccountData(ctx, "u-1")
	if err != nil || len(bundle.Webhooks) != 1 || len(bundle.Invocations) != 1 {
		t.Fatalf("ExportAccountData: %+v err=%v", bundle, err)
	}
	if err := st.CleanupAccountData(ctx, "u-1"); err != nil {
		t.Fatalf("CleanupAccountData: %v", err)
	}
	afterCleanup, err := st.ExportAccountData(ctx, "u-1")
	if err != nil || len(afterCleanup.Webhooks) != 0 || len(afterCleanup.Invocations) != 0 {
		t.Fatalf("expected empty export after cleanup, got %+v err=%v", afterCleanup, err)
	}
}

func TestCircleWebhookQuotasAndCleanup(t *testing.T) {
	ctx := t.Context()
	circleID := datastore.NewID()
	ds := datastoretest.NewStore(t, "domains.openplatform", Schema())
	st := &OpenPlatformStore{Store: ds}
	in := api.CreateWebhookInput{OwnerType: api.OwnerCircle, OwnerID: circleID, CreatorAccountID: "a", MaxAllowed: 2}
	if _, err := st.CreateWebhook(ctx, in); err != nil {
		t.Fatal(err)
	}
	in.Enabled = true
	hook, err := st.CreateWebhook(ctx, in)
	if err != nil {
		t.Fatalf("second circle hook within unified quota failed: %v", err)
	}
	if _, err := st.CreateWebhook(ctx, in); !errors.Is(err, api.ErrLimitReached) {
		t.Fatalf("expected ErrLimitReached once unified quota exhausted, got %v", err)
	}
	del, err := st.CreateDelivery(ctx, api.WebhookDelivery{WebhookID: hook.WebhookID, Status: api.DeliveryStatusPending})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.CleanupAccountData(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if rows, err := st.ListWebhooks(ctx, api.OwnerCircle, circleID); err != nil || len(rows) != 0 {
		t.Fatalf("remaining hooks = %v err=%v", rows, err)
	}
	if _, ok, err := st.GetDelivery(ctx, del.DeliveryID); err != nil || ok {
		t.Fatalf("remaining delivery = %v err=%v", ok, err)
	}
}
func TestConcurrentCircleWebhookQuota(t *testing.T) {
	ctx := t.Context()
	circleID := datastore.NewID()
	ds := datastoretest.NewStore(t, "domains.openplatform", Schema())
	const n = 12
	ready, start, results := make(chan struct{}, n), make(chan struct{}), make(chan error, n)
	for i := range n {
		go func() {
			st := &OpenPlatformStore{Store: ds}
			ready <- struct{}{}
			<-start
			_, err := st.CreateWebhook(ctx, api.CreateWebhookInput{OwnerType: api.OwnerCircle, OwnerID: circleID, CreatorAccountID: string(rune('a' + i)), Enabled: true, MaxAllowed: 2})
			results <- err
		}()
	}
	for range n {
		<-ready
	}
	close(start)
	var created int
	for range n {
		err := <-results
		if err == nil {
			created++
		} else if !errors.Is(err, api.ErrLimitReached) {
			t.Error(err)
		}
	}
	if created != 2 {
		t.Fatalf("created %d, want exactly two", created)
	}
}
func TestLegacyCircleWebhookQuarantine(t *testing.T) {
	ctx := t.Context()
	circleID := datastore.NewID()
	ds := datastoretest.NewStore(t, "domains.openplatform", Schema())
	st := &OpenPlatformStore{Store: ds}
	if err := ds.Collection(colWebhooks).InsertOne(ctx, webhookDoc{WebhookID: circleID, OwnerType: api.OwnerCircle, OwnerID: circleID, CreatorAccountID: "stranger", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	got, found, err := st.GetWebhook(ctx, circleID)
	if err != nil || !found || got.Enabled {
		t.Errorf("legacy found=%v enabled=%v err=%v", found, got.Enabled, err)
	}
	if _, err := st.CreateWebhook(ctx, api.CreateWebhookInput{OwnerType: api.OwnerCircle, OwnerID: circleID, CreatorAccountID: "owner", Enabled: true, MaxAllowed: 1}); err != nil {
		t.Errorf("legacy blocked verified subscription: %v", err)
	}
	if err := st.CleanupAccountData(ctx, "stranger"); err != nil {
		t.Fatal(err)
	}
	if _, exists, err := st.GetWebhook(ctx, circleID); err != nil || exists {
		t.Errorf("legacy survived cleanup: %v %v", exists, err)
	}
}

func TestCircleWebhookUnifiedQuotaPool(t *testing.T) {
	ctx := t.Context()
	circleID := datastore.NewID()
	ds := datastoretest.NewStore(t, "domains.openplatform", Schema())
	st := &OpenPlatformStore{Store: ds}

	if _, err := st.CreateWebhook(ctx, api.CreateWebhookInput{
		OwnerType: api.OwnerCircle, OwnerID: circleID, CreatorAccountID: "a", Enabled: false, MaxAllowed: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateWebhook(ctx, api.CreateWebhookInput{
		OwnerType: api.OwnerCircle, OwnerID: circleID, CreatorAccountID: "b", Enabled: true, MaxAllowed: 1,
	}); !errors.Is(err, api.ErrLimitReached) {
		t.Fatalf("disabled and enabled circle webhooks bypassed unified MaxAllowed quota: got err=%v, want api.ErrLimitReached", err)
	}
}
