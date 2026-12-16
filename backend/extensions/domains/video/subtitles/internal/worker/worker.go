// Package worker executes asynchronous automatic speech recognition (ASR) subtitle generation jobs.
package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/asr"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles/internal/codec"
)

const (
	jobLease            = 10 * time.Minute
	MaxSourceMediaBytes = 2 << 30 // 2 GiB cap on streamed ASR media input
	maxHLSPlaylistBytes = 1 << 20 // 1 MiB cap on HLS text playlist inspection
	maxHLSSegments      = 4096
)

// PlaybackManifestSummary matches transcode.manifests@1.0.0 via unnamed struct alias (zero cross-leaf Go import).
type PlaybackManifestSummary = struct {
	VideoUUID       string
	PartID          string
	Status          string
	AudioOnlyKey    string
	HLSMasterKey    string
	DASHManifestKey string
}

type ManifestReader interface {
	GetManifestSummary(ctx context.Context, videoUUID, partID string) (PlaybackManifestSummary, bool, error)
}

// ASRPayload carries the serialized job arguments for subtitles.asr.
type ASRPayload struct {
	VideoUUID          string `json:"videoUuid"`
	PartID             string `json:"partId"`
	SourceObjectKey    string `json:"sourceObjectKey,omitempty"`
	LanguageHint       string `json:"languageHint,omitempty"`
	Label              string `json:"label,omitempty"`
	RequestedByAccount string `json:"requestedByAccount"`
	RequestedByUID     int64  `json:"requestedByUid"`
}

// Handler builds the jobs.HandlerSpec for async ASR subtitle generation on jobs.QueueMedia.
func Handler(st api.Store, objects objectstore.Store, transcriber asr.Transcriber, manifests ManifestReader, clk clock.Source, randReader io.Reader) jobs.HandlerSpec {
	return HandlerWithMaxBytes(st, objects, transcriber, manifests, clk, randReader, MaxSourceMediaBytes)
}

// HandlerWithMaxBytes builds the ASR worker handler with an explicit max media source size ceiling.
func HandlerWithMaxBytes(st api.Store, objects objectstore.Store, transcriber asr.Transcriber, manifests ManifestReader, clk clock.Source, randReader io.Reader, maxSourceBytes int64) jobs.HandlerSpec {
	if maxSourceBytes <= 0 {
		maxSourceBytes = MaxSourceMediaBytes
	}
	return jobs.HandlerSpec{
		ID:    api.JobKindASR,
		Queue: jobs.QueueMedia,
		Kind:  api.JobKindASR,
		Lease: jobLease,
		Handle: func(ctx context.Context, job jobs.JobContext) error {
			return runASR(ctx, st, objects, transcriber, manifests, clk, randReader, maxSourceBytes, job)
		},
	}
}

func isPlaylistObjectKey(key string) bool {
	low := strings.ToLower(strings.TrimSpace(key))
	return strings.HasSuffix(low, ".m3u8") || strings.HasSuffix(low, ".m3u") || strings.HasSuffix(low, ".mpd")
}

func runASR(ctx context.Context, st api.Store, objects objectstore.Store, transcriber asr.Transcriber, manifests ManifestReader, clk clock.Source, randReader io.Reader, maxSourceBytes int64, job jobs.JobContext) error {
	if st == nil {
		return api.ErrStoreUnavailable
	}
	if objects == nil {
		return objectstore.ErrUnavailable
	}
	if transcriber == nil {
		return asr.ErrUnavailable
	}

	var p ASRPayload
	if err := json.Unmarshal(job.Payload, &p); err != nil {
		return fmt.Errorf("decode asr payload: %w", err)
	}
	p.VideoUUID = strings.TrimSpace(p.VideoUUID)
	p.PartID = strings.TrimSpace(p.PartID)
	p.SourceObjectKey = strings.TrimSpace(p.SourceObjectKey)
	p.LanguageHint = strings.TrimSpace(p.LanguageHint)
	p.Label = strings.TrimSpace(p.Label)
	if p.VideoUUID == "" || p.PartID == "" {
		return errors.New("incomplete asr job payload")
	}

	heartbeat := func(pct int, stage string) {
		if job.Heartbeat != nil {
			// Advisory progress heartbeat; ASR execution continues regardless.
			_ = job.Heartbeat(ctx, pct, stage)
		}
	}
	heartbeat(5, "resolving_media")

	// Prefer binary audio/media assets over HLS/DASH text playlists (.m3u8/.mpd must NEVER be sent as audio bytes to ASR).
	var directCandidates []string
	var hlsAudioFallbackKeys []string
	if manifests != nil {
		summary, ok, err := manifests.GetManifestSummary(ctx, p.VideoUUID, p.PartID)
		if err == nil && ok {
			if summary.AudioOnlyKey != "" && objectstore.ValidObjectKey(summary.AudioOnlyKey) {
				if !isPlaylistObjectKey(summary.AudioOnlyKey) {
					directCandidates = append(directCandidates, summary.AudioOnlyKey)
				} else if strings.HasSuffix(strings.ToLower(summary.AudioOnlyKey), ".m3u8") {
					hlsAudioFallbackKeys = append(hlsAudioFallbackKeys, summary.AudioOnlyKey)
				}
			}
			if summary.HLSMasterKey != "" && objectstore.ValidObjectKey(summary.HLSMasterKey) && strings.HasSuffix(strings.ToLower(summary.HLSMasterKey), ".m3u8") {
				hlsAudioFallbackKeys = append(hlsAudioFallbackKeys, summary.HLSMasterKey)
			}
		}
	}
	if p.SourceObjectKey != "" && objectstore.ValidObjectKey(p.SourceObjectKey) && !isPlaylistObjectKey(p.SourceObjectKey) {
		directCandidates = append(directCandidates, p.SourceObjectKey)
	}
	if len(directCandidates) == 0 && len(hlsAudioFallbackKeys) == 0 {
		return errors.New("no non-playlist audio or source media object available for ASR")
	}

	workDir, err := os.MkdirTemp("", "dokidoki-asr-*")
	if err != nil {
		return err
	}
	defer func() {
		// Temporary ASR scratch workspace holds no persisted state once subtitle is stored.
		_ = os.RemoveAll(workDir)
	}()

	heartbeat(15, "downloading_audio")
	var audioPath string
	var lastDownloadErr error
	for _, key := range directCandidates {
		dlPath, dlErr := downloadMediaStream(ctx, objects, key, workDir, maxSourceBytes)
		if dlErr == nil {
			audioPath = dlPath
			break
		}
		lastDownloadErr = dlErr
	}
	if audioPath == "" {
		for _, playlistKey := range hlsAudioFallbackKeys {
			dlPath, dlErr := assembleHLSFragmentedAudio(ctx, objects, playlistKey, workDir, maxSourceBytes)
			if dlErr == nil {
				audioPath = dlPath
				break
			}
			lastDownloadErr = dlErr
		}
	}
	if audioPath == "" {
		if lastDownloadErr == nil {
			lastDownloadErr = errors.New("no valid binary audio stream found")
		}
		return fmt.Errorf("download media for asr: %w", lastDownloadErr)
	}

	heartbeat(35, "transcribing")
	res, err := transcriber.Transcribe(ctx, asr.Request{
		AudioPath:    audioPath,
		LanguageHint: p.LanguageHint,
	})
	if err != nil {
		return fmt.Errorf("asr transcribe: %w", err)
	}

	rawVTT := strings.TrimSpace(res.WebVTT)
	if rawVTT == "" && len(res.Cues) > 0 {
		rawVTT = renderCuesToVTT(res.Cues)
	}
	if rawVTT == "" {
		return errors.New("asr returned empty transcript")
	}

	heartbeat(75, "validating_webvtt")
	parsed, err := codec.ParseAndConvert(api.FormatVTT, []byte(rawVTT))
	if err != nil {
		return fmt.Errorf("validate asr webvtt: %w", err)
	}

	now := clock.Now(clk).UTC()
	nowMillis := now.UnixMilli()
	subtitleID, err := entropy.UUIDv7At(entropy.Reader(randReader), now)
	if err != nil {
		return err
	}

	safeUUID := sanitizeKeySegment(p.VideoUUID)
	safePart := sanitizeKeySegment(p.PartID)
	vttKey := fmt.Sprintf("subtitles/%s/%s/%s.vtt", safeUUID, safePart, subtitleID)
	if !objectstore.ValidObjectKey(vttKey) {
		return objectstore.ErrInvalidKey
	}

	heartbeat(85, "uploading_subtitle")
	if _, err := objects.PutObject(ctx, objectstore.PutInput{
		Key:          vttKey,
		Body:         bytes.NewReader(parsed.VTTBytes),
		Size:         int64(len(parsed.VTTBytes)),
		ContentType:  "text/vtt; charset=utf-8",
		CacheControl: "public, max-age=31536000, immutable",
	}); err != nil {
		return fmt.Errorf("upload asr webvtt: %w", err)
	}

	lang := strings.TrimSpace(res.Language)
	if !codec.ValidLanguage(lang) {
		if codec.ValidLanguage(p.LanguageHint) {
			lang = p.LanguageHint
		} else {
			lang = "und"
		}
	}
	label := p.Label
	if label == "" {
		label = lang + " (ASR)"
	}

	if err := st.CreateSubtitle(ctx, api.Subtitle{
		SubtitleID:           subtitleID,
		VideoUUID:            p.VideoUUID,
		PartID:               p.PartID,
		Language:             lang,
		Label:                label,
		Format:               api.FormatVTT,
		Source:               api.SourceASR,
		ContributorAccountID: p.RequestedByAccount,
		ContributorUID:       p.RequestedByUID,
		RawObjectKey:         vttKey,
		VTTObjectKey:         vttKey,
		CueCount:             parsed.CueCount,
		CreatedAt:            nowMillis,
		UpdatedAt:            nowMillis,
	}); err != nil {
		return fmt.Errorf("persist asr subtitle: %w", err)
	}

	heartbeat(100, "ready")
	return nil
}

func downloadMediaStream(ctx context.Context, objects objectstore.Store, key, workDir string, maxBytes int64) (string, error) {
	base := path.Base(key)
	if base == "" || base == "." || base == "/" || isPlaylistObjectKey(base) {
		base = "media.bin"
	}
	dst := filepath.Join(workDir, base)
	got, err := objects.GetObject(ctx, objectstore.GetInput{Key: key})
	if err != nil {
		return "", err
	}
	if (got.Info.Size > 0 && got.Info.Size > maxBytes) || (got.ContentLength > 0 && got.ContentLength > maxBytes) {
		_ = got.Body.Close() // Closing oversized object stream before rejecting ASR input.
		return "", fmt.Errorf("source media %s exceeds maximum size (%d bytes)", key, maxBytes)
	}

	outFile, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		_ = got.Body.Close() // Closing unread object stream when temp file creation fails.
		return "", err
	}

	written, copyErr := io.Copy(outFile, io.LimitReader(got.Body, maxBytes+1))
	closeBodyErr := got.Body.Close()
	closeFileErr := outFile.Close()
	if copyErr != nil || closeBodyErr != nil || closeFileErr != nil {
		_ = os.Remove(dst) // Clean up partial temp file immediately on transfer failure.
		return "", errors.Join(copyErr, closeBodyErr, closeFileErr)
	}
	if written > maxBytes {
		_ = os.Remove(dst) // Clean up oversized temp file immediately when stream exceeds cap.
		return "", fmt.Errorf("source media %s exceeded maximum size (%d bytes)", key, maxBytes)
	}
	if written == 0 {
		_ = os.Remove(dst) // Empty object cannot be transcribed.
		return "", fmt.Errorf("source media %s is empty", key)
	}
	return dst, nil
}

// assembleHLSFragmentedAudio resolves an HLS audio master or media playlist into a real binary CMAF fMP4 (.m4a)
// media file by concatenating the initialization segment (EXT-X-MAP) and sequential media segments without ever
// passing a text .m3u8 playlist to the ASR engine.
func assembleHLSFragmentedAudio(ctx context.Context, objects objectstore.Store, playlistKey, workDir string, maxBytes int64) (string, error) {
	playlistBody, err := readSmallTextObject(ctx, objects, playlistKey, maxHLSPlaylistBytes)
	if err != nil {
		return "", err
	}

	mediaPlaylistKey := playlistKey
	mediaPlaylistBody := playlistBody
	// If playlistKey is a master playlist referencing an audio media playlist, hop once to that child playlist.
	if childRel := findHLSAudioChildPlaylist(playlistBody); childRel != "" {
		resolved := resolveRelativeObjectKey(path.Dir(playlistKey), childRel)
		if !objectstore.ValidObjectKey(resolved) {
			return "", errors.New("invalid child audio playlist key in HLS manifest")
		}
		childBody, childErr := readSmallTextObject(ctx, objects, resolved, maxHLSPlaylistBytes)
		if childErr != nil {
			return "", childErr
		}
		mediaPlaylistKey = resolved
		mediaPlaylistBody = childBody
	}

	initRel, segRels := parseHLSMediaSegments(mediaPlaylistBody)
	if len(segRels) == 0 {
		return "", errors.New("HLS playlist contains no binary audio segments for ASR")
	}
	if len(segRels) > maxHLSSegments {
		return "", fmt.Errorf("HLS audio segment count %d exceeds limit %d", len(segRels), maxHLSSegments)
	}

	baseDir := path.Dir(mediaPlaylistKey)
	ext := ".m4a"
	if initRel == "" && strings.HasSuffix(strings.ToLower(segRels[0]), ".ts") {
		ext = ".ts"
	}
	dst := filepath.Join(workDir, "assembled_audio"+ext)
	outFile, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}

	var totalWritten int64
	appendPart := func(rel string) error {
		partKey := resolveRelativeObjectKey(baseDir, rel)
		if !objectstore.ValidObjectKey(partKey) {
			return fmt.Errorf("invalid HLS audio segment key %q", rel)
		}
		got, getErr := objects.GetObject(ctx, objectstore.GetInput{Key: partKey})
		if getErr != nil {
			return getErr
		}
		rem := maxBytes - totalWritten
		n, cErr := io.Copy(outFile, io.LimitReader(got.Body, rem+1))
		bErr := got.Body.Close()
		totalWritten += n
		if cErr != nil || bErr != nil {
			return errors.Join(cErr, bErr)
		}
		if totalWritten > maxBytes {
			return fmt.Errorf("assembled HLS audio exceeded maximum size (%d bytes)", maxBytes)
		}
		return nil
	}

	if initRel != "" {
		if err := appendPart(initRel); err != nil {
			_ = outFile.Close() // Release partial temp file handle before removing failed HLS assembly artifact.
			_ = os.Remove(dst)  // Clean up incomplete temp audio file on initialization segment failure.
			return "", err
		}
	}
	for _, segRel := range segRels {
		if err := appendPart(segRel); err != nil {
			_ = outFile.Close() // Release partial temp file handle before removing failed HLS assembly artifact.
			_ = os.Remove(dst)  // Clean up incomplete temp audio file on media segment failure.
			return "", err
		}
	}
	if err := outFile.Close(); err != nil {
		_ = os.Remove(dst) // Clean up incomplete temp audio file when descriptor flush/close fails.
		return "", err
	}
	if totalWritten == 0 {
		_ = os.Remove(dst) // Clean up zero-byte temp audio file before rejecting empty stream.
		return "", errors.New("assembled HLS audio is empty")
	}
	return dst, nil
}

func readSmallTextObject(ctx context.Context, objects objectstore.Store, key string, limit int64) (string, error) {
	got, err := objects.GetObject(ctx, objectstore.GetInput{Key: key})
	if err != nil {
		return "", err
	}
	data, readErr := io.ReadAll(io.LimitReader(got.Body, limit+1))
	closeErr := got.Body.Close()
	if readErr != nil || closeErr != nil {
		return "", errors.Join(readErr, closeErr)
	}
	if int64(len(data)) > limit {
		return "", fmt.Errorf("playlist object %s exceeds %d bytes", key, limit)
	}
	return string(data), nil
}

func resolveRelativeObjectKey(baseDir, rel string) string {
	rel = strings.TrimSpace(rel)
	if rel == "" || strings.Contains(rel, "://") || strings.HasPrefix(rel, "/") || strings.Contains(rel, "..") || strings.Contains(rel, "\\") {
		return ""
	}
	return path.Clean(path.Join(baseDir, rel))
}

func findHLSAudioChildPlaylist(playlist string) string {
	var firstVariantPlaylist string
	for _, line := range strings.Split(strings.ReplaceAll(playlist, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "#EXT-X-MEDIA:") && strings.Contains(trimmed, "TYPE=AUDIO") {
			if uri := extractQuotedURI(trimmed); strings.HasSuffix(strings.ToLower(uri), ".m3u8") {
				return uri
			}
		}
		if !strings.HasPrefix(trimmed, "#") && strings.HasSuffix(strings.ToLower(trimmed), ".m3u8") && firstVariantPlaylist == "" {
			firstVariantPlaylist = trimmed
		}
	}
	return firstVariantPlaylist
}

func parseHLSMediaSegments(playlist string) (initURI string, segments []string) {
	for _, line := range strings.Split(strings.ReplaceAll(playlist, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "#EXT-X-MAP:") {
			if uri := extractQuotedURI(trimmed); uri != "" && !isPlaylistObjectKey(uri) {
				initURI = uri
			}
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			continue
		}
		if !isPlaylistObjectKey(trimmed) {
			segments = append(segments, trimmed)
		}
	}
	return initURI, segments
}

func extractQuotedURI(tagLine string) string {
	idx := strings.Index(tagLine, `URI="`)
	if idx < 0 {
		return ""
	}
	rest := tagLine[idx+len(`URI="`):]
	end := strings.IndexByte(rest, '"')
	if end <= 0 {
		return ""
	}
	return strings.TrimSpace(rest[:end])
}

func renderCuesToVTT(cues []asr.Cue) string {
	var b strings.Builder
	b.WriteString("WEBVTT\n\n")
	for _, c := range cues {
		text := strings.TrimSpace(c.Text)
		if text == "" {
			continue
		}
		fmt.Fprintf(&b, "%s --> %s\n%s\n\n", formatVTTDuration(c.Start), formatVTTDuration(c.End), text)
	}
	return b.String()
}

func formatVTTDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	ms := d.Milliseconds()
	hours := ms / 3600000
	ms %= 3600000
	mins := ms / 60000
	ms %= 60000
	secs := ms / 1000
	remMS := ms % 1000
	return fmt.Sprintf("%02d:%02d:%02d.%03d", hours, mins, secs, remMS)
}

func sanitizeKeySegment(raw string) string {
	return strings.NewReplacer("/", "-", "\\", "-", "?", "-", "#", "-", "..", "-").Replace(strings.TrimSpace(raw))
}
