package httpapi

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
)

const (
	streamIdleWindow          = 60 * time.Second
	manifestStreamCacheHeader = "private, max-age=300"
	segmentStreamCacheHeader  = "private, max-age=3600, immutable"
	maxManifestFilterBytes    = 8 << 20 // 8 MiB safety ceiling for in-memory HLS/DASH manifest filtering
)

// StreamTokenClaims binds a signed playback token to a single object-storage key prefix,
// viewer high-quality/HDR entitlement state, locked rendition identifiers, and Unix expiry.
type StreamTokenClaims struct {
	Prefix      string   `json:"p"`
	AllowHQ     bool     `json:"hq"`
	ExpUnix     int64    `json:"exp"`
	LockedTiers []string `json:"lt,omitempty"`
}

type streamSigner struct {
	configured []byte
	random     io.Reader
	once       sync.Once
	generated  [32]byte
	genErr     error
}

func newStreamSigner(configured []byte, random io.Reader) *streamSigner {
	var copied []byte
	if len(configured) > 0 {
		copied = slices.Clone(configured)
	}
	return &streamSigner{
		configured: copied,
		random:     random,
	}
}

func (s *streamSigner) secret() ([]byte, error) {
	if s == nil {
		return nil, errors.New("stream signer not initialized")
	}
	if len(s.configured) > 0 {
		return s.configured, nil
	}
	s.once.Do(func() {
		rdr := s.random
		if rdr == nil {
			rdr = rand.Reader
		} else {
			rdr = entropy.Reader(rdr)
		}
		_, s.genErr = io.ReadFull(rdr, s.generated[:])
	})
	if s.genErr != nil {
		return nil, s.genErr
	}
	return s.generated[:], nil
}

// SignStreamToken encodes and HMAC-SHA256 signs a URL-safe prefix-scoped media streaming token.
func SignStreamToken(secret []byte, claims StreamTokenClaims) (string, error) {
	if len(secret) == 0 {
		return "", errors.New("empty stream signing secret")
	}
	if !isValidStreamPrefix(claims.Prefix) {
		return "", errors.New("invalid stream prefix")
	}
	if claims.ExpUnix <= 0 {
		return "", errors.New("invalid stream token expiry")
	}
	raw, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	payloadB64 := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(payloadB64))
	sigB64 := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return payloadB64 + "." + sigB64, nil
}

// VerifyStreamToken verifies the HMAC-SHA256 signature, prefix constraints, and expiry of token.
// When invalid or expired, errCode returns "transcode.stream_token_invalid" or "transcode.stream_token_expired".
func VerifyStreamToken(secret []byte, token string, now time.Time) (StreamTokenClaims, string, bool) {
	if len(secret) == 0 || token == "" || len(token) > 4096 {
		return StreamTokenClaims{}, "transcode.stream_token_invalid", false
	}
	payloadB64, sigB64, ok := strings.Cut(token, ".")
	if !ok || payloadB64 == "" || sigB64 == "" || strings.Contains(sigB64, ".") {
		return StreamTokenClaims{}, "transcode.stream_token_invalid", false
	}
	gotSig, err := base64.RawURLEncoding.DecodeString(sigB64)
	if err != nil || len(gotSig) != sha256.Size {
		return StreamTokenClaims{}, "transcode.stream_token_invalid", false
	}
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(payloadB64))
	expectedSig := mac.Sum(nil)
	if !hmac.Equal(gotSig, expectedSig) {
		return StreamTokenClaims{}, "transcode.stream_token_invalid", false
	}
	rawJSON, err := base64.RawURLEncoding.DecodeString(payloadB64)
	if err != nil {
		return StreamTokenClaims{}, "transcode.stream_token_invalid", false
	}
	var claims StreamTokenClaims
	dec := json.NewDecoder(bytes.NewReader(rawJSON))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&claims); err != nil {
		return StreamTokenClaims{}, "transcode.stream_token_invalid", false
	}
	if !isValidStreamPrefix(claims.Prefix) || claims.ExpUnix <= 0 {
		return StreamTokenClaims{}, "transcode.stream_token_invalid", false
	}
	if now.UTC().Unix() >= claims.ExpUnix {
		return StreamTokenClaims{}, "transcode.stream_token_expired", false
	}
	return claims, "", true
}

func isValidStreamPrefix(prefix string) bool {
	if !strings.HasSuffix(prefix, "/") {
		return false
	}
	if !strings.HasPrefix(prefix, "renditions/") && !strings.HasPrefix(prefix, "sprites/") {
		return false
	}
	trimmed := strings.TrimSuffix(prefix, "/")
	return objectstore.ValidObjectKey(trimmed)
}

func splitStreamObjectKey(fullKey string) (prefix, rel string, ok bool) {
	if !objectstore.ValidObjectKey(fullKey) {
		return "", "", false
	}
	idx := strings.LastIndexByte(fullKey, '/')
	if idx <= 0 || idx >= len(fullKey)-1 {
		return "", "", false
	}
	prefix = fullKey[:idx+1]
	rel = fullKey[idx+1:]
	if !isValidStreamPrefix(prefix) || !isValidStreamSubpath(rel) {
		return "", "", false
	}
	return prefix, rel, true
}

func (h Handlers) resolveStreamSecret() ([]byte, error) {
	if h.signer != nil {
		return h.signer.secret()
	}
	if len(h.StreamSecret) > 0 {
		return h.StreamSecret, nil
	}
	return nil, errors.New("stream signing secret unavailable")
}

func (h Handlers) buildSignedStreamURL(fullKey string, allowHQ bool, lockedTiers []string, exp time.Time, tokenCache map[string]string) (string, error) {
	prefix, rel, ok := splitStreamObjectKey(fullKey)
	if !ok {
		return "", errors.New("invalid streamable object key")
	}
	tok, cached := tokenCache[prefix]
	if !cached {
		secret, err := h.resolveStreamSecret()
		if err != nil {
			return "", err
		}
		signed, err := SignStreamToken(secret, StreamTokenClaims{
			Prefix:      prefix,
			AllowHQ:     allowHQ,
			ExpUnix:     exp.UTC().Unix(),
			LockedTiers: lockedTiers,
		})
		if err != nil {
			return "", err
		}
		tok = signed
		tokenCache[prefix] = tok
	}
	return "/api/v1/videos/stream/" + tok + "/" + rel, nil
}

func hasEncodedTraversalOrSeparator(raw string) bool {
	if raw == "" {
		return false
	}
	lower := strings.ToLower(raw)
	for _, banned := range []string{"%2f", "%5c", "%00", "..", "\\"} {
		if strings.Contains(lower, banned) {
			return true
		}
	}
	// Catch percent-encoded dots (%2e) used to smuggle ".." segments.
	if strings.Contains(lower, "%2e") {
		decodedDots := strings.ReplaceAll(lower, "%2e", ".")
		if strings.Contains(decodedDots, "..") {
			return true
		}
	}
	return false
}

func isValidStreamSubpath(subpath string) bool {
	if subpath == "" || len(subpath) > 384 {
		return false
	}
	if strings.HasPrefix(subpath, "/") || strings.HasSuffix(subpath, "/") {
		return false
	}
	if strings.ContainsAny(subpath, "\\?#\x00\r\n") || strings.Contains(subpath, "..") {
		return false
	}
	for _, seg := range strings.Split(subpath, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

func extractStreamSubpath(r *http.Request) string {
	if v := r.PathValue("subpath"); v != "" {
		return v
	}
	if v := r.PathValue("subpath..."); v != "" {
		return v
	}
	if v := r.PathValue("*"); v != "" {
		return v
	}
	const routePrefix = "/api/v1/videos/stream/"
	if strings.HasPrefix(r.URL.Path, routePrefix) {
		rest := strings.TrimPrefix(r.URL.Path, routePrefix)
		if _, after, ok := strings.Cut(rest, "/"); ok {
			return after
		}
	}
	return ""
}

func (h Handlers) streamMedia(w http.ResponseWriter, r *http.Request) {
	if h.Objects == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
		return
	}
	secret, err := h.resolveStreamSecret()
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
		return
	}

	token := strings.TrimSpace(r.PathValue("token"))
	if token == "" {
		const routePrefix = "/api/v1/videos/stream/"
		if strings.HasPrefix(r.URL.Path, routePrefix) {
			rest := strings.TrimPrefix(r.URL.Path, routePrefix)
			tokPart, _, _ := strings.Cut(rest, "/")
			token = strings.TrimSpace(tokPart)
		}
	}
	now := clock.Now(h.Clock).UTC()
	claims, errCode, ok := VerifyStreamToken(secret, token, now)
	if !ok {
		h.writeErr(w, r, http.StatusUnauthorized, errCode)
		return
	}

	rawInspect := r.URL.RawPath
	if rawInspect == "" {
		rawInspect, _, _ = strings.Cut(r.RequestURI, "?")
	}
	subpath := extractStreamSubpath(r)
	if hasEncodedTraversalOrSeparator(rawInspect) || !isValidStreamSubpath(subpath) {
		h.writeErr(w, r, http.StatusBadRequest, "transcode.invalid_stream_path")
		return
	}

	fullKey := claims.Prefix + subpath
	if !objectstore.ValidObjectKey(fullKey) {
		h.writeErr(w, r, http.StatusBadRequest, "transcode.invalid_stream_path")
		return
	}

	if !claims.AllowHQ && isLockedHQSubpath(subpath, claims.LockedTiers) {
		h.writeErr(w, r, http.StatusForbidden, "transcode.high_quality_locked")
		return
	}

	ext := strings.ToLower(path.Ext(subpath))
	isManifest := ext == ".m3u8" || ext == ".mpd" || ext == ".vtt"
	contentType := streamContentTypeForExt(ext)
	cacheControl := segmentStreamCacheHeader
	if isManifest {
		cacheControl = manifestStreamCacheHeader
	}

	var startPtr, endPtr *int64
	hasRangeHeader := false
	if rangeHdr := strings.TrimSpace(r.Header.Get("Range")); strings.HasPrefix(rangeHdr, "bytes=") {
		s, e, validRange := parseSingleByteRange(strings.TrimPrefix(rangeHdr, "bytes="))
		if !validRange {
			w.Header().Set("Cache-Control", "no-store")
			h.writeErr(w, r, http.StatusRequestedRangeNotSatisfiable, "transcode.range_not_satisfiable")
			return
		}
		startPtr, endPtr = s, e
		hasRangeHeader = true
	}

	// Dynamic VIP filtering applies to HLS master playlists and DASH MPD manifests when !claims.AllowHQ.
	if !claims.AllowHQ && (ext == ".m3u8" || ext == ".mpd") {
		h.serveFilteredManifest(w, r, fullKey, ext, contentType, cacheControl, claims.LockedTiers, hasRangeHeader, startPtr, endPtr)
		return
	}

	rc := http.NewResponseController(w)
	extend := func(dl time.Time) {
		// Best-effort idle write deadline extension for long CMAF segment streams.
		_ = rc.SetWriteDeadline(dl)
	}
	extend(time.Now().Add(streamIdleWindow))

	got, err := h.Objects.GetObject(r.Context(), objectstore.GetInput{
		Key:   fullKey,
		Start: startPtr,
		End:   endPtr,
	})
	if err != nil {
		if errors.Is(err, objectstore.ErrNotFound) {
			h.writeErr(w, r, http.StatusNotFound, "transcode.stream_not_found")
			return
		}
		if hasRangeHeader && isRangeSatisfiabilityError(err) {
			w.Header().Set("Cache-Control", "no-store")
			h.writeErr(w, r, http.StatusRequestedRangeNotSatisfiable, "transcode.range_not_satisfiable")
			return
		}
		h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
		return
	}
	defer func() {
		// Closing object read stream after response emission cannot change HTTP status.
		_ = got.Body.Close()
	}()

	if contentType == "" {
		contentType = got.Info.ContentType
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	// If caller sent a Range header against an in-memory/stub objectstore that returned
	// the full object without populating ContentRange, slice the stream deterministically here.
	if hasRangeHeader && got.ContentRange == "" {
		rawAll, readErr := io.ReadAll(got.Body)
		if readErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
			return
		}
		serveBytesWithOptionalRange(w, r, h, rawAll, contentType, cacheControl, got.Info.ETag, true, startPtr, endPtr)
		return
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", cacheControl)
	w.Header().Set("Accept-Ranges", "bytes")
	if got.Info.ETag != "" {
		w.Header().Set("ETag", got.Info.ETag)
	}
	if got.ContentLength >= 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(got.ContentLength, 10))
	}
	if got.ContentRange != "" {
		w.Header().Set("Content-Range", got.ContentRange)
		w.WriteHeader(http.StatusPartialContent)
	} else {
		w.WriteHeader(http.StatusOK)
	}
	reader := &streamDeadlineReader{src: got.Body, idleWindow: streamIdleWindow, extend: extend, lastExtend: time.Now()}
	// Client disconnects mid-segment during ABR switching or scrubbing are normal.
	_, _ = io.Copy(w, reader)
}

func (h Handlers) serveFilteredManifest(
	w http.ResponseWriter,
	r *http.Request,
	fullKey, ext, contentType, cacheControl string,
	lockedTiers []string,
	hasRange bool,
	startPtr, endPtr *int64,
) {
	got, err := h.Objects.GetObject(r.Context(), objectstore.GetInput{Key: fullKey})
	if err != nil {
		if errors.Is(err, objectstore.ErrNotFound) {
			h.writeErr(w, r, http.StatusNotFound, "transcode.stream_not_found")
			return
		}
		h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
		return
	}
	raw, readErr := io.ReadAll(io.LimitReader(got.Body, maxManifestFilterBytes+1))
	_ = got.Body.Close() // Manifest stream read completed before applying dynamic tier filtering.
	if readErr != nil || len(raw) > maxManifestFilterBytes {
		h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
		return
	}

	var filtered []byte
	switch ext {
	case ".m3u8":
		filtered = []byte(filterMasterHLSForNonVIP(string(raw), lockedTiers))
	case ".mpd":
		filtered = []byte(filterDASHMPDForNonVIP(string(raw), lockedTiers))
	default:
		filtered = raw
	}
	serveBytesWithOptionalRange(w, r, h, filtered, contentType, cacheControl, "", hasRange, startPtr, endPtr)
}

func serveBytesWithOptionalRange(
	w http.ResponseWriter,
	r *http.Request,
	h Handlers,
	payload []byte,
	contentType, cacheControl, etag string,
	hasRange bool,
	startPtr, endPtr *int64,
) {
	total := int64(len(payload))
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", cacheControl)
	w.Header().Set("Accept-Ranges", "bytes")
	if etag != "" {
		w.Header().Set("ETag", etag)
	}
	if !hasRange {
		w.Header().Set("Content-Length", strconv.FormatInt(total, 10))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload) // Client disconnect after header write cannot be recovered.
		return
	}
	start, end, ok := resolveSliceByteRange(startPtr, endPtr, total)
	if !ok {
		w.Header().Del("Content-Type")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", total))
		h.writeErr(w, r, http.StatusRequestedRangeNotSatisfiable, "transcode.range_not_satisfiable")
		return
	}
	part := payload[start : end+1]
	w.Header().Set("Content-Length", strconv.Itoa(len(part)))
	w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, total))
	w.WriteHeader(http.StatusPartialContent)
	_, _ = w.Write(part) // Client disconnect after header write cannot be recovered.
}

func parseSingleByteRange(spec string) (*int64, *int64, bool) {
	if strings.Contains(spec, ",") {
		return nil, nil, false
	}
	left, right, ok := strings.Cut(spec, "-")
	if !ok {
		return nil, nil, false
	}
	left = strings.TrimSpace(left)
	right = strings.TrimSpace(right)
	var startPtr, endPtr *int64
	if left != "" {
		v, err := strconv.ParseInt(left, 10, 64)
		if err != nil || v < 0 {
			return nil, nil, false
		}
		startPtr = &v
	}
	if right != "" {
		v, err := strconv.ParseInt(right, 10, 64)
		if err != nil || v < 0 {
			return nil, nil, false
		}
		endPtr = &v
		if startPtr == nil && v == 0 {
			return nil, nil, false
		}
	}
	if startPtr == nil && endPtr == nil {
		return nil, nil, false
	}
	if startPtr != nil && endPtr != nil && *startPtr > *endPtr {
		return nil, nil, false
	}
	return startPtr, endPtr, true
}

func resolveSliceByteRange(startPtr, endPtr *int64, total int64) (int64, int64, bool) {
	if total <= 0 {
		return 0, 0, false
	}
	if startPtr == nil {
		if endPtr == nil || *endPtr <= 0 {
			return 0, 0, false
		}
		suffix := *endPtr
		if suffix > total {
			suffix = total
		}
		return total - suffix, total - 1, true
	}
	start := *startPtr
	if start < 0 || start >= total {
		return 0, 0, false
	}
	end := total - 1
	if endPtr != nil && *endPtr < end {
		end = *endPtr
	}
	if start > end {
		return 0, 0, false
	}
	return start, end, true
}

func isRangeSatisfiabilityError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "range") || strings.Contains(msg, "invalidrange")
}

func streamContentTypeForExt(ext string) string {
	switch ext {
	case ".m3u8":
		return "application/vnd.apple.mpegurl"
	case ".mpd":
		return "application/dash+xml"
	case ".m4s":
		return "video/iso.segment"
	case ".mp4":
		return "video/mp4"
	case ".vtt":
		return "text/vtt; charset=utf-8"
	case ".webp":
		return "image/webp"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	default:
		return ""
	}
}

// isLockedHQSubpath reports whether a relative stream path or representation identifier
// targets a VIP-locked rendition tier (explicitly listed in lockedTiers or intrinsically >1080p / 4K / HDR).
func isLockedHQSubpath(subpath string, lockedTiers []string) bool {
	cleaned, _, _ := strings.Cut(strings.TrimSpace(subpath), "?")
	cleaned, _, _ = strings.Cut(cleaned, "#")
	cleaned = strings.Trim(cleaned, "/")
	if cleaned == "" {
		return false
	}

	lockedSet := make(map[string]struct{}, len(lockedTiers)*2)
	for _, t := range lockedTiers {
		lt := strings.ToLower(strings.TrimSpace(t))
		if lt == "" {
			continue
		}
		lockedSet[lt] = struct{}{}
		lockedSet["video_"+lt] = struct{}{}
	}

	for _, seg := range strings.Split(cleaned, "/") {
		low := strings.ToLower(strings.TrimSpace(seg))
		if low == "" {
			continue
		}
		stem := strings.TrimSuffix(low, path.Ext(low))
		if _, hit := lockedSet[low]; hit {
			return true
		}
		if _, hit := lockedSet[stem]; hit {
			return true
		}
		if hasIntrinsicHQToken(stem) {
			return true
		}
	}
	return false
}

func hasIntrinsicHQToken(stem string) bool {
	// Split tier/file stem on '_', '-', '.' to inspect discrete quality descriptors.
	tokens := strings.FieldsFunc(stem, func(r rune) bool {
		return r == '_' || r == '-' || r == '.'
	})
	for _, tok := range tokens {
		if tok == "" {
			continue
		}
		if tok == "video" {
			continue
		}
		switch tok {
		case "4k", "8k", "uhd", "hdr", "hdr10", "hdr10plus", "dolby", "dv", "hlg", "pq":
			return true
		}
		// Match resolution tokens like "2160p", "2160p60", "1440p", "1440p60", "4320p".
		if pIdx := strings.IndexByte(tok, 'p'); pIdx > 0 {
			heightPart := tok[:pIdx]
			fpsPart := tok[pIdx+1:]
			if isAllDigits(heightPart) && (fpsPart == "" || isAllDigits(fpsPart)) {
				if h, err := strconv.Atoi(heightPart); err == nil && h > 1080 {
					return true
				}
			}
		}
	}
	return false
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isHDRCodecProfile(codecs string) bool {
	low := strings.ToLower(codecs)
	for _, marker := range []string{
		"hvc1.2.4.",
		"hev1.2.4.",
		"av01.0.08m.10",
		"av01.0.09m.10",
		"av01.0.12m.10",
		"av01.0.13m.10",
		"avc1.6e00",
		"dvhe.",
		"dvh1.",
	} {
		if strings.Contains(low, marker) {
			return true
		}
	}
	return false
}

func isLockedHLSStreamInf(streamInfLine, uriLine string, lockedTiers []string) bool {
	if isLockedHQSubpath(uriLine, lockedTiers) {
		return true
	}
	attrs := strings.TrimPrefix(strings.TrimSpace(streamInfLine), "#EXT-X-STREAM-INF:")
	attrs = strings.TrimPrefix(attrs, "#EXT-X-I-FRAME-STREAM-INF:")
	upperAttrs := strings.ToUpper(attrs)
	if strings.Contains(upperAttrs, "VIDEO-RANGE=PQ") || strings.Contains(upperAttrs, "VIDEO-RANGE=HLG") {
		return true
	}
	if resVal := extractHLSAttrValue(attrs, "RESOLUTION"); resVal != "" {
		if wStr, hStr, ok := strings.Cut(strings.ToLower(resVal), "x"); ok {
			w, errW := strconv.Atoi(strings.TrimSpace(wStr))
			h, errH := strconv.Atoi(strings.TrimSpace(hStr))
			if (errH == nil && h > 1080) || (errW == nil && w > 1920) {
				return true
			}
		}
	}
	if codecsVal := extractHLSAttrValue(attrs, "CODECS"); codecsVal != "" && isHDRCodecProfile(codecsVal) {
		return true
	}
	if uriAttr := extractHLSAttrValue(attrs, "URI"); uriAttr != "" && isLockedHQSubpath(uriAttr, lockedTiers) {
		return true
	}
	return false
}

func extractHLSAttrValue(attrs, key string) string {
	upper := strings.ToUpper(attrs)
	target := strings.ToUpper(key) + "="
	idx := strings.Index(upper, target)
	if idx < 0 {
		return ""
	}
	rest := attrs[idx+len(target):]
	if strings.HasPrefix(rest, "\"") {
		rest = rest[1:]
		if end := strings.IndexByte(rest, '"'); end >= 0 {
			return rest[:end]
		}
		return rest
	}
	if end := strings.IndexByte(rest, ','); end >= 0 {
		return strings.TrimSpace(rest[:end])
	}
	return strings.TrimSpace(rest)
}

// filterMasterHLSForNonVIP strips locked high-quality/HDR #EXT-X-STREAM-INF + URI blocks from an HLS master playlist.
// Child media playlists (#EXTINF segment lists without #EXT-X-STREAM-INF) are returned unchanged.
func filterMasterHLSForNonVIP(body string, lockedTiers []string) string {
	if !strings.Contains(body, "#EXT-X-STREAM-INF:") && !strings.Contains(body, "#EXT-X-I-FRAME-STREAM-INF:") {
		return body
	}
	normalized := strings.ReplaceAll(body, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	out := make([]string, 0, len(lines))

	for i := 0; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if strings.HasPrefix(trimmed, "#EXT-X-I-FRAME-STREAM-INF:") {
			if isLockedHLSStreamInf(trimmed, "", lockedTiers) {
				continue
			}
			out = append(out, lines[i])
			continue
		}
		if strings.HasPrefix(trimmed, "#EXT-X-STREAM-INF:") {
			// Advance to the associated variant URI line (skipping blank/comment lines if any).
			uriIdx := i + 1
			for uriIdx < len(lines) {
				cand := strings.TrimSpace(lines[uriIdx])
				if cand == "" || strings.HasPrefix(cand, "#") {
					uriIdx++
					continue
				}
				break
			}
			if uriIdx < len(lines) {
				uriLine := strings.TrimSpace(lines[uriIdx])
				if isLockedHLSStreamInf(trimmed, uriLine, lockedTiers) {
					i = uriIdx
					continue
				}
			}
		}
		out = append(out, lines[i])
	}
	return strings.Join(out, "\n")
}

type spanRange struct {
	start int
	end   int
}

// filterDASHMPDForNonVIP removes locked high-quality/4K/HDR <Representation> blocks from an MPEG-DASH MPD document
// while preserving surrounding XML structure, audio AdaptationSets, and attributes intact.
func filterDASHMPDForNonVIP(rawMPD string, lockedTiers []string) string {
	dec := xml.NewDecoder(strings.NewReader(rawMPD))
	var removals []spanRange

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "Representation" {
			continue
		}
		afterOpen := int(dec.InputOffset())
		openStart := findXMLTagOpen(rawMPD, afterOpen)

		var repID, codecs string
		var width, height int
		for _, a := range se.Attr {
			switch a.Name.Local {
			case "id":
				repID = a.Value
			case "width":
				width, _ = strconv.Atoi(strings.TrimSpace(a.Value))
			case "height":
				height, _ = strconv.Atoi(strings.TrimSpace(a.Value))
			case "codecs":
				codecs = a.Value
			}
		}

		// Inspect child elements of <Representation> (such as <SegmentTemplate> or <BaseURL>) while advancing past </Representation>.
		locked := width > 1920 || height > 1080 || isLockedHQSubpath(repID, lockedTiers) || isHDRCodecProfile(codecs)
		depth := 1
		for depth > 0 {
			innerTok, innerErr := dec.Token()
			if innerErr != nil {
				depth = 0
				break
			}
			switch it := innerTok.(type) {
			case xml.StartElement:
				depth++
				if !locked {
					for _, a := range it.Attr {
						if (a.Name.Local == "initialization" || a.Name.Local == "media") && isLockedHQSubpath(a.Value, lockedTiers) {
							locked = true
							break
						}
					}
					if it.Name.Local == "BaseURL" {
						var baseText string
						if err := dec.DecodeElement(&baseText, &it); err == nil {
							depth--
							if isLockedHQSubpath(baseText, lockedTiers) {
								locked = true
							}
						}
					}
				}
			case xml.EndElement:
				depth--
			}
		}
		afterClose := int(dec.InputOffset())
		if locked && openStart >= 0 && afterClose > openStart && afterClose <= len(rawMPD) {
			// Trim leading horizontal indentation and one trailing newline for clean XML output.
			for openStart > 0 && (rawMPD[openStart-1] == ' ' || rawMPD[openStart-1] == '\t') {
				openStart--
			}
			if afterClose < len(rawMPD) && rawMPD[afterClose] == '\r' {
				afterClose++
			}
			if afterClose < len(rawMPD) && rawMPD[afterClose] == '\n' {
				afterClose++
			}
			removals = append(removals, spanRange{start: openStart, end: afterClose})
		}
	}

	if len(removals) == 0 {
		return rawMPD
	}
	var b strings.Builder
	b.Grow(len(rawMPD))
	cursor := 0
	for _, rem := range removals {
		if rem.start > cursor {
			b.WriteString(rawMPD[cursor:rem.start])
		}
		if rem.end > cursor {
			cursor = rem.end
		}
	}
	if cursor < len(rawMPD) {
		b.WriteString(rawMPD[cursor:])
	}
	return b.String()
}

func findXMLTagOpen(src string, afterOpen int) int {
	if afterOpen > len(src) {
		afterOpen = len(src)
	}
	inSingle := false
	inDouble := false
	for i := afterOpen - 1; i >= 0; i-- {
		switch src[i] {
		case '"':
			if !inSingle {
				inDouble = !inDouble
			}
		case '\'':
			if !inDouble {
				inSingle = !inSingle
			}
		case '<':
			if !inSingle && !inDouble {
				return i
			}
		}
	}
	return -1
}

type streamDeadlineReader struct {
	src        io.Reader
	idleWindow time.Duration
	extend     func(time.Time)
	lastExtend time.Time
}

func (r *streamDeadlineReader) Read(p []byte) (int, error) {
	now := time.Now()
	if now.Sub(r.lastExtend) >= time.Second {
		r.lastExtend = now
		r.extend(now.Add(r.idleWindow))
	}
	n, err := r.src.Read(p)
	if n > 0 {
		nowAfter := time.Now()
		if nowAfter.Sub(r.lastExtend) >= time.Second {
			r.lastExtend = nowAfter
			r.extend(nowAfter.Add(r.idleWindow))
		}
	}
	return n, err
}
