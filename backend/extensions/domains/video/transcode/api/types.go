// Package api defines persistence and playback manifest contracts owned by domains.transcode.
package api

import (
	"context"
	"errors"
)

const (
	StatusQueued     = "queued"
	StatusProcessing = "processing"
	StatusReady      = "ready"
	StatusFailed     = "failed"

	JobKindTranscode = "transcode.video"
)

var (
	ErrNotFound         = errors.New("transcode record not found")
	ErrStoreUnavailable = errors.New("transcode store unavailable")
)

// PlaybackManifestSummary is the unnamed struct alias exposed via transcode.manifests@1.0.0
// so sibling leaves (e.g. domains.subtitles) read playback manifest keys without importing transcode/api.
type PlaybackManifestSummary = struct {
	VideoUUID       string
	PartID          string
	Status          string
	AudioOnlyKey    string
	HLSMasterKey    string
	DASHManifestKey string
}

// ManifestReader is the narrow cross-leaf port provided via transcode.manifests@1.0.0.
type ManifestReader interface {
	GetManifestSummary(ctx context.Context, videoUUID, partID string) (PlaybackManifestSummary, bool, error)
}

type TranscodeJob struct {
	JobID             string
	VideoUUID         string
	PartID            string
	SourceObjectKey   string
	RequestedBy       string
	Codecs            []string
	MaxHeight         int
	PreserveHDR       bool
	NormalizeLoudness bool
	EmitAudioOnly     bool
	Status            string
	ProgressPct       int
	Stage             string
	ErrorCode         string
	CreatedAt         int64
	UpdatedAt         int64
	CompletedAt       *int64
}

type AudioTrackInfo struct {
	Index    int
	Language string
	Title    string
	Codec    string
	Channels int
}

type RenditionInfo struct {
	Name      string
	Codec     string
	Width     int
	Height    int
	MaxFPS    int
	VideoKbps int
	AudioKbps int
	HDR       bool
}

type CandidateCoverInfo struct {
	Index    int
	AssetKey string
	BlurHash string
	Width    int
	Height   int
}

type SpritesInfo struct {
	WebVTTKey   string
	SpriteKeys  []string
	ThumbWidth  int
	ThumbHeight int
	IntervalSec float64
	CueCount    int
}

type VideoRenditions struct {
	VideoUUID          string
	PartID             string
	HLSMasterKey       string
	DASHManifestKey    string
	AudioOnlyHLSKey    string
	HDRPreserved       bool
	LoudnessNormalized bool
	AudioTracks        []AudioTrackInfo
	Renditions         []RenditionInfo
	CandidateCovers    []CandidateCoverInfo
	Sprites            SpritesInfo
	DurationSeconds    float64
	UpdatedAt          int64
}

// Store defines the persistence contract owned by domains.transcode.
type Store interface {
	CreateJob(ctx context.Context, job TranscodeJob) error
	FindJobByID(ctx context.Context, jobID string) (TranscodeJob, bool, error)
	ListJobsByVideo(ctx context.Context, videoUUID, partID string, page, pageSize int) ([]TranscodeJob, int64, error)
	MarkProcessing(ctx context.Context, jobID, stage string, nowMillis int64) (bool, error)
	UpdateProgress(ctx context.Context, jobID string, progressPct int, stage string, nowMillis int64) error
	MarkReady(ctx context.Context, jobID string, nowMillis int64) error
	MarkFailed(ctx context.Context, jobID, errorCode string, nowMillis int64) error

	UpsertRenditions(ctx context.Context, doc VideoRenditions) error
	GetRenditions(ctx context.Context, videoUUID, partID string) (VideoRenditions, bool, error)
	ListRenditionsByVideo(ctx context.Context, videoUUID string) ([]VideoRenditions, error)
	GetManifestSummary(ctx context.Context, videoUUID, partID string) (PlaybackManifestSummary, bool, error)
}
