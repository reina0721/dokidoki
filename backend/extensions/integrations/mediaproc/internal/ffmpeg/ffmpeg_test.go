//go:build ffmpeg

package ffmpeg_test

import (
	"context"
	"encoding/xml"
	"image"
	_ "image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	mediaprocport "github.com/reina0721/dokidoki/backend/contracts/infra/mediaproc"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/mediaproc/internal/ffmpeg"
)

func requireFFmpeg(t *testing.T) (string, string) {
	t.Helper()
	ffmpegBin, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Fatal("ffmpeg not found in PATH")
	}
	ffprobeBin, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Fatal("ffprobe not found in PATH")
	}
	return ffmpegBin, ffprobeBin
}

func synthesizeDualAudioVideo(t *testing.T, ffmpegBin, dstPath string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), ffmpegBin,
		"-y",
		"-hide_banner",
		"-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc2=size=640x360:rate=30:duration=2",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=2",
		"-f", "lavfi", "-i", "sine=frequency=880:sample_rate=48000:duration=2",
		"-map", "0:v:0",
		"-map", "1:a:0",
		"-map", "2:a:0",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "96k",
		"-metadata:s:a:0", "language=eng",
		"-metadata:s:a:0", "title=English",
		"-metadata:s:a:0", "handler_name=English",
		"-metadata:s:a:1", "language=jpn",
		"-metadata:s:a:1", "title=Japanese",
		"-metadata:s:a:1", "handler_name=Japanese",
		"-shortest",
		dstPath,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("synthesize test video failed: %v\n%s", err, out)
	}
}

func synthesizeHDRVideo(t *testing.T, ffmpegBin, dstPath string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), ffmpegBin,
		"-y",
		"-hide_banner",
		"-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc2=size=320x180:rate=24:duration=1",
		"-vf", "setparams=color_primaries=bt2020:color_trc=smpte2084:colorspace=bt2020nc",
		"-c:v", "libx264", "-preset", "ultrafast",
		"-pix_fmt", "yuv420p10le",
		"-profile:v", "high10",
		"-color_primaries", "bt2020",
		"-color_trc", "smpte2084",
		"-colorspace", "bt2020nc",
		dstPath,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("synthesize HDR test video failed: %v\n%s", err, out)
	}
}

func TestEndToEndProbeTranscodeCoversSprites(t *testing.T) {
	ffmpegBin, ffprobeBin := requireFFmpeg(t)
	engine := ffmpeg.New(ffmpegBin, ffprobeBin, 2)

	tmp := t.TempDir()
	videoPath := filepath.Join(tmp, "sample.mp4")
	synthesizeDualAudioVideo(t, ffmpegBin, videoPath)

	t.Run("Probe parses video and dual audio streams", func(t *testing.T) {
		info, err := engine.Probe(t.Context(), videoPath)
		if err != nil {
			t.Fatalf("Probe failed: %v", err)
		}
		if info.Video == nil {
			t.Fatal("expected video stream info")
		}
		if info.Video.Width != 640 || info.Video.Height != 360 {
			t.Fatalf("got dimensions %dx%d, want 640x360", info.Video.Width, info.Video.Height)
		}
		if info.Video.Codec != "h264" || info.Video.IsHDR {
			t.Fatalf("unexpected video metadata: %+v", info.Video)
		}
		if info.Video.FPS < 29 || info.Video.FPS > 31 {
			t.Fatalf("unexpected FPS: %.2f", info.Video.FPS)
		}
		if info.Duration.Seconds() < 1.5 || info.Duration.Seconds() > 2.5 {
			t.Fatalf("unexpected duration: %v", info.Duration)
		}
		if len(info.Audio) != 2 {
			t.Fatalf("got %d audio streams, want 2: %+v", len(info.Audio), info.Audio)
		}
		if info.Audio[0].Language != "eng" || info.Audio[0].Title != "English" {
			t.Fatalf("unexpected audio[0]: %+v", info.Audio[0])
		}
		if info.Audio[1].Language != "jpn" || info.Audio[1].Title != "Japanese" {
			t.Fatalf("unexpected audio[1]: %+v", info.Audio[1])
		}
	})

	t.Run("TranscodeAdaptive emits CMAF HLS DASH EBU-R128 multi-audio and audio-only", func(t *testing.T) {
		outDir := filepath.Join(tmp, "adaptive")
		var stages []string
		var lastPct int
		res, err := engine.TranscodeAdaptive(t.Context(), mediaprocport.TranscodeRequest{
			InputPath: videoPath,
			OutputDir: outDir,
			Renditions: []mediaprocport.RenditionSpec{
				{Name: "240p", Width: 426, Height: 240, MaxFPS: 30, VideoKbps: 400, AudioKbps: 96, Codec: "h264"},
				{Name: "360p", Width: 640, Height: 360, MaxFPS: 30, VideoKbps: 800, AudioKbps: 128, Codec: "h264"},
				{Name: "720p", Width: 1280, Height: 720, MaxFPS: 30, VideoKbps: 2500, AudioKbps: 128, Codec: "h264"},
				{Name: "1080p60", Width: 1920, Height: 1080, MaxFPS: 60, VideoKbps: 5000, AudioKbps: 128, Codec: "h264"},
			},
			NormalizeLoudness: true,
			EmitAudioOnly:     true,
			PreserveHDR:       false,
			EmitHLS:           true,
			EmitDASH:          true,
		}, func(_ context.Context, pct int, stage string) {
			if pct < lastPct {
				t.Errorf("progress went backwards: %d -> %d (%s)", lastPct, pct, stage)
			}
			lastPct = pct
			stages = append(stages, stage)
		})
		if err != nil {
			t.Fatalf("TranscodeAdaptive failed: %v", err)
		}

		// Verify no upscaling beyond source 360p.
		if len(res.Renditions) != 2 {
			t.Fatalf("expected 2 non-upscaled renditions (240p, 360p), got %+v", res.Renditions)
		}
		if res.Renditions[0].Height != 240 || res.Renditions[1].Height != 360 {
			t.Fatalf("unexpected rendition heights: %+v", res.Renditions)
		}
		if !res.LoudnessApplied {
			t.Fatal("expected LoudnessApplied=true")
		}
		if res.AudioTrackCount != 2 {
			t.Fatalf("expected AudioTrackCount=2, got %d", res.AudioTrackCount)
		}
		if lastPct != 100 || !slices.Contains(stages, "loudness_analysis") || !slices.Contains(stages, "complete") {
			t.Fatalf("unexpected progress trace: lastPct=%d stages=%v", lastPct, stages)
		}

		// Verify HLS master playlist and audio groups.
		masterBytes, err := os.ReadFile(res.HLSMasterPath)
		if err != nil {
			t.Fatalf("read master.m3u8: %v", err)
		}
		master := string(masterBytes)
		for _, want := range []string{
			"#EXTM3U",
			"#EXT-X-VERSION:7",
			"#EXT-X-MEDIA:TYPE=AUDIO",
			`LANGUAGE="eng"`,
			`LANGUAGE="jpn"`,
			`URI="audio_0/playlist.m3u8"`,
			`URI="audio_1/playlist.m3u8"`,
			"video_240p/playlist.m3u8",
			"video_360p/playlist.m3u8",
		} {
			if !strings.Contains(master, want) {
				t.Errorf("master.m3u8 missing %q:\n%s", want, master)
			}
		}

		// Verify standalone audio_only.m3u8.
		audioOnlyBytes, err := os.ReadFile(res.AudioOnlyHLSPath)
		if err != nil {
			t.Fatalf("read audio_only.m3u8: %v", err)
		}
		audioOnly := string(audioOnlyBytes)
		if !strings.Contains(audioOnly, `LANGUAGE="eng"`) || !strings.Contains(audioOnly, `LANGUAGE="jpn"`) || !strings.Contains(audioOnly, "audio_0/playlist.m3u8") {
			t.Fatalf("unexpected audio_only.m3u8:\n%s", audioOnly)
		}

		// Verify CMAF fMP4 init and segment files exist.
		for _, rel := range []string{
			"video_240p/init.mp4",
			"video_240p/seg_000.m4s",
			"video_360p/init.mp4",
			"video_360p/seg_000.m4s",
			"audio_0/init.mp4",
			"audio_0/seg_000.m4s",
			"audio_1/init.mp4",
			"audio_1/seg_000.m4s",
		} {
			st, statErr := os.Stat(filepath.Join(outDir, rel))
			if statErr != nil || st.Size() == 0 {
				t.Fatalf("expected non-empty CMAF artifact %s, err=%v", rel, statErr)
			}
		}

		// Verify MPEG-DASH manifest XML structure.
		mpdBytes, err := os.ReadFile(res.DASHManifestPath)
		if err != nil {
			t.Fatalf("read manifest.mpd: %v", err)
		}
		var parsedMPD struct {
			XMLName xml.Name `xml:"MPD"`
			Period  struct {
				AdaptationSets []struct {
					ContentType     string `xml:"contentType,attr"`
					Lang            string `xml:"lang,attr"`
					Representations []struct {
						ID              string `xml:"id,attr"`
						Width           int    `xml:"width,attr"`
						Height          int    `xml:"height,attr"`
						SegmentTemplate struct {
							Initialization string `xml:"initialization,attr"`
							Media          string `xml:"media,attr"`
							Timeline       struct {
								Entries []struct {
									D int64 `xml:"d,attr"`
								} `xml:"S"`
							} `xml:"SegmentTimeline"`
						} `xml:"SegmentTemplate"`
					} `xml:"Representation"`
				} `xml:"AdaptationSet"`
			} `xml:"Period"`
		}
		if err := xml.Unmarshal(mpdBytes, &parsedMPD); err != nil {
			t.Fatalf("invalid manifest.mpd XML: %v\n%s", err, string(mpdBytes))
		}
		if len(parsedMPD.Period.AdaptationSets) != 3 {
			t.Fatalf("expected 3 AdaptationSets (1 video + 2 audio), got %d:\n%s", len(parsedMPD.Period.AdaptationSets), string(mpdBytes))
		}
		if len(parsedMPD.Period.AdaptationSets[0].Representations) != 2 {
			t.Fatalf("expected 2 video representations in DASH MPD, got %d", len(parsedMPD.Period.AdaptationSets[0].Representations))
		}
		if parsedMPD.Period.AdaptationSets[1].Lang != "eng" || parsedMPD.Period.AdaptationSets[2].Lang != "jpn" {
			t.Fatalf("unexpected audio AdaptationSet languages: %q, %q", parsedMPD.Period.AdaptationSets[1].Lang, parsedMPD.Period.AdaptationSets[2].Lang)
		}

		// Probe the generated HLS master playlist directly with ffprobe to confirm playability.
		hlsInfo, err := engine.Probe(t.Context(), res.HLSMasterPath)
		if err != nil {
			t.Fatalf("ffprobe failed on generated master.m3u8: %v", err)
		}
		if hlsInfo.Video == nil || len(hlsInfo.Audio) == 0 {
			t.Fatalf("probed HLS master missing streams: %+v", hlsInfo)
		}
	})

	t.Run("ExtractCandidateCovers extracts evenly spaced valid JPEGs", func(t *testing.T) {
		coversDir := filepath.Join(tmp, "covers")
		paths, err := engine.ExtractCandidateCovers(t.Context(), videoPath, coversDir, 3)
		if err != nil {
			t.Fatalf("ExtractCandidateCovers failed: %v", err)
		}
		if len(paths) != 3 {
			t.Fatalf("got %d covers, want 3", len(paths))
		}
		for _, p := range paths {
			f, err := os.Open(p)
			if err != nil {
				t.Fatalf("open cover %s: %v", p, err)
			}
			cfg, format, err := image.DecodeConfig(f)
			_ = f.Close() // Read-only test fixture file handle closed after DecodeConfig.
			if err != nil {
				t.Fatalf("decode cover %s: %v", p, err)
			}
			if format != "jpeg" || cfg.Width != 640 || cfg.Height != 360 {
				t.Fatalf("unexpected cover %s: format=%s %dx%d", p, format, cfg.Width, cfg.Height)
			}
		}
	})

	t.Run("GenerateSprites tiles WebP sheet and emits valid WebVTT xywh", func(t *testing.T) {
		spritesDir := filepath.Join(tmp, "sprites")
		res, err := engine.GenerateSprites(t.Context(), mediaprocport.SpriteRequest{
			InputPath:   videoPath,
			OutputDir:   spritesDir,
			ThumbWidth:  160,
			ThumbHeight: 90,
			Columns:     2,
			Rows:        2,
			IntervalSec: 0.5,
			Format:      "webp",
		})
		if err != nil {
			t.Fatalf("GenerateSprites failed: %v", err)
		}
		if len(res.SpritePaths) == 0 || res.CueCount < 2 {
			t.Fatalf("unexpected sprite result: %+v", res)
		}
		for _, sp := range res.SpritePaths {
			st, err := os.Stat(sp)
			if err != nil || st.Size() == 0 {
				t.Fatalf("sprite file %s missing or empty: %v", sp, err)
			}
		}
		if !strings.HasPrefix(res.WebVTTBody, "WEBVTT\n\n") {
			t.Fatalf("WebVTT missing header:\n%s", res.WebVTTBody)
		}
		base := filepath.Base(res.SpritePaths[0])
		if !strings.Contains(res.WebVTTBody, base+"#xywh=0,0,160,90") ||
			!strings.Contains(res.WebVTTBody, base+"#xywh=160,0,160,90") {
			t.Fatalf("WebVTT missing expected #xywh coordinates:\n%s", res.WebVTTBody)
		}
		vttDisk, err := os.ReadFile(res.WebVTTPath)
		if err != nil || string(vttDisk) != res.WebVTTBody {
			t.Fatalf("sprites.vtt mismatch: err=%v", err)
		}
	})
}

func TestHDRProbeMetadataAndTranscodeFlagPlan(t *testing.T) {
	ffmpegBin, ffprobeBin := requireFFmpeg(t)
	engine := ffmpeg.New(ffmpegBin, ffprobeBin, 2)

	tmp := t.TempDir()
	hdrPath := filepath.Join(tmp, "hdr10.mp4")
	synthesizeHDRVideo(t, ffmpegBin, hdrPath)

	info, err := engine.Probe(t.Context(), hdrPath)
	if err != nil {
		t.Fatalf("Probe HDR clip failed: %v", err)
	}
	if info.Video == nil || !info.Video.IsHDR {
		t.Fatalf("expected IsHDR=true, got %+v", info.Video)
	}
	if info.Video.ColorPrimaries != "bt2020" || info.Video.ColorTransfer != "smpte2084" {
		t.Fatalf("unexpected HDR color metadata: %+v", info.Video)
	}

	// Verify explicit 10-bit HDR encoding flags in the ffmpeg command plan.
	args := ffmpeg.BuildVideoEncodeArgs(
		hdrPath,
		mediaprocport.RenditionSpec{Name: "180p", Width: 320, Height: 180, MaxFPS: 24, VideoKbps: 600, Codec: "hevc", HDR: true},
		info,
		true,
		2,
		"libx265",
		filepath.Join(tmp, "seg_%03d.m4s"),
		filepath.Join(tmp, "playlist.m3u8"),
	)
	joined := strings.Join(args, " ")
	for _, want := range []string{
		"-pix_fmt yuv420p10le",
		"-profile:v main10",
		"-color_primaries bt2020",
		"-color_trc smpte2084",
		"-colorspace bt2020nc",
		"-tag:v hvc1",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("HDR args missing %q:\n%s", want, joined)
		}
	}

	// Execute real HDR transcode and verify HDR metadata is preserved on output.
	hdrOut := filepath.Join(tmp, "hdr_out")
	res, err := engine.TranscodeAdaptive(t.Context(), mediaprocport.TranscodeRequest{
		InputPath:   hdrPath,
		OutputDir:   hdrOut,
		Renditions:  []mediaprocport.RenditionSpec{{Name: "180p", Width: 320, Height: 180, MaxFPS: 24, VideoKbps: 600, Codec: "h264"}},
		PreserveHDR: true,
		EmitHLS:     true,
	}, nil)
	if err != nil {
		t.Fatalf("HDR TranscodeAdaptive failed: %v", err)
	}
	if !res.HDRPreserved {
		t.Fatal("expected HDRPreserved=true")
	}
	probedOut, err := engine.Probe(t.Context(), res.HLSMasterPath)
	if err != nil {
		t.Fatalf("Probe HDR HLS output failed: %v", err)
	}
	if probedOut.Video == nil || !probedOut.Video.IsHDR || probedOut.Video.PixFmt != "yuv420p10le" {
		t.Fatalf("expected preserved 10-bit HDR output, got %+v", probedOut.Video)
	}
}

func TestFilterRenditionsNeverUpscalesAndGuaranteesAtLeastOne(t *testing.T) {
	tiny := mediaprocport.MediaInfo{
		Video: &mediaprocport.VideoStreamInfo{Width: 160, Height: 120, FPS: 24},
	}
	got := ffmpeg.FilterRenditions(tiny, []mediaprocport.RenditionSpec{
		{Name: "360p", Width: 640, Height: 360, MaxFPS: 30, VideoKbps: 800, Codec: "h264"},
		{Name: "1080p60", Width: 1920, Height: 1080, MaxFPS: 60, VideoKbps: 5000, Codec: "h264"},
	}, false)
	if len(got) != 1 {
		t.Fatalf("expected 1 clamped fallback rendition, got %+v", got)
	}
	if got[0].Width > 160 || got[0].Height > 120 || got[0].MaxFPS > 24 {
		t.Fatalf("fallback rendition upscaled beyond tiny source: %+v", got[0])
	}
}

func TestLoudnormPass1ParsingAndSinglePassFallback(t *testing.T) {
	validStderr := []byte(`
[Parsed_loudnorm_0 @ 0x1] {
	"input_i" : "-18.42",
	"input_tp" : "-3.10",
	"input_lra" : "5.20",
	"input_thresh" : "-28.50",
	"target_offset" : "0.15"
}
`)
	stats, ok := ffmpeg.ParseLoudnormStats(validStderr)
	if !ok {
		t.Fatal("expected valid loudnorm stats")
	}
	filter := ffmpeg.BuildLoudnormFilter(stats, ok)
	if !strings.Contains(filter, "measured_I=-18.42") || !strings.Contains(filter, "linear=true") {
		t.Fatalf("unexpected 2-pass loudnorm filter: %s", filter)
	}

	shortClipStderr := []byte(`{"input_i":"-inf","input_tp":"-inf","input_lra":"0.00","input_thresh":"-inf","target_offset":"inf"}`)
	_, ok = ffmpeg.ParseLoudnormStats(shortClipStderr)
	if ok {
		t.Fatal("expected -inf loudnorm output to trigger fallback")
	}
	fallback := ffmpeg.BuildLoudnormFilter(ffmpeg.LoudnormStats{}, false)
	if fallback != "loudnorm=I=-14:TP=-1:LRA=11" {
		t.Fatalf("unexpected single-pass fallback: %s", fallback)
	}
}
