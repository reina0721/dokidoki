package imgproc

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/bep/imagemeta"

	mediaprocport "github.com/reina0721/dokidoki/backend/contracts/infra/mediaproc"
)

// extractEXIF decodes structured camera EXIF metadata from inputPath.
// It returns (nil, nil) when the image has no EXIF metadata or uses a container
// without supported EXIF tags. GPS coordinates are never stored in the returned
// struct; HasGPS records their presence and GPSScrubbed reflects stripGPS.
func extractEXIF(inputPath string, stripGPS bool) (*mediaprocport.EXIFMetadata, error) {
	f, err := os.Open(inputPath)
	if err != nil {
		return nil, fmt.Errorf("%w: open image for exif: %v", mediaprocport.ErrInvalidMedia, err)
	}
	defer func() {
		_ = f.Close() // Read-only source image descriptor close error cannot affect extracted EXIF metadata.
	}()

	format, ok, err := detectImageMetaFormat(f)
	if err != nil {
		return nil, fmt.Errorf("%w: sniff image format for exif: %v", mediaprocport.ErrInvalidMedia, err)
	}
	if !ok {
		return nil, nil
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("%w: rewind image for exif: %v", mediaprocport.ErrInvalidMedia, err)
	}

	var (
		meta         mediaprocport.EXIFMetadata
		lensFallback string
		focalLength  string
		focal35mm    string
		fNumber      string
		apertureAPEX string
		exposureTime string
		shutterAPEX  string
		isoPrimary   int
		isoFallback  int
		dtOriginal   string
		offOriginal  string
		dtCreate     string
		offCreate    string
	)

	_, decodeErr := imagemeta.Decode(imagemeta.Options{
		R:           f,
		ImageFormat: format,
		Sources:     imagemeta.EXIF,
		ShouldHandleTag: func(ti imagemeta.TagInfo) bool {
			if ti.Source != imagemeta.EXIF {
				return false
			}
			if !strings.HasPrefix(ti.Namespace, "IFD0") {
				return false
			}
			// Skip InteroperabilityIFD because its tag IDs (0x0001/0x0002) collide with GPS tag IDs.
			return !strings.Contains(ti.Namespace, "InteroperabilityIFD")
		},
		HandleTag: func(ti imagemeta.TagInfo) error {
			if isGPSNamespace(ti.Namespace) {
				// Record GPS presence without storing any coordinate payload.
				meta.HasGPS = true
				return nil
			}

			switch ti.Tag {
			case "Make":
				if s := trimEXIFString(ti.Value); s != "" {
					meta.Make = s
				}
			case "Model":
				if s := trimEXIFString(ti.Value); s != "" {
					meta.Model = s
				}
			case "LensModel":
				if s := trimEXIFString(ti.Value); s != "" {
					meta.LensModel = s
				}
			case "Lens":
				if lensFallback == "" {
					lensFallback = trimEXIFString(ti.Value)
				}
			case "FocalLength":
				if s := formatFocalLength(ti.Value); s != "" {
					focalLength = s
				}
			case "FocalLengthIn35mmFormat":
				if focal35mm == "" {
					focal35mm = formatFocalLength(ti.Value)
				}
			case "FNumber":
				if s := formatAperture(ti.Value, 100); s != "" {
					fNumber = s
				}
			case "ApertureValue":
				if apertureAPEX == "" {
					apertureAPEX = formatAperture(ti.Value, 10)
				}
			case "ExposureTime":
				if s := formatExposureTime(ti.Value); s != "" {
					exposureTime = s
				}
			case "ShutterSpeedValue":
				if shutterAPEX == "" {
					shutterAPEX = formatExposureTime(ti.Value)
				}
			case "ISO", "ISOSpeedRatings":
				if v := toPositiveInt(ti.Value); v > 0 {
					isoPrimary = v
				}
			case "ISOSpeed", "RecommendedExposureIndex", "StandardOutputSensitivity":
				if isoFallback == 0 {
					isoFallback = toPositiveInt(ti.Value)
				}
			case "DateTimeOriginal":
				if s := trimEXIFString(ti.Value); s != "" {
					dtOriginal = s
				}
			case "OffsetTimeOriginal":
				if s := trimEXIFString(ti.Value); s != "" {
					offOriginal = s
				}
			case "CreateDate":
				if s := trimEXIFString(ti.Value); s != "" {
					dtCreate = s
				}
			case "OffsetTimeDigitized":
				if s := trimEXIFString(ti.Value); s != "" {
					offCreate = s
				}
			case "Orientation":
				if v := toPositiveInt(ti.Value); v >= 1 && v <= 8 {
					meta.Orientation = v
				}
			case "ColorSpace":
				if s := formatColorSpace(ti.Value); s != "" {
					meta.ColorSpace = s
				}
			}
			return nil
		},
	})
	if decodeErr != nil {
		var pathErr *os.PathError
		if errors.As(decodeErr, &pathErr) {
			return nil, fmt.Errorf("read exif metadata: %w", decodeErr)
		}
		// Treat malformed or unsupported EXIF payloads gracefully without failing image processing.
	}

	if meta.LensModel == "" {
		meta.LensModel = lensFallback
	}
	if focalLength != "" {
		meta.FocalLength = focalLength
	} else {
		meta.FocalLength = focal35mm
	}
	if fNumber != "" {
		meta.Aperture = fNumber
	} else {
		meta.Aperture = apertureAPEX
	}
	if exposureTime != "" {
		meta.ExposureTime = exposureTime
	} else {
		meta.ExposureTime = shutterAPEX
	}
	if isoPrimary > 0 {
		meta.ISO = isoPrimary
	} else {
		meta.ISO = isoFallback
	}
	if ts := parseEXIFTimestamp(dtOriginal, offOriginal); ts != 0 {
		meta.TakenAt = ts
	} else if ts := parseEXIFTimestamp(dtCreate, offCreate); ts != 0 {
		meta.TakenAt = ts
	}
	if stripGPS && meta.HasGPS {
		meta.GPSScrubbed = true
	}

	if isEXIFEmpty(&meta) {
		return nil, nil
	}
	return &meta, nil
}

func detectImageMetaFormat(r io.Reader) (imagemeta.ImageFormat, bool, error) {
	var header [16]byte
	n, err := io.ReadFull(r, header[:])
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return imagemeta.ImageFormatAuto, false, err
	}
	buf := header[:n]
	if len(buf) < 2 {
		return imagemeta.ImageFormatAuto, false, nil
	}
	if buf[0] == 0xFF && buf[1] == 0xD8 {
		return imagemeta.JPEG, true, nil
	}
	if len(buf) >= 8 && string(buf[:8]) == pngSignature {
		return imagemeta.PNG, true, nil
	}
	if len(buf) >= 12 && string(buf[:4]) == "RIFF" && string(buf[8:12]) == "WEBP" {
		return imagemeta.WebP, true, nil
	}
	if len(buf) >= 4 && ((buf[0] == 'I' && buf[1] == 'I' && buf[2] == 42 && buf[3] == 0) ||
		(buf[0] == 'M' && buf[1] == 'M' && buf[2] == 0 && buf[3] == 42)) {
		return imagemeta.TIFF, true, nil
	}
	if len(buf) >= 12 && string(buf[4:8]) == "ftyp" {
		brand := string(buf[8:12])
		switch brand {
		case "avif", "avis", "MA1B", "MA1A":
			return imagemeta.AVIF, true, nil
		case "heic", "heix", "hevc", "hevx", "mif1", "msf1":
			return imagemeta.HEIF, true, nil
		}
	}
	if (buf[0] == 0xFF && buf[1] == 0x0A) ||
		(len(buf) >= 12 && bytes.Equal(buf[:12], []byte{0x00, 0x00, 0x00, 0x0C, 'J', 'X', 'L', ' ', 0x0D, 0x0A, 0x87, 0x0A})) {
		return imagemeta.JXL, true, nil
	}
	return imagemeta.ImageFormatAuto, false, nil
}

func isGPSNamespace(ns string) bool {
	return ns == "GPSInfoIFD" || strings.HasSuffix(ns, "/GPSInfoIFD")
}

func isEXIFEmpty(m *mediaprocport.EXIFMetadata) bool {
	return m.Make == "" &&
		m.Model == "" &&
		m.LensModel == "" &&
		m.FocalLength == "" &&
		m.Aperture == "" &&
		m.ExposureTime == "" &&
		m.ISO == 0 &&
		m.TakenAt == 0 &&
		m.Orientation == 0 &&
		m.ColorSpace == "" &&
		!m.HasGPS
}

func trimEXIFString(v any) string {
	switch s := v.(type) {
	case string:
		return strings.TrimSpace(strings.TrimRight(s, "\x00"))
	case []byte:
		return strings.TrimSpace(strings.TrimRight(string(s), "\x00"))
	default:
		return ""
	}
}

func toPositiveInt(v any) int {
	switch n := v.(type) {
	case int:
		if n > 0 {
			return n
		}
	case int8:
		if n > 0 {
			return int(n)
		}
	case int16:
		if n > 0 {
			return int(n)
		}
	case int32:
		if n > 0 {
			return int(n)
		}
	case int64:
		if n > 0 {
			return int(n)
		}
	case uint:
		if n > 0 {
			return int(n)
		}
	case uint8:
		if n > 0 {
			return int(n)
		}
	case uint16:
		if n > 0 {
			return int(n)
		}
	case uint32:
		if n > 0 {
			return int(n)
		}
	case uint64:
		if n > 0 && n <= math.MaxInt {
			return int(n)
		}
	case float64:
		if n > 0 && !math.IsNaN(n) && !math.IsInf(n, 0) {
			return int(math.Round(n))
		}
	case string:
		if parsed, err := strconv.Atoi(strings.TrimSpace(n)); err == nil && parsed > 0 {
			return parsed
		}
	case []any:
		for _, elem := range n {
			if parsed := toPositiveInt(elem); parsed > 0 {
				return parsed
			}
		}
	}
	return 0
}

func toPositiveFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case imagemeta.Rat[uint32]:
		if n.Den() == 0 {
			return 0, false
		}
		f := n.Float64()
		return f, f > 0 && !math.IsNaN(f) && !math.IsInf(f, 0)
	case imagemeta.Rat[int32]:
		if n.Den() == 0 {
			return 0, false
		}
		f := n.Float64()
		return f, f > 0 && !math.IsNaN(f) && !math.IsInf(f, 0)
	case float64:
		return n, n > 0 && !math.IsNaN(n) && !math.IsInf(n, 0)
	case float32:
		f := float64(n)
		return f, f > 0 && !math.IsNaN(f) && !math.IsInf(f, 0)
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		i := toPositiveInt(n)
		return float64(i), i > 0
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
		return f, err == nil && f > 0 && !math.IsNaN(f) && !math.IsInf(f, 0)
	default:
		return 0, false
	}
}

func formatFocalLength(v any) string {
	f, ok := toPositiveFloat(v)
	if !ok {
		return ""
	}
	rounded := math.Round(f*100) / 100
	return strconv.FormatFloat(rounded, 'f', -1, 64) + "mm"
}

func formatAperture(v any, scale float64) string {
	f, ok := toPositiveFloat(v)
	if !ok {
		return ""
	}
	rounded := math.Round(f*scale) / scale
	return "f/" + strconv.FormatFloat(rounded, 'f', -1, 64)
}

func formatExposureTime(v any) string {
	switch r := v.(type) {
	case imagemeta.Rat[uint32]:
		num, den := r.Num(), r.Den()
		if num == 0 || den == 0 {
			return ""
		}
		if num < den {
			if num == 1 {
				return fmt.Sprintf("1/%d", den)
			}
			return fmt.Sprintf("%d/%d", num, den)
		}
		sec := math.Round(r.Float64()*100) / 100
		return strconv.FormatFloat(sec, 'f', -1, 64) + "s"
	case imagemeta.Rat[int32]:
		num, den := r.Num(), r.Den()
		if num <= 0 || den <= 0 {
			return ""
		}
		if num < den {
			if num == 1 {
				return fmt.Sprintf("1/%d", den)
			}
			return fmt.Sprintf("%d/%d", num, den)
		}
		sec := math.Round(r.Float64()*100) / 100
		return strconv.FormatFloat(sec, 'f', -1, 64) + "s"
	default:
		f, ok := toPositiveFloat(v)
		if !ok {
			return ""
		}
		if f >= 1 {
			sec := math.Round(f*100) / 100
			return strconv.FormatFloat(sec, 'f', -1, 64) + "s"
		}
		inv := math.Round(1 / f)
		if inv >= 2 {
			return fmt.Sprintf("1/%d", int64(inv))
		}
		sec := math.Round(f*100) / 100
		return strconv.FormatFloat(sec, 'f', -1, 64) + "s"
	}
}

func formatColorSpace(v any) string {
	if s := trimEXIFString(v); s != "" {
		return s
	}
	n := toPositiveInt(v)
	switch n {
	case 0:
		return ""
	case 1:
		return "sRGB"
	case 2:
		return "AdobeRGB"
	case 65535:
		return "Uncalibrated"
	default:
		return strconv.Itoa(n)
	}
}

func parseEXIFTimestamp(raw, offset string) int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(raw, "0000:00:00") || strings.HasPrefix(raw, "0000-00-00") {
		return 0
	}

	offset = strings.TrimSpace(offset)
	candidate := raw
	if offset != "" && isValidEXIFOffset(offset) && len(raw) == 19 {
		candidate = raw + offset
	}

	for _, layout := range []string{
		"2006:01:02 15:04:05Z07:00",
		"2006:01:02 15:04:05-07:00",
		"2006-01-02 15:04:05Z07:00",
		"2006-01-02T15:04:05Z07:00",
		time.RFC3339,
	} {
		if tm, err := time.Parse(layout, candidate); err == nil && !tm.IsZero() {
			return tm.UnixMilli()
		}
	}

	for _, layout := range []string{
		"2006:01:02 15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
	} {
		if tm, err := time.ParseInLocation(layout, raw, time.UTC); err == nil && !tm.IsZero() {
			return tm.UnixMilli()
		}
	}

	return 0
}

func isValidEXIFOffset(s string) bool {
	if s == "Z" || s == "z" {
		return true
	}
	if len(s) != 6 || (s[0] != '+' && s[0] != '-') || s[3] != ':' {
		return false
	}
	for _, i := range [4]int{1, 2, 4, 5} {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	h := (s[1]-'0')*10 + (s[2] - '0')
	m := (s[4]-'0')*10 + (s[5] - '0')
	return h <= 23 && m <= 59
}
