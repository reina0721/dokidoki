package speechasr_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/speechasr"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
)

type recordingSection struct {
	keys   []string
	values map[string]string
}

func (s *recordingSection) Lookup(key string) (string, bool) {
	s.keys = append(s.keys, key)
	v, ok := s.values[key]
	return v, ok
}

func TestLoadSettingsScopedAndValidated(t *testing.T) {
	wantKeys := []string{
		"ASR_DRIVER",
		"ASR_HTTP_ENDPOINT",
		"ASR_HTTP_API_KEY",
		"ASR_MODEL",
		"ASR_CLI_BIN",
		"ASR_CLI_MODEL_PATH",
		"ASR_DEPENDENCY_POLICY",
	}

	sec := &recordingSection{}
	cfg, err := speechasr.Load(t.Context(), sec)
	if err != nil {
		t.Fatalf("Load defaults failed: %v", err)
	}
	if !slices.Equal(sec.keys, wantKeys) {
		t.Fatalf("looked up keys = %v, want %v", sec.keys, wantKeys)
	}
	if cfg.Driver != "disabled" {
		t.Fatalf("default driver = %q, want disabled", cfg.Driver)
	}

	custom, err := speechasr.Load(t.Context(), configport.Values{
		"ASR_DRIVER":            "http",
		"ASR_HTTP_ENDPOINT":     "https://asr.example/v1/audio/transcriptions",
		"ASR_HTTP_API_KEY":      "sk-test",
		"ASR_MODEL":             "whisper-large-v3",
		"ASR_CLI_BIN":           "/usr/local/bin/whisper",
		"ASR_CLI_MODEL_PATH":    "/models/ggml-base.bin",
		"ASR_DEPENDENCY_POLICY": `{"timeout":"10s","maxInFlight":4}`,
	})
	if err != nil {
		t.Fatalf("Load custom failed: %v", err)
	}
	if custom.Driver != "http" || custom.Model != "whisper-large-v3" || custom.Budget.MaxInFlight != 4 {
		t.Fatalf("unexpected custom config: %+v", custom)
	}

	_, err = speechasr.Load(t.Context(), configport.Values{"ASR_DRIVER": "unknown"})
	var fieldErr *configport.FieldError
	if !errors.As(err, &fieldErr) || fieldErr.Field != "ASR_DRIVER" {
		t.Fatalf("expected FieldError(ASR_DRIVER), got %v", err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := speechasr.Load(ctx, configport.Values{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestBindLeavesBorrowedClientUnmodifiedAndValidatesManifest(t *testing.T) {
	borrowed := &http.Client{}
	transcriber, err := speechasr.Bind(speechasr.Inputs{
		Settings: speechasr.Settings{
			Driver:       "http",
			HTTPEndpoint: "https://asr.example/v1/audio/transcriptions",
		},
		Client: borrowed,
	})
	if err != nil || transcriber == nil {
		t.Fatalf("Bind failed: transcriber=%v err=%v", transcriber, err)
	}
	if borrowed.Transport != nil || borrowed.Timeout != 0 || borrowed.Jar != nil || borrowed.CheckRedirect != nil {
		t.Fatal("Bind mutated caller-owned http.Client")
	}

	var m spi.Manifest
	if err := manifestfile.Read("extension.json", &m); err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	if m.Format != spi.NamedFormat || m.ID != "integrations.speechasr" || len(m.Units) != 1 {
		t.Fatalf("unexpected manifest header: %+v", m)
	}
	if err := m.Units[0].ValidateBindings(m.Format); err != nil {
		t.Fatalf("ValidateBindings failed: %v", err)
	}
}
