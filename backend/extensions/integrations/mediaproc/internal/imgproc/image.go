package imgproc

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/bbrks/go-blurhash"
	"github.com/disintegration/imaging"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/webp"

	mediaprocport "github.com/reina0721/dokidoki/backend/contracts/infra/mediaproc"
)

const (
	defaultMaxPixels     = int64(67108864)
	defaultImageQuality  = 85
	defaultWatermarkOpac = 0.35
)

// StillEncoder transcodes a lossless PNG intermediate into WebP or AVIF.
type StillEncoder func(ctx context.Context, srcPNG, dstPath, format string, quality int) error

// Engine decodes, auto-orients, computes BlurHash, watermarks, and encodes image derivatives.
type Engine struct {
	maxPixels    int64
	stillEncoder StillEncoder
}

// New constructs an image processing engine with a pixel budget guard and optional WebP/AVIF encoder.
func New(maxPixels int64, encoder StillEncoder) *Engine {
	if maxPixels <= 0 {
		maxPixels = defaultMaxPixels
	}
	return &Engine{
		maxPixels:    maxPixels,
		stillEncoder: encoder,
	}
}

// ProcessImage validates pixel bounds before decoding, normalizes EXIF orientation (stripping EXIF metadata
// from re-encoded variants), computes BlurHash, optionally extracts structured camera EXIF and dominant colors,
// optionally losslessly scrubs the original file, applies optional watermarking, and generates multi-size derivatives.
func (e *Engine) ProcessImage(ctx context.Context, req mediaprocport.ImageRequest) (mediaprocport.ImageResult, error) {
	if err := ctx.Err(); err != nil {
		return mediaprocport.ImageResult{}, err
	}

	hasExtraOps := req.ExtractEXIF || req.ExtractPalette || req.ScrubOriginalEXIF
	sizes := req.Sizes
	if len(sizes) == 0 && !hasExtraOps {
		sizes = []mediaprocport.ImageSizeSpec{{
			Preset:  "original",
			Format:  "jpeg",
			Quality: defaultImageQuality,
		}}
	}
	needsOutputDir := len(sizes) > 0 || req.ScrubOriginalEXIF

	if strings.TrimSpace(req.InputPath) == "" || (needsOutputDir && strings.TrimSpace(req.OutputDir) == "") {
		return mediaprocport.ImageResult{}, fmt.Errorf("%w: input path and output directory are required", mediaprocport.ErrInvalidMedia)
	}

	// Guard against decompression bombs before allocating pixel buffers.
	if err := e.checkDimensions(req.InputPath); err != nil {
		return mediaprocport.ImageResult{}, err
	}

	src, err := decodeAutoOriented(req.InputPath)
	if err != nil {
		return mediaprocport.ImageResult{}, err
	}
	bounds := src.Bounds()
	srcW, srcH := bounds.Dx(), bounds.Dy()
	if srcW <= 0 || srcH <= 0 || int64(srcW) > e.maxPixels/int64(srcH) {
		return mediaprocport.ImageResult{}, fmt.Errorf("%w: decoded image exceeds pixel limit", mediaprocport.ErrInvalidMedia)
	}

	hash, err := computeBlurHash(src)
	if err != nil {
		return mediaprocport.ImageResult{}, fmt.Errorf("compute blurhash: %w", err)
	}

	var exifMeta *mediaprocport.EXIFMetadata
	if req.ExtractEXIF {
		if err := ctx.Err(); err != nil {
			return mediaprocport.ImageResult{}, err
		}
		exifMeta, err = extractEXIF(req.InputPath, req.StripGPS || req.ScrubOriginalEXIF)
		if err != nil {
			return mediaprocport.ImageResult{}, err
		}
	}

	var dominantColors []string
	if req.ExtractPalette {
		if err := ctx.Err(); err != nil {
			return mediaprocport.ImageResult{}, err
		}
		dominantColors = extractDominantColors(src, req.PaletteMaxColors)
	}

	if needsOutputDir {
		if err := os.MkdirAll(req.OutputDir, 0o755); err != nil {
			return mediaprocport.ImageResult{}, fmt.Errorf("create image output directory: %w", err)
		}
	}

	var (
		exifScrubbed bool
		scrubbedPath string
	)
	if req.ScrubOriginalEXIF {
		if err := ctx.Err(); err != nil {
			return mediaprocport.ImageResult{}, err
		}
		scrubbedPath, err = scrubOriginalEXIF(req.InputPath, req.OutputDir, src)
		if err != nil {
			return mediaprocport.ImageResult{}, err
		}
		exifScrubbed = true
	}

	variants := make([]mediaprocport.ImageVariant, 0, len(sizes))
	for i, spec := range sizes {
		if err := ctx.Err(); err != nil {
			return mediaprocport.ImageResult{}, err
		}
		variant, err := e.renderVariant(ctx, src, req.OutputDir, spec, i, req.Watermark)
		if err != nil {
			return mediaprocport.ImageResult{}, err
		}
		variants = append(variants, variant)
	}

	return mediaprocport.ImageResult{
		Width:                srcW,
		Height:               srcH,
		BlurHash:             hash,
		Variants:             variants,
		EXIF:                 exifMeta,
		DominantColors:       dominantColors,
		EXIFScrubbed:         exifScrubbed,
		ScrubbedOriginalPath: scrubbedPath,
	}, nil
}

func (e *Engine) checkDimensions(inputPath string) error {
	f, err := os.Open(inputPath)
	if err != nil {
		return fmt.Errorf("%w: open image: %v", mediaprocport.ErrInvalidMedia, err)
	}
	defer func() {
		_ = f.Close() // Read-only source image descriptor close error cannot affect decoded validation.
	}()

	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		if errors.Is(err, image.ErrFormat) {
			if _, seekErr := f.Seek(0, io.SeekStart); seekErr != nil {
				return fmt.Errorf("%w: rewind image: %v", mediaprocport.ErrInvalidMedia, seekErr)
			}
			cfg, err = webp.DecodeConfig(f)
		}
		if err != nil {
			return fmt.Errorf("%w: decode image header: %v", mediaprocport.ErrInvalidMedia, err)
		}
	}

	if cfg.Width <= 0 || cfg.Height <= 0 {
		return fmt.Errorf("%w: invalid image dimensions %dx%d", mediaprocport.ErrInvalidMedia, cfg.Width, cfg.Height)
	}
	if int64(cfg.Width) > e.maxPixels/int64(cfg.Height) {
		return fmt.Errorf("%w: image dimensions %dx%d exceed max pixel limit %d", mediaprocport.ErrInvalidMedia, cfg.Width, cfg.Height, e.maxPixels)
	}
	return nil
}

func decodeAutoOriented(inputPath string) (image.Image, error) {
	img, err := imaging.Open(inputPath, imaging.AutoOrientation(true))
	if err == nil {
		return img, nil
	}
	if !errors.Is(err, image.ErrFormat) {
		return nil, fmt.Errorf("%w: decode image: %v", mediaprocport.ErrInvalidMedia, err)
	}

	f, openErr := os.Open(inputPath)
	if openErr != nil {
		return nil, fmt.Errorf("%w: open webp image: %v", mediaprocport.ErrInvalidMedia, openErr)
	}
	defer func() {
		_ = f.Close() // Read-only WebP descriptor close error cannot affect already-decoded pixels.
	}()

	decoded, webpErr := webp.Decode(f)
	if webpErr != nil {
		return nil, fmt.Errorf("%w: decode image: %v", mediaprocport.ErrInvalidMedia, webpErr)
	}
	return decoded, nil
}

func computeBlurHash(src image.Image) (string, error) {
	thumb := imaging.Fit(src, 64, 64, imaging.Box)
	w, h := thumb.Bounds().Dx(), thumb.Bounds().Dy()
	xComp := min(4, max(1, w))
	yComp := min(3, max(1, h))
	return blurhash.Encode(xComp, yComp, thumb)
}

func (e *Engine) renderVariant(ctx context.Context, src image.Image, outputDir string, spec mediaprocport.ImageSizeSpec, idx int, wm mediaprocport.WatermarkSpec) (mediaprocport.ImageVariant, error) {
	resized := resizeNoUpscale(src, spec.MaxWidth, spec.MaxHeight)
	if wm.Enabled && strings.TrimSpace(wm.Text) != "" {
		resized = applyWatermark(resized, wm)
	}

	preset := sanitizePreset(spec.Preset, idx)
	quality := spec.Quality
	if quality <= 0 || quality > 100 {
		quality = defaultImageQuality
	}
	format := normalizeImageFormat(spec.Format)

	outPath, actualFormat, err := e.encodeVariant(ctx, resized, outputDir, preset, format, quality)
	if err != nil {
		return mediaprocport.ImageVariant{}, err
	}

	st, err := os.Stat(outPath)
	if err != nil {
		return mediaprocport.ImageVariant{}, fmt.Errorf("stat image variant: %w", err)
	}

	b := resized.Bounds()
	return mediaprocport.ImageVariant{
		Preset: preset,
		Format: actualFormat,
		Width:  b.Dx(),
		Height: b.Dy(),
		Path:   outPath,
		Bytes:  st.Size(),
	}, nil
}

func resizeNoUpscale(src image.Image, maxW, maxH int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	switch {
	case maxW > 0 && maxH > 0:
		if w <= maxW && h <= maxH {
			return src
		}
		return imaging.Fit(src, maxW, maxH, imaging.Lanczos)
	case maxW > 0 && w > maxW:
		return imaging.Resize(src, maxW, 0, imaging.Lanczos)
	case maxH > 0 && h > maxH:
		return imaging.Resize(src, 0, maxH, imaging.Lanczos)
	default:
		return src
	}
}

func applyWatermark(src image.Image, wm mediaprocport.WatermarkSpec) image.Image {
	opacity := wm.Opacity
	if opacity <= 0 {
		opacity = defaultWatermarkOpac
	}
	if opacity > 1 {
		opacity = 1
	}
	alpha := uint8(math.Round(opacity * 255))
	if alpha == 0 {
		alpha = 1
	}
	shadowAlpha := alpha / 2
	if shadowAlpha == 0 {
		shadowAlpha = 1
	}

	bounds := src.Bounds()
	canvas := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(canvas, canvas.Bounds(), src, bounds.Min, draw.Src)

	overlay := image.NewNRGBA(canvas.Bounds())
	text := strings.TrimSpace(wm.Text)
	face := basicfont.Face7x13
	metrics := face.Metrics()
	ascent := metrics.Ascent.Ceil()
	descent := metrics.Descent.Ceil()
	lineH := ascent + descent
	textW := font.MeasureString(face, text).Ceil()

	drawText := func(x, y int) {
		shadowDrawer := font.Drawer{
			Dst:  overlay,
			Src:  image.NewUniform(color.NRGBA{R: 0, G: 0, B: 0, A: shadowAlpha}),
			Face: face,
			Dot:  fixed.P(x+1, y+1),
		}
		shadowDrawer.DrawString(text)

		fgDrawer := font.Drawer{
			Dst:  overlay,
			Src:  image.NewUniform(color.NRGBA{R: 255, G: 255, B: 255, A: alpha}),
			Face: face,
			Dot:  fixed.P(x, y),
		}
		fgDrawer.DrawString(text)
	}

	w, h := canvas.Bounds().Dx(), canvas.Bounds().Dy()
	margin := 8

	// Always draw a crisp bottom-right corner watermark.
	cornerX := max(margin, w-textW-margin)
	cornerY := max(ascent+margin, h-descent-margin)
	drawText(cornerX, cornerY)

	// Add light tiled overlays across larger images for content attribution.
	stepX := max(textW+64, 160)
	stepY := max(lineH+64, 96)
	if w >= stepX+margin && h >= stepY+margin {
		for y := ascent + margin + stepY/3; y < h-lineH-margin; y += stepY {
			for x := margin + stepX/4; x < w-textW-margin; x += stepX {
				drawText(x, y)
			}
		}
	}

	draw.Draw(canvas, canvas.Bounds(), overlay, image.Point{}, draw.Over)
	return canvas
}

func (e *Engine) encodeVariant(ctx context.Context, img image.Image, outputDir, preset, format string, quality int) (string, string, error) {
	switch format {
	case "jpeg":
		outPath := filepath.Join(outputDir, preset+".jpg")
		if err := writeJPEG(outPath, img, quality); err != nil {
			return "", "", err
		}
		return outPath, "jpeg", nil

	case "png":
		outPath := filepath.Join(outputDir, preset+".png")
		if err := writePNG(outPath, img); err != nil {
			return "", "", err
		}
		return outPath, "png", nil

	case "webp":
		return e.encodeViaFFmpegOrFallback(ctx, img, outputDir, preset, []string{"webp"}, quality)

	case "avif":
		return e.encodeViaFFmpegOrFallback(ctx, img, outputDir, preset, []string{"avif", "webp"}, quality)

	default:
		return "", "", fmt.Errorf("%w: unsupported image format %q", mediaprocport.ErrInvalidMedia, format)
	}
}

func (e *Engine) encodeViaFFmpegOrFallback(ctx context.Context, img image.Image, outputDir, preset string, attempts []string, quality int) (string, string, error) {
	if e.stillEncoder == nil {
		outPath := filepath.Join(outputDir, preset+".png")
		if err := writePNG(outPath, img); err != nil {
			return "", "", err
		}
		return outPath, "png", nil
	}

	tmpFile, err := os.CreateTemp(outputDir, ".imgproc-*.png")
	if err != nil {
		return "", "", fmt.Errorf("create temp png: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer func() {
		_ = os.Remove(tmpPath) // Temporary intermediate PNG holds no persisted output state.
	}()

	if err := png.Encode(tmpFile, img); err != nil {
		_ = tmpFile.Close() // File close follows failed PNG encoding and temporary file removal.
		return "", "", fmt.Errorf("encode temp png: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return "", "", fmt.Errorf("close temp png: %w", err)
	}

	for _, target := range attempts {
		outPath := filepath.Join(outputDir, preset+"."+target)
		if err := e.stillEncoder(ctx, tmpPath, outPath, target, quality); err == nil {
			if st, statErr := os.Stat(outPath); statErr == nil && st.Size() > 0 {
				return outPath, target, nil
			}
		} else if ctx.Err() != nil {
			return "", "", ctx.Err()
		}
		_ = os.Remove(outPath) // Incomplete failed encoder output is removed before fallback attempt.
	}

	// Clean fallback to lossless PNG when optional host video/still encoders are unavailable.
	fallbackPath := filepath.Join(outputDir, preset+".png")
	if err := writePNG(fallbackPath, img); err != nil {
		return "", "", err
	}
	return fallbackPath, "png", nil
}

func writeJPEG(outPath string, img image.Image, quality int) error {
	f, err := os.Create(outPath)
	if err != nil {
		return fmt.Errorf("create jpeg %s: %w", outPath, err)
	}
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: quality}); err != nil {
		_ = f.Close()          // Close follows failed JPEG encode before deleting partial output.
		_ = os.Remove(outPath) // Partial JPEG output is deleted after encode error.
		return fmt.Errorf("encode jpeg %s: %w", outPath, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close jpeg %s: %w", outPath, err)
	}
	return nil
}

func writePNG(outPath string, img image.Image) error {
	f, err := os.Create(outPath)
	if err != nil {
		return fmt.Errorf("create png %s: %w", outPath, err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()          // Close follows failed PNG encode before deleting partial output.
		_ = os.Remove(outPath) // Partial PNG output is deleted after encode error.
		return fmt.Errorf("encode png %s: %w", outPath, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close png %s: %w", outPath, err)
	}
	return nil
}

func normalizeImageFormat(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "jpg", "jpeg":
		return "jpeg"
	case "png":
		return "png"
	case "webp":
		return "webp"
	case "avif":
		return "avif"
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

func sanitizePreset(raw string, idx int) string {
	trimmed := strings.TrimSpace(raw)
	var b strings.Builder
	for _, r := range trimmed {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return fmt.Sprintf("variant_%d", idx)
	}
	return b.String()
}
