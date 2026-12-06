package contributions_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/internal/contributions"
)

type stubStore struct {
	api.Store
	bundle  api.ExportBundle
	cleaned []string
}

func (s *stubStore) ExportAccountData(_ context.Context, _ string) (api.ExportBundle, error) {
	return s.bundle, nil
}

func (s *stubStore) CleanupAccountData(_ context.Context, accountID string) error {
	s.cleaned = append(s.cleaned, accountID)
	return nil
}

func TestExportSourceAndCleanupHook(t *testing.T) {
	st := &stubStore{
		bundle: api.ExportBundle{
			Notifications: []api.Notification{
				{
					NotificationID:     "n-1",
					RecipientAccountID: "acct-1",
					Category:           api.CategoryReply,
					EventType:          api.EventCommentReply,
					ActorAccountID:     "acct-2",
					ActorUID:           200,
					RecentActorIDs:     []string{"acct-2"},
					ActorCount:         1,
					Title:              "New reply",
					Priority:           api.PriorityNormal,
					CreatedAt:          1000,
					UpdatedAt:          1000,
				},
			},
			Settings: api.DefaultSettings("acct-1"),
			WebPushSubscriptions: []api.WebPushSubscription{
				{
					SubscriptionID: "sub-1",
					AccountID:      "acct-1",
					Endpoint:       "https://push.example/sub/1",
					P256dh:         "secret-p256dh-must-not-export",
					Auth:           "secret-auth-must-not-export",
					UserAgent:      "Firefox",
					CreatedAt:      1000,
					UpdatedAt:      1000,
				},
			},
			DevicePushTokens: []api.DevicePushToken{
				{
					DeviceID:   "dev-1",
					AccountID:  "acct-1",
					Platform:   api.PlatformIOS,
					Token:      "secret-device-token-must-not-export",
					DeviceName: "iPhone",
					CreatedAt:  1000,
					UpdatedAt:  1000,
				},
			},
			DigestState: &api.DigestState{
				AccountID:           "acct-1",
				LastDigestAt:        2000,
				LastDigestLocalDate: "2026-12-06",
				LastDigestCount:     3,
				UpdatedAt:           2000,
			},
		},
	}

	exp := contributions.NewExportSource(st)
	if exp.ID != "notifications" || exp.Filename != "notifications-export.json" {
		t.Fatalf("unexpected export source metadata: %+v", exp)
	}
	raw, err := exp.Export(t.Context(), "acct-1")
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	if strings.Contains(string(raw), "secret-p256dh") || strings.Contains(string(raw), "secret-auth") || strings.Contains(string(raw), "secret-device-token") {
		t.Fatalf("export leaked raw push credentials: %s", raw)
	}

	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal export JSON: %v", err)
	}
	if _, ok := decoded["notifications"]; !ok {
		t.Fatalf("missing notifications key in export: %s", raw)
	}
	if _, ok := decoded["settings"]; !ok {
		t.Fatalf("missing settings key in export: %s", raw)
	}
	if _, ok := decoded["digestState"]; !ok {
		t.Fatalf("missing digestState key in export: %s", raw)
	}

	hook := contributions.NewCleanupHook(st)
	if hook.ID != "notifications" {
		t.Fatalf("unexpected cleanup hook ID: %q", hook.ID)
	}
	if err := hook.AnonymizeAccount(t.Context(), "acct-1"); err != nil {
		t.Fatalf("AnonymizeAccount: %v", err)
	}
	if len(st.cleaned) != 1 || st.cleaned[0] != "acct-1" {
		t.Fatalf("expected CleanupAccountData(acct-1), got %+v", st.cleaned)
	}
}
