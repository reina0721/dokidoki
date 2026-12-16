// Package masksvg provides strict XML-based SVG sanitization, static geometric
// template anti-occlusion mask generation (for explicit baseline requests), and ETag computation.
package masksvg

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
)

const (
	MaxSVGBytes           = 64 << 10 // 64 KiB per keyframe SVG
	MaxKeyframesPerSeg    = 240
	MaxSegmentsPerRequest = 120
	MaxGeneratedSegments  = 720 // up to 2 hours at 10s chunks
	DefaultSegmentStepMs  = 10000
	DefaultDurationMs     = 60000
)

var (
	ErrEmptySVG          = errors.New("mask svg is empty")
	ErrSVGTooLarge       = errors.New("mask svg exceeds size limit")
	ErrUnsafeSVG         = errors.New("mask svg contains forbidden element or attribute")
	ErrMalformedSVG      = errors.New("mask svg is not valid xml")
	ErrInvalidSegment    = errors.New("invalid mask segment definition")
	ErrInvalidMaskFormat = errors.New("invalid mask format")
)

// Sanitize validates that raw is a well-formed, strictly safe geometric SVG mask document.
// It rejects <script>, event handler attributes (on*), external href/xlink:href/URL references,
// XML directives/processing instructions, and any element or attribute outside the safe allowlist.
func Sanitize(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ErrEmptySVG
	}
	if len(trimmed) > MaxSVGBytes {
		return "", ErrSVGTooLarge
	}
	lowerRaw := strings.ToLower(trimmed)
	for _, banned := range []string{"<script", "javascript:", "vbscript:", "<!doctype", "<!entity", "<?xml-stylesheet", "<foreignobject", "expression("} {
		if strings.Contains(lowerRaw, banned) {
			return "", ErrUnsafeSVG
		}
	}

	dec := xml.NewDecoder(strings.NewReader(trimmed))
	dec.Strict = true
	dec.Entity = map[string]string{}

	depth := 0
	sawRoot := false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", ErrMalformedSVG
		}
		switch t := tok.(type) {
		case xml.Directive, xml.ProcInst:
			return "", ErrUnsafeSVG
		case xml.StartElement:
			tag := strings.ToLower(strings.TrimSpace(t.Name.Local))
			if !sawRoot {
				if tag != "svg" {
					return "", ErrUnsafeSVG
				}
				sawRoot = true
			}
			if !allowedElement(tag) {
				return "", ErrUnsafeSVG
			}
			if err := validateAttributes(t.Attr); err != nil {
				return "", err
			}
			depth++
			if depth > 16 {
				return "", ErrUnsafeSVG
			}
		case xml.EndElement:
			depth--
			if depth < 0 {
				return "", ErrMalformedSVG
			}
		case xml.CharData:
			if len(bytes.TrimSpace(t)) > 0 {
				return "", ErrUnsafeSVG
			}
		case xml.Comment:
			// Strip/ignore harmless XML comments if they contain no script markers (already checked above).
		}
	}
	if !sawRoot || depth != 0 {
		return "", ErrMalformedSVG
	}
	return trimmed, nil
}

func allowedElement(tag string) bool {
	switch tag {
	case "svg", "g", "defs", "mask", "clippath", "path", "rect", "circle", "ellipse", "polygon", "polyline", "line":
		return true
	default:
		return false
	}
}

func validateAttributes(attrs []xml.Attr) error {
	for _, a := range attrs {
		local := strings.ToLower(strings.TrimSpace(a.Name.Local))
		space := strings.ToLower(strings.TrimSpace(a.Name.Space))
		val := strings.TrimSpace(a.Value)
		lowerVal := strings.ToLower(val)

		// Reject ALL event handlers (onclick, onload, onerror, etc.).
		if strings.HasPrefix(local, "on") {
			return ErrUnsafeSVG
		}
		// Reject ALL href/xlink:href/src/style/form attributes outright.
		switch local {
		case "href", "src", "action", "formaction", "style", "data", "codebase":
			return ErrUnsafeSVG
		}
		if strings.Contains(space, "xlink") {
			return ErrUnsafeSVG
		}
		// Special handling for xmlns namespace declaration.
		if local == "xmlns" || space == "xmlns" {
			if local == "xmlns" && val != "http://www.w3.org/2000/svg" {
				return ErrUnsafeSVG
			}
			if space == "xmlns" {
				return ErrUnsafeSVG
			}
			continue
		}
		if !allowedAttribute(local) {
			return ErrUnsafeSVG
		}
		// Reject external URIs or script protocols inside any attribute value.
		if hasExternalOrScriptRef(lowerVal) {
			return ErrUnsafeSVG
		}
		if local == "mask" || local == "clip-path" {
			if !isLocalFragmentURL(val) {
				return ErrUnsafeSVG
			}
		}
		if local == "transform" && strings.Contains(lowerVal, "url(") {
			return ErrUnsafeSVG
		}
	}
	return nil
}

func allowedAttribute(name string) bool {
	switch name {
	case "viewbox", "width", "height", "preserveaspectratio",
		"id", "d", "x", "y", "x1", "y1", "x2", "y2",
		"cx", "cy", "r", "rx", "ry", "points",
		"fill", "fill-rule", "fill-opacity",
		"stroke", "stroke-width", "stroke-opacity",
		"opacity", "transform", "mask", "clip-path",
		"maskunits", "maskcontentunits":
		return true
	default:
		return false
	}
}

func hasExternalOrScriptRef(lowerVal string) bool {
	for _, needle := range []string{
		"http://", "https://", "//", "javascript:", "vbscript:", "data:", "file:", "ftp:", "expression(",
	} {
		if strings.Contains(lowerVal, needle) {
			return true
		}
	}
	return false
}

func isLocalFragmentURL(val string) bool {
	if !strings.HasPrefix(val, "url(#") || !strings.HasSuffix(val, ")") {
		return false
	}
	id := val[len("url(#") : len(val)-1]
	if id == "" || len(id) > 64 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_'
		if !ok {
			return false
		}
	}
	return true
}

// ValidateFormat checks that format is empty (defaults to "svg"), "svg", or "webmask".
func ValidateFormat(format string) (string, error) {
	f := strings.TrimSpace(strings.ToLower(format))
	if f == "" {
		return api.MaskFormatSVG, nil
	}
	if f != api.MaskFormatSVG && f != api.MaskFormatWebMask {
		return "", ErrInvalidMaskFormat
	}
	return f, nil
}

// ValidateSegments validates segment bounds, timing monotonicity, and strictly sanitizes every SVG keyframe.
func ValidateSegments(format string, segments []api.MaskSegment) ([]api.MaskSegment, error) {
	normFmt, err := ValidateFormat(format)
	if err != nil {
		return nil, err
	}
	if len(segments) == 0 || len(segments) > MaxSegmentsPerRequest {
		return nil, ErrInvalidSegment
	}
	seenIdx := make(map[int]bool, len(segments))
	out := make([]api.MaskSegment, 0, len(segments))
	for _, seg := range segments {
		if seg.SegmentIndex < 0 || seenIdx[seg.SegmentIndex] {
			return nil, ErrInvalidSegment
		}
		seenIdx[seg.SegmentIndex] = true
		if seg.StartMs < 0 || seg.EndMs <= seg.StartMs {
			return nil, ErrInvalidSegment
		}
		if len(seg.Keyframes) == 0 || len(seg.Keyframes) > MaxKeyframesPerSeg {
			return nil, ErrInvalidSegment
		}
		segFmt := normFmt
		if strings.TrimSpace(seg.Format) != "" {
			sf, fErr := ValidateFormat(seg.Format)
			if fErr != nil {
				return nil, fErr
			}
			segFmt = sf
		}
		kfs := make([]api.MaskKeyframe, 0, len(seg.Keyframes))
		for _, kf := range seg.Keyframes {
			if kf.TimeMs < seg.StartMs || kf.TimeMs > seg.EndMs {
				return nil, ErrInvalidSegment
			}
			clean, sErr := Sanitize(kf.SVG)
			if sErr != nil {
				return nil, sErr
			}
			kfs = append(kfs, api.MaskKeyframe{
				TimeMs: kf.TimeMs,
				SVG:    clean,
			})
		}
		out = append(out, api.MaskSegment{
			SegmentIndex: seg.SegmentIndex,
			Format:       segFmt,
			StartMs:      seg.StartMs,
			EndMs:        seg.EndMs,
			Keyframes:    kfs,
		})
	}
	return out, nil
}

// ValidMode reports whether mode is empty or one of the supported baseline generation modes.
func ValidMode(mode string) (string, bool) {
	m := strings.TrimSpace(strings.ToLower(mode))
	if m == "" {
		return api.MaskModeCombined, true
	}
	switch m {
	case api.MaskModeSubtitleSafe, api.MaskModeCenterPortrait, api.MaskModeCombined:
		return m, true
	default:
		return "", false
	}
}

// GenerateBaseline produces deterministic static geometric template SVG keyframe segments
// (subtitle-safe band or center-stage silhouette). Callers must only invoke this when a
// static baseline template is explicitly requested, never masquerading as AI video segmentation.
func GenerateBaseline(durationMs int64, mode string) ([]api.MaskSegment, error) {
	normMode, ok := ValidMode(mode)
	if !ok {
		return nil, ErrInvalidSegment
	}
	if durationMs <= 0 {
		durationMs = DefaultDurationMs
	}
	step := int64(DefaultSegmentStepMs)
	count := int((durationMs + step - 1) / step)
	if count < 1 {
		count = 1
	}
	if count > MaxGeneratedSegments {
		step = (durationMs + int64(MaxGeneratedSegments) - 1) / int64(MaxGeneratedSegments)
		count = MaxGeneratedSegments
	}

	svgBody := baselineSVG(normMode)
	cleanSVG, err := Sanitize(svgBody)
	if err != nil {
		return nil, err
	}

	out := make([]api.MaskSegment, 0, count)
	for i := 0; i < count; i++ {
		start := int64(i) * step
		end := start + step
		if end > durationMs {
			end = durationMs
		}
		if end <= start {
			end = start + 1000
		}
		mid := start + (end-start)/2
		kfs := []api.MaskKeyframe{
			{TimeMs: start, SVG: cleanSVG},
		}
		if mid > start && mid < end {
			kfs = append(kfs, api.MaskKeyframe{TimeMs: mid, SVG: cleanSVG})
		}
		out = append(out, api.MaskSegment{
			SegmentIndex: i,
			Format:       api.MaskFormatSVG,
			StartMs:      start,
			EndMs:        end,
			Keyframes:    kfs,
		})
	}
	return out, nil
}

func baselineSVG(mode string) string {
	const header = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1920 1080"><rect x="0" y="0" width="1920" height="1080" fill="#FFFFFF"/>`
	const subtitleBand = `<rect x="160" y="900" width="1600" height="150" rx="12" fill="#000000"/>`
	const portraitSilhouette = `<ellipse cx="960" cy="400" rx="220" ry="260" fill="#000000"/><rect x="680" y="640" width="560" height="440" rx="120" fill="#000000"/>`
	switch mode {
	case api.MaskModeSubtitleSafe:
		return header + subtitleBand + `</svg>`
	case api.MaskModeCenterPortrait:
		return header + portraitSilhouette + `</svg>`
	default:
		return header + portraitSilhouette + subtitleBand + `</svg>`
	}
}

// ComputeETag returns a deterministic strong ETag for a mask segment slice response.
func ComputeETag(videoUUID string, partID int, version int64, segments []api.MaskSegment) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s|%d|%d|%d|", videoUUID, partID, version, len(segments))
	for _, seg := range segments {
		fmt.Fprintf(h, "%d:%d:%d:%d:%s;", seg.SegmentIndex, seg.StartMs, seg.EndMs, seg.Version, seg.Format)
		for _, kf := range seg.Keyframes {
			fmt.Fprintf(h, "%d=%s,", kf.TimeMs, kf.SVG)
		}
	}
	sum := hex.EncodeToString(h.Sum(nil))[:16]
	return fmt.Sprintf(`"dm-mask-v%d-%s"`, version, sum)
}
