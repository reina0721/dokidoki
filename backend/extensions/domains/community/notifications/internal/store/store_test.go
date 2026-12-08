package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/api"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestStoreDocumentConversionsAndSchemaMetadata(t *testing.T) {
	spec := Schema()
	if spec.ID != "notifications" || len(spec.Collections) != 6 {
		t.Fatalf("unexpected schema metadata: %+v", spec)
	}

	st := &NotificationStore{}
	id, err := st.newID()
	if err != nil || len(id) != 36 {
		t.Fatalf("newID: id=%q err=%v", id, err)
	}

	// Settings conversion forces system.InApp = true.
	raw := api.DefaultSettings("acct-1")
	raw.Matrix[api.CategorySystem] = api.ChannelPrefs{InApp: false, Realtime: false}
	doc := settingsDocFromAPI(raw)
	roundTrip := doc.toAPI()
	if !roundTrip.Matrix[api.CategorySystem].InApp {
		t.Fatal("expected system.InApp forced true on settings conversion")
	}

	// Counter conversion clamps negative values cleanly.
	cnt := (counterDoc{
		AccountID:  "acct-1",
		Total:      -5,
		ByCategory: map[string]int64{api.CategoryReply: -2, api.CategorySystem: 3},
	}).toAPI()
	if cnt.Total != 0 || cnt.ByCategory[api.CategoryReply] != 0 || cnt.ByCategory[api.CategorySystem] != 3 {
		t.Fatalf("unexpected counter conversion: %+v", cnt)
	}

	// Nil Store returns ErrUnavailable.
	if _, err := st.GetUnreadCounts(t.Context(), "acct-1"); !errors.Is(err, api.ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable on nil Store, got %v", err)
	}
}

func TestNotificationStoreLifecycle(t *testing.T) {
	ctx := context.Background()
	ds := datastoretest.NewStore(t, "domains.notifications", Schema())
	st := &NotificationStore{Store: ds}
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC).UnixMilli()

	// 1. Fold two likes within window -> single unread row with actorCount=2, recentActorIds=[fan-2, fan-1], and total unread=1.
	first, err := st.UpsertNotification(ctx, api.UpsertNotificationInput{
		RecipientAccountID: "creator-1",
		Category:           api.CategoryInteraction,
		EventType:          api.EventLike,
		ActorAccountID:     "fan-1",
		ActorUID:           101,
		TargetKind:         "video",
		TargetID:           "vid-1",
		Title:              "New like",
		Priority:           api.PriorityNormal,
		Foldable:           true,
		FoldWindowMillis:   900_000,
		MaxRecentActors:    2,
		Now:                now,
	})
	if err != nil || first.Folded || first.Counts.Total != 1 || first.Notification.ActorCount != 1 {
		t.Fatalf("first upsert: %+v err=%v", first, err)
	}

	second, err := st.UpsertNotification(ctx, api.UpsertNotificationInput{
		RecipientAccountID: "creator-1",
		Category:           api.CategoryInteraction,
		EventType:          api.EventLike,
		ActorAccountID:     "fan-2",
		ActorUID:           102,
		TargetKind:         "video",
		TargetID:           "vid-1",
		Title:              "New like",
		Priority:           api.PriorityNormal,
		Foldable:           true,
		FoldWindowMillis:   900_000,
		MaxRecentActors:    2,
		Now:                now + 60_000,
	})
	if err != nil || !second.Folded || second.Notification.NotificationID != first.Notification.NotificationID ||
		second.Notification.ActorCount != 2 || second.Counts.Total != 1 ||
		len(second.Notification.RecentActorIDs) != 2 || second.Notification.RecentActorIDs[0] != "fan-2" || second.Notification.RecentActorIDs[1] != "fan-1" {
		t.Fatalf("second folded upsert: %+v err=%v", second, err)
	}

	// Same actor again within window refreshes timestamp without incrementing actorCount.
	dupActor, err := st.UpsertNotification(ctx, api.UpsertNotificationInput{
		RecipientAccountID: "creator-1",
		Category:           api.CategoryInteraction,
		EventType:          api.EventLike,
		ActorAccountID:     "fan-2",
		ActorUID:           102,
		TargetKind:         "video",
		TargetID:           "vid-1",
		Title:              "New like",
		Priority:           api.PriorityNormal,
		Foldable:           true,
		FoldWindowMillis:   900_000,
		MaxRecentActors:    2,
		Now:                now + 90_000,
	})
	if err != nil || !dupActor.Folded || dupActor.Notification.ActorCount != 2 {
		t.Fatalf("duplicate actor fold: %+v err=%v", dupActor, err)
	}

	// Third distinct actor prepends and caps recentActorIds at MaxRecentActors=2.
	third, err := st.UpsertNotification(ctx, api.UpsertNotificationInput{
		RecipientAccountID: "creator-1",
		Category:           api.CategoryInteraction,
		EventType:          api.EventLike,
		ActorAccountID:     "fan-3",
		ActorUID:           103,
		TargetKind:         "video",
		TargetID:           "vid-1",
		Title:              "New like",
		Priority:           api.PriorityNormal,
		Foldable:           true,
		FoldWindowMillis:   900_000,
		MaxRecentActors:    2,
		Now:                now + 100_000,
	})
	if err != nil || !third.Folded || third.Notification.ActorCount != 3 ||
		len(third.Notification.RecentActorIDs) != 2 || third.Notification.RecentActorIDs[0] != "fan-3" || third.Notification.RecentActorIDs[1] != "fan-2" {
		t.Fatalf("third folded upsert: %+v err=%v", third, err)
	}

	// 2. Mark read -> unread drops to 0.
	_, counts, err := st.MarkRead(ctx, "creator-1", first.Notification.NotificationID, now+120_000)
	if err != nil || counts.Total != 0 {
		t.Fatalf("MarkRead: counts=%+v err=%v", counts, err)
	}

	// 3. Settings + digest query + known accounts.
	settings := api.DefaultSettings("creator-1")
	settings.DigestFrequency = api.DigestDaily
	if _, err := st.PutSettings(ctx, settings, now); err != nil {
		t.Fatalf("PutSettings: %v", err)
	}
	digestUsers, err := st.ListDigestEnabledSettings(ctx, "", 10)
	if err != nil || len(digestUsers) != 1 || digestUsers[0].AccountID != "creator-1" {
		t.Fatalf("ListDigestEnabledSettings: got=%+v err=%v", digestUsers, err)
	}
	known, err := st.ListKnownAccountIDs(ctx, "", 10)
	if err != nil || len(known) != 1 || known[0] != "creator-1" {
		t.Fatalf("ListKnownAccountIDs: got=%+v err=%v", known, err)
	}

	// 4. Push subscriptions + device tokens + export + cleanup.
	sub, err := st.UpsertWebPushSubscription(ctx, api.WebPushSubscription{
		AccountID: "creator-1",
		Endpoint:  "https://push.example/1",
		P256dh:    "k1",
		Auth:      "a1",
	}, now)
	if err != nil || sub.SubscriptionID == "" {
		t.Fatalf("UpsertWebPushSubscription: %+v err=%v", sub, err)
	}
	dev, err := st.UpsertDevicePushToken(ctx, api.DevicePushToken{
		AccountID:  "creator-1",
		Platform:   api.PlatformIOS,
		Token:      "tok-1",
		DeviceName: "iPhone",
	}, now)
	if err != nil || dev.DeviceID == "" {
		t.Fatalf("UpsertDevicePushToken: %+v err=%v", dev, err)
	}
	bundle, err := st.ExportAccountData(ctx, "creator-1")
	if err != nil || len(bundle.Notifications) != 1 || len(bundle.WebPushSubscriptions) != 1 || len(bundle.DevicePushTokens) != 1 {
		t.Fatalf("ExportAccountData: %+v err=%v", bundle, err)
	}
	if err := st.CleanupAccountData(ctx, "creator-1"); err != nil {
		t.Fatalf("CleanupAccountData: %v", err)
	}
	afterCleanup, err := st.ExportAccountData(ctx, "creator-1")
	if err != nil || len(afterCleanup.Notifications) != 0 || len(afterCleanup.WebPushSubscriptions) != 0 || len(afterCleanup.DevicePushTokens) != 0 {
		t.Fatalf("expected empty account data after cleanup, got %+v err=%v", afterCleanup, err)
	}
}
