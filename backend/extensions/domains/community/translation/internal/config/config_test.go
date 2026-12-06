package config_test

import (
	"context"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/translation/internal/config"
)

type stubReader struct {
	raw   []byte
	found bool
	err   error
}

func (s stubReader) GetRaw(_ context.Context, _ string) ([]byte, int64, bool, error) {
	return s.raw, 1, s.found, s.err
}

func TestLoadDefaultsAndOverrides(t *testing.T) {
	def := config.Load(t.Context(), nil)
	if !def.Enabled || def.MaxTextLength != 4000 || def.CacheTTLSeconds != 604800 || def.DailyUserQuota != 100 || def.DailyGuestQuota != 20 {
		t.Fatalf("unexpected defaults: %+v", def)
	}
	wantLangs := []string{"en", "zh-Hans", "zh-Hant", "ja", "ko", "fr", "de", "es", "id", "vi"}
	if !slices.Equal(def.SupportedLanguageList(), wantLangs) {
		t.Fatalf("default languages = %v, want %v", def.SupportedLanguageList(), wantLangs)
	}

	raw := []byte(`{"enabled":false,"maxTextLength":12000,"cacheTTLSeconds":3600,"dailyUserQuota":500,"dailyGuestQuota":0,"supportedLanguages":"EN, zh_TW, ja, invalid_tag, ja"}`)
	got := config.Load(t.Context(), stubReader{raw: raw, found: true})
	if got.Enabled {
		t.Fatal("expected enabled=false override to be preserved")
	}
	if got.MaxTextLength != 12000 || got.CacheTTLSeconds != 3600 || got.DailyUserQuota != 500 || got.DailyGuestQuota != 0 {
		t.Fatalf("unexpected overrides: %+v", got)
	}
	if !slices.Equal(got.SupportedLanguageList(), []string{"en", "zh-Hant", "ja"}) {
		t.Fatalf("normalized languages = %v, want [en zh-Hant ja]", got.SupportedLanguageList())
	}
}

func TestClampOutOfRange(t *testing.T) {
	raw := []byte(`{"maxTextLength":999999,"cacheTTLSeconds":5,"dailyUserQuota":-10,"dailyGuestQuota":99999,"supportedLanguages":"  , ??? "}`)
	got := config.Load(t.Context(), stubReader{raw: raw, found: true})
	if got.MaxTextLength != config.MaxMaxTextLength {
		t.Fatalf("maxTextLength = %d, want %d", got.MaxTextLength, config.MaxMaxTextLength)
	}
	if got.CacheTTLSeconds != config.DefaultCacheTTLSeconds {
		t.Fatalf("cacheTTLSeconds = %d, want %d", got.CacheTTLSeconds, config.DefaultCacheTTLSeconds)
	}
	if got.DailyUserQuota != config.DefaultDailyUserQuota {
		t.Fatalf("dailyUserQuota = %d, want %d", got.DailyUserQuota, config.DefaultDailyUserQuota)
	}
	if got.DailyGuestQuota != config.MaxDailyGuestQuota {
		t.Fatalf("dailyGuestQuota = %d, want %d", got.DailyGuestQuota, config.MaxDailyGuestQuota)
	}
	if got.SupportedLanguages != config.DefaultSupportedLanguages {
		t.Fatalf("supportedLanguages = %q, want default", got.SupportedLanguages)
	}
}

func TestSchemaSpecFields(t *testing.T) {
	spec := config.SchemaSpec()
	if spec.Namespace != "translation" || spec.Owner != "domains.translation" {
		t.Fatalf("unexpected schema metadata: %+v", spec)
	}
	if len(spec.Fields) != 6 {
		t.Fatalf("expected 6 schema fields, got %d", len(spec.Fields))
	}
}
