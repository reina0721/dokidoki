package processor

import (
	"context"
	"strconv"
	"strings"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

const (
	DefaultFFmpegBin  = "ffmpeg"
	DefaultFFprobeBin = "ffprobe"
	DefaultMaxPixels  = int64(67108864) // 64 megapixels decompression-bomb guard
	DefaultThreads    = 0
)

type Settings struct {
	FFmpegBin  string
	FFprobeBin string
	MaxPixels  int64
	Threads    int
}

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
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
