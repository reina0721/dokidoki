package ffmpeg

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	mediaprocport "github.com/reina0721/dokidoki/backend/contracts/infra/mediaproc"
)

const (
	defaultThumbWidth  = 160
	defaultThumbHeight = 90
	defaultSpriteCols  = 10
	defaultSpriteRows  = 10
)

// GenerateSprites extracts scaled thumbnails at an adaptive interval, tiles them into
// Cols x Rows WebP or JPEG sprite sheets, and writes a matching WebVTT cue sheet.
func (e *Engine) GenerateSprites(ctx context.Context, req mediaprocport.SpriteRequest) (mediaprocport.SpriteResult, error) {
	if err := ctx.Err(); err != nil {
		return mediaprocport.SpriteResult{}, err
	}
	if strings.TrimSpace(req.InputPath) == "" || strings.TrimSpace(req.OutputDir) == "" {
		return mediaprocport.SpriteResult{}, fmt.Errorf("%w: input path and output directory are required", mediaprocport.ErrInvalidMedia)
	}

	info, err := e.Probe(ctx, req.InputPath)
	if err != nil {
		return mediaprocport.SpriteResult{}, err
	}
	if info.Video == nil {
		return mediaprocport.SpriteResult{}, fmt.Errorf("%w: sprite generation requires a video stream", mediaprocport.ErrInvalidMedia)
	}
	if err := os.MkdirAll(req.OutputDir, 0o755); err != nil {
		return mediaprocport.SpriteResult{}, fmt.Errorf("create sprite output directory: %w", err)
	}

	thumbW := req.ThumbWidth
	if thumbW <= 0 {
		thumbW = defaultThumbWidth
	}
	thumbH := req.ThumbHeight
	if thumbH <= 0 {
		thumbH = defaultThumbHeight
	}
	cols := req.Columns
	if cols <= 0 {
		cols = defaultSpriteCols
	}
	rows := req.Rows
	if rows <= 0 {
		rows = defaultSpriteRows
	}

	ext, err := normalizeSpriteFormat(req.Format)
	if err != nil {
		return mediaprocport.SpriteResult{}, err
	}

	durSec := info.Duration.Seconds()
	if durSec <= 0 {
		durSec = 1.0
	}
	interval := req.IntervalSec
	if interval <= 0 {
		interval = adaptiveSpriteInterval(durSec)
	}

	vf := fmt.Sprintf(
		"fps=1/%.6f,scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2:black,tile=%dx%d",
		interval, thumbW, thumbH, thumbW, thumbH, cols, rows,
	)
	outPattern := filepath.Join(req.OutputDir, "sprite_%d."+ext)

	args := []string{
		"-y",
		"-hide_banner",
		"-loglevel", "error",
		"-protocol_whitelist", localInputProtocols,
		"-i", req.InputPath,
		"-vf", vf,
		"-start_number", "0",
	}
	if ext == "webp" {
		args = append(args, "-c:v", "libwebp", "-quality", "75")
	} else {
		args = append(args, "-q:v", "4")
	}
	args = append(args, outPattern)

	if _, err := runCommand(ctx, e.ffmpegBin, args); err != nil {
		if ext == "webp" && ctx.Err() == nil {
			// Fall back to JPEG sprite sheets when host ffmpeg lacks libwebp.
			ext = "jpg"
			outPattern = filepath.Join(req.OutputDir, "sprite_%d."+ext)
			fallbackArgs := []string{
				"-y",
				"-hide_banner",
				"-loglevel", "error",
				"-protocol_whitelist", localInputProtocols,
				"-i", req.InputPath,
				"-vf", vf,
				"-start_number", "0",
				"-q:v", "4",
				outPattern,
			}
			if _, fbErr := runCommand(ctx, e.ffmpegBin, fallbackArgs); fbErr != nil {
				return mediaprocport.SpriteResult{}, fmt.Errorf("generate sprites: %w", fbErr)
			}
		} else {
			return mediaprocport.SpriteResult{}, fmt.Errorf("generate sprites: %w", err)
		}
	}

	spritePaths, err := discoverSprites(req.OutputDir, ext)
	if err != nil || len(spritePaths) == 0 {
		return mediaprocport.SpriteResult{}, fmt.Errorf("%w: sprite generation produced no sheets", mediaprocport.ErrInvalidMedia)
	}

	perSheet := cols * rows
	cueCount := max(1, int(math.Ceil(durSec/interval)))
	if maxCues := len(spritePaths) * perSheet; cueCount > maxCues {
		cueCount = maxCues
	}

	vttBody := buildSpriteWebVTT(spritePaths, cueCount, cols, rows, thumbW, thumbH, interval, durSec)
	vttPath := filepath.Join(req.OutputDir, "sprites.vtt")
	if err := os.WriteFile(vttPath, []byte(vttBody), 0o644); err != nil {
		return mediaprocport.SpriteResult{}, fmt.Errorf("write sprites.vtt: %w", err)
	}

	return mediaprocport.SpriteResult{
		SpritePaths: spritePaths,
		WebVTTPath:  vttPath,
		WebVTTBody:  vttBody,
		ThumbWidth:  thumbW,
		ThumbHeight: thumbH,
		IntervalSec: interval,
		CueCount:    cueCount,
	}, nil
}

func normalizeSpriteFormat(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "webp":
		return "webp", nil
	case "jpg", "jpeg":
		return "jpg", nil
	default:
		return "", fmt.Errorf("%w: unsupported sprite format %q", mediaprocport.ErrInvalidMedia, raw)
	}
}

func adaptiveSpriteInterval(durSec float64) float64 {
	switch {
	case durSec <= 10:
		return 1.0
	case durSec <= 60:
		return 2.0
	case durSec <= 600:
		return 5.0
	case durSec <= 3600:
		return 10.0
	default:
		return 20.0
	}
}

func discoverSprites(outputDir, ext string) ([]string, error) {
	entries, err := os.ReadDir(outputDir)
	if err != nil {
		return nil, err
	}
	type numberedSprite struct {
		index int
		path  string
	}
	prefix := "sprite_"
	suffix := "." + ext
	var found []numberedSprite
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, suffix) {
			continue
		}
		mid := strings.TrimSuffix(strings.TrimPrefix(name, prefix), suffix)
		idx, err := strconv.Atoi(mid)
		if err != nil || idx < 0 {
			continue
		}
		found = append(found, numberedSprite{
			index: idx,
			path:  filepath.Join(outputDir, name),
		})
	}
	slices.SortFunc(found, func(a, b numberedSprite) int { return a.index - b.index })
	paths := make([]string, len(found))
	for i, f := range found {
		paths[i] = f.path
	}
	return paths, nil
}

func buildSpriteWebVTT(spritePaths []string, cueCount, cols, rows, thumbW, thumbH int, interval, durSec float64) string {
	var b strings.Builder
	b.WriteString("WEBVTT\n\n")
	perSheet := cols * rows
	for i := range cueCount {
		sheetIdx := i / perSheet
		if sheetIdx >= len(spritePaths) {
			sheetIdx = len(spritePaths) - 1
		}
		posInSheet := i % perSheet
		col := posInSheet % cols
		row := posInSheet / cols
		x := col * thumbW
		y := row * thumbH

		startSec := float64(i) * interval
		endSec := math.Min(float64(i+1)*interval, durSec)
		if endSec <= startSec {
			endSec = startSec + interval
		}

		fmt.Fprintf(&b, "%s --> %s\n%s#xywh=%d,%d,%d,%d\n\n",
			formatVTTSeconds(startSec),
			formatVTTSeconds(endSec),
			filepath.Base(spritePaths[sheetIdx]),
			x, y, thumbW, thumbH,
		)
	}
	return b.String()
}

func formatVTTSeconds(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	totalMS := int64(math.Round(sec * 1000))
	ms := totalMS % 1000
	totalSec := totalMS / 1000
	s := totalSec % 60
	totalMin := totalSec / 60
	m := totalMin % 60
	h := totalMin / 60
	return fmt.Sprintf("%02d:%02d:%02d.%03d", h, m, s, ms)
}
