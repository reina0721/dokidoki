package mailcopy

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/maillocale"
)

func TestNormalizeLocale(t *testing.T) {
	for expected, inputs := range map[string][]string{
		"en":         {"en", "en-US", " en_GB ", "en-AU", "en-CA", "ii"},
		"zh-Hans-CN": {"zh", "cn", "ch", "chs", "zh-CN", "zh-SG", "zh-Hans", "zh-Hans-CN", "zh_Hans_SG", "EN-us", "", "es"},
		"zh-Hant-TW": {"tw", "cht", "zh-TW", "zh-HK", "zh-MO", "zh-Hant", "zh-Hant-TW", "zh_Hant_HK", "zh-Hant-MO"},
		"ja":         {"ja", "ja_JP"},
		"ko":         {"ko", "ko-KR"},
		"vi":         {"vi", "vi-VN"},
		"id":         {"id", "id-ID", "in", " in_ID "},
		"fr":         {"fr", "fr-FR", "fr-CA"},
		"yue":        {"yue", "yue-HK", "zh-YUE", "zh-yue"},
	} {
		for _, input := range inputs {
			if got := NormalizeLocale(input); got != expected {
				t.Errorf("NormalizeLocale(%q) = %q, want %q", input, got, expected)
			}
		}
	}
}

func TestVerificationEmails(t *testing.T) {
	// Keep the complete public renderings separate from the embedded translations and layout.
	data, err := os.ReadFile("testdata/verification-mail.golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var expected map[string]map[string]Email
	if err := json.Unmarshal(data, &expected); err != nil {
		t.Fatal(err)
	}
	if len(expected) != 9 {
		t.Fatalf("golden fixture has %d languages, want 9", len(expected))
	}
	catalog := New()
	if err := catalog.Validate(); err != nil {
		t.Fatal(err)
	}
	for language, messages := range expected {
		if len(messages) != 8 {
			t.Fatalf("%s golden fixture has %d scenarios, want 8", language, len(messages))
		}
		for scenario, want := range messages {
			t.Run(language+"/"+scenario, func(t *testing.T) {
				got, err := catalog.RenderVerificationEmail(language, scenario, "001239")
				if err != nil {
					t.Fatal(err)
				}
				for _, policy := range []struct {
					v2  bool
					ttl time.Duration
				}{{true, 30 * time.Minute}, {false, 75 * time.Millisecond}} {
					versioned, err := catalog.RenderMail(maillocale.Select(language), scenario, "001239", policy.ttl, policy.v2)
					if err != nil || versioned != want {
						t.Errorf("v2=%t ttl=%s differs from golden: %v", policy.v2, policy.ttl, err)
					}
				}
				if got.Subject != want.Subject {
					t.Errorf("subject = %q, want %q", got.Subject, want.Subject)
				}
				if got.HTML != want.HTML {
					t.Errorf("HTML = %q, want %q", got.HTML, want.HTML)
				}
			})
		}
	}
}

func TestVerificationEmailEscapesText(t *testing.T) {
	mail, err := New().RenderVerificationEmail("en-US", "SendLoginVerificationCode", "<b>01</b>")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(mail.HTML, "<b>01</b>") || !strings.Contains(mail.HTML, "&lt;b&gt;01&lt;/b&gt;") {
		t.Fatal("HTML did not escape the supplied code")
	}
	if _, err := New().RenderVerificationEmail("en", "unknown", "000000"); err == nil {
		t.Fatal("unknown email scenario was accepted")
	}
}

func TestEffectiveExpiryUsesLocaleUnitsAndExactDurations(t *testing.T) {
	const scenario = "SendLoginVerificationCode"
	catalog := New()
	for _, tc := range []struct {
		lang string
		ttl  time.Duration
		want string
	}{
		{"en", 75 * time.Millisecond, "This code expires in 75 milliseconds."},
		{"en", time.Minute, "This code expires in 1 minute."},
		{"en", 90 * time.Second, "This code expires in 90 seconds."},
		{"en", time.Nanosecond, "This code expires in 0.000001 milliseconds."},
		{"en", time.Millisecond, "This code expires in 1 millisecond."},
		{"en", time.Duration(1<<63 - 1), "This code expires in 9223372036854.775807 milliseconds."},
		{"fr", 1250 * time.Millisecond, "Ce code est valable 1250 millisecondes."},
		{"fr", 1500 * time.Microsecond, "Ce code est valable 1,5 milliseconde."},
		{"fr", 2 * time.Second, "Ce code est valable 2 secondes."},
		{"fr", time.Second, "Ce code est valable 1 seconde."},
		{"yue-HK", 125 * time.Millisecond, "呢個驗證碼喺 125 毫秒內有效"},
		{"zh-Hans-CN", 125 * time.Millisecond, "验证码 125 毫秒内有效"},
		{"zh-Hant-TW", 125 * time.Millisecond, "驗證碼在 125 毫秒內有效"},
		{"ja", 125 * time.Millisecond, "このコードの有効期限は125ミリ秒です。"},
		{"ko", 125 * time.Millisecond, "이 코드는 125밀리초 동안 유효합니다."},
		{"id", 125 * time.Millisecond, "Kode ini berlaku selama 125 milidetik."},
		{"vi", 125 * time.Millisecond, "Mã có hiệu lực trong 125 mili giây."},
	} {
		t.Run(tc.lang+"/"+tc.ttl.String(), func(t *testing.T) {
			legacy, err := catalog.RenderVerificationEmail(tc.lang, scenario, "<b>07</b>")
			if err != nil {
				t.Fatal(err)
			}
			got, err := catalog.RenderMail(maillocale.Select(tc.lang), scenario, "<b>07</b>", tc.ttl, true)
			if err != nil || got.Subject != legacy.Subject || !strings.Contains(got.HTML, tc.want) ||
				!strings.Contains(got.HTML, "&lt;b&gt;07&lt;/b&gt;") || strings.Contains(got.HTML, "<b>07</b>") {
				t.Fatalf("incorrect localized notice, subject or HTML escaping: %v; expected %q", err, tc.want)
			}
		})
	}
}
