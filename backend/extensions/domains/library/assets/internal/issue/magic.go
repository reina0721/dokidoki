package issue

import (
	"bytes"
	"context"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
)

const magicHeaderReadBytes int64 = 512

func readObjectMagicHeader(ctx context.Context, objects objectstore.Store, key string) ([]byte, error) {
	start := int64(0)
	end := magicHeaderReadBytes - 1 // 511 inclusive => first 512 bytes
	got, err := objects.GetObject(ctx, objectstore.GetInput{
		Key:   key,
		Start: &start,
		End:   &end,
	})
	if err != nil {
		return nil, err
	}
	defer got.Body.Close()
	return io.ReadAll(io.LimitReader(got.Body, magicHeaderReadBytes))
}

func mimeCategory(contentType string) string {
	base, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(contentType)), ";")
	base = strings.TrimSpace(base)
	switch {
	case strings.HasPrefix(base, "image/"):
		return "image"
	case strings.HasPrefix(base, "video/"):
		return "video"
	case strings.HasPrefix(base, "audio/"):
		return "audio"
	default:
		return ""
	}
}

func inferSingleMIMECategory(allowed []string) string {
	var inferred string
	for _, m := range allowed {
		cat := mimeCategory(m)
		if cat == "" {
			return ""
		}
		if inferred == "" {
			inferred = cat
		} else if inferred != cat {
			return ""
		}
	}
	return inferred
}

var polyglotDangerTokens = [][]byte{
	[]byte("<!doctype html"),
	[]byte("<html"),
	[]byte("<script"),
	[]byte("<svg"),
	[]byte("<?xml"),
	[]byte("<iframe"),
	[]byte("<object"),
	[]byte("<embed"),
	[]byte("javascript:"),
}

func containsActiveContentPolyglot(header []byte) bool {
	lower := bytes.ToLower(header)
	for _, tok := range polyglotDangerTokens {
		if bytes.Contains(lower, tok) {
			return true
		}
	}
	return false
}

func matchesMagicBytesCategory(header []byte, category, declaredContentType string, allowTIFF bool) bool {
	if len(header) == 0 {
		return false
	}
	if containsActiveContentPolyglot(header) {
		return false
	}
	normalizedMIME, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(declaredContentType)), ";")
	normalizedMIME = strings.TrimSpace(normalizedMIME)

	switch category {
	case "image":
		return isValidImageHeader(header, normalizedMIME, allowTIFF)
	case "video":
		return isValidVideoHeader(header)
	case "audio":
		return isValidAudioHeader(header)
	case "attachment":
		return IsSafeAttachmentMagicHeader(header)
	default:
		return true
	}
}

// IsSafeAttachmentMagicHeader verifies that an uploaded document/archive attachment
// begins with a whitelisted non-executable file signature (PDF, ZIP/EPUB, 7z, GZIP, TAR,
// or clean UTF-8 text/JSON/CSV/Markdown) and never carries PE/ELF/Mach-O/shebang binaries
// or active HTML/SVG/script polyglots.
func IsSafeAttachmentMagicHeader(h []byte) bool {
	if len(h) == 0 || containsActiveContentPolyglot(h) {
		return false
	}
	// Reject Windows PE/MZ, Linux ELF, Mach-O / Java class, and Unix shebang scripts.
	if (len(h) >= 2 && h[0] == 'M' && h[1] == 'Z') ||
		bytes.HasPrefix(h, []byte{0x7F, 'E', 'L', 'F'}) ||
		bytes.HasPrefix(h, []byte{0xFE, 0xED, 0xFA, 0xCE}) ||
		bytes.HasPrefix(h, []byte{0xFE, 0xED, 0xFA, 0xCF}) ||
		bytes.HasPrefix(h, []byte{0xCE, 0xFA, 0xED, 0xFE}) ||
		bytes.HasPrefix(h, []byte{0xCF, 0xFA, 0xED, 0xFE}) ||
		bytes.HasPrefix(h, []byte{0xCA, 0xFE, 0xBA, 0xBE}) ||
		bytes.HasPrefix(h, []byte("#!")) {
		return false
	}
	// PDF (%PDF-)
	if bytes.HasPrefix(h, []byte("%PDF-")) {
		return true
	}
	// ZIP / EPUB (PK\x03\x04 or empty archive PK\x05\x06)
	if bytes.HasPrefix(h, []byte("PK\x03\x04")) || bytes.HasPrefix(h, []byte("PK\x05\x06")) {
		return true
	}
	// 7-Zip
	if bytes.HasPrefix(h, []byte{'7', 'z', 0xBC, 0xAF, 0x27, 0x1C}) {
		return true
	}
	// GZIP
	if len(h) >= 2 && h[0] == 0x1F && h[1] == 0x8B {
		return true
	}
	// POSIX TAR ("ustar" at byte offset 257)
	if len(h) >= 262 && bytes.Equal(h[257:262], []byte("ustar")) {
		return true
	}
	// Safe UTF-8 plain text / Markdown / JSON / CSV (no NUL bytes; allow trailing multi-byte UTF-8 boundary at 512B clip).
	if bytes.IndexByte(h, 0x00) >= 0 {
		return false
	}
	check := h
	for len(check) > 0 && len(h)-len(check) < utf8.UTFMax && !utf8.Valid(check) {
		check = check[:len(check)-1]
	}
	return len(check) > 0 && utf8.Valid(check)
}

func isValidImageHeader(h []byte, declaredMIME string, allowTIFF bool) bool {
	// PNG
	if bytes.HasPrefix(h, []byte("\x89PNG\r\n\x1a\n")) {
		return true
	}
	// JPEG
	if len(h) >= 3 && h[0] == 0xFF && h[1] == 0xD8 && h[2] == 0xFF {
		return true
	}
	// GIF87a / GIF89a
	if bytes.HasPrefix(h, []byte("GIF87a")) || bytes.HasPrefix(h, []byte("GIF89a")) {
		return true
	}
	// WebP (RIFF....WEBP)
	if len(h) >= 12 && bytes.Equal(h[0:4], []byte("RIFF")) && bytes.Equal(h[8:12], []byte("WEBP")) {
		return true
	}
	// ISO-BMFF still/animated image containers (AVIF / HEIF / MIAF)
	if len(h) >= 12 && bytes.Equal(h[4:8], []byte("ftyp")) && isISOBMFFImageBrand(h[8:12]) {
		return true
	}
	// TIFF (allowed for rich archival photography/illustration purposes or explicit image/tiff policy)
	if (allowTIFF || declaredMIME == "image/tiff") &&
		(bytes.HasPrefix(h, []byte("II*\x00")) || bytes.HasPrefix(h, []byte("MM\x00*"))) {
		return true
	}
	// BMP / ICO when explicitly declared by custom policy
	if declaredMIME == "image/bmp" && len(h) >= 2 && h[0] == 'B' && h[1] == 'M' {
		return true
	}
	if (declaredMIME == "image/x-icon" || declaredMIME == "image/vnd.microsoft.icon") &&
		bytes.HasPrefix(h, []byte{0x00, 0x00, 0x01, 0x00}) {
		return true
	}
	return false
}

func isISOBMFFImageBrand(brand []byte) bool {
	switch string(brand) {
	case "avif", "avis", "mif1", "msf1", "heic", "heix", "hevc", "hevx", "miaf":
		return true
	default:
		return false
	}
}

func isValidVideoHeader(h []byte) bool {
	// ISO-BMFF (MP4 / QuickTime MOV / M4V / 3GP)
	if len(h) >= 8 && isISOBMFFVideoBox(h) {
		return true
	}
	// WebM / Matroska (EBML header 0x1A45DFA3)
	if bytes.HasPrefix(h, []byte{0x1A, 0x45, 0xDF, 0xA3}) {
		return true
	}
	// AVI (RIFF....AVI )
	if len(h) >= 12 && bytes.Equal(h[0:4], []byte("RIFF")) && bytes.Equal(h[8:12], []byte("AVI ")) {
		return true
	}
	// FLV
	if len(h) >= 4 && bytes.Equal(h[0:3], []byte("FLV")) {
		return true
	}
	// Ogg container (OGV / Theora)
	if bytes.HasPrefix(h, []byte("OggS")) {
		return true
	}
	// MPEG-PS
	if len(h) >= 4 && h[0] == 0x00 && h[1] == 0x00 && h[2] == 0x01 && (h[3] == 0xBA || h[3] == 0xB3) {
		return true
	}
	// MPEG-TS (0x47 sync byte; verify second 188-byte packet sync when buffer holds >= 189 bytes)
	if len(h) >= 4 && h[0] == 0x47 && (len(h) < 189 || h[188] == 0x47) {
		return true
	}
	return false
}

func isISOBMFFVideoBox(h []byte) bool {
	switch string(h[4:8]) {
	case "ftyp":
		if len(h) >= 12 && isISOBMFFImageBrand(h[8:12]) {
			return false
		}
		return true
	case "moov", "mdat", "wide", "free", "skip", "styp", "pnot":
		return true
	default:
		return false
	}
}

func isValidAudioHeader(h []byte) bool {
	// ID3v2-tagged MP3 or raw MPEG audio frame sync
	if bytes.HasPrefix(h, []byte("ID3")) || (len(h) >= 2 && h[0] == 0xFF && (h[1]&0xE0) == 0xE0) {
		return true
	}
	// WAV (RIFF....WAVE)
	if len(h) >= 12 && bytes.Equal(h[0:4], []byte("RIFF")) && bytes.Equal(h[8:12], []byte("WAVE")) {
		return true
	}
	// FLAC
	if bytes.HasPrefix(h, []byte("fLaC")) {
		return true
	}
	// Ogg (Vorbis / Opus)
	if bytes.HasPrefix(h, []byte("OggS")) {
		return true
	}
	// ISO-BMFF M4A / AAC
	if len(h) >= 8 && bytes.Equal(h[4:8], []byte("ftyp")) {
		return true
	}
	// WebM / Matroska audio
	if bytes.HasPrefix(h, []byte{0x1A, 0x45, 0xDF, 0xA3}) {
		return true
	}
	// AIFF / AIFC
	if len(h) >= 12 && bytes.Equal(h[0:4], []byte("FORM")) &&
		(bytes.Equal(h[8:12], []byte("AIFF")) || bytes.Equal(h[8:12], []byte("AIFC"))) {
		return true
	}
	return false
}
