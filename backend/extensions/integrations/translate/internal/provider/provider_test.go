package provider

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/translate"
)

func TestSandboxDeterministicTranslation(t *testing.T) {
	cfg, err := Load(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("Load default: %v", err)
	}
	adapter := New(cfg, nil, nil)

	res, err := adapter.Translate(t.Context(), translate.Request{
		Text:       "你好世界",
		TargetLang: "en",
	})
	if err != nil {
		t.Fatalf("Translate sandbox: %v", err)
	}
	if res.TranslatedText != "[en] 你好世界" || res.DetectedSourceLang != "zh" || res.Provider != DriverSandbox {
		t.Fatalf("unexpected sandbox result: %+v", res)
	}

	if _, err := adapter.Translate(t.Context(), translate.Request{Text: "hello"}); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("expected ErrInvalidRequest for missing targetLang, got %v", err)
	}
}

func TestLibreTranslateDriverMockHTTP(t *testing.T) {
	var gotPath string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"translatedText":   "Bonjour le monde",
			"detectedLanguage": map[string]any{"language": "en", "confidence": 99.0},
		})
	}))
	defer srv.Close()

	cfg, err := Load(t.Context(), configport.Values{
		"TRANSLATE_DRIVER":          "libretranslate",
		"TRANSLATE_ENDPOINT":        srv.URL,
		"TRANSLATE_API_KEY":         "lt-secret",
		"TRANSLATE_TIMEOUT_SECONDS": "5",
	})
	if err != nil {
		t.Fatalf("Load libretranslate: %v", err)
	}
	adapter := New(cfg, srv.Client(), nil)
	res, err := adapter.Translate(t.Context(), translate.Request{
		Text:       "Hello world",
		TargetLang: "fr",
	})
	if err != nil {
		t.Fatalf("Translate libretranslate: %v", err)
	}
	if gotPath != "/translate" || gotBody["source"] != "auto" || gotBody["target"] != "fr" || gotBody["api_key"] != "lt-secret" {
		t.Fatalf("unexpected libretranslate request: path=%q body=%+v", gotPath, gotBody)
	}
	if res.TranslatedText != "Bonjour le monde" || res.DetectedSourceLang != "en" || res.Provider != DriverLibreTranslate {
		t.Fatalf("unexpected libretranslate result: %+v", res)
	}
}

func TestOpenAICompatDriverMockHTTP(t *testing.T) {
	var gotPath, gotAuth string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"role": "assistant", "content": "  こんにちは世界  "}},
			},
		})
	}))
	defer srv.Close()

	cfg, err := Load(t.Context(), configport.Values{
		"TRANSLATE_DRIVER":          "openai_compat",
		"TRANSLATE_ENDPOINT":        srv.URL + "/v1",
		"TRANSLATE_API_KEY":         "sk-test",
		"TRANSLATE_MODEL":           "qwen-translate",
		"TRANSLATE_TIMEOUT_SECONDS": "10",
	})
	if err != nil {
		t.Fatalf("Load openai_compat: %v", err)
	}
	adapter := New(cfg, srv.Client(), nil)
	res, err := adapter.Translate(t.Context(), translate.Request{
		Text:       "Hello world",
		SourceLang: "en",
		TargetLang: "ja",
	})
	if err != nil {
		t.Fatalf("Translate openai_compat: %v", err)
	}
	if gotPath != "/v1/chat/completions" || gotAuth != "Bearer sk-test" || gotBody["model"] != "qwen-translate" {
		t.Fatalf("unexpected openai_compat request: path=%q auth=%q body=%+v", gotPath, gotAuth, gotBody)
	}
	if res.TranslatedText != "こんにちは世界" || res.DetectedSourceLang != "en" || res.Provider != DriverOpenAICompat {
		t.Fatalf("unexpected openai_compat result: %+v", res)
	}

	// Missing HTTP client returns clean error.
	noClient := New(cfg, nil, nil)
	if _, err := noClient.Translate(t.Context(), translate.Request{Text: "hi", TargetLang: "ja"}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable when client nil, got %v", err)
	}

	// Invalid config field rejected.
	if _, err := Load(t.Context(), configport.Values{"TRANSLATE_TIMEOUT_SECONDS": "0"}); err == nil || !strings.Contains(err.Error(), "TRANSLATE_TIMEOUT_SECONDS") {
		t.Fatalf("expected invalid timeout error, got %v", err)
	}
}
