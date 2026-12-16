package ffmpeg

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	mediaprocport "github.com/reina0721/dokidoki/backend/contracts/infra/mediaproc"
)

// EncodeStillImage transcodes a PNG intermediate file into WebP or AVIF via ffmpeg.
func (e *Engine) EncodeStillImage(ctx context.Context, srcPNG, dstPath, format string, quality int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if quality <= 0 || quality > 100 {
		quality = 85
	}

	switch strings.ToLower(strings.TrimSpace(format)) {
	case "webp":
		args := []string{
			"-y",
			"-hide_banner",
			"-loglevel", "error",
			"-protocol_whitelist", localInputProtocols,
			"-i", srcPNG,
			"-c:v", "libwebp",
			"-quality", strconv.Itoa(quality),
			dstPath,
		}
		_, err := runCommand(ctx, e.ffmpegBin, args)
		return err

	case "avif":
		crf := qualityToAV1CRF(quality)
		aomArgs := []string{
			"-y",
			"-hide_banner",
			"-loglevel", "error",
			"-protocol_whitelist", localInputProtocols,
			"-i", srcPNG,
			"-c:v", "libaom-av1",
			"-still-picture", "1",
			"-cpu-used", "6",
			"-crf", strconv.Itoa(crf),
			"-pix_fmt", "yuv420p",
			dstPath,
		}
		_, err := runCommand(ctx, e.ffmpegBin, aomArgs)
		if err == nil || ctx.Err() != nil {
			return err
		}
		svtArgs := []string{
			"-y",
			"-hide_banner",
			"-loglevel", "error",
			"-protocol_whitelist", localInputProtocols,
			"-i", srcPNG,
			"-frames:v", "1",
			"-c:v", "libsvtav1",
			"-preset", "8",
			"-crf", strconv.Itoa(crf),
			"-pix_fmt", "yuv420p",
			dstPath,
		}
		_, svtErr := runCommand(ctx, e.ffmpegBin, svtArgs)
		return svtErr

	default:
		return fmt.Errorf("%w: unsupported still image target format %q", mediaprocport.ErrInvalidMedia, format)
	}
}

func qualityToAV1CRF(quality int) int {
	crf := int(math.Round(float64(100-quality) * 0.55))
	if crf < 12 {
		return 12
	}
	if crf > 55 {
		return 55
	}
	return crf
}
