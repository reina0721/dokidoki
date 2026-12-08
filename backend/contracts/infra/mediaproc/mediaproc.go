// Package mediaproc defines vendor-neutral media probing, transcoding, sprite, and image-processing contracts.
package mediaproc

import (
	"context"
	"errors"
	"time"
)

var (
	ErrUnavailable = errors.New("media processor unavailable")
	ErrInvalidMedia = errors.New("invalid or unsupported media input")
)

type VideoStreamInfo struct {
	Codec          string
	Width          int
	Height         int
	FPS            float64
	BitRate        int64
	PixFmt         string
	ColorPrimaries string
	ColorTransfer  string
	ColorSpace     string
	IsHDR          bool
}

type AudioStreamInfo struct {
	Index      int
	Codec      string
	Channels   int
	SampleRate int
	BitRate    int64
	Language   string
	Title      string
}

type MediaInfo struct {
	FormatName string
	Duration   time.Duration
	SizeBytes  int64
	Video      *VideoStreamInfo
	Audio      []AudioStreamInfo
}

type RenditionSpec struct {
	Name      string // e.g. "360p", "720p", "1080p60", "2160p60"
	Width     int
	Height    int
	MaxFPS    int
	VideoKbps int
	AudioKbps int
	Codec     string // "h264", "hevc", "av1"
	HDR       bool
}

type TranscodeRequest struct {
	InputPath         string
	OutputDir         string
	Renditions        []RenditionSpec
	NormalizeLoudness bool // EBU R128 (-14 LUFS)
	EmitAudioOnly     bool
	PreserveHDR       bool
	EmitHLS           bool
	EmitDASH          bool
}

type TranscodeResult struct {
	Info             MediaInfo
	HLSMasterPath    string
	DASHManifestPath string
	AudioOnlyHLSPath string
	OutputFiles      []string
	Renditions       []RenditionSpec
	HDRPreserved     bool
	LoudnessApplied  bool
	AudioTrackCount  int
}

type SpriteRequest struct {
	InputPath   string
	OutputDir   string
	ThumbWidth  int
	ThumbHeight int
	Columns     int
	Rows        int
	IntervalSec float64
	Format      string // "webp" or "jpg"
}

type SpriteResult struct {
	SpritePaths []string
	WebVTTPath  string
	WebVTTBody  string
	ThumbWidth  int
	ThumbHeight int
	IntervalSec float64
	CueCount    int
}

type ImageSizeSpec struct {
	Preset    string // e.g. "thumb", "medium", "large"
	MaxWidth  int
	MaxHeight int
	Format    string // "webp", "avif", "jpeg", "png"
	Quality   int
}

type WatermarkSpec struct {
	Enabled bool
	Text    string
	Opacity float64
}

type EXIFMetadata struct {
	Make         string
	Model        string
	LensModel    string
	FocalLength  string
	Aperture     string
	ExposureTime string
	ISO          int
	TakenAt      int64
	Orientation  int
	ColorSpace   string
	HasGPS       bool
	GPSScrubbed  bool
}

type ImageRequest struct {
	InputPath         string
	OutputDir         string
	Sizes             []ImageSizeSpec
	Watermark         WatermarkSpec
	ExtractEXIF       bool
	StripGPS          bool
	ExtractPalette    bool
	PaletteMaxColors  int
	ScrubOriginalEXIF bool
}

type ImageVariant struct {
	Preset string
	Format string
	Width  int
	Height int
	Path   string
	Bytes  int64
}

type ImageResult struct {
	Width                int
	Height               int
	BlurHash             string
	Variants             []ImageVariant
	EXIF                 *EXIFMetadata
	DominantColors       []string
	EXIFScrubbed         bool
	ScrubbedOriginalPath string
}

type ProgressFunc func(ctx context.Context, pct int, stage string)

type Processor interface {
	Probe(ctx context.Context, inputPath string) (MediaInfo, error)
	TranscodeAdaptive(ctx context.Context, req TranscodeRequest, progress ProgressFunc) (TranscodeResult, error)
	ExtractCandidateCovers(ctx context.Context, inputPath, outputDir string, count int) ([]string, error)
	GenerateSprites(ctx context.Context, req SpriteRequest) (SpriteResult, error)
	ProcessImage(ctx context.Context, req ImageRequest) (ImageResult, error)
}
