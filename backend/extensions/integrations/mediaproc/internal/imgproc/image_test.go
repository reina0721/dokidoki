package imgproc_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/bbrks/go-blurhash"
	"golang.org/x/image/webp"

	mediaprocport "github.com/reina0721/dokidoki/backend/contracts/infra/mediaproc"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/mediaproc/internal/ffmpeg"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/mediaproc/internal/imgproc"
)

// buildJPEGWithEXIFOrientation encodes img as a JPEG and injects a minimal APP1 Exif
// segment with Orientation = orientation (1..8).
func buildJPEGWithEXIFOrientation(t *testing.T, img image.Image, orientation uint16) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	raw := buf.Bytes()
	if len(raw) < 2 || raw[0] != 0xFF || raw[1] != 0xD8 {
		t.Fatal("missing JPEG SOI marker")
	}

	// Little-endian TIFF header + 1 IFD0 entry for Orientation tag (0x0112).
	var tiff bytes.Buffer
	tiff.WriteString("II")
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(42)) // Byte-buffer writes never return errors.
	_ = binary.Write(&tiff, binary.LittleEndian, uint32(8))  // Byte-buffer writes never return errors.
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(1))  // Byte-buffer writes never return errors.
	// Entry: Tag=0x0112 (Orientation), Type=3 (SHORT), Count=1, Value=orientation.
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(0x0112)) // Byte-buffer writes never return errors.
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(3))      // Byte-buffer writes never return errors.
	_ = binary.Write(&tiff, binary.LittleEndian, uint32(1))      // Byte-buffer writes never return errors.
	_ = binary.Write(&tiff, binary.LittleEndian, orientation)    // Byte-buffer writes never return errors.
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(0))      // Byte-buffer writes never return errors.
	_ = binary.Write(&tiff, binary.LittleEndian, uint32(0))      // Byte-buffer writes never return errors.

	payload := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	segLen := uint16(len(payload) + 2)

	var out bytes.Buffer
	out.Write(raw[:2])
	out.Write([]byte{0xFF, 0xE1})
	_ = binary.Write(&out, binary.BigEndian, segLen) // Byte-buffer writes never return errors.
	out.Write(payload)
	out.Write(raw[2:])
	return out.Bytes()
}

func TestProcessImageEXIFBlurHashWebPAndWatermark(t *testing.T) {
	tmp := t.TempDir()

	// Create an 80x40 dark image tagged with EXIF Orientation=6 (rotate 90 deg CW -> 40x80).
	src := image.NewNRGBA(image.Rect(0, 0, 160, 80))
	for y := 0; y < 80; y++ {
		for x := 0; x < 160; x++ {
			if y < 40 {
				src.SetNRGBA(x, y, color.NRGBA{R: 30, G: 40, B: 60, A: 255})
			} else {
				src.SetNRGBA(x, y, color.NRGBA{R: 20, G: 25, B: 35, A: 255})
			}
		}
	}
	inPath := filepath.Join(tmp, "rotated.jpg")
	if err := os.WriteFile(inPath, buildJPEGWithEXIFOrientation(t, src, 6), 0o644); err != nil {
		t.Fatalf("write EXIF jpeg: %v", err)
	}

	var stillEnc imgproc.StillEncoder
	hasFFmpeg := false
	if ffmpegBin, err := exec.LookPath("ffmpeg"); err == nil {
		hasFFmpeg = true
		stillEnc = ffmpeg.New(ffmpegBin, "ffprobe", 1).EncodeStillImage
	}

	engine := imgproc.New(67108864, stillEnc)
	outPlain := filepath.Join(tmp, "out_plain")
	resPlain, err := engine.ProcessImage(t.Context(), mediaprocport.ImageRequest{
		InputPath: inPath,
		OutputDir: outPlain,
		Sizes: []mediaprocport.ImageSizeSpec{
			{Preset: "thumb", MaxWidth: 60, MaxHeight: 60, Format: "webp", Quality: 80},
			{Preset: "clean", MaxWidth: 200, MaxHeight: 200, Format: "jpeg", Quality: 90},
			{Preset: "lossless", MaxWidth: 200, MaxHeight: 200, Format: "png"},
		},
	})
	if err != nil {
		t.Fatalf("ProcessImage plain failed: %v", err)
	}

	// Auto-orientation rotates 160x80 with Orientation=6 into 80x160.
	if resPlain.Width != 80 || resPlain.Height != 160 {
		t.Fatalf("EXIF auto-orientation failed: got %dx%d, want 80x160", resPlain.Width, resPlain.Height)
	}

	// Verify BlurHash is valid and decodable.
	if resPlain.BlurHash == "" {
		t.Fatal("expected non-empty BlurHash")
	}
	if _, err := blurhash.Decode(resPlain.BlurHash, 16, 16, 1); err != nil {
		t.Fatalf("BlurHash %q failed to decode: %v", resPlain.BlurHash, err)
	}

	if len(resPlain.Variants) != 3 {
		t.Fatalf("got %d variants, want 3", len(resPlain.Variants))
	}

	// Verify thumb WebP variant (when ffmpeg is installed) and no upscaling.
	thumb := resPlain.Variants[0]
	if thumb.Width != 30 || thumb.Height != 60 {
		t.Fatalf("thumb dimensions = %dx%d, want 30x60", thumb.Width, thumb.Height)
	}
	if hasFFmpeg {
		if thumb.Format != "webp" {
			t.Fatalf("expected webp format when ffmpeg is available, got %q", thumb.Format)
		}
		f, err := os.Open(thumb.Path)
		if err != nil {
			t.Fatalf("open webp output: %v", err)
		}
		cfg, err := webp.DecodeConfig(f)
		_ = f.Close() // Read-only test WebP output closed after verifying header.
		if err != nil || cfg.Width != 30 || cfg.Height != 60 {
			t.Fatalf("invalid webp output: cfg=%+v err=%v", cfg, err)
		}
	}

	// Verify PII EXIF segment was stripped from re-encoded JPEG.
	cleanBytes, err := os.ReadFile(resPlain.Variants[1].Path)
	if err != nil {
		t.Fatalf("read clean jpeg: %v", err)
	}
	if bytes.Contains(cleanBytes, []byte("Exif\x00\x00")) {
		t.Fatal("re-encoded JPEG retained EXIF metadata")
	}

	// Verify watermark visibly alters pixels in the output PNG.
	outWM := filepath.Join(tmp, "out_wm")
	resWM, err := engine.ProcessImage(t.Context(), mediaprocport.ImageRequest{
		InputPath: inPath,
		OutputDir: outWM,
		Sizes: []mediaprocport.ImageSizeSpec{
			{Preset: "lossless", MaxWidth: 200, MaxHeight: 200, Format: "png"},
		},
		Watermark: mediaprocport.WatermarkSpec{
			Enabled: true,
			Text:    "DOKIDOKI",
			Opacity: 0.75,
		},
	})
	if err != nil {
		t.Fatalf("ProcessImage watermarked failed: %v", err)
	}

	plainImg := decodePNGFile(t, resPlain.Variants[2].Path)
	wmImg := decodePNGFile(t, resWM.Variants[0].Path)
	diffPixels := 0
	for y := plainImg.Bounds().Min.Y; y < plainImg.Bounds().Max.Y; y++ {
		for x := plainImg.Bounds().Min.X; x < plainImg.Bounds().Max.X; x++ {
			r1, g1, b1, _ := plainImg.At(x, y).RGBA()
			r2, g2, b2, _ := wmImg.At(x, y).RGBA()
			if r1 != r2 || g1 != g2 || b1 != b2 {
				diffPixels++
			}
		}
	}
	if diffPixels == 0 {
		t.Fatal("watermark did not modify any pixels")
	}
}

func TestDecompressionBombGuardRejectsBeforeDecode(t *testing.T) {
	tmp := t.TempDir()
	// Valid 200x200 PNG = 40,000 pixels, rejected when MaxPixels = 10,000.
	img := image.NewNRGBA(image.Rect(0, 0, 200, 200))
	inPath := filepath.Join(tmp, "large.png")
	f, err := os.Create(inPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close() // Test fixture file close follows failed encode.
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	engine := imgproc.New(10000, nil)
	_, err = engine.ProcessImage(t.Context(), mediaprocport.ImageRequest{
		InputPath: inPath,
		OutputDir: filepath.Join(tmp, "out"),
		Sizes:     []mediaprocport.ImageSizeSpec{{Preset: "thumb", MaxWidth: 50, MaxHeight: 50, Format: "png"}},
	})
	if !errors.Is(err, mediaprocport.ErrInvalidMedia) {
		t.Fatalf("expected ErrInvalidMedia for pixel limit breach, got %v", err)
	}
}

func TestWebPAndAVIFFallbackToPNGWhenEncoderFails(t *testing.T) {
	tmp := t.TempDir()
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	inPath := filepath.Join(tmp, "in.png")
	f, err := os.Create(inPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close() // Test fixture file close follows failed encode.
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	failingEncoder := func(_ context.Context, _, _, _ string, _ int) error {
		return errors.New("encoder missing on minimal host")
	}
	engine := imgproc.New(67108864, failingEncoder)
	res, err := engine.ProcessImage(t.Context(), mediaprocport.ImageRequest{
		InputPath: inPath,
		OutputDir: filepath.Join(tmp, "out"),
		Sizes: []mediaprocport.ImageSizeSpec{
			{Preset: "card", MaxWidth: 64, MaxHeight: 64, Format: "avif"},
			{Preset: "mini", MaxWidth: 32, MaxHeight: 32, Format: "webp"},
		},
	})
	if err != nil {
		t.Fatalf("ProcessImage fallback failed: %v", err)
	}
	for _, v := range res.Variants {
		if v.Format != "png" || v.Bytes == 0 {
			t.Fatalf("expected clean PNG fallback, got %+v", v)
		}
	}
}

func decodePNGFile(t *testing.T, p string) image.Image {
	t.Helper()
	f, err := os.Open(p)
	if err != nil {
		t.Fatalf("open png %s: %v", p, err)
	}
	defer func() {
		_ = f.Close() // Read-only test PNG descriptor closed after decode.
	}()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode png %s: %v", p, err)
	}
	return img
}
