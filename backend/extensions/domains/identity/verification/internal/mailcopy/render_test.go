package mailcopy

import (
	"strings"
	"testing"
)

func TestNormalizeLocale(t *testing.T) {
	for input, expected := range map[string]string{
		" en_GB ": "en", "ii": "en", "zh_Hans_SG": "zh-Hans-CN", "cht": "zh-Hant-TW",
		"zh_Hant_HK": "zh-Hant-TW", "ja_JP": "ja", "ko-KR": "ko", "vi-VN": "vi",
		" in_ID ": "id", "fr-CA": "fr", "zh-YUE": "yue", "yue-HK": "yue",
		"EN-us": "zh-Hans-CN", "": "zh-Hans-CN", "es": "zh-Hans-CN",
	} {
		if got := NormalizeLocale(input); got != expected {
			t.Errorf("NormalizeLocale(%q) = %q, want %q", input, got, expected)
		}
	}
}

func TestVerificationEmails(t *testing.T) {
	if err := New().Validate(); err != nil {
		t.Fatal(err)
	}
	for _, lang := range locales {
		subjects := make(map[string]bool)
		for _, scenario := range scenarios {
			mail, err := New().RenderVerificationEmail(lang, scenario, "001239")
			if err != nil {
				t.Fatalf("%s %s: %v", lang, scenario, err)
			}
			if !strings.HasPrefix(mail.Subject, "DokiDoki · ") || subjects[mail.Subject] {
				t.Errorf("%s %s: unexpected subject %q", lang, scenario, mail.Subject)
			}
			subjects[mail.Subject] = true
			if !strings.Contains(mail.HTML, `lang="`+lang+`"`) || !strings.Contains(mail.HTML, ">001239<") {
				t.Errorf("%s %s: missing locale or code", lang, scenario)
			}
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
