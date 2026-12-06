package mediaproc_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/mediaproc"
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

func TestLoadSettingsDefaultsAndValidation(t *testing.T) {
	wantKeys := []string{
		"MEDIAPROC_FFMPEG_BIN",
		"MEDIAPROC_FFPROBE_BIN",
		"MEDIAPROC_MAX_PIXELS",
		"MEDIAPROC_THREADS",
	}

	sec := &recordingSection{}
	cfg, err := mediaproc.Load(t.Context(), sec)
	if err != nil {
		t.Fatalf("Load defaults failed: %v", err)
	}
	if !slices.Equal(sec.keys, wantKeys) {
		t.Fatalf("looked up keys = %v, want %v", sec.keys, wantKeys)
	}
	if cfg.FFmpegBin != "ffmpeg" || cfg.FFprobeBin != "ffprobe" || cfg.MaxPixels != 67108864 || cfg.Threads != 0 {
		t.Fatalf("unexpected default settings: %+v", cfg)
	}

	custom := configport.Values{
		"MEDIAPROC_FFMPEG_BIN":  " /usr/bin/ffmpeg ",
		"MEDIAPROC_FFPROBE_BIN": " /usr/bin/ffprobe ",
		"MEDIAPROC_MAX_PIXELS":  "16777216",
		"MEDIAPROC_THREADS":     "4",
	}
	cfg, err = mediaproc.Load(t.Context(), custom)
	if err != nil {
		t.Fatalf("Load custom failed: %v", err)
	}
	if cfg.FFmpegBin != "/usr/bin/ffmpeg" || cfg.FFprobeBin != "/usr/bin/ffprobe" || cfg.MaxPixels != 16777216 || cfg.Threads != 4 {
		t.Fatalf("unexpected custom settings: %+v", cfg)
	}

	for _, tc := range []struct {
		name   string
		values configport.Values
		field  string
	}{
		{"negative max pixels", configport.Values{"MEDIAPROC_MAX_PIXELS": "-1"}, "MEDIAPROC_MAX_PIXELS"},
		{"non-numeric max pixels", configport.Values{"MEDIAPROC_MAX_PIXELS": "big"}, "MEDIAPROC_MAX_PIXELS"},
		{"negative threads", configport.Values{"MEDIAPROC_THREADS": "-2"}, "MEDIAPROC_THREADS"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := mediaproc.Load(t.Context(), tc.values)
			var fieldErr *configport.FieldError
			if !errors.As(err, &fieldErr) || fieldErr.Field != tc.field {
				t.Fatalf("got err %v, want FieldError(%s)", err, tc.field)
			}
		})
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := mediaproc.Load(ctx, configport.Values{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestBindAndManifestFormat2(t *testing.T) {
	proc, err := mediaproc.Bind(mediaproc.Inputs{Settings: mediaproc.Settings{}})
	if err != nil || proc == nil {
		t.Fatalf("Bind failed: proc=%v err=%v", proc, err)
	}

	var m spi.Manifest
	if err := manifestfile.Read("extension.json", &m); err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	if m.Format != spi.NamedFormat || m.ID != "integrations.mediaproc" || len(m.Units) != 1 {
		t.Fatalf("unexpected manifest header: %+v", m)
	}
	if err := m.Units[0].ValidateBindings(m.Format); err != nil {
		t.Fatalf("ValidateBindings failed: %v", err)
	}
}
