package httpapi

import (
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/transcode/api"
)

type TriggerTranscodeRequest struct {
	SourceObjectKey   string   `json:"sourceObjectKey"`
	Codecs            []string `json:"codecs,omitempty"`
	MaxHeight         int      `json:"maxHeight,omitempty"`
	PreserveHDR       *bool    `json:"preserveHdr,omitempty"`
	NormalizeLoudness *bool    `json:"normalizeLoudness,omitempty"`
	EmitAudioOnly     *bool    `json:"emitAudioOnly,omitempty"`
}

type TranscodeJobData struct {
	JobID             string   `json:"jobId"`
	VideoUUID         string   `json:"videoUuid"`
	PartID            string   `json:"partId"`
	SourceObjectKey   string   `json:"sourceObjectKey"`
	Codecs            []string `json:"codecs"`
	MaxHeight         int      `json:"maxHeight"`
	PreserveHDR       bool     `json:"preserveHdr"`
	NormalizeLoudness bool     `json:"normalizeLoudness"`
	EmitAudioOnly     bool     `json:"emitAudioOnly"`
	Status            string   `json:"status"`
	ProgressPct       int      `json:"progressPct"`
	Stage             string   `json:"stage"`
	ErrorCode         string   `json:"errorCode,omitempty"`
	CreatedAt         string   `json:"createdAt"`
	UpdatedAt         string   `json:"updatedAt"`
	CompletedAt       string   `json:"completedAt,omitempty"`
}

type AudioTrackData struct {
	Index    int    `json:"index"`
	Language string `json:"language"`
	Title    string `json:"title"`
	Codec    string `json:"codec"`
	Channels int    `json:"channels"`
}

type RenditionData struct {
	Name                string `json:"name"`
	Codec               string `json:"codec"`
	Width               int    `json:"width"`
	Height              int    `json:"height"`
	MaxFPS              int    `json:"maxFps"`
	VideoKbps           int    `json:"videoKbps"`
	AudioKbps           int    `json:"audioKbps"`
	HDR                 bool   `json:"hdr"`
	Locked              bool   `json:"locked"`
	RequiredEntitlement string `json:"requiredEntitlement,omitempty"`
}

type PlaybackManifestData struct {
	VideoUUID          string           `json:"videoUuid"`
	PartID             string           `json:"partId"`
	HLSMasterURL       string           `json:"hlsMasterUrl,omitempty"`
	DASHManifestURL    string           `json:"dashManifestUrl,omitempty"`
	AudioOnlyURL       string           `json:"audioOnlyUrl,omitempty"`
	HDRPreserved       bool             `json:"hdrPreserved"`
	LoudnessNormalized bool             `json:"loudnessNormalized"`
	DurationSeconds    float64          `json:"durationSeconds"`
	AudioTracks        []AudioTrackData `json:"audioTracks"`
	Renditions         []RenditionData  `json:"renditions"`
	ViewerIsVIP        bool             `json:"viewerIsVip"`
	MaxAllowedHeight   int              `json:"maxAllowedHeight,omitempty"`
	MaxAllowedFPS      int              `json:"maxAllowedFps,omitempty"`
	AllowHDR           bool             `json:"allowHdr"`
	ExpiresAt          string           `json:"expiresAt,omitempty"`
	UpdatedAt          string           `json:"updatedAt,omitempty"`
}

type CandidateCoverData struct {
	Index      int    `json:"index"`
	PartID     string `json:"partId"`
	AssetKey   string `json:"assetKey"`
	PreviewURL string `json:"previewUrl"`
	BlurHash   string `json:"blurhash"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	ExpiresAt  string `json:"expiresAt,omitempty"`
}

type SpritesData struct {
	VideoUUID   string   `json:"videoUuid"`
	PartID      string   `json:"partId"`
	WebVTTURL   string   `json:"webvttUrl"`
	SpriteURLs  []string `json:"spriteUrls"`
	ThumbWidth  int      `json:"thumbWidth"`
	ThumbHeight int      `json:"thumbHeight"`
	IntervalSec float64  `json:"intervalSec"`
	CueCount    int      `json:"cueCount"`
	ExpiresAt   string   `json:"expiresAt,omitempty"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toJobData(j api.TranscodeJob) TranscodeJobData {
	codecs := j.Codecs
	if codecs == nil {
		codecs = []string{}
	}
	out := TranscodeJobData{
		JobID:             j.JobID,
		VideoUUID:         j.VideoUUID,
		PartID:            j.PartID,
		SourceObjectKey:   j.SourceObjectKey,
		Codecs:            codecs,
		MaxHeight:         j.MaxHeight,
		PreserveHDR:       j.PreserveHDR,
		NormalizeLoudness: j.NormalizeLoudness,
		EmitAudioOnly:     j.EmitAudioOnly,
		Status:            j.Status,
		ProgressPct:       j.ProgressPct,
		Stage:             j.Stage,
		ErrorCode:         j.ErrorCode,
		CreatedAt:         formatMillis(j.CreatedAt),
		UpdatedAt:         formatMillis(j.UpdatedAt),
	}
	if j.CompletedAt != nil {
		out.CompletedAt = formatMillis(*j.CompletedAt)
	}
	return out
}
