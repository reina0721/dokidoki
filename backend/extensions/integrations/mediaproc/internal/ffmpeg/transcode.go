package ffmpeg

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	mediaprocport "github.com/reina0721/dokidoki/backend/contracts/infra/mediaproc"
)

const (
	defaultHLSSegmentSeconds = 4
	defaultAudioKbps         = 128
	defaultAudioSampleRate   = 48000
	defaultAudioChannels     = 2
)

// LoudnormStats holds pass-1 EBU R128 measurement metrics reported by ffmpeg's loudnorm filter.
type LoudnormStats struct {
	InputI       string `json:"input_i"`
	InputTP      string `json:"input_tp"`
	InputLRA     string `json:"input_lra"`
	InputThresh  string `json:"input_thresh"`
	TargetOffset string `json:"target_offset"`
}

type segmentEntry struct {
	filename string
	duration float64
}

type encodedVideoTrack struct {
	spec       mediaprocport.RenditionSpec
	dirName    string
	playlist   string
	initFile   string
	codecTag   string
	segments   []segmentEntry
	bandwidth  int
	avgBitrate int
}

type encodedAudioTrack struct {
	ordinal    int
	stream     mediaprocport.AudioStreamInfo
	dirName    string
	playlist   string
	initFile   string
	language   string
	name       string
	kbps       int
	channels   int
	sampleRate int
	segments   []segmentEntry
}

// TranscodeAdaptive produces non-upscaled adaptive CMAF fMP4 renditions with optional HDR preservation,
// 2-pass EBU R128 loudness normalization, multi-audio & audio-only HLS, HLS master playlist, and MPEG-DASH manifest.
func (e *Engine) TranscodeAdaptive(ctx context.Context, req mediaprocport.TranscodeRequest, progress mediaprocport.ProgressFunc) (mediaprocport.TranscodeResult, error) {
	if err := ctx.Err(); err != nil {
		return mediaprocport.TranscodeResult{}, err
	}
	if strings.TrimSpace(req.InputPath) == "" || strings.TrimSpace(req.OutputDir) == "" {
		return mediaprocport.TranscodeResult{}, fmt.Errorf("%w: input path and output directory are required", mediaprocport.ErrInvalidMedia)
	}

	reportProgress(ctx, progress, 5, "probe")
	info, err := e.Probe(ctx, req.InputPath)
	if err != nil {
		return mediaprocport.TranscodeResult{}, err
	}
	if err := ValidateMediaInfo(info); err != nil {
		return mediaprocport.TranscodeResult{}, err
	}
	if info.Video == nil || info.Video.Width <= 0 || info.Video.Height <= 0 {
		return mediaprocport.TranscodeResult{}, fmt.Errorf("%w: adaptive transcode requires a valid video stream", mediaprocport.ErrInvalidMedia)
	}
	if len(info.Audio) > MaxAudioTracks {
		info.Audio = info.Audio[:MaxAudioTracks]
	}
	if err := os.MkdirAll(req.OutputDir, 0o755); err != nil {
		return mediaprocport.TranscodeResult{}, fmt.Errorf("create output directory: %w", err)
	}

	emitHLS := req.EmitHLS
	emitDASH := req.EmitDASH
	if !emitHLS && !emitDASH {
		emitHLS = true
	}

	preserveHDR := req.PreserveHDR && info.Video.IsHDR
	renditions := FilterRenditions(info, req.Renditions, preserveHDR)

	// Measure EBU R128 loudness per audio stream in pass 1 before encoding audio tracks.
	loudnormFilters := make([]string, len(info.Audio))
	loudnessApplied := false
	if req.NormalizeLoudness && len(info.Audio) > 0 {
		reportProgress(ctx, progress, 15, "loudness_analysis")
		for i := range info.Audio {
			stats, ok, err := e.measureLoudnorm(ctx, req.InputPath, i)
			if err != nil {
				if ctx.Err() != nil {
					return mediaprocport.TranscodeResult{}, ctx.Err()
				}
				// Fall back to single-pass loudnorm when pass-1 measurement cannot produce stats.
				loudnormFilters[i] = BuildLoudnormFilter(LoudnormStats{}, false)
				continue
			}
			loudnormFilters[i] = BuildLoudnormFilter(stats, ok)
		}
		loudnessApplied = true
	}

	// Encode each filtered video rendition into CMAF fMP4 segments.
	videoTracks := make([]encodedVideoTrack, 0, len(renditions))
	for i, spec := range renditions {
		pct := 20 + ((i + 1) * 50 / len(renditions))
		reportProgress(ctx, progress, pct, "transcode_video:"+spec.Name)

		track, err := e.encodeVideoRendition(ctx, req.InputPath, req.OutputDir, spec, info, preserveHDR)
		if err != nil {
			return mediaprocport.TranscodeResult{}, err
		}
		videoTracks = append(videoTracks, track)
	}

	// Encode each detected audio stream independently into standalone fMP4/AAC tracks.
	audioKbps := selectAudioKbps(renditions)
	audioTracks := make([]encodedAudioTrack, 0, len(info.Audio))
	for i, stream := range info.Audio {
		pct := 70 + ((i + 1) * 20 / len(info.Audio))
		reportProgress(ctx, progress, pct, fmt.Sprintf("transcode_audio:%d", i))

		track, err := e.encodeAudioStream(ctx, req.InputPath, req.OutputDir, i, stream, audioKbps, loudnormFilters[i])
		if err != nil {
			return mediaprocport.TranscodeResult{}, err
		}
		audioTracks = append(audioTracks, track)
	}

	reportProgress(ctx, progress, 95, "package_manifests")

	var hlsMasterPath string
	if emitHLS {
		masterBody := RenderMasterHLS(videoTracks, audioTracks)
		hlsMasterPath = filepath.Join(req.OutputDir, "master.m3u8")
		if err := os.WriteFile(hlsMasterPath, []byte(masterBody), 0o644); err != nil {
			return mediaprocport.TranscodeResult{}, fmt.Errorf("write master.m3u8: %w", err)
		}
	}

	var audioOnlyPath string
	if req.EmitAudioOnly && len(audioTracks) > 0 {
		audioBody := RenderAudioOnlyHLS(audioTracks)
		audioOnlyPath = filepath.Join(req.OutputDir, "audio_only.m3u8")
		if err := os.WriteFile(audioOnlyPath, []byte(audioBody), 0o644); err != nil {
			return mediaprocport.TranscodeResult{}, fmt.Errorf("write audio_only.m3u8: %w", err)
		}
	}

	var dashPath string
	if emitDASH {
		mpdBody, err := RenderDASHMPD(info, videoTracks, audioTracks)
		if err != nil {
			return mediaprocport.TranscodeResult{}, fmt.Errorf("render DASH manifest: %w", err)
		}
		dashPath = filepath.Join(req.OutputDir, "manifest.mpd")
		if err := os.WriteFile(dashPath, []byte(mpdBody), 0o644); err != nil {
			return mediaprocport.TranscodeResult{}, fmt.Errorf("write manifest.mpd: %w", err)
		}
	}

	// Remove variant .m3u8 files if caller requested DASH-only without HLS or audio-only HLS.
	if !emitHLS {
		for _, vt := range videoTracks {
			p := filepath.Join(req.OutputDir, vt.dirName, "playlist.m3u8")
			_ = os.Remove(p) // Variant HLS playlist is unneeded when only DASH output is requested.
		}
		if audioOnlyPath == "" {
			for _, at := range audioTracks {
				p := filepath.Join(req.OutputDir, at.dirName, "playlist.m3u8")
				_ = os.Remove(p) // Audio HLS playlist is unneeded when neither HLS nor audio-only HLS is requested.
			}
		}
	}

	outputFiles, err := collectOutputFiles(req.OutputDir)
	if err != nil {
		return mediaprocport.TranscodeResult{}, fmt.Errorf("collect output files: %w", err)
	}

	reportProgress(ctx, progress, 100, "complete")

	return mediaprocport.TranscodeResult{
		Info:             info,
		HLSMasterPath:    hlsMasterPath,
		DASHManifestPath: dashPath,
		AudioOnlyHLSPath: audioOnlyPath,
		OutputFiles:      outputFiles,
		Renditions:       renditions,
		HDRPreserved:     preserveHDR,
		LoudnessApplied:  loudnessApplied,
		AudioTrackCount:  len(audioTracks),
	}, nil
}

// FilterRenditions filters requested renditions so output never upscales beyond source height or FPS
// and always guarantees at least one valid rendition.
func FilterRenditions(info mediaprocport.MediaInfo, requested []mediaprocport.RenditionSpec, preserveHDR bool) []mediaprocport.RenditionSpec {
	srcW := 640
	srcH := 360
	srcFPS := 30.0
	if info.Video != nil {
		if info.Video.Width > 0 {
			srcW = info.Video.Width
		}
		if info.Video.Height > 0 {
			srcH = info.Video.Height
		}
		if info.Video.FPS > 0 {
			srcFPS = info.Video.FPS
		}
	}

	if len(requested) == 0 {
		requested = defaultRenditionLadder()
	}

	srcFPSCap := nominalFPSCap(srcFPS)
	srcCeilingFPS := max(srcFPSCap, int(math.Ceil(srcFPS)))

	// Identify heights that have a lower-FPS rendition so redundant high-FPS variants
	// (e.g. 1080p60 when 1080p30 already exists on a 30fps source) are dropped rather than duplicated.
	lowerFPSHeights := map[string]bool{}
	for _, r := range requested {
		codec := normalizeCodec(r.Codec)
		if r.Height > 0 && r.Height <= srcH && (r.MaxFPS <= 0 || r.MaxFPS <= srcCeilingFPS) {
			lowerFPSHeights[fmt.Sprintf("%s:%d", codec, r.Height)] = true
		}
	}

	var kept []mediaprocport.RenditionSpec
	for _, r := range requested {
		codec := normalizeCodec(r.Codec)
		if r.Height <= 0 || r.Height > srcH {
			continue
		}
		if r.MaxFPS > srcCeilingFPS && lowerFPSHeights[fmt.Sprintf("%s:%d", codec, r.Height)] {
			continue
		}
		kept = append(kept, finalizeRendition(r, srcW, srcH, srcFPSCap, preserveHDR))
	}

	if len(kept) == 0 {
		lowest := requested[0]
		for _, r := range requested[1:] {
			if r.Height > 0 && (lowest.Height <= 0 || r.Height < lowest.Height) {
				lowest = r
			}
		}
		lowest.Height = ensureEven(srcH)
		lowest.Width = ensureEven(srcW)
		if strings.TrimSpace(lowest.Name) == "" || lowest.Height != srcH {
			lowest.Name = fmt.Sprintf("%dp", lowest.Height)
		}
		kept = append(kept, finalizeRendition(lowest, srcW, srcH, srcFPSCap, preserveHDR))
	}

	return deduplicateRenditionNames(kept)
}

func defaultRenditionLadder() []mediaprocport.RenditionSpec {
	return []mediaprocport.RenditionSpec{
		{Name: "360p", Width: 640, Height: 360, MaxFPS: 30, VideoKbps: 800, AudioKbps: 96, Codec: "h264"},
		{Name: "720p", Width: 1280, Height: 720, MaxFPS: 30, VideoKbps: 2500, AudioKbps: 128, Codec: "h264"},
		{Name: "1080p", Width: 1920, Height: 1080, MaxFPS: 30, VideoKbps: 5000, AudioKbps: 128, Codec: "h264"},
	}
}

func finalizeRendition(r mediaprocport.RenditionSpec, srcW, srcH, srcFPSCap int, preserveHDR bool) mediaprocport.RenditionSpec {
	outH := ensureEven(min(r.Height, srcH))
	if outH < 2 {
		outH = 2
	}
	// Preserve source aspect ratio while bounding by requested width when specified.
	scaledW := int(math.Round(float64(srcW) * float64(outH) / float64(srcH)))
	if r.Width > 0 && scaledW > r.Width {
		scaledW = r.Width
		outH = ensureEven(int(math.Round(float64(srcH) * float64(scaledW) / float64(srcW))))
	}
	outW := ensureEven(min(scaledW, srcW))
	if outW < 2 {
		outW = 2
	}

	fps := r.MaxFPS
	if fps <= 0 || fps > srcFPSCap {
		fps = srcFPSCap
	}

	codec := normalizeCodec(r.Codec)
	videoKbps := r.VideoKbps
	if videoKbps <= 0 {
		videoKbps = estimateVideoKbps(outH)
	}
	audioKbps := r.AudioKbps
	if audioKbps <= 0 {
		audioKbps = defaultAudioKbps
	}
	name := sanitizeName(r.Name)
	if name == "" {
		name = fmt.Sprintf("%dp", outH)
	}

	return mediaprocport.RenditionSpec{
		Name:      name,
		Width:     outW,
		Height:    outH,
		MaxFPS:    fps,
		VideoKbps: videoKbps,
		AudioKbps: audioKbps,
		Codec:     codec,
		HDR:       preserveHDR,
	}
}

func deduplicateRenditionNames(specs []mediaprocport.RenditionSpec) []mediaprocport.RenditionSpec {
	seen := make(map[string]int, len(specs))
	out := make([]mediaprocport.RenditionSpec, len(specs))
	for i, s := range specs {
		count := seen[s.Name]
		seen[s.Name] = count + 1
		if count > 0 {
			s.Name = fmt.Sprintf("%s_%s_%d", s.Name, s.Codec, count+1)
		}
		out[i] = s
	}
	return out
}

// BuildVideoEncodeArgs constructs explicit ffmpeg argv for a CMAF fMP4 video rendition.
func BuildVideoEncodeArgs(inputPath string, spec mediaprocport.RenditionSpec, info mediaprocport.MediaInfo, preserveHDR bool, threads int, videoEncoder string, segPattern, playlistPath string) []string {
	codec := normalizeCodec(spec.Codec)
	if videoEncoder == "" {
		videoEncoder = primaryVideoEncoder(codec)
	}

	fps := max(1, spec.MaxFPS)
	gop := max(1, fps*defaultHLSSegmentSeconds)
	minKeyint := max(1, fps)
	keyframeExpr := fmt.Sprintf("expr:gte(t,n_forced*%d)", defaultHLSSegmentSeconds)
	vf := fmt.Sprintf("scale=%d:%d:flags=lanczos", ensureEven(spec.Width), ensureEven(spec.Height))
	if info.Video != nil && info.Video.FPS > float64(fps)+0.5 {
		vf = fmt.Sprintf("%s,fps=%s", vf, downsampleFPSFilterValue(info.Video.FPS, fps))
	}

	pixFmt := "yuv420p"
	var hdrPrimaries, hdrTransfer, hdrSpace string
	if preserveHDR {
		pixFmt = "yuv420p10le"
		hdrPrimaries = "bt2020"
		hdrTransfer = "smpte2084"
		hdrSpace = "bt2020nc"
		if info.Video != nil {
			if info.Video.ColorPrimaries != "" {
				hdrPrimaries = info.Video.ColorPrimaries
			}
			if info.Video.ColorTransfer != "" {
				hdrTransfer = info.Video.ColorTransfer
			}
			if info.Video.ColorSpace != "" {
				hdrSpace = info.Video.ColorSpace
			}
		}
		vf = fmt.Sprintf("%s,setparams=color_primaries=%s:color_trc=%s:colorspace=%s", vf, hdrPrimaries, hdrTransfer, hdrSpace)
	}

	args := []string{
		"-y",
		"-hide_banner",
		"-loglevel", "error",
	}
	if threads > 0 {
		args = append(args, "-threads", strconv.Itoa(threads))
	}
	args = append(args,
		"-protocol_whitelist", localInputProtocols,
		"-i", inputPath,
		"-map", "0:v:0",
		"-an",
		"-sn",
		"-dn",
		"-vf", vf,
		"-c:v", videoEncoder,
		"-pix_fmt", pixFmt,
		"-sc_threshold", "0",
		"-force_key_frames", keyframeExpr,
	)

	switch videoEncoder {
	case "libx264":
		profile := "high"
		if preserveHDR {
			profile = "high10"
		}
		args = append(args,
			"-preset", "veryfast",
			"-profile:v", profile,
			"-g", strconv.Itoa(gop),
			"-keyint_min", strconv.Itoa(minKeyint),
		)
	case "libx265":
		profile := "main"
		if preserveHDR {
			profile = "main10"
		}
		args = append(args,
			"-preset", "fast",
			"-profile:v", profile,
			"-tag:v", "hvc1",
			"-g", strconv.Itoa(gop),
			"-keyint_min", strconv.Itoa(minKeyint),
			"-x265-params", fmt.Sprintf("log-level=error:keyint=%d:min-keyint=%d:scenecut=0", gop, minKeyint),
		)
	case "libsvtav1":
		args = append(args,
			"-preset", "8",
			"-g", strconv.Itoa(gop),
		)
	case "libaom-av1":
		args = append(args,
			"-cpu-used", "6",
			"-row-mt", "1",
			"-g", strconv.Itoa(gop),
		)
	}

	if preserveHDR {
		args = append(args,
			"-color_primaries", hdrPrimaries,
			"-color_trc", hdrTransfer,
			"-colorspace", hdrSpace,
		)
	}

	maxRate := int(math.Round(float64(spec.VideoKbps) * 1.2))
	bufSize := spec.VideoKbps * 2
	args = append(args,
		"-b:v", fmt.Sprintf("%dk", spec.VideoKbps),
		"-maxrate", fmt.Sprintf("%dk", maxRate),
		"-bufsize", fmt.Sprintf("%dk", bufSize),
		"-f", "hls",
		"-hls_time", strconv.Itoa(defaultHLSSegmentSeconds),
		"-hls_playlist_type", "vod",
		"-hls_segment_type", "fmp4",
		"-hls_fmp4_init_filename", "init.mp4",
		"-hls_flags", "independent_segments",
		"-hls_segment_filename", filepath.ToSlash(segPattern),
		filepath.ToSlash(playlistPath),
	)
	return args
}

func (e *Engine) encodeVideoRendition(ctx context.Context, inputPath, outputDir string, spec mediaprocport.RenditionSpec, info mediaprocport.MediaInfo, preserveHDR bool) (encodedVideoTrack, error) {
	dirName := "video_" + spec.Name
	variantDir := filepath.Join(outputDir, dirName)
	if err := os.MkdirAll(variantDir, 0o755); err != nil {
		return encodedVideoTrack{}, fmt.Errorf("create video rendition dir: %w", err)
	}

	segPattern := filepath.Join(variantDir, "seg_%03d.m4s")
	playlistPath := filepath.Join(variantDir, "playlist.m3u8")

	encoder := primaryVideoEncoder(spec.Codec)
	args := BuildVideoEncodeArgs(inputPath, spec, info, preserveHDR, e.threads, encoder, segPattern, playlistPath)
	_, err := runCommand(ctx, e.ffmpegBin, args)
	if err != nil && spec.Codec == "av1" && encoder == "libsvtav1" && ctx.Err() == nil {
		// Fall back cleanly to libaom-av1 when libsvtav1 is unavailable in the host build.
		fallbackArgs := BuildVideoEncodeArgs(inputPath, spec, info, preserveHDR, e.threads, "libaom-av1", segPattern, playlistPath)
		_, err = runCommand(ctx, e.ffmpegBin, fallbackArgs)
	}
	if err != nil {
		return encodedVideoTrack{}, fmt.Errorf("encode video rendition %s: %w", spec.Name, err)
	}

	segments, err := parseHLSPlaylistSegments(playlistPath)
	if err != nil {
		return encodedVideoTrack{}, fmt.Errorf("parse video rendition playlist %s: %w", spec.Name, err)
	}

	avgBitrate := spec.VideoKbps * 1000
	bandwidth := int(math.Round(float64(avgBitrate) * 1.2))
	return encodedVideoTrack{
		spec:       spec,
		dirName:    dirName,
		playlist:   dirName + "/playlist.m3u8",
		initFile:   dirName + "/init.mp4",
		codecTag:   videoCodecString(spec.Codec, spec.Height, preserveHDR),
		segments:   segments,
		bandwidth:  bandwidth,
		avgBitrate: avgBitrate,
	}, nil
}

func (e *Engine) measureLoudnorm(ctx context.Context, inputPath string, audioOrdinal int) (LoudnormStats, bool, error) {
	args := []string{
		"-hide_banner",
		"-nostats",
		"-protocol_whitelist", localInputProtocols,
		"-i", inputPath,
		"-map", fmt.Sprintf("0:a:%d", audioOrdinal),
		"-af", "loudnorm=I=-14:TP=-1:LRA=11:print_format=json",
		"-f", "null",
		"-",
	}
	out, err := runCommand(ctx, e.ffmpegBin, args)
	if err != nil {
		return LoudnormStats{}, false, err
	}
	stats, ok := ParseLoudnormStats(out.stderr)
	return stats, ok, nil
}

// ParseLoudnormStats extracts and validates the JSON summary produced by ffmpeg's loudnorm pass 1.
func ParseLoudnormStats(stderr []byte) (LoudnormStats, bool) {
	text := string(stderr)
	end := strings.LastIndex(text, "}")
	if end < 0 {
		return LoudnormStats{}, false
	}
	start := strings.LastIndex(text[:end], "{")
	if start < 0 {
		return LoudnormStats{}, false
	}

	var stats LoudnormStats
	if err := json.Unmarshal([]byte(text[start:end+1]), &stats); err != nil {
		return LoudnormStats{}, false
	}

	// Short or silent clips yield -inf / nan values; reject those so callers use single-pass fallback.
	inI, okI := parseFiniteFloat(stats.InputI)
	_, okTP := parseFiniteFloat(stats.InputTP)
	_, okLRA := parseFiniteFloat(stats.InputLRA)
	_, okThresh := parseFiniteFloat(stats.InputThresh)
	_, okOffset := parseFiniteFloat(stats.TargetOffset)
	if !okI || !okTP || !okLRA || !okThresh || !okOffset || inI <= -70 || inI >= 0 {
		return LoudnormStats{}, false
	}
	return stats, true
}

// BuildLoudnormFilter produces either a 2-pass linear loudnorm filter or a single-pass fallback filter.
func BuildLoudnormFilter(stats LoudnormStats, hasStats bool) string {
	if !hasStats {
		return "loudnorm=I=-14:TP=-1:LRA=11"
	}
	return fmt.Sprintf(
		"loudnorm=I=-14:TP=-1:LRA=11:measured_I=%s:measured_TP=%s:measured_LRA=%s:measured_thresh=%s:offset=%s:linear=true",
		stats.InputI,
		stats.InputTP,
		stats.InputLRA,
		stats.InputThresh,
		stats.TargetOffset,
	)
}

func (e *Engine) encodeAudioStream(ctx context.Context, inputPath, outputDir string, ordinal int, stream mediaprocport.AudioStreamInfo, kbps int, loudnormFilter string) (encodedAudioTrack, error) {
	dirName := fmt.Sprintf("audio_%d", ordinal)
	trackDir := filepath.Join(outputDir, dirName)
	if err := os.MkdirAll(trackDir, 0o755); err != nil {
		return encodedAudioTrack{}, fmt.Errorf("create audio track dir: %w", err)
	}

	segPattern := filepath.Join(trackDir, "seg_%03d.m4s")
	playlistPath := filepath.Join(trackDir, "playlist.m3u8")

	channels := defaultAudioChannels
	if stream.Channels > 0 && stream.Channels < defaultAudioChannels {
		channels = stream.Channels
	}

	args := []string{
		"-y",
		"-hide_banner",
		"-loglevel", "error",
	}
	if e.threads > 0 {
		args = append(args, "-threads", strconv.Itoa(e.threads))
	}
	args = append(args,
		"-protocol_whitelist", localInputProtocols,
		"-i", inputPath,
		"-map", fmt.Sprintf("0:a:%d", ordinal),
		"-vn",
		"-sn",
		"-dn",
	)
	if loudnormFilter != "" {
		args = append(args, "-af", loudnormFilter)
	}
	args = append(args,
		"-c:a", "aac",
		"-b:a", fmt.Sprintf("%dk", kbps),
		"-ac", strconv.Itoa(channels),
		"-ar", strconv.Itoa(defaultAudioSampleRate),
		"-f", "hls",
		"-hls_time", strconv.Itoa(defaultHLSSegmentSeconds),
		"-hls_playlist_type", "vod",
		"-hls_segment_type", "fmp4",
		"-hls_fmp4_init_filename", "init.mp4",
		"-hls_flags", "independent_segments",
		"-hls_segment_filename", filepath.ToSlash(segPattern),
		filepath.ToSlash(playlistPath),
	)

	if _, err := runCommand(ctx, e.ffmpegBin, args); err != nil {
		return encodedAudioTrack{}, fmt.Errorf("encode audio track %d: %w", ordinal, err)
	}

	segments, err := parseHLSPlaylistSegments(playlistPath)
	if err != nil {
		return encodedAudioTrack{}, fmt.Errorf("parse audio track playlist %d: %w", ordinal, err)
	}

	lang := strings.TrimSpace(stream.Language)
	if lang == "" {
		lang = "und"
	}
	name := strings.TrimSpace(stream.Title)
	if name == "" {
		if lang != "und" {
			name = strings.ToUpper(lang)
		} else {
			name = fmt.Sprintf("Audio %d", ordinal+1)
		}
	}

	return encodedAudioTrack{
		ordinal:    ordinal,
		stream:     stream,
		dirName:    dirName,
		playlist:   dirName + "/playlist.m3u8",
		initFile:   dirName + "/init.mp4",
		language:   lang,
		name:       name,
		kbps:       kbps,
		channels:   channels,
		sampleRate: defaultAudioSampleRate,
		segments:   segments,
	}, nil
}

// RenderMasterHLS builds a valid HLS v7 master playlist referencing CMAF video renditions and audio groups.
func RenderMasterHLS(videoTracks []encodedVideoTrack, audioTracks []encodedAudioTrack) string {
	var b strings.Builder
	b.WriteString("#EXTM3U\n")
	b.WriteString("#EXT-X-VERSION:7\n")
	b.WriteString("#EXT-X-INDEPENDENT-SEGMENTS\n")

	audioBitrate := 0
	for i, at := range audioTracks {
		if i == 0 {
			audioBitrate = at.kbps * 1000
		}
		def := "NO"
		if i == 0 {
			def = "YES"
		}
		fmt.Fprintf(&b,
			"#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID=\"audio\",NAME=%q,LANGUAGE=%q,DEFAULT=%s,AUTOSELECT=YES,URI=%q\n",
			at.name, at.language, def, at.playlist,
		)
	}

	for _, vt := range videoTracks {
		codecs := vt.codecTag
		audioAttr := ""
		if len(audioTracks) > 0 {
			codecs += ",mp4a.40.2"
			audioAttr = ",AUDIO=\"audio\""
		}
		fmt.Fprintf(&b,
			"#EXT-X-STREAM-INF:BANDWIDTH=%d,AVERAGE-BANDWIDTH=%d,RESOLUTION=%dx%d,FRAME-RATE=%.3f,CODECS=%q%s\n%s\n",
			vt.bandwidth+audioBitrate,
			vt.avgBitrate+audioBitrate,
			vt.spec.Width,
			vt.spec.Height,
			float64(vt.spec.MaxFPS),
			codecs,
			audioAttr,
			vt.playlist,
		)
	}
	return b.String()
}

// RenderAudioOnlyHLS builds a standalone HLS v7 master playlist for audio-only streaming across all tracks.
func RenderAudioOnlyHLS(audioTracks []encodedAudioTrack) string {
	var b strings.Builder
	b.WriteString("#EXTM3U\n")
	b.WriteString("#EXT-X-VERSION:7\n")
	b.WriteString("#EXT-X-INDEPENDENT-SEGMENTS\n")

	for i, at := range audioTracks {
		def := "NO"
		if i == 0 {
			def = "YES"
		}
		fmt.Fprintf(&b,
			"#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID=\"audio\",NAME=%q,LANGUAGE=%q,DEFAULT=%s,AUTOSELECT=YES,URI=%q\n",
			at.name, at.language, def, at.playlist,
		)
	}
	if len(audioTracks) > 0 {
		primary := audioTracks[0]
		fmt.Fprintf(&b,
			"#EXT-X-STREAM-INF:BANDWIDTH=%d,AVERAGE-BANDWIDTH=%d,CODECS=\"mp4a.40.2\",AUDIO=\"audio\"\n%s\n",
			primary.kbps*1000,
			primary.kbps*1000,
			primary.playlist,
		)
	}
	return b.String()
}

type dashMPD struct {
	XMLName                   xml.Name   `xml:"MPD"`
	Xmlns                     string     `xml:"xmlns,attr"`
	Type                      string     `xml:"type,attr"`
	MediaPresentationDuration string     `xml:"mediaPresentationDuration,attr"`
	MinBufferTime             string     `xml:"minBufferTime,attr"`
	Profiles                  string     `xml:"profiles,attr"`
	Period                    dashPeriod `xml:"Period"`
}

type dashPeriod struct {
	ID             string              `xml:"id,attr"`
	AdaptationSets []dashAdaptationSet `xml:"AdaptationSet"`
}

type dashAdaptationSet struct {
	ID               string               `xml:"id,attr"`
	MimeType         string               `xml:"mimeType,attr"`
	ContentType      string               `xml:"contentType,attr"`
	Lang             string               `xml:"lang,attr,omitempty"`
	SegmentAlignment string               `xml:"segmentAlignment,attr"`
	StartWithSAP     string               `xml:"startWithSAP,attr"`
	Roles            []dashDescriptor     `xml:"Role,omitempty"`
	Representations  []dashRepresentation `xml:"Representation"`
}

type dashDescriptor struct {
	SchemeIDURI string `xml:"schemeIdUri,attr"`
	Value       string `xml:"value,attr"`
}

type dashRepresentation struct {
	ID                string               `xml:"id,attr"`
	Bandwidth         int                  `xml:"bandwidth,attr"`
	Width             int                  `xml:"width,attr,omitempty"`
	Height            int                  `xml:"height,attr,omitempty"`
	FrameRate         string               `xml:"frameRate,attr,omitempty"`
	Codecs            string               `xml:"codecs,attr"`
	AudioSamplingRate int                  `xml:"audioSamplingRate,attr,omitempty"`
	AudioChannels     []dashDescriptor     `xml:"AudioChannelConfiguration,omitempty"`
	SegmentTemplate   *dashSegmentTemplate `xml:"SegmentTemplate"`
}

type dashSegmentTemplate struct {
	Timescale      int                  `xml:"timescale,attr"`
	Initialization string               `xml:"initialization,attr"`
	Media          string               `xml:"media,attr"`
	StartNumber    int                  `xml:"startNumber,attr"`
	Timeline       *dashSegmentTimeline `xml:"SegmentTimeline"`
}

type dashSegmentTimeline struct {
	Entries []dashTimelineS `xml:"S"`
}

type dashTimelineS struct {
	T *int64 `xml:"t,attr,omitempty"`
	D int64  `xml:"d,attr"`
}

// RenderDASHMPD generates an ISO/IEC 23009-1 MPEG-DASH MPD referencing the transcoded CMAF fMP4 segments.
func RenderDASHMPD(info mediaprocport.MediaInfo, videoTracks []encodedVideoTrack, audioTracks []encodedAudioTrack) (string, error) {
	dur := info.Duration
	if dur <= 0 && len(videoTracks) > 0 {
		var totalSec float64
		for _, seg := range videoTracks[0].segments {
			totalSec += seg.duration
		}
		dur = time.Duration(math.Round(totalSec * float64(time.Second)))
	}

	var sets []dashAdaptationSet
	if len(videoTracks) > 0 {
		videoSet := dashAdaptationSet{
			ID:               "0",
			MimeType:         "video/mp4",
			ContentType:      "video",
			SegmentAlignment: "true",
			StartWithSAP:     "1",
		}
		for _, vt := range videoTracks {
			videoSet.Representations = append(videoSet.Representations, dashRepresentation{
				ID:        vt.dirName,
				Bandwidth: vt.bandwidth,
				Width:     vt.spec.Width,
				Height:    vt.spec.Height,
				FrameRate: strconv.Itoa(vt.spec.MaxFPS),
				Codecs:    vt.codecTag,
				SegmentTemplate: &dashSegmentTemplate{
					Timescale:      1000,
					Initialization: vt.initFile,
					Media:          vt.dirName + "/seg_$Number%03d$.m4s",
					StartNumber:    0,
					Timeline:       buildSegmentTimeline(vt.segments),
				},
			})
		}
		sets = append(sets, videoSet)
	}

	for i, at := range audioTracks {
		roleVal := "alternate"
		if i == 0 {
			roleVal = "main"
		}
		audioSet := dashAdaptationSet{
			ID:               strconv.Itoa(i + 1),
			MimeType:         "audio/mp4",
			ContentType:      "audio",
			Lang:             at.language,
			SegmentAlignment: "true",
			StartWithSAP:     "1",
			Roles: []dashDescriptor{{
				SchemeIDURI: "urn:mpeg:dash:role:2011",
				Value:       roleVal,
			}},
			Representations: []dashRepresentation{{
				ID:                at.dirName,
				Bandwidth:         at.kbps * 1000,
				Codecs:            "mp4a.40.2",
				AudioSamplingRate: at.sampleRate,
				AudioChannels: []dashDescriptor{{
					SchemeIDURI: "urn:mpeg:dash:23003:3:audio_channel_configuration:2011",
					Value:       strconv.Itoa(at.channels),
				}},
				SegmentTemplate: &dashSegmentTemplate{
					Timescale:      1000,
					Initialization: at.initFile,
					Media:          at.dirName + "/seg_$Number%03d$.m4s",
					StartNumber:    0,
					Timeline:       buildSegmentTimeline(at.segments),
				},
			}},
		}
		sets = append(sets, audioSet)
	}

	mpd := dashMPD{
		Xmlns:                     "urn:mpeg:dash:schema:mpd:2011",
		Type:                      "static",
		MediaPresentationDuration: formatISODuration(dur),
		MinBufferTime:             "PT2S",
		Profiles:                  "urn:mpeg:dash:profile:isoff-live:2011",
		Period: dashPeriod{
			ID:             "0",
			AdaptationSets: sets,
		},
	}

	raw, err := xml.MarshalIndent(mpd, "", "  ")
	if err != nil {
		return "", err
	}
	return xml.Header + string(raw) + "\n", nil
}

func buildSegmentTimeline(segments []segmentEntry) *dashSegmentTimeline {
	entries := make([]dashTimelineS, 0, len(segments))
	for i, seg := range segments {
		ms := max(int64(1), int64(math.Round(seg.duration*1000)))
		entry := dashTimelineS{D: ms}
		if i == 0 {
			zero := int64(0)
			entry.T = &zero
		}
		entries = append(entries, entry)
	}
	return &dashSegmentTimeline{Entries: entries}
}

func parseHLSPlaylistSegments(playlistPath string) ([]segmentEntry, error) {
	raw, err := os.ReadFile(playlistPath)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	var segments []segmentEntry
	var pendingDur float64
	hasPending := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "#EXTINF:") {
			val := strings.TrimPrefix(trimmed, "#EXTINF:")
			durStr, _, _ := strings.Cut(val, ",")
			if d, err := strconv.ParseFloat(strings.TrimSpace(durStr), 64); err == nil && d > 0 {
				pendingDur = d
				hasPending = true
			}
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			continue
		}
		if hasPending {
			segments = append(segments, segmentEntry{
				filename: trimmed,
				duration: pendingDur,
			})
			hasPending = false
			pendingDur = 0
		}
	}
	if len(segments) == 0 {
		return nil, fmt.Errorf("playlist %s produced no media segments", playlistPath)
	}
	return segments, nil
}

func collectOutputFiles(rootDir string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(rootDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !d.IsDir() {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.Sort(files)
	return files, nil
}

func formatISODuration(d time.Duration) string {
	if d <= 0 {
		return "PT0S"
	}
	sec := d.Seconds()
	return fmt.Sprintf("PT%.3fS", sec)
}

func normalizeCodec(codec string) string {
	switch strings.ToLower(strings.TrimSpace(codec)) {
	case "hevc", "h265":
		return "hevc"
	case "av1":
		return "av1"
	default:
		return "h264"
	}
}

func primaryVideoEncoder(codec string) string {
	switch normalizeCodec(codec) {
	case "hevc":
		return "libx265"
	case "av1":
		return "libsvtav1"
	default:
		return "libx264"
	}
}

func videoCodecString(codec string, height int, hdr bool) string {
	switch normalizeCodec(codec) {
	case "hevc":
		if hdr {
			return "hvc1.2.4.L123.B0"
		}
		return "hvc1.1.6.L120.B0"
	case "av1":
		if hdr {
			return "av01.0.08M.10"
		}
		return "av01.0.08M.08"
	default:
		if hdr {
			return "avc1.6e0028"
		}
		if height >= 1080 {
			return "avc1.640028"
		}
		return "avc1.64001f"
	}
}

func selectAudioKbps(renditions []mediaprocport.RenditionSpec) int {
	best := 0
	for _, r := range renditions {
		if r.AudioKbps > best {
			best = r.AudioKbps
		}
	}
	if best <= 0 {
		return defaultAudioKbps
	}
	return best
}

func estimateVideoKbps(height int) int {
	switch {
	case height >= 2160:
		return 14000
	case height >= 1440:
		return 8000
	case height >= 1080:
		return 5000
	case height >= 720:
		return 2500
	case height >= 480:
		return 1200
	default:
		return 800
	}
}

func ensureEven(v int) int {
	if v <= 2 {
		return 2
	}
	return v - (v % 2)
}

func sanitizeName(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range trimmed {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func parseFiniteFloat(raw string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

func reportProgress(ctx context.Context, fn mediaprocport.ProgressFunc, pct int, stage string) {
	if fn != nil {
		fn(ctx, pct, stage)
	}
}

// nominalFPSCap maps fractional broadcast/NTSC frame rates (23.976, 29.97, 59.94, 119.88)
// onto their standard nominal tier ceilings (24, 30, 60, 120) so 59.94fps sources select 60fps tiers cleanly.
func nominalFPSCap(srcFPS float64) int {
	for _, nominal := range []int{24, 25, 30, 50, 60, 120} {
		ntsc := float64(nominal) * 1000.0 / 1001.0
		if math.Abs(srcFPS-float64(nominal)) <= 0.6 || math.Abs(srcFPS-ntsc) <= 0.6 {
			return nominal
		}
	}
	return max(1, int(math.Round(srcFPS)))
}

func isNTSCFractionalFPS(srcFPS float64) bool {
	for _, nominal := range []int{24, 30, 60, 120} {
		ntsc := float64(nominal) * 1000.0 / 1001.0
		if math.Abs(srcFPS-ntsc) < 0.03 && math.Abs(srcFPS-float64(nominal)) > 0.02 {
			return true
		}
	}
	return false
}

// downsampleFPSFilterValue preserves the 1001 NTSC fractional timebase when downsampling
// a 59.94fps (60000/1001) or 119.88fps (120000/1001) source to 30fps/24fps/60fps tiers,
// ensuring exact IDR keyframe and segment timestamp alignment across the entire ABR ladder.
func downsampleFPSFilterValue(srcFPS float64, targetFPS int) string {
	if isNTSCFractionalFPS(srcFPS) && (targetFPS == 24 || targetFPS == 30 || targetFPS == 60) {
		return fmt.Sprintf("%d000/1001", targetFPS)
	}
	return strconv.Itoa(targetFPS)
}
