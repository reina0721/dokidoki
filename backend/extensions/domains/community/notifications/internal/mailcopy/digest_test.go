package mailcopy

import (
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/api"
)

func TestResolveLocaleNormalizationAndFallback(t *testing.T) {
	cases := []struct {
		in   []string
		want string
	}{
		{[]string{"zh-CN"}, "zh-Hans"},
		{[]string{"zh_TW"}, "zh-Hant"},
		{[]string{"ja-JP"}, "ja"},
		{[]string{"ko-KR"}, "ko"},
		{[]string{"en-US"}, "en"},
		{[]string{"fr-FR", "ja"}, "ja"},
		{[]string{"de-DE"}, "en"},
		{nil, "en"},
	}
	for _, tc := range cases {
		if got := ResolveLocale(tc.in...); got != tc.want {
			t.Errorf("ResolveLocale(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestRenderDigestAllFiveLocalesTimezoneAndEscaping(t *testing.T) {
	ts := time.Date(2026, 12, 7, 0, 30, 0, 0, time.UTC).UnixMilli() // 09:30 Asia/Tokyo
	items := []api.Notification{
		{
			NotificationID: "n-1",
			Category:       api.CategoryInteraction,
			EventType:      api.EventLike,
			Title:          "New likes on <script>alert(1)</script>",
			Summary:        "Popular video",
			LinkPath:       "/video/123",
			ActorCount:     7,
			UpdatedAt:      ts,
		},
		{
			NotificationID: "n-2",
			Category:       api.CategoryReply,
			EventType:      api.EventCommentReply,
			Title:          "Alice replied to your comment",
			Summary:        "Great breakdown!",
			LinkPath:       "/video/123#comment-9",
			ActorCount:     1,
			UpdatedAt:      ts,
		},
	}

	checks := []struct {
		locale      string
		tz          string
		wantSubject string
		wantTime    string
	}{
		{"en", "UTC", "(2 new)", "00:30 UTC"},
		{"zh-Hans", "Asia/Shanghai", "2 条新消息", "08:30 CST"},
		{"zh-Hant", "Asia/Taipei", "2 則新訊息", "08:30 CST"},
		{"ja", "Asia/Tokyo", "新着 2 件", "09:30 JST"},
		{"ko", "Asia/Seoul", "새 알림 2건", "09:30 KST"},
	}

	for _, tc := range checks {
		got := RenderDigest(tc.locale, tc.tz, items)
		if got.Locale != tc.locale {
			t.Fatalf("locale=%s: got locale %q", tc.locale, got.Locale)
		}
		if !strings.Contains(got.Subject, tc.wantSubject) {
			t.Errorf("locale=%s: subject %q missing %q", tc.locale, got.Subject, tc.wantSubject)
		}
		if !strings.Contains(got.Text, tc.wantTime) || !strings.Contains(got.HTML, tc.wantTime) {
			t.Errorf("locale=%s: rendered digest missing localized timestamp %q", tc.locale, tc.wantTime)
		}
		if strings.Contains(got.HTML, "<script>") {
			t.Errorf("locale=%s: unescaped script tag in HTML output", tc.locale)
		}
		if !strings.Contains(got.HTML, "&lt;script&gt;") {
			t.Errorf("locale=%s: expected HTML-escaped title", tc.locale)
		}
		if !strings.Contains(got.Text, "7") {
			t.Errorf("locale=%s: expected folded actorCount 7 in text output", tc.locale)
		}
	}

	empty := RenderDigest("en", "Invalid/Zone", nil)
	if !strings.Contains(empty.Text, "no new unread notifications") || !strings.Contains(empty.HTML, "UTC") {
		t.Fatalf("unexpected empty digest fallback: %+v", empty)
	}
}
