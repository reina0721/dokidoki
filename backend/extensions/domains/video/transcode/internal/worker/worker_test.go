package worker_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bbrks/go-blurhash"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/mediaproc"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/transcode/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/transcode/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/transcode/internal/worker"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
)

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

type memObjectStore struct {
	mu      sync.Mutex
	objects map[string][]byte
	types   map[string]string
}

func newMemObjectStore() *memObjectStore {
	return &memObjectStore{
		objects: map[string][]byte{},
		types:   map[string]string{},
	}
}

func (m *memObjectStore) DriverName() string { return "mem" }

func (m *memObjectStore) PutObject(_ context.Context, in objectstore.PutInput) (objectstore.ObjectInfo, error) {
	data, err := io.ReadAll(in.Body)
	if err != nil {
		return objectstore.ObjectInfo{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.objects[in.Key] = data
	m.types[in.Key] = in.ContentType
	return objectstore.ObjectInfo{Key: in.Key, Size: int64(len(data)), ContentType: in.ContentType}, nil
}

func (m *memObjectStore) GetObject(_ context.Context, in objectstore.GetInput) (objectstore.GetOutput, error) {
	m.mu.Lock()
	data, ok := m.objects[in.Key]
	m.mu.Unlock()
	if !ok {
		return objectstore.GetOutput{}, objectstore.ErrNotFound
	}
	return objectstore.GetOutput{
		Body:          io.NopCloser(bytes.NewReader(data)),
		Info:          objectstore.ObjectInfo{Key: in.Key, Size: int64(len(data))},
		ContentLength: int64(len(data)),
	}, nil
}

func (m *memObjectStore) HeadObject(_ context.Context, key string) (objectstore.ObjectInfo, error) {
	m.mu.Lock()
	data, ok := m.objects[key]
	m.mu.Unlock()
	if !ok {
		return objectstore.ObjectInfo{}, objectstore.ErrNotFound
	}
	return objectstore.ObjectInfo{Key: key, Size: int64(len(data))}, nil
}

func (m *memObjectStore) DeleteObject(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.objects, key)
	return nil
}

func (m *memObjectStore) ListPrefix(context.Context, string, int, string) (objectstore.ListOutput, error) {
	return objectstore.ListOutput{}, nil
}
func (m *memObjectStore) PresignPut(context.Context, objectstore.PresignInput) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, nil
}
func (m *memObjectStore) PresignGet(_ context.Context, in objectstore.PresignInput) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{URL: "https://media.test/" + in.Key, Method: http.MethodGet, ExpiresAt: time.Now().Add(in.Expires)}, nil
}
func (m *memObjectStore) InitMultipart(context.Context, string, string) (objectstore.MultipartInit, error) {
	return objectstore.MultipartInit{}, nil
}
func (m *memObjectStore) PresignUploadPart(context.Context, string, string, int32, time.Duration) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, nil
}
func (m *memObjectStore) CompleteMultipart(context.Context, string, string, []objectstore.CompletedPart) (objectstore.ObjectInfo, error) {
	return objectstore.ObjectInfo{}, nil
}
func (m *memObjectStore) AbortMultipart(context.Context, string, string) error { return nil }

// realFFmpegProcessor exercises real host ffmpeg/ffprobe binaries directly without cross-leaf imports.
type realFFmpegProcessor struct {
	ffmpegBin  string
	ffprobeBin string
}

func (p realFFmpegProcessor) Probe(ctx context.Context, inputPath string) (mediaproc.MediaInfo, error) {
	cmd := exec.CommandContext(ctx, p.ffprobeBin,
		"-v", "error",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
		inputPath,
	)
	out, err := cmd.Output()
	if err != nil {
		return mediaproc.MediaInfo{}, fmt.Errorf("ffprobe %s: %w", inputPath, err)
	}
	var parsed struct {
		Format struct {
			FormatName string `json:"format_name"`
			Duration   string `json:"duration"`
			Size       string `json:"size"`
		} `json:"format"`
		Streams []struct {
			Index         int               `json:"index"`
			CodecType     string            `json:"codec_type"`
			CodecName     string            `json:"codec_name"`
			Width         int               `json:"width"`
			Height        int               `json:"height"`
			Channels      int               `json:"channels"`
			SampleRate    string            `json:"sample_rate"`
			PixFmt        string            `json:"pix_fmt"`
			ColorTransfer string            `json:"color_transfer"`
			Tags          map[string]string `json:"tags"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		return mediaproc.MediaInfo{}, err
	}
	durSec, _ := strconv.ParseFloat(parsed.Format.Duration, 64)
	sizeBytes, _ := strconv.ParseInt(parsed.Format.Size, 10, 64)
	info := mediaproc.MediaInfo{
		FormatName: parsed.Format.FormatName,
		Duration:   time.Duration(math.Round(durSec * float64(time.Second))),
		SizeBytes:  sizeBytes,
	}
	for _, s := range parsed.Streams {
		switch s.CodecType {
		case "video":
			if info.Video == nil {
				info.Video = &mediaproc.VideoStreamInfo{
					Codec:         s.CodecName,
					Width:         s.Width,
					Height:        s.Height,
					FPS:           30,
					PixFmt:        s.PixFmt,
					ColorTransfer: s.ColorTransfer,
					IsHDR:         s.ColorTransfer == "smpte2084" || s.ColorTransfer == "arib-std-b67",
				}
			}
		case "audio":
			sr, _ := strconv.Atoi(s.SampleRate)
			info.Audio = append(info.Audio, mediaproc.AudioStreamInfo{
				Index:      s.Index,
				Codec:      s.CodecName,
				Channels:   s.Channels,
				SampleRate: sr,
				Language:   s.Tags["language"],
				Title:      s.Tags["title"],
			})
		}
	}
	return info, nil
}

func (p realFFmpegProcessor) TranscodeAdaptive(ctx context.Context, req mediaproc.TranscodeRequest, progress mediaproc.ProgressFunc) (mediaproc.TranscodeResult, error) {
	if progress != nil {
		progress(ctx, 10, "probe")
	}
	info, err := p.Probe(ctx, req.InputPath)
	if err != nil {
		return mediaproc.TranscodeResult{}, err
	}
	if err := os.MkdirAll(req.OutputDir, 0o755); err != nil {
		return mediaproc.TranscodeResult{}, err
	}

	// Keep only non-upscaled renditions (matching production FilterRenditions behavior).
	var kept []mediaproc.RenditionSpec
	for _, r := range req.Renditions {
		if r.Height <= info.Video.Height && r.Codec == "h264" {
			kept = append(kept, r)
		}
	}
	if len(kept) == 0 {
		kept = []mediaproc.RenditionSpec{{Name: "360p", Width: info.Video.Width, Height: info.Video.Height, MaxFPS: 30, VideoKbps: 800, AudioKbps: 96, Codec: "h264"}}
	}

	var outputFiles []string
	var master strings.Builder
	master.WriteString("#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-INDEPENDENT-SEGMENTS\n")

	for i, r := range kept {
		if progress != nil {
			progress(ctx, 25+i*25/len(kept), "transcode_video:"+r.Name)
		}
		vDir := filepath.Join(req.OutputDir, "video_"+r.Name)
		if err := os.MkdirAll(vDir, 0o755); err != nil {
			return mediaproc.TranscodeResult{}, err
		}
		vPlaylist := filepath.Join(vDir, "playlist.m3u8")
		cmd := exec.CommandContext(ctx, p.ffmpegBin,
			"-y", "-hide_banner", "-loglevel", "error",
			"-i", req.InputPath,
			"-map", "0:v:0", "-an",
			"-vf", fmt.Sprintf("scale=%d:%d", r.Width, r.Height),
			"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
			"-f", "hls", "-hls_time", "4", "-hls_playlist_type", "vod",
			"-hls_segment_type", "fmp4", "-hls_fmp4_init_filename", "init.mp4",
			"-hls_segment_filename", filepath.Join(vDir, "seg_%03d.m4s"),
			vPlaylist,
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			return mediaproc.TranscodeResult{}, fmt.Errorf("encode video %s: %v\n%s", r.Name, err, out)
		}
		fmt.Fprintf(&master, "#EXT-X-STREAM-INF:BANDWIDTH=%d,RESOLUTION=%dx%d,CODECS=\"avc1.64001f,mp4a.40.2\",AUDIO=\"audio\"\nvideo_%s/playlist.m3u8\n",
			r.VideoKbps*1000, r.Width, r.Height, r.Name)
	}

	var audioOnly strings.Builder
	audioOnly.WriteString("#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-INDEPENDENT-SEGMENTS\n")
	for i, a := range info.Audio {
		if progress != nil {
			progress(ctx, 65+i*20/max(1, len(info.Audio)), fmt.Sprintf("transcode_audio:%d", i))
		}
		aDir := filepath.Join(req.OutputDir, fmt.Sprintf("audio_%d", i))
		if err := os.MkdirAll(aDir, 0o755); err != nil {
			return mediaproc.TranscodeResult{}, err
		}
		aPlaylist := filepath.Join(aDir, "playlist.m3u8")
		args := []string{"-y", "-hide_banner", "-loglevel", "error", "-i", req.InputPath, "-map", fmt.Sprintf("0:a:%d", i), "-vn"}
		if req.NormalizeLoudness {
			args = append(args, "-af", "loudnorm=I=-14:TP=-1:LRA=11")
		}
		args = append(args,
			"-c:a", "aac", "-b:a", "96k", "-ar", "48000",
			"-f", "hls", "-hls_time", "4", "-hls_playlist_type", "vod",
			"-hls_segment_type", "fmp4", "-hls_fmp4_init_filename", "init.mp4",
			"-hls_segment_filename", filepath.Join(aDir, "seg_%03d.m4s"),
			aPlaylist,
		)
		if out, err := exec.CommandContext(ctx, p.ffmpegBin, args...).CombinedOutput(); err != nil {
			return mediaproc.TranscodeResult{}, fmt.Errorf("encode audio %d: %v\n%s", i, err, out)
		}
		def := "NO"
		if i == 0 {
			def = "YES"
		}
		lang := a.Language
		if lang == "" {
			lang = "und"
		}
		title := a.Title
		if title == "" {
			title = fmt.Sprintf("Audio %d", i+1)
		}
		line := fmt.Sprintf("#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID=\"audio\",NAME=%q,LANGUAGE=%q,DEFAULT=%s,AUTOSELECT=YES,URI=\"audio_%d/playlist.m3u8\"\n", title, lang, def, i)
		master.WriteString(line)
		audioOnly.WriteString(line)
	}
	if len(info.Audio) > 0 {
		audioOnly.WriteString("#EXT-X-STREAM-INF:BANDWIDTH=96000,CODECS=\"mp4a.40.2\",AUDIO=\"audio\"\naudio_0/playlist.m3u8\n")
	}

	hlsPath := filepath.Join(req.OutputDir, "master.m3u8")
	if err := os.WriteFile(hlsPath, []byte(master.String()), 0o644); err != nil {
		return mediaproc.TranscodeResult{}, err
	}
	dashPath := filepath.Join(req.OutputDir, "manifest.mpd")
	mpd := `<?xml version="1.0" encoding="UTF-8"?><MPD xmlns="urn:mpeg:dash:schema:mpd:2011" type="static" mediaPresentationDuration="PT2.000S" minBufferTime="PT2S"><Period id="0"></Period></MPD>`
	if err := os.WriteFile(dashPath, []byte(mpd), 0o644); err != nil {
		return mediaproc.TranscodeResult{}, err
	}
	var audioOnlyPath string
	if req.EmitAudioOnly && len(info.Audio) > 0 {
		audioOnlyPath = filepath.Join(req.OutputDir, "audio_only.m3u8")
		if err := os.WriteFile(audioOnlyPath, []byte(audioOnly.String()), 0o644); err != nil {
			return mediaproc.TranscodeResult{}, err
		}
	}

	if err := filepath.WalkDir(req.OutputDir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !d.IsDir() {
			outputFiles = append(outputFiles, path)
		}
		return nil
	}); err != nil {
		return mediaproc.TranscodeResult{}, err
	}
	if progress != nil {
		progress(ctx, 100, "complete")
	}
	return mediaproc.TranscodeResult{
		Info:             info,
		HLSMasterPath:    hlsPath,
		DASHManifestPath: dashPath,
		AudioOnlyHLSPath: audioOnlyPath,
		OutputFiles:      outputFiles,
		Renditions:       kept,
		HDRPreserved:     req.PreserveHDR && info.Video.IsHDR,
		LoudnessApplied:  req.NormalizeLoudness && len(info.Audio) > 0,
		AudioTrackCount:  len(info.Audio),
	}, nil
}

func (p realFFmpegProcessor) ExtractCandidateCovers(ctx context.Context, inputPath, outputDir string, count int) ([]string, error) {
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return nil, err
	}
	paths := make([]string, 0, count)
	for i := range count {
		ts := fmt.Sprintf("%.2f", float64(i)*0.4+0.1)
		outPath := filepath.Join(outputDir, fmt.Sprintf("cover_%d.jpg", i))
		cmd := exec.CommandContext(ctx, p.ffmpegBin,
			"-y", "-hide_banner", "-loglevel", "error",
			"-ss", ts, "-i", inputPath, "-frames:v", "1", "-q:v", "3", outPath,
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			return nil, fmt.Errorf("extract cover %d: %v\n%s", i, err, out)
		}
		paths = append(paths, outPath)
	}
	return paths, nil
}

func (p realFFmpegProcessor) GenerateSprites(ctx context.Context, req mediaproc.SpriteRequest) (mediaproc.SpriteResult, error) {
	if err := os.MkdirAll(req.OutputDir, 0o755); err != nil {
		return mediaproc.SpriteResult{}, err
	}
	spritePath := filepath.Join(req.OutputDir, "sprite_0.jpg")
	vf := fmt.Sprintf("fps=1,scale=%d:%d,tile=2x1", req.ThumbWidth, req.ThumbHeight)
	cmd := exec.CommandContext(ctx, p.ffmpegBin,
		"-y", "-hide_banner", "-loglevel", "error",
		"-i", req.InputPath, "-vf", vf, "-frames:v", "1", spritePath,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		return mediaproc.SpriteResult{}, fmt.Errorf("generate sprites: %v\n%s", err, out)
	}
	vtt := fmt.Sprintf("WEBVTT\n\n00:00:00.000 --> 00:00:01.000\nsprite_0.jpg#xywh=0,0,%d,%d\n\n00:00:01.000 --> 00:00:02.000\nsprite_0.jpg#xywh=%d,0,%d,%d\n",
		req.ThumbWidth, req.ThumbHeight, req.ThumbWidth, req.ThumbWidth, req.ThumbHeight)
	vttPath := filepath.Join(req.OutputDir, "sprites.vtt")
	if err := os.WriteFile(vttPath, []byte(vtt), 0o644); err != nil {
		return mediaproc.SpriteResult{}, err
	}
	return mediaproc.SpriteResult{
		SpritePaths: []string{spritePath},
		WebVTTPath:  vttPath,
		WebVTTBody:  vtt,
		ThumbWidth:  req.ThumbWidth,
		ThumbHeight: req.ThumbHeight,
		IntervalSec: 1.0,
		CueCount:    2,
	}, nil
}

func (p realFFmpegProcessor) ProcessImage(ctx context.Context, req mediaproc.ImageRequest) (mediaproc.ImageResult, error) {
	if err := os.MkdirAll(req.OutputDir, 0o755); err != nil {
		return mediaproc.ImageResult{}, err
	}
	f, err := os.Open(req.InputPath)
	if err != nil {
		return mediaproc.ImageResult{}, err
	}
	img, _, decErr := image.Decode(f)
	_ = f.Close() // Read-only cover image handle closed after decoding pixels.
	if decErr != nil {
		return mediaproc.ImageResult{}, decErr
	}
	hash, err := blurhash.Encode(4, 3, img)
	if err != nil {
		return mediaproc.ImageResult{}, err
	}
	outPath := filepath.Join(req.OutputDir, "cover.webp")
	format := "webp"
	cmd := exec.CommandContext(ctx, p.ffmpegBin, "-y", "-hide_banner", "-loglevel", "error", "-i", req.InputPath, "-c:v", "libwebp", "-quality", "80", outPath)
	if err := cmd.Run(); err != nil {
		outPath = req.InputPath
		format = "jpeg"
	}
	st, err := os.Stat(outPath)
	if err != nil {
		return mediaproc.ImageResult{}, err
	}
	b := img.Bounds()
	return mediaproc.ImageResult{
		Width:    b.Dx(),
		Height:   b.Dy(),
		BlurHash: hash,
		Variants: []mediaproc.ImageVariant{{
			Preset: "cover",
			Format: format,
			Width:  b.Dx(),
			Height: b.Dy(),
			Path:   outPath,
			Bytes:  st.Size(),
		}},
	}, nil
}

func synthesizeTestMP4(t *testing.T, ffmpegBin string) []byte {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "input.mp4")
	cmd := exec.CommandContext(t.Context(), ffmpegBin,
		"-y", "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc2=size=640x360:rate=30:duration=2",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=2",
		"-f", "lavfi", "-i", "sine=frequency=880:sample_rate=48000:duration=2",
		"-map", "0:v:0", "-map", "1:a:0", "-map", "2:a:0",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "96k",
		"-metadata:s:a:0", "language=eng",
		"-metadata:s:a:0", "title=English",
		"-metadata:s:a:1", "language=jpn",
		"-metadata:s:a:1", "title=Japanese",
		"-shortest",
		dst,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("synthesize mp4 failed: %v\n%s", err, out)
	}
	raw, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("read synthetic mp4: %v", err)
	}
	return raw
}

func TestWorkerRealFFmpegEndToEndMongo(t *testing.T) {
	ffmpegBin, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not found in PATH")
	}
	ffprobeBin, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe not found in PATH")
	}

	ctx, db := mongotest.MongoDatabase(t, 60*time.Second)
	conn := mongoadapters.ForDatabase(db).Connection()
	if err := store.EnsureIndexes(ctx, db); err != nil {
		t.Fatalf("EnsureIndexes: %v", err)
	}
	st := store.New(conn)

	objects := newMemObjectStore()
	sourceBytes := synthesizeTestMP4(t, ffmpegBin)
	sourceKey := "uploads/video-stream/vid-e2e/source.mp4"
	if _, err := objects.PutObject(ctx, objectstore.PutInput{
		Key:         sourceKey,
		Body:        bytes.NewReader(sourceBytes),
		Size:        int64(len(sourceBytes)),
		ContentType: "video/mp4",
	}); err != nil {
		t.Fatalf("PutObject source: %v", err)
	}

	clk := fixedClock{now: time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)}
	jobID := "0194b1c2-0000-7000-8000-000000000001"
	videoUUID := "0194b1c2-0000-7000-8000-000000000101"
	partID := "1"
	if err := st.CreateJob(ctx, api.TranscodeJob{
		JobID:             jobID,
		VideoUUID:         videoUUID,
		PartID:            partID,
		SourceObjectKey:   sourceKey,
		RequestedBy:       "acct-creator",
		Codecs:            []string{"h264"},
		MaxHeight:         720,
		PreserveHDR:       true,
		NormalizeLoudness: true,
		EmitAudioOnly:     true,
		Status:            api.StatusQueued,
		Stage:             "queued",
		CreatedAt:         clk.Now().UnixMilli(),
		UpdatedAt:         clk.Now().UnixMilli(),
	}); err != nil {
		t.Fatalf("CreateJob: %v", err)
	}

	payload, _ := json.Marshal(worker.TranscodePayload{
		JobID:             jobID,
		VideoUUID:         videoUUID,
		PartID:            partID,
		SourceObjectKey:   sourceKey,
		Codecs:            []string{"h264"},
		MaxHeight:         720,
		PreserveHDR:       true,
		NormalizeLoudness: true,
		EmitAudioOnly:     true,
	})

	proc := realFFmpegProcessor{ffmpegBin: ffmpegBin, ffprobeBin: ffprobeBin}
	spec := worker.Handler(st, objects, proc, clk)
	if spec.Queue != jobs.QueueMedia || spec.Kind != api.JobKindTranscode || spec.Lease != 10*time.Minute {
		t.Fatalf("unexpected handler spec: %+v", spec)
	}

	var heartbeats []int
	var stages []string
	if err := spec.Handle(ctx, jobs.JobContext{
		JobID:   jobID,
		Queue:   jobs.QueueMedia,
		Kind:    api.JobKindTranscode,
		Attempt: 1,
		Payload: payload,
		Heartbeat: func(_ context.Context, pct int, stage string) error {
			heartbeats = append(heartbeats, pct)
			stages = append(stages, stage)
			return nil
		},
	}); err != nil {
		t.Fatalf("transcode worker failed: %v", err)
	}

	if len(heartbeats) < 4 || heartbeats[len(heartbeats)-1] != 100 {
		t.Fatalf("expected heartbeats reaching 100, got %v stages=%v", heartbeats, stages)
	}

	jobRec, found, err := st.FindJobByID(ctx, jobID)
	if err != nil || !found || jobRec.Status != api.StatusReady || jobRec.ProgressPct != 100 || jobRec.CompletedAt == nil {
		t.Fatalf("unexpected job state: found=%v err=%v rec=%+v", found, err, jobRec)
	}

	rend, found, err := st.GetRenditions(ctx, videoUUID, partID)
	if err != nil || !found {
		t.Fatalf("GetRenditions: found=%v err=%v", found, err)
	}
	if !strings.HasSuffix(rend.HLSMasterKey, "/master.m3u8") ||
		!strings.HasSuffix(rend.DASHManifestKey, "/manifest.mpd") ||
		!strings.HasSuffix(rend.AudioOnlyHLSKey, "/audio_only.m3u8") {
		t.Fatalf("unexpected manifest keys: hls=%q dash=%q audio=%q", rend.HLSMasterKey, rend.DASHManifestKey, rend.AudioOnlyHLSKey)
	}
	if !rend.LoudnessNormalized {
		t.Fatal("expected LoudnessNormalized=true")
	}
	if len(rend.AudioTracks) != 2 || rend.AudioTracks[0].Language != "eng" || rend.AudioTracks[1].Language != "jpn" {
		t.Fatalf("unexpected audio tracks: %+v", rend.AudioTracks)
	}
	if len(rend.Renditions) == 0 || rend.Renditions[0].Height != 360 {
		t.Fatalf("unexpected renditions: %+v", rend.Renditions)
	}
	if len(rend.CandidateCovers) != 4 {
		t.Fatalf("expected 4 candidate covers, got %d", len(rend.CandidateCovers))
	}
	for i, c := range rend.CandidateCovers {
		wantKey := fmt.Sprintf("covers/%s/%s/candidate_%d.webp", videoUUID, partID, i)
		if c.AssetKey != wantKey || c.BlurHash == "" || c.Width != 640 || c.Height != 360 {
			t.Fatalf("unexpected candidate cover[%d]: %+v", i, c)
		}
		if len(objects.objects[c.AssetKey]) == 0 {
			t.Fatalf("candidate cover %q missing from objectstore", c.AssetKey)
		}
	}
	if rend.Sprites.WebVTTKey != fmt.Sprintf("sprites/%s/%s/sprites.vtt", videoUUID, partID) ||
		len(rend.Sprites.SpriteKeys) == 0 || rend.Sprites.ThumbWidth != 160 || rend.Sprites.ThumbHeight != 90 || rend.Sprites.CueCount < 2 {
		t.Fatalf("unexpected sprites metadata: %+v", rend.Sprites)
	}
	if !strings.Contains(string(objects.objects[rend.Sprites.WebVTTKey]), "WEBVTT") {
		t.Fatalf("uploaded sprites WebVTT invalid: %s", string(objects.objects[rend.Sprites.WebVTTKey]))
	}

	// Verify GetManifestSummary cross-leaf contract returns ready summary.
	summary, ok, err := st.GetManifestSummary(ctx, videoUUID, partID)
	if err != nil || !ok || summary.Status != api.StatusReady || summary.AudioOnlyKey != rend.AudioOnlyHLSKey {
		t.Fatalf("unexpected manifest summary: ok=%v err=%v summary=%+v", ok, err, summary)
	}

	// Failure path: missing source object marks job failed cleanly.
	failJobID := "0194b1c2-0000-7000-8000-000000000002"
	if err := st.CreateJob(ctx, api.TranscodeJob{
		JobID:           failJobID,
		VideoUUID:       videoUUID,
		PartID:          "2",
		SourceObjectKey: "uploads/missing.mp4",
		RequestedBy:     "acct-creator",
		Codecs:          []string{"h264"},
		MaxHeight:       1080,
		Status:          api.StatusQueued,
		Stage:           "queued",
		CreatedAt:       clk.Now().UnixMilli(),
		UpdatedAt:       clk.Now().UnixMilli(),
	}); err != nil {
		t.Fatalf("CreateJob fail case: %v", err)
	}
	failPayload, _ := json.Marshal(worker.TranscodePayload{
		JobID:           failJobID,
		VideoUUID:       videoUUID,
		PartID:          "2",
		SourceObjectKey: "uploads/missing.mp4",
		Codecs:          []string{"h264"},
		MaxHeight:       1080,
	})
	if err := spec.Handle(ctx, jobs.JobContext{JobID: failJobID, Queue: jobs.QueueMedia, Kind: api.JobKindTranscode, Payload: failPayload}); err == nil {
		t.Fatal("expected error for missing source object")
	}
	failedDoc, found, err := st.FindJobByID(ctx, failJobID)
	if err != nil || !found || failedDoc.Status != api.StatusFailed || failedDoc.ErrorCode != "download_failed" {
		t.Fatalf("expected failed job doc with download_failed, got found=%v err=%v doc=%+v", found, err, failedDoc)
	}
}
