package codec_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles/internal/codec"
)

func TestParseAndConvertSRTASSWebVTTAndXSSSanitization(t *testing.T) {
	t.Run("SRT with UTF-8 BOM and XSS payloads sanitized to clean WebVTT", func(t *testing.T) {
		rawSRT := "\xEF\xBB\xBF1\r\n00:00:01,000 --> 00:00:04,500\r\nHello <script>alert(1)</script>World!\r\n\r\n2\r\n00:00:05,000 --> 00:00:08,000\r\nClick <img src=x onerror=alert(1)><b onclick=\"evil()\">here</b> javascript:alert(2)\r\n"
		res, err := codec.ParseAndConvert("srt", []byte(rawSRT))
		if err != nil {
			t.Fatalf("ParseAndConvert SRT failed: %v", err)
		}
		if res.Format != api.FormatSRT || res.CueCount != 2 {
			t.Fatalf("unexpected SRT result: format=%q cues=%d", res.Format, res.CueCount)
		}
		vtt := string(res.VTTBytes)
		if !strings.HasPrefix(vtt, "WEBVTT") {
			t.Fatalf("missing WEBVTT header:\n%s", vtt)
		}
		if !strings.Contains(vtt, "Hello World!") || !strings.Contains(vtt, "here") {
			t.Fatalf("expected sanitized cue text preserved:\n%s", vtt)
		}
		for _, forbidden := range []string{"<script", "alert(", "<img", "onerror", "onclick", "javascript:"} {
			if strings.Contains(strings.ToLower(vtt), forbidden) {
				t.Fatalf("XSS payload %q leaked into WebVTT:\n%s", forbidden, vtt)
			}
		}
	})

	t.Run("ASS preserves raw ASS bytes and converts to sanitized WebVTT", func(t *testing.T) {
		rawASS := strings.Join([]string{
			"[Script Info]",
			"ScriptType: v4.00+",
			"PlayResX: 1920",
			"PlayResY: 1080",
			"",
			"[V4+ Styles]",
			"Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding",
			"Style: Default,Arial,48,&H00FFFFFF,&H000000FF,&H00000000,&H00000000,0,0,0,0,100,100,0,0,1,2,2,2,10,10,10,1",
			"",
			"[Events]",
			"Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text",
			`Dialogue: 0,0:00:01.00,0:00:03.50,Default,,0,0,0,,{\pos(960,540)}Welcome <script>steal()</script>to DokiDoki`,
			`Dialogue: 0,0:00:04.00,0:00:06.00,Default,,0,0,0,,Second line <iframe src="https://evil.test"></iframe>clean`,
		}, "\n")
		res, err := codec.ParseAndConvert("ass", []byte(rawASS))
		if err != nil {
			t.Fatalf("ParseAndConvert ASS failed: %v", err)
		}
		if res.Format != api.FormatASS || res.CueCount != 2 {
			t.Fatalf("unexpected ASS result: format=%q cues=%d", res.Format, res.CueCount)
		}
		if !bytes.Contains(res.RawBytes, []byte("[V4+ Styles]")) || !bytes.Contains(res.RawBytes, []byte(`{\pos(960,540)}`)) {
			t.Fatal("expected original ASS styling preserved in RawBytes")
		}
		vtt := string(res.VTTBytes)
		if !strings.HasPrefix(vtt, "WEBVTT") || !strings.Contains(vtt, "Welcome to DokiDoki") || !strings.Contains(vtt, "Second line clean") {
			t.Fatalf("unexpected converted WebVTT from ASS:\n%s", vtt)
		}
		if strings.Contains(strings.ToLower(vtt), "<script") || strings.Contains(strings.ToLower(vtt), "<iframe") {
			t.Fatalf("XSS leaked into converted WebVTT:\n%s", vtt)
		}
	})

	t.Run("WebVTT parses and strips nested obfuscated script tags", func(t *testing.T) {
		rawVTT := "WEBVTT\n\n00:00:00.500 --> 00:00:02.000\nSafe <scr<script>x</script>ipt>evil()</script> line\n"
		res, err := codec.ParseAndConvert("vtt", []byte(rawVTT))
		if err != nil {
			t.Fatalf("ParseAndConvert VTT failed: %v", err)
		}
		if res.Format != api.FormatVTT || res.CueCount != 1 {
			t.Fatalf("unexpected VTT result: format=%q cues=%d", res.Format, res.CueCount)
		}
		vtt := string(res.VTTBytes)
		if strings.Contains(strings.ToLower(vtt), "script") || strings.Contains(strings.ToLower(vtt), "evil(") {
			t.Fatalf("obfuscated script survived sanitization:\n%s", vtt)
		}
		if !strings.Contains(vtt, "Safe") {
			t.Fatalf("expected safe cue text preserved:\n%s", vtt)
		}
	})

	t.Run("rejects invalid UTF-8, >5MiB, empty/script-only, and malformed payloads", func(t *testing.T) {
		if _, err := codec.ParseAndConvert("srt", []byte{0xff, 0xfe, 0xfd}); !errors.Is(err, codec.ErrInvalidUTF8) {
			t.Fatalf("expected ErrInvalidUTF8, got %v", err)
		}
		oversized := bytes.Repeat([]byte("a"), codec.MaxBytes+1)
		if _, err := codec.ParseAndConvert("vtt", oversized); !errors.Is(err, codec.ErrTooLarge) {
			t.Fatalf("expected ErrTooLarge, got %v", err)
		}
		if _, err := codec.ParseAndConvert("vtt", []byte("WEBVTT\n\n")); !errors.Is(err, codec.ErrEmptyTrack) {
			t.Fatalf("expected ErrEmptyTrack on empty VTT, got %v", err)
		}
		scriptOnly := "WEBVTT\n\n00:00:01.000 --> 00:00:02.000\n<script>alert(1)</script>\n"
		if _, err := codec.ParseAndConvert("vtt", []byte(scriptOnly)); !errors.Is(err, codec.ErrEmptyTrack) {
			t.Fatalf("expected ErrEmptyTrack when cue only held XSS, got %v", err)
		}
		if _, err := codec.ParseAndConvert("vtt", []byte("NOT A WEBVTT FILE")); !errors.Is(err, codec.ErrMalformed) {
			t.Fatalf("expected ErrMalformed on invalid VTT header, got %v", err)
		}
		if _, err := codec.ParseAndConvert("ass", []byte("plain text without events")); !errors.Is(err, codec.ErrMalformed) {
			t.Fatalf("expected ErrMalformed on invalid ASS, got %v", err)
		}
		if _, err := codec.ParseAndConvert("ttml", []byte("<tt/>")); !errors.Is(err, codec.ErrUnsupportedFormat) {
			t.Fatalf("expected ErrUnsupportedFormat, got %v", err)
		}
	})

	t.Run("ValidLanguage validates BCP-47 tags", func(t *testing.T) {
		for _, good := range []string{"en", "en-US", "zh-Hans", "zh-Hant", "ja", "ko", "yue-Hant-HK"} {
			if !codec.ValidLanguage(good) {
				t.Errorf("expected ValidLanguage(%q) == true", good)
			}
		}
		for _, bad := range []string{"", "x", "english-too-long-tag", "en US", "../etc"} {
			if codec.ValidLanguage(bad) {
				t.Errorf("expected ValidLanguage(%q) == false", bad)
			}
		}
	})
}
