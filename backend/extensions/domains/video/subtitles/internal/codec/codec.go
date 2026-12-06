// Package codec parses, validates, sanitizes, and converts SRT, ASS/SSA, and WebVTT subtitles using go-astisub.
package codec

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/asticode/go-astisub"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles/api"
)

const (
	// MaxBytes is the maximum raw subtitle payload size (5 MiB).
	MaxBytes = 5 << 20
)

var (
	ErrTooLarge          = errors.New("subtitle content exceeds 5 MiB limit")
	ErrInvalidUTF8       = errors.New("subtitle content must be valid UTF-8")
	ErrUnsupportedFormat = errors.New("unsupported subtitle format")
	ErrMalformed         = errors.New("malformed subtitle content")
	ErrEmptyTrack        = errors.New("subtitle track contains no usable cues")
)

var (
	reDangerousBlock  = regexp.MustCompile(`(?is)<\s*(script|style|iframe|object|embed|svg|math)\b[^>]*>.*?<\s*/\s*(script|style|iframe|object|embed|svg|math)\s*>`)
	reDangerousSingle = regexp.MustCompile(`(?is)<\s*/?\s*(script|style|iframe|object|embed|svg|math|img|link|meta|base|form|input|button|textarea|select|video|audio|source|a)\b[^>]*>`)
	reEventHandler    = regexp.MustCompile(`(?is)\s+on[a-z0-9_-]+\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+)`)
	reDangerousScheme = regexp.MustCompile(`(?i)\b(?:javascript|vbscript|data\s*:\s*text/html)\s*:[^\s<>"]*`)
	reASSOverrideTag  = regexp.MustCompile(`\{[^}]*\}`)
	reMultiSpace      = regexp.MustCompile(`[ \t]{2,}`)
	reLangTag         = regexp.MustCompile(`^[a-zA-Z]{2,3}(?:-[a-zA-Z0-9]{2,8}){0,3}$`)
)

// ParsedSubtitle holds validated original bytes (for ASS/SRT renderers) and sanitized WebVTT bytes.
type ParsedSubtitle struct {
	Format   string
	RawBytes []byte
	VTTBytes []byte
	CueCount int
}

// ValidLanguage checks BCP-47 language tags such as "en", "zh-Hans", "zh-Hant", "ja", "en-US".
func ValidLanguage(lang string) bool {
	return reLangTag.MatchString(strings.TrimSpace(lang))
}

// NormalizeFormat maps accepted format strings ("srt", "ass", "ssa", "vtt", "webvtt") to canonical api.Format*.
func NormalizeFormat(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "srt":
		return api.FormatSRT, true
	case "ass", "ssa":
		return api.FormatASS, true
	case "vtt", "webvtt":
		return api.FormatVTT, true
	default:
		return "", false
	}
}

// ParseAndConvert validates UTF-8 and size bounds (<= 5 MiB), parses SRT/ASS/WebVTT via go-astisub,
// strips dangerous HTML/script/event-handler payloads from cue text, and emits normalized WebVTT bytes.
func ParseAndConvert(format string, raw []byte) (ParsedSubtitle, error) {
	normFmt, ok := NormalizeFormat(format)
	if !ok {
		return ParsedSubtitle{}, ErrUnsupportedFormat
	}
	if len(raw) == 0 {
		return ParsedSubtitle{}, ErrEmptyTrack
	}
	if len(raw) > MaxBytes {
		return ParsedSubtitle{}, ErrTooLarge
	}
	if !utf8.Valid(raw) {
		return ParsedSubtitle{}, ErrInvalidUTF8
	}

	cleanedInput := bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if len(bytes.TrimSpace(cleanedInput)) == 0 {
		return ParsedSubtitle{}, ErrEmptyTrack
	}

	// Normalize CRLF/CR to LF for deterministic astisub parsing across platforms.
	normalizedText := strings.ReplaceAll(string(cleanedInput), "\r\n", "\n")
	normalizedText = strings.ReplaceAll(normalizedText, "\r", "\n")

	// Pre-strip dangerous HTML/script blocks before go-astisub parses tags into separate LineItems,
	// so inner script body text cannot survive tag stripping.
	preSanitized := preSanitizeCueLines(normalizedText, normFmt)

	var (
		subs *astisub.Subtitles
		err  error
	)
	switch normFmt {
	case api.FormatSRT:
		subs, err = astisub.ReadFromSRT(strings.NewReader(preSanitized))
	case api.FormatASS:
		if !strings.Contains(normalizedText, "[Events]") && !strings.Contains(normalizedText, "Dialogue:") {
			return ParsedSubtitle{}, ErrMalformed
		}
		subs, err = astisub.ReadFromSSA(strings.NewReader(normalizedText))
	case api.FormatVTT:
		if !strings.HasPrefix(strings.TrimSpace(normalizedText), "WEBVTT") {
			return ParsedSubtitle{}, ErrMalformed
		}
		subs, err = astisub.ReadFromWebVTT(strings.NewReader(preSanitized))
	}
	if err != nil {
		return ParsedSubtitle{}, fmt.Errorf("%w: %v", ErrMalformed, err)
	}
	if subs == nil || len(subs.Items) == 0 {
		return ParsedSubtitle{}, ErrEmptyTrack
	}

	sanitized := sanitizeSubtitles(subs, normFmt == api.FormatASS)
	if len(sanitized.Items) == 0 {
		return ParsedSubtitle{}, ErrEmptyTrack
	}

	var vttBuf bytes.Buffer
	if err := sanitized.WriteToWebVTT(&vttBuf); err != nil {
		return ParsedSubtitle{}, fmt.Errorf("%w: write webvtt: %v", ErrMalformed, err)
	}
	vttBytes := vttBuf.Bytes()
	if !bytes.HasPrefix(vttBytes, []byte("WEBVTT")) {
		return ParsedSubtitle{}, ErrMalformed
	}

	rawOut := append([]byte(nil), cleanedInput...)
	if normFmt == api.FormatVTT {
		// Store the sanitized WebVTT as canonical output for WebVTT uploads.
		rawOut = append([]byte(nil), vttBytes...)
	}

	return ParsedSubtitle{
		Format:   normFmt,
		RawBytes: rawOut,
		VTTBytes: vttBytes,
		CueCount: len(sanitized.Items),
	}, nil
}

func preSanitizeCueLines(text, normFmt string) string {
	if normFmt == api.FormatASS {
		return text
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.Contains(line, "-->") || strings.HasPrefix(trimmed, "WEBVTT") {
			continue
		}
		lines[i] = stripDangerousMarkup(line)
	}
	return strings.Join(lines, "\n")
}

func sanitizeSubtitles(src *astisub.Subtitles, stripASSOverrides bool) *astisub.Subtitles {
	dst := astisub.NewSubtitles()
	for _, item := range src.Items {
		if item == nil {
			continue
		}
		if item.EndAt < item.StartAt || item.StartAt < 0 {
			continue
		}
		cleanItem := &astisub.Item{
			StartAt: item.StartAt,
			EndAt:   item.EndAt,
		}
		for _, line := range item.Lines {
			var parts []string
			for _, li := range line.Items {
				if li.Text != "" {
					parts = append(parts, li.Text)
				}
			}
			merged := SanitizeCueText(strings.Join(parts, ""), stripASSOverrides)
			if merged == "" {
				continue
			}
			cleanItem.Lines = append(cleanItem.Lines, astisub.Line{
				VoiceName: SanitizeCueText(line.VoiceName, stripASSOverrides),
				Items:     []astisub.LineItem{{Text: merged}},
			})
		}
		if len(cleanItem.Lines) > 0 {
			cleanItem.Index = len(dst.Items) + 1
			dst.Items = append(dst.Items, cleanItem)
		}
	}
	dst.Order()
	return dst
}

func stripDangerousMarkup(text string) string {
	s := text
	// Collapse nested dangerous tag blocks (e.g. <scr<script>x</script>ipt>...</script>) to fixpoint first,
	// before removing stray opening/closing tags that would otherwise expose inner script text.
	for range 4 {
		prev := s
		s = reDangerousBlock.ReplaceAllString(s, "")
		if s == prev {
			break
		}
	}
	for range 4 {
		prev := s
		s = reDangerousSingle.ReplaceAllString(s, "")
		s = reEventHandler.ReplaceAllString(s, "")
		s = reDangerousScheme.ReplaceAllString(s, "")
		if s == prev {
			break
		}
	}
	// Remove any stray unclosed dangerous open tags like "<script" without ">".
	if idx := strings.Index(strings.ToLower(s), "<script"); idx >= 0 {
		s = s[:idx]
	}
	return s
}

// SanitizeCueText removes script/iframe/object/style/img/link tags, inline on* event handlers,
// and javascript:/vbscript:/data:text/html URIs from subtitle cue text.
func SanitizeCueText(text string, stripASSOverrides bool) string {
	s := text
	if stripASSOverrides {
		s = reASSOverrideTag.ReplaceAllString(s, "")
	}
	s = stripDangerousMarkup(s)
	s = reMultiSpace.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}
