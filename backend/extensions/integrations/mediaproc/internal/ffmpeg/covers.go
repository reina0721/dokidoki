package ffmpeg

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	mediaprocport "github.com/reina0721/dokidoki/backend/contracts/infra/mediaproc"
)

const (
	minCandidateCovers = 1
	maxCandidateCovers = 6
)

// ExtractCandidateCovers extracts 1..6 representative keyframes evenly spaced across the
// interior of the video duration to avoid pure-black intro/outro frames.
func (e *Engine) ExtractCandidateCovers(ctx context.Context, inputPath, outputDir string, count int) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(inputPath) == "" || strings.TrimSpace(outputDir) == "" {
		return nil, fmt.Errorf("%w: input path and output directory are required", mediaprocport.ErrInvalidMedia)
	}

	if count < minCandidateCovers {
		count = minCandidateCovers
	}
	if count > maxCandidateCovers {
		count = maxCandidateCovers
	}

	info, err := e.Probe(ctx, inputPath)
	if err != nil {
		return nil, err
	}
	if info.Video == nil {
		return nil, fmt.Errorf("%w: cover extraction requires a video stream", mediaprocport.ErrInvalidMedia)
	}
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return nil, fmt.Errorf("create cover output directory: %w", err)
	}

	durSec := info.Duration.Seconds()
	timestamps := candidateTimestamps(durSec, count)
	thumbWindow := 12
	if durSec > 0 && durSec < 4 {
		thumbWindow = 4
	}

	paths := make([]string, 0, count)
	for i, ts := range timestamps {
		outPath := filepath.Join(outputDir, fmt.Sprintf("cover_%d.jpg", i+1))
		if err := e.extractSingleCover(ctx, inputPath, outPath, ts, thumbWindow); err != nil {
			return nil, err
		}
		paths = append(paths, outPath)
	}
	return paths, nil
}

func candidateTimestamps(durSec float64, count int) []float64 {
	if durSec <= 0 {
		out := make([]float64, count)
		return out
	}
	if count == 1 {
		return []float64{durSec * 0.50}
	}
	start := durSec * 0.10
	end := durSec * 0.90
	// Keep seek target inside valid playable frame bounds for short clips.
	if maxEnd := math.Max(0, durSec-0.15); end > maxEnd {
		end = maxEnd
	}
	if start > end {
		start = 0
	}
	out := make([]float64, count)
	for i := range count {
		frac := float64(i) / float64(count-1)
		out[i] = start + (end-start)*frac
	}
	return out
}

func (e *Engine) extractSingleCover(ctx context.Context, inputPath, outPath string, ts float64, thumbWindow int) error {
	args := []string{
		"-y",
		"-hide_banner",
		"-loglevel", "error",
		"-ss", fmt.Sprintf("%.3f", ts),
		"-protocol_whitelist", localInputProtocols,
		"-i", inputPath,
		"-vf", fmt.Sprintf("thumbnail=n=%d", thumbWindow),
		"-frames:v", "1",
		"-q:v", "2",
		outPath,
	}
	_, err := runCommand(ctx, e.ffmpegBin, args)
	if err == nil && fileNonEmpty(outPath) {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}

	// Retry direct seek without thumbnail lookahead when remaining frames near EOF are scarce.
	fallback := []string{
		"-y",
		"-hide_banner",
		"-loglevel", "error",
		"-ss", fmt.Sprintf("%.3f", ts),
		"-protocol_whitelist", localInputProtocols,
		"-i", inputPath,
		"-frames:v", "1",
		"-q:v", "2",
		outPath,
	}
	if _, fbErr := runCommand(ctx, e.ffmpegBin, fallback); fbErr == nil && fileNonEmpty(outPath) {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}

	// Final fallback to frame 0 for ultra-short clips where seeking lands past the final frame.
	startFallback := []string{
		"-y",
		"-hide_banner",
		"-loglevel", "error",
		"-protocol_whitelist", localInputProtocols,
		"-i", inputPath,
		"-frames:v", "1",
		"-q:v", "2",
		outPath,
	}
	if _, startErr := runCommand(ctx, e.ffmpegBin, startFallback); startErr != nil {
		return fmt.Errorf("extract candidate cover at %.3fs: %w", ts, startErr)
	}
	if !fileNonEmpty(outPath) {
		return fmt.Errorf("%w: cover extraction produced empty output", mediaprocport.ErrInvalidMedia)
	}
	return nil
}

func fileNonEmpty(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir() && st.Size() > 0
}
