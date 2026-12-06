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

const jobLease = 10 * time.Minute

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
	return jobs.HandlerSpec{
		ID:    api.JobKindASR,
		Queue: jobs.QueueMedia,
		Kind:  api.JobKindASR,
		Lease: jobLease,
		Handle: func(ctx context.Context, job jobs.JobContext) error {
			return runASR(ctx, st, objects, transcriber, manifests, clk, randReader, job)
		},
	}
}

func runASR(ctx context.Context, st api.Store, objects objectstore.Store, transcriber asr.Transcriber, manifests ManifestReader, clk clock.Source, randReader io.Reader, job jobs.JobContext) error {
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

	var candidates []string
	if manifests != nil {
		summary, ok, err := manifests.GetManifestSummary(ctx, p.VideoUUID, p.PartID)
		if err == nil && ok {
			if summary.AudioOnlyKey != "" && objectstore.ValidObjectKey(summary.AudioOnlyKey) {
				candidates = append(candidates, summary.AudioOnlyKey)
			}
			if summary.HLSMasterKey != "" && objectstore.ValidObjectKey(summary.HLSMasterKey) {
				candidates = append(candidates, summary.HLSMasterKey)
			}
		}
	}
	if p.SourceObjectKey != "" && objectstore.ValidObjectKey(p.SourceObjectKey) {
		candidates = append(candidates, p.SourceObjectKey)
	}
	if len(candidates) == 0 {
		return errors.New("no audio or source media object available for ASR")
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
	for _, key := range candidates {
		dlPath, dlErr := downloadMediaInput(ctx, objects, key, workDir)
		if dlErr == nil {
			audioPath = dlPath
			break
		}
		lastDownloadErr = dlErr
	}
	if audioPath == "" {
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

func downloadMediaInput(ctx context.Context, objects objectstore.Store, key, workDir string) (string, error) {
	base := path.Base(key)
	if base == "" || base == "." || base == "/" {
		base = "media.bin"
	}
	dst := filepath.Join(workDir, base)
	data, err := readObjectBytes(ctx, objects, key)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(dst, data, 0o600); err != nil {
		return "", err
	}
	if strings.HasSuffix(strings.ToLower(key), ".m3u8") {
		baseDir := path.Dir(key)
		downloadReferencedHLSAssets(ctx, objects, baseDir, workDir, string(data), 0)
	}
	return dst, nil
}

func downloadReferencedHLSAssets(ctx context.Context, objects objectstore.Store, baseObjDir, localDir, playlist string, depth int) {
	if depth > 2 {
		return
	}
	for _, line := range strings.Split(playlist, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		var relURI string
		if strings.HasPrefix(trimmed, "#") {
			if idx := strings.Index(trimmed, `URI="`); idx >= 0 {
				rest := trimmed[idx+len(`URI="`):]
				if end := strings.IndexByte(rest, '"'); end > 0 {
					relURI = rest[:end]
				}
			}
		} else {
			relURI = trimmed
		}
		if relURI == "" || strings.Contains(relURI, "://") || strings.HasPrefix(relURI, "/") || strings.Contains(relURI, "..") {
			continue
		}
		objKey := path.Clean(path.Join(baseObjDir, relURI))
		if !objectstore.ValidObjectKey(objKey) {
			continue
		}
		data, err := readObjectBytes(ctx, objects, objKey)
		if err != nil {
			continue
		}
		targetPath := filepath.Join(localDir, filepath.FromSlash(relURI))
		if err := os.MkdirAll(filepath.Dir(targetPath), 0o700); err != nil {
			continue
		}
		if err := os.WriteFile(targetPath, data, 0o600); err != nil {
			continue
		}
		if strings.HasSuffix(strings.ToLower(relURI), ".m3u8") {
			downloadReferencedHLSAssets(ctx, objects, path.Dir(objKey), filepath.Dir(targetPath), string(data), depth+1)
		}
	}
}

func readObjectBytes(ctx context.Context, objects objectstore.Store, key string) ([]byte, error) {
	got, err := objects.GetObject(ctx, objectstore.GetInput{Key: key})
	if err != nil {
		return nil, err
	}
	data, readErr := io.ReadAll(got.Body)
	closeErr := got.Body.Close()
	if readErr != nil || closeErr != nil {
		return nil, errors.Join(readErr, closeErr)
	}
	return data, nil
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
