package processor

import (
	"context"
	"strconv"
	"strings"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace = "integrations.mediaproc"

	DefaultFFmpegBin  = "ffmpeg"
	DefaultFFprobeBin = "ffprobe"
	DefaultMaxPixels  = int64(67108864) // 64 megapixels decompression-bomb guard
	DefaultThreads    = 0
	MaxThreads        = 256
)

type Settings struct {
	FFmpegBin  string `json:"ffmpeg_bin"`
	FFprobeBin string `json:"ffprobe_bin"`
	MaxPixels  int64  `json:"max_pixels"`
	Threads    int    `json:"threads"`
}

func normalizeSettings(s Settings) Settings {
	s.FFmpegBin = strings.TrimSpace(s.FFmpegBin)
	if s.FFmpegBin == "" {
		s.FFmpegBin = DefaultFFmpegBin
	}
	s.FFprobeBin = strings.TrimSpace(s.FFprobeBin)
	if s.FFprobeBin == "" {
		s.FFprobeBin = DefaultFFprobeBin
	}
	if s.MaxPixels <= 0 {
		s.MaxPixels = DefaultMaxPixels
	}
	if s.Threads < 0 {
		s.Threads = DefaultThreads
	} else if s.Threads > MaxThreads {
		s.Threads = MaxThreads
	}
	return s
}

func SchemaSpec() runtimecfg.SchemaSpec {
	minPixels := float64(1)
	minThreads := float64(0)
	maxThreads := float64(MaxThreads)
	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     Namespace,
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "ffmpeg_bin",
				Type:           runtimecfg.TypeString,
				Default:        DefaultFFmpegBin,
				Group:          "mediaproc",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.mediaproc.ffmpeg_bin",
			},
			{
				Key:            "ffprobe_bin",
				Type:           runtimecfg.TypeString,
				Default:        DefaultFFprobeBin,
				Group:          "mediaproc",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.mediaproc.ffprobe_bin",
			},
			{
				Key:            "max_pixels",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxPixels,
				Min:            &minPixels,
				Group:          "mediaproc",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.mediaproc.max_pixels",
			},
			{
				Key:            "threads",
				Type:           runtimecfg.TypeInt,
				Default:        int64(DefaultThreads),
				Min:            &minThreads,
				Max:            &maxThreads,
				Group:          "mediaproc",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.mediaproc.threads",
			},
		},
	}
}

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
	}
	if s == nil {
		return normalizeSettings(Settings{}), nil
	}

	ffmpegBin := DefaultFFmpegBin
	if raw, ok := s.Lookup("MEDIAPROC_FFMPEG_BIN"); ok {
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			ffmpegBin = trimmed
		}
	}

	ffprobeBin := DefaultFFprobeBin
	if raw, ok := s.Lookup("MEDIAPROC_FFPROBE_BIN"); ok {
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			ffprobeBin = trimmed
		}
	}

	maxPixels := DefaultMaxPixels
	if raw, ok := s.Lookup("MEDIAPROC_MAX_PIXELS"); ok {
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			parsed, err := strconv.ParseInt(trimmed, 10, 64)
			if err != nil || parsed <= 0 {
				return Settings{}, configport.InvalidField(s, "MEDIAPROC_MAX_PIXELS")
			}
			maxPixels = parsed
		}
	}

	threads := DefaultThreads
	if raw, ok := s.Lookup("MEDIAPROC_THREADS"); ok {
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			parsed, err := strconv.Atoi(trimmed)
			if err != nil || parsed < 0 {
				return Settings{}, configport.InvalidField(s, "MEDIAPROC_THREADS")
			}
			threads = parsed
		}
	}

	return Settings{
		FFmpegBin:  ffmpegBin,
		FFprobeBin: ffprobeBin,
		MaxPixels:  maxPixels,
		Threads:    threads,
	}, nil
}
