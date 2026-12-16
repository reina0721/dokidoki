package ffmpeg_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	mediaprocport "github.com/reina0721/dokidoki/backend/contracts/infra/mediaproc"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/mediaproc/internal/ffmpeg"
)

const stderrFloodEnv = "DOKIDOKI_TEST_FFMPEG_STDERR_FLOOD"

func TestMain(m *testing.M) {
	if os.Getenv(stderrFloodEnv) == "1" {
		// Emit 512 KiB of noisy warning lines followed by a distinctive tail marker and exit non-zero.
		chunk := bytes.Repeat([]byte("corrupt packet warning line padding 0123456789abcdef\n"), 200)
		for range 52 {
			_, _ = os.Stderr.Write(chunk)
		}
		_, _ = os.Stderr.WriteString("FINAL_TAIL_DIAGNOSTIC_MARKER\n")
		os.Exit(1)
	}
	os.Exit(m.Run())
}

func TestProtocolWhitelistKeyframeAlignmentAnd5994FPSTierSelection(t *testing.T) {
	probeArgs := ffmpeg.BuildProbeArgs("/tmp/local.mp4")
	pwIdx := slices.Index(probeArgs, "-protocol_whitelist")
	inIdx := slices.Index(probeArgs, "/tmp/local.mp4")
	if pwIdx < 0 || pwIdx+1 >= len(probeArgs) || probeArgs[pwIdx+1] != "file,pipe" || pwIdx >= inIdx {
		t.Fatalf("BuildProbeArgs missing pre-input -protocol_whitelist file,pipe: %v", probeArgs)
	}

	// 59.94fps (60000/1001) 4K source must keep 1080p (30fps) AND 1080p60 (60fps) AND 2160p60 (60fps).
	src5994 := mediaprocport.MediaInfo{
		Video: &mediaprocport.VideoStreamInfo{
			Codec:  "h264",
			Width:  3840,
			Height: 2160,
			FPS:    60000.0 / 1001.0, // 59.94005994...
		},
	}
	ladder := []mediaprocport.RenditionSpec{
		{Name: "720p", Width: 1280, Height: 720, MaxFPS: 30, VideoKbps: 2800, Codec: "h264"},
		{Name: "1080p", Width: 1920, Height: 1080, MaxFPS: 30, VideoKbps: 5000, Codec: "h264"},
		{Name: "1080p60", Width: 1920, Height: 1080, MaxFPS: 60, VideoKbps: 6500, Codec: "h264"},
		{Name: "2160p60", Width: 3840, Height: 2160, MaxFPS: 60, VideoKbps: 22000, Codec: "h264"},
	}
	filtered := ffmpeg.FilterRenditions(src5994, ladder, false)
	if len(filtered) != 4 {
		t.Fatalf("expected all 4 tiers selected for 4K 59.94fps source, got %+v", filtered)
	}
	if filtered[2].Name != "1080p60" || filtered[2].MaxFPS != 60 || filtered[3].Name != "2160p60" || filtered[3].MaxFPS != 60 {
		t.Fatalf("expected 60fps nominal tier ceiling preserved on 59.94fps source, got %+v", filtered)
	}

	// Verify 30fps tier downsampled from 59.94fps uses exact NTSC 30000/1001 timebase + wall-clock 4s keyframe alignment.
	args30 := ffmpeg.BuildVideoEncodeArgs("/tmp/in.mp4", filtered[1], src5994, false, 2, "libx264", "/tmp/seg_%03d.m4s", "/tmp/playlist.m3u8")
	joined30 := strings.Join(args30, " ")
	for _, want := range []string{
		"-protocol_whitelist file,pipe -i /tmp/in.mp4",
		"fps=30000/1001",
		"-sc_threshold 0",
		"-force_key_frames expr:gte(t,n_forced*4)",
	} {
		if !strings.Contains(joined30, want) {
			t.Errorf("30fps encode args from 59.94fps source missing %q:\n%s", want, joined30)
		}
	}

	// Verify 60fps tier from 59.94fps source keeps native 59.94fps without redundant fps filter + has 4s forced keyframes.
	args60 := ffmpeg.BuildVideoEncodeArgs("/tmp/in.mp4", filtered[2], src5994, false, 2, "libx265", "/tmp/seg_%03d.m4s", "/tmp/playlist.m3u8")
	joined60 := strings.Join(args60, " ")
	if strings.Contains(joined60, "fps=") {
		t.Errorf("60fps tier on 59.94fps source should keep native 60000/1001 rate without fps filter:\n%s", joined60)
	}
	for _, want := range []string{
		"-protocol_whitelist file,pipe -i /tmp/in.mp4",
		"-sc_threshold 0",
		"-force_key_frames expr:gte(t,n_forced*4)",
	} {
		if !strings.Contains(joined60, want) {
			t.Errorf("60fps encode args missing %q:\n%s", want, joined60)
		}
	}
}

func TestProbeRejectsOversizedDimensionsDurationAnd128TrackAudioBombs(t *testing.T) {
	// 1. Valid 8K (7680x4320), 2h, 8-track input succeeds.
	validStreams := []map[string]any{
		{"index": 0, "codec_type": "video", "codec_name": "hevc", "width": 7680, "height": 4320, "avg_frame_rate": "60/1"},
	}
	for i := 1; i <= 8; i++ {
		validStreams = append(validStreams, map[string]any{
			"index": i, "codec_type": "audio", "codec_name": "aac", "channels": 2, "sample_rate": "48000",
		})
	}
	validJSON, _ := json.Marshal(map[string]any{
		"format":  map[string]any{"format_name": "matroska", "duration": "7200.0"},
		"streams": validStreams,
	})
	if _, err := ffmpeg.ParseProbeJSON(validJSON); err != nil {
		t.Fatalf("expected valid 8K 8-audio media to pass, got %v", err)
	}

	// 2. Dimensions > 7680x4320 rejected with ErrInvalidMedia.
	for _, dims := range [][2]int{{7682, 4320}, {3840, 4322}, {15360, 8640}} {
		raw, _ := json.Marshal(map[string]any{
			"format": map[string]any{"format_name": "mp4", "duration": "10.0"},
			"streams": []map[string]any{
				{"index": 0, "codec_type": "video", "codec_name": "h264", "width": dims[0], "height": dims[1], "avg_frame_rate": "30/1"},
			},
		})
		if _, err := ffmpeg.ParseProbeJSON(raw); !errors.Is(err, mediaprocport.ErrInvalidMedia) {
			t.Fatalf("dimensions %dx%d expected ErrInvalidMedia, got %v", dims[0], dims[1], err)
		}
	}

	// 3. Duration > 24h (86400s) rejected with ErrInvalidMedia.
	longRaw, _ := json.Marshal(map[string]any{
		"format": map[string]any{"format_name": "mp4", "duration": "90000.0"},
		"streams": []map[string]any{
			{"index": 0, "codec_type": "video", "codec_name": "h264", "width": 1920, "height": 1080, "avg_frame_rate": "30/1"},
		},
	})
	if _, err := ffmpeg.ParseProbeJSON(longRaw); !errors.Is(err, mediaprocport.ErrInvalidMedia) {
		t.Fatalf("25h duration expected ErrInvalidMedia, got %v", err)
	}

	// 4. 9-track audio & 128-track MKV bomb rejected before spawning transcode subprocesses.
	for _, trackCount := range []int{9, 128} {
		streams := []map[string]any{
			{"index": 0, "codec_type": "video", "codec_name": "h264", "width": 1920, "height": 1080, "avg_frame_rate": "30/1"},
		}
		for i := 1; i <= trackCount; i++ {
			streams = append(streams, map[string]any{
				"index": i, "codec_type": "audio", "codec_name": "aac", "channels": 2, "sample_rate": "48000",
			})
		}
		bombRaw, _ := json.Marshal(map[string]any{
			"format":  map[string]any{"format_name": "matroska", "duration": "30.0"},
			"streams": streams,
		})
		if _, err := ffmpeg.ParseProbeJSON(bombRaw); !errors.Is(err, mediaprocport.ErrInvalidMedia) {
			t.Fatalf("%d-track audio bomb expected ErrInvalidMedia, got %v", trackCount, err)
		}
	}
}

func TestTailBufferAndSubprocessStderrBoundedAt64KiB(t *testing.T) {
	tb := ffmpeg.NewTailBuffer(ffmpeg.MaxStderrBytes)
	var expected bytes.Buffer
	for i := range 4000 {
		line := fmt.Sprintf("frame-warning-%05d-abcdefghijklmnopqrstuvwxyz0123456789\n", i)
		n, err := tb.Write([]byte(line))
		if err != nil || n != len(line) {
			t.Fatalf("TailBuffer.Write: n=%d err=%v", n, err)
		}
		expected.WriteString(line)
	}
	got := tb.Bytes()
	if len(got) != ffmpeg.MaxStderrBytes {
		t.Fatalf("TailBuffer len = %d, want exact cap %d", len(got), ffmpeg.MaxStderrBytes)
	}
	all := expected.Bytes()
	if !bytes.Equal(got, all[len(all)-ffmpeg.MaxStderrBytes:]) {
		t.Fatal("TailBuffer did not preserve exact trailing 64 KiB bytes")
	}

	// End-to-end subprocess stderr flood check using test binary fixture.
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(stderrFloodEnv, "1")
	eng := ffmpeg.New(exe, exe, 1)
	_, err = eng.Probe(t.Context(), "/tmp/flood.bin")
	if !errors.Is(err, mediaprocport.ErrInvalidMedia) || !strings.Contains(err.Error(), "FINAL_TAIL_DIAGNOSTIC_MARKER") {
		t.Fatalf("expected bounded stderr error preserving tail marker, got %v", err)
	}
}
