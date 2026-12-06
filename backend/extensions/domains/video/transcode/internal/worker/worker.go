// Package worker runs asynchronous FFmpeg adaptive transcoding, cover extraction, and sprite generation jobs.
package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/mediaproc"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/transcode/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/transcode/internal/ladder"
)

const (
	jobLease             = 10 * time.Minute
	candidateCoverCount  = 4
	spriteThumbWidth     = 160
	spriteThumbHeight    = 90
	spriteGridColumns    = 10
	spriteGridRows       = 10
	immutableCacheHeader = "public, max-age=31536000, immutable"
)

// TranscodePayload carries the serialized job arguments for transcode.video.
type TranscodePayload struct {
	JobID             string   `json:"jobId"`
	VideoUUID         string   `json:"videoUuid"`
	PartID            string   `json:"partId"`
	SourceObjectKey   string   `json:"sourceObjectKey"`
	Codecs            []string `json:"codecs"`
	MaxHeight         int      `json:"maxHeight"`
	PreserveHDR       bool     `json:"preserveHdr"`
	NormalizeLoudness bool     `json:"normalizeLoudness"`
	EmitAudioOnly     bool     `json:"emitAudioOnly"`
}

// Handler builds the jobs.HandlerSpec for async adaptive video transcoding on jobs.QueueMedia.
func Handler(st api.Store, objects objectstore.Store, proc mediaproc.Processor, clk clock.Source) jobs.HandlerSpec {
	return jobs.HandlerSpec{
		ID:    api.JobKindTranscode,
		Queue: jobs.QueueMedia,
		Kind:  api.JobKindTranscode,
		Lease: jobLease,
		Handle: func(ctx context.Context, job jobs.JobContext) error {
			return runTranscode(ctx, st, objects, proc, clk, job)
		},
	}
}

func runTranscode(ctx context.Context, st api.Store, objects objectstore.Store, proc mediaproc.Processor, clk clock.Source, job jobs.JobContext) error {
	if st == nil {
		return api.ErrStoreUnavailable
	}
	if objects == nil {
		return objectstore.ErrUnavailable
	}
	if proc == nil {
		return mediaproc.ErrUnavailable
	}

	var p TranscodePayload
	if err := json.Unmarshal(job.Payload, &p); err != nil {
		return fmt.Errorf("decode transcode job payload: %w", err)
	}
	p.JobID = strings.TrimSpace(p.JobID)
	p.VideoUUID = strings.TrimSpace(p.VideoUUID)
	p.PartID = strings.TrimSpace(p.PartID)
	p.SourceObjectKey = strings.TrimSpace(p.SourceObjectKey)

	failJob := func(code string, cause error) error {
		if p.JobID != "" {
			// Best-effort status transition before propagating job error back to the queue runner.
			_ = st.MarkFailed(ctx, p.JobID, code, clock.Now(clk).UnixMilli())
		}
		return cause
	}

	if p.JobID == "" || p.VideoUUID == "" || p.PartID == "" || !objectstore.ValidObjectKey(p.SourceObjectKey) {
		return failJob("invalid_payload", errors.New("incomplete or invalid transcode payload"))
	}

	claimed, err := st.MarkProcessing(ctx, p.JobID, "downloading", clock.Now(clk).UnixMilli())
	if err != nil {
		return err
	}
	if !claimed {
		return nil
	}

	report := func(pct int, stage string) {
		if job.Heartbeat != nil {
			// Advisory job progress heartbeat; transcode continues even if heartbeat update lags.
			_ = job.Heartbeat(ctx, pct, stage)
		}
		// Best-effort progress projection for creator status polling.
		_ = st.UpdateProgress(ctx, p.JobID, pct, stage, clock.Now(clk).UnixMilli())
	}

	report(5, "downloading")

	workDir, err := os.MkdirTemp("", "dokidoki-transcode-*")
	if err != nil {
		return failJob("workspace_failed", err)
	}
	defer func() {
		// Temporary transcode scratch directory holds no persisted state after upload completes.
		_ = os.RemoveAll(workDir)
	}()

	sourcePath := filepath.Join(workDir, "source.bin")
	if err := downloadObject(ctx, objects, p.SourceObjectKey, sourcePath); err != nil {
		return failJob("download_failed", fmt.Errorf("download source %s: %w", p.SourceObjectKey, err))
	}

	transcodeDir := filepath.Join(workDir, "renditions")
	if err := os.MkdirAll(transcodeDir, 0o700); err != nil {
		return failJob("workspace_failed", err)
	}

	specs := ladder.Build(p.Codecs, p.MaxHeight, p.PreserveHDR)
	report(10, "transcoding")
	res, err := proc.TranscodeAdaptive(ctx, mediaproc.TranscodeRequest{
		InputPath:         sourcePath,
		OutputDir:         transcodeDir,
		Renditions:        specs,
		NormalizeLoudness: p.NormalizeLoudness,
		EmitAudioOnly:     p.EmitAudioOnly,
		PreserveHDR:       p.PreserveHDR,
		EmitHLS:           true,
		EmitDASH:          true,
	}, func(cbCtx context.Context, pct int, stage string) {
		if pct < 0 {
			pct = 0
		}
		if pct > 100 {
			pct = 100
		}
		mapped := 10 + (pct * 60 / 100)
		if job.Heartbeat != nil {
			// Advisory processor progress forwarded to the job lease heartbeat.
			_ = job.Heartbeat(cbCtx, mapped, stage)
		}
		// Best-effort progress projection while FFmpeg encodes segments.
		_ = st.UpdateProgress(cbCtx, p.JobID, mapped, stage, clock.Now(clk).UnixMilli())
	})
	if err != nil {
		return failJob("transcode_failed", fmt.Errorf("transcode adaptive: %w", err))
	}

	report(72, "uploading_renditions")
	safeUUID := sanitizeKeySegment(p.VideoUUID)
	safePart := sanitizeKeySegment(p.PartID)
	versionTS := clock.Now(clk).UnixMilli()
	rendPrefix := fmt.Sprintf("renditions/%s/%s/v%d", safeUUID, safePart, versionTS)

	filesToUpload, err := resolveOutputFiles(transcodeDir, res.OutputFiles)
	if err != nil {
		return failJob("upload_failed", err)
	}

	var hlsMasterKey, dashManifestKey, audioOnlyHLSKey string
	cleanHLS := filepath.Clean(res.HLSMasterPath)
	cleanDASH := filepath.Clean(res.DASHManifestPath)
	cleanAudioOnly := filepath.Clean(res.AudioOnlyHLSPath)

	for _, fullPath := range filesToUpload {
		rel, relErr := filepath.Rel(transcodeDir, fullPath)
		if relErr != nil {
			return failJob("upload_failed", relErr)
		}
		relSlash := filepath.ToSlash(rel)
		objKey := rendPrefix + "/" + relSlash
		if !objectstore.ValidObjectKey(objKey) {
			return failJob("upload_failed", fmt.Errorf("%w: %s", objectstore.ErrInvalidKey, objKey))
		}
		if err := uploadFile(ctx, objects, fullPath, objKey, contentTypeForMediaPath(relSlash)); err != nil {
			return failJob("upload_failed", fmt.Errorf("upload rendition %s: %w", objKey, err))
		}
		cleaned := filepath.Clean(fullPath)
		if res.HLSMasterPath != "" && cleaned == cleanHLS {
			hlsMasterKey = objKey
		}
		if res.DASHManifestPath != "" && cleaned == cleanDASH {
			dashManifestKey = objKey
		}
		if res.AudioOnlyHLSPath != "" && cleaned == cleanAudioOnly {
			audioOnlyHLSKey = objKey
		}
	}

	report(80, "extracting_covers")
	coversRawDir := filepath.Join(workDir, "covers-raw")
	coverPaths, err := proc.ExtractCandidateCovers(ctx, sourcePath, coversRawDir, candidateCoverCount)
	if err != nil {
		return failJob("covers_failed", fmt.Errorf("extract candidate covers: %w", err))
	}
	candidateCovers := make([]api.CandidateCoverInfo, 0, len(coverPaths))
	for i, rawCoverPath := range coverPaths {
		outDir := filepath.Join(workDir, fmt.Sprintf("cover-proc-%d", i))
		imgRes, imgErr := proc.ProcessImage(ctx, mediaproc.ImageRequest{
			InputPath: rawCoverPath,
			OutputDir: outDir,
			Sizes: []mediaproc.ImageSizeSpec{
				{Preset: "cover", MaxWidth: 1280, MaxHeight: 720, Format: "webp", Quality: 82},
			},
		})
		if imgErr != nil {
			return failJob("covers_failed", fmt.Errorf("process candidate cover %d: %w", i, imgErr))
		}
		uploadPath := rawCoverPath
		ct := "image/jpeg"
		width := imgRes.Width
		height := imgRes.Height
		if len(imgRes.Variants) > 0 {
			v := imgRes.Variants[0]
			uploadPath = v.Path
			ct = "image/" + v.Format
			if v.Width > 0 {
				width = v.Width
			}
			if v.Height > 0 {
				height = v.Height
			}
		}
		coverKey := fmt.Sprintf("covers/%s/%s/candidate_%d.webp", safeUUID, safePart, i)
		if err := uploadFile(ctx, objects, uploadPath, coverKey, ct); err != nil {
			return failJob("covers_failed", fmt.Errorf("upload candidate cover %d: %w", i, err))
		}
		candidateCovers = append(candidateCovers, api.CandidateCoverInfo{
			Index:    i,
			AssetKey: coverKey,
			BlurHash: imgRes.BlurHash,
			Width:    width,
			Height:   height,
		})
	}

	report(90, "generating_sprites")
	spritesDir := filepath.Join(workDir, "sprites")
	spriteRes, err := proc.GenerateSprites(ctx, mediaproc.SpriteRequest{
		InputPath:   sourcePath,
		OutputDir:   spritesDir,
		ThumbWidth:  spriteThumbWidth,
		ThumbHeight: spriteThumbHeight,
		Columns:     spriteGridColumns,
		Rows:        spriteGridRows,
		Format:      "webp",
	})
	if err != nil {
		return failJob("sprites_failed", fmt.Errorf("generate sprites: %w", err))
	}

	spriteKeys := make([]string, 0, len(spriteRes.SpritePaths))
	for _, sp := range spriteRes.SpritePaths {
		base := filepath.Base(sp)
		spKey := fmt.Sprintf("sprites/%s/%s/%s", safeUUID, safePart, base)
		if !objectstore.ValidObjectKey(spKey) {
			return failJob("sprites_failed", fmt.Errorf("%w: %s", objectstore.ErrInvalidKey, spKey))
		}
		if err := uploadFile(ctx, objects, sp, spKey, contentTypeForMediaPath(base)); err != nil {
			return failJob("sprites_failed", fmt.Errorf("upload sprite %s: %w", spKey, err))
		}
		spriteKeys = append(spriteKeys, spKey)
	}

	vttKey := ""
	if spriteRes.WebVTTPath != "" {
		vttKey = fmt.Sprintf("sprites/%s/%s/sprites.vtt", safeUUID, safePart)
		if err := uploadFile(ctx, objects, spriteRes.WebVTTPath, vttKey, "text/vtt; charset=utf-8"); err != nil {
			return failJob("sprites_failed", fmt.Errorf("upload sprite webvtt: %w", err))
		}
	}

	audioTracks := make([]api.AudioTrackInfo, 0, len(res.Info.Audio))
	for _, a := range res.Info.Audio {
		audioTracks = append(audioTracks, api.AudioTrackInfo{
			Index:    a.Index,
			Language: a.Language,
			Title:    a.Title,
			Codec:    a.Codec,
			Channels: a.Channels,
		})
	}
	rendInfos := make([]api.RenditionInfo, 0, len(res.Renditions))
	for _, r := range res.Renditions {
		rendInfos = append(rendInfos, api.RenditionInfo{
			Name:      r.Name,
			Codec:     r.Codec,
			Width:     r.Width,
			Height:    r.Height,
			MaxFPS:    r.MaxFPS,
			VideoKbps: r.VideoKbps,
			AudioKbps: r.AudioKbps,
			HDR:       r.HDR,
		})
	}

	nowMillis := clock.Now(clk).UnixMilli()
	if err := st.UpsertRenditions(ctx, api.VideoRenditions{
		VideoUUID:          p.VideoUUID,
		PartID:             p.PartID,
		HLSMasterKey:       hlsMasterKey,
		DASHManifestKey:    dashManifestKey,
		AudioOnlyHLSKey:    audioOnlyHLSKey,
		HDRPreserved:       res.HDRPreserved,
		LoudnessNormalized: res.LoudnessApplied,
		AudioTracks:        audioTracks,
		Renditions:         rendInfos,
		CandidateCovers:    candidateCovers,
		Sprites: api.SpritesInfo{
			WebVTTKey:   vttKey,
			SpriteKeys:  spriteKeys,
			ThumbWidth:  spriteRes.ThumbWidth,
			ThumbHeight: spriteRes.ThumbHeight,
			IntervalSec: spriteRes.IntervalSec,
			CueCount:    spriteRes.CueCount,
		},
		DurationSeconds: res.Info.Duration.Seconds(),
		UpdatedAt:       nowMillis,
	}); err != nil {
		return failJob("persist_failed", fmt.Errorf("persist video renditions: %w", err))
	}

	if err := st.MarkReady(ctx, p.JobID, nowMillis); err != nil {
		return err
	}
	if job.Heartbeat != nil {
		// Final advisory progress heartbeat after durable ready transition.
		_ = job.Heartbeat(ctx, 100, "ready")
	}
	return nil
}

func downloadObject(ctx context.Context, objects objectstore.Store, key, dstPath string) error {
	got, err := objects.GetObject(ctx, objectstore.GetInput{Key: key})
	if err != nil {
		return err
	}
	f, err := os.Create(dstPath)
	if err != nil {
		_ = got.Body.Close() // Closing unread object stream before propagating local file create error.
		return err
	}
	_, copyErr := io.Copy(f, got.Body)
	closeBodyErr := got.Body.Close()
	closeFileErr := f.Close()
	return errors.Join(copyErr, closeBodyErr, closeFileErr)
}

func uploadFile(ctx context.Context, objects objectstore.Store, srcPath, key, contentType string) error {
	st, err := os.Stat(srcPath)
	if err != nil {
		return err
	}
	f, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	_, putErr := objects.PutObject(ctx, objectstore.PutInput{
		Key:          key,
		Body:         f,
		Size:         st.Size(),
		ContentType:  contentType,
		CacheControl: immutableCacheHeader,
	})
	closeErr := f.Close()
	return errors.Join(putErr, closeErr)
}

func resolveOutputFiles(rootDir string, listed []string) ([]string, error) {
	if len(listed) > 0 {
		out := slices.Clone(listed)
		slices.Sort(out)
		return out, nil
	}
	var discovered []string
	err := filepath.WalkDir(rootDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !d.IsDir() {
			discovered = append(discovered, p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.Sort(discovered)
	return discovered, nil
}

func sanitizeKeySegment(raw string) string {
	return strings.NewReplacer("/", "-", "\\", "-", "?", "-", "#", "-", "..", "-").Replace(strings.TrimSpace(raw))
}

func contentTypeForMediaPath(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".m3u8":
		return "application/vnd.apple.mpegurl"
	case ".mpd":
		return "application/dash+xml"
	case ".mp4":
		return "video/mp4"
	case ".m4s":
		return "video/iso.segment"
	case ".webp":
		return "image/webp"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".vtt":
		return "text/vtt; charset=utf-8"
	default:
		return "application/octet-stream"
	}
}
