package store

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"golang.org/x/crypto/argon2"
)

const (
	accessArgonMemoryKiB uint32 = 32 * 1024
	accessArgonTime      uint32 = 2
	accessArgonThreads   uint8  = 1
	accessArgonKeyLen    uint32 = 32
	accessArgonSaltLen          = 16
	unlockSecretBytes           = 32
	unlockTokenTTL              = 24 * time.Hour

	MaxChaptersPerPart    = 100
	MaxChapterTitleRunes  = 120
	MaxCollaboratorsCount = 10
)

func HashAccessPassword(password string) (string, error) {
	if len(password) < 4 || len(password) > 128 {
		return "", api.ErrInvalidInput
	}
	var salt [accessArgonSaltLen]byte
	if _, err := rand.Read(salt[:]); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt[:], accessArgonTime, accessArgonMemoryKiB, accessArgonThreads, accessArgonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, accessArgonMemoryKiB, accessArgonTime, accessArgonThreads,
		base64.RawStdEncoding.EncodeToString(salt[:]),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

func VerifyAccessPassword(stored, candidate string) bool {
	if stored == "" || candidate == "" {
		return false
	}
	mem, iterations, threads, salt, expected, err := parseArgon2id(stored)
	if err != nil {
		return false
	}
	actual := argon2.IDKey([]byte(candidate), salt, iterations, mem, threads, uint32(len(expected)))
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

func parseArgon2id(encoded string) (mem, iterations uint32, threads uint8, salt, hash []byte, err error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return 0, 0, 0, nil, nil, errors.New("unsupported hash format")
	}
	if parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return 0, 0, 0, nil, nil, errors.New("unsupported argon2 version")
	}
	var m64, t64, p64 uint64
	for param := range strings.SplitSeq(parts[3], ",") {
		k, v, ok := strings.Cut(param, "=")
		if !ok {
			return 0, 0, 0, nil, nil, errors.New("malformed argon2 params")
		}
		n, perr := strconv.ParseUint(v, 10, 32)
		if perr != nil || n == 0 {
			return 0, 0, 0, nil, nil, errors.New("invalid argon2 param value")
		}
		switch k {
		case "m":
			m64 = n
		case "t":
			t64 = n
		case "p":
			p64 = n
		default:
			return 0, 0, 0, nil, nil, errors.New("unknown argon2 param")
		}
	}
	if m64 == 0 || t64 == 0 || p64 == 0 || p64 > 255 {
		return 0, 0, 0, nil, nil, errors.New("incomplete argon2 params")
	}
	salt, err = base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return 0, 0, 0, nil, nil, errors.New("invalid argon2 salt")
	}
	hash, err = base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(hash) == 0 {
		return 0, 0, 0, nil, nil, errors.New("invalid argon2 digest")
	}
	return uint32(m64), uint32(t64), uint8(p64), salt, hash, nil
}

func GenerateUnlockSecret() (string, error) {
	var raw [unlockSecretBytes]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

func SignUnlockToken(videoUUID, secretHex string, expiresAt int64) (string, error) {
	if videoUUID == "" || secretHex == "" || expiresAt <= 0 {
		return "", api.ErrInvalidInput
	}
	secret, err := hex.DecodeString(secretHex)
	if err != nil || len(secret) == 0 {
		return "", errors.New("invalid unlock secret")
	}
	payload := strings.ToLower(videoUUID) + "|" + strconv.FormatInt(expiresAt, 10)
	encodedPayload := base64.RawURLEncoding.EncodeToString([]byte(payload))
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(encodedPayload)) // hash.Hash.Write never returns an error.
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return encodedPayload + "." + sig, nil
}

func VerifyUnlockTokenSignature(videoUUID, secretHex, token string, nowMillis int64) bool {
	if videoUUID == "" || secretHex == "" || token == "" {
		return false
	}
	secret, err := hex.DecodeString(secretHex)
	if err != nil || len(secret) == 0 {
		return false
	}
	encodedPayload, encodedSig, ok := strings.Cut(token, ".")
	if !ok || encodedPayload == "" || encodedSig == "" {
		return false
	}
	sig, err := base64.RawURLEncoding.DecodeString(encodedSig)
	if err != nil || len(sig) != sha256.Size {
		return false
	}
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(encodedPayload)) // hash.Hash.Write never returns an error.
	if !hmac.Equal(mac.Sum(nil), sig) {
		return false
	}
	rawPayload, err := base64.RawURLEncoding.DecodeString(encodedPayload)
	if err != nil {
		return false
	}
	tokUUID, expRaw, ok := strings.Cut(string(rawPayload), "|")
	if !ok || !strings.EqualFold(tokUUID, videoUUID) {
		return false
	}
	expMillis, err := strconv.ParseInt(expRaw, 10, 64)
	if err != nil || expMillis <= nowMillis {
		return false
	}
	return true
}

func NormalizeVisibility(v string) string { return api.NormalizeVisibility(v) }
func NormalizeFormat(f string) string     { return api.NormalizeFormat(f) }
func NormalizeAgeRating(r string) string  { return api.NormalizeAgeRating(r) }
func NormalizeCommentPolicy(p *api.CommentPolicy) (api.CommentPolicy, bool) {
	return api.NormalizeCommentPolicy(p)
}

func ValidatePartChaptersAndSegments(chapters []api.Chapter, segments *api.PartSegments, maxDuration float64) ([]chapterDoc, *partSegmentsDoc, error) {
	if len(chapters) > MaxChaptersPerPart {
		return nil, nil, api.ErrInvalidInput
	}
	validFloat := func(v float64) bool {
		return !math.IsNaN(v) && !math.IsInf(v, 0)
	}
	outChapters := make([]chapterDoc, 0, len(chapters))
	var prevStart, prevEnd float64
	for i, ch := range chapters {
		title := strings.TrimSpace(ch.Title)
		if title == "" || utf8.RuneCountInString(title) > MaxChapterTitleRunes {
			return nil, nil, api.ErrInvalidInput
		}
		if !validFloat(ch.StartSeconds) || !validFloat(ch.EndSeconds) {
			return nil, nil, api.ErrInvalidInput
		}
		if ch.StartSeconds < 0 || ch.EndSeconds <= ch.StartSeconds {
			return nil, nil, api.ErrInvalidInput
		}
		if maxDuration > 0 && ch.EndSeconds > maxDuration {
			return nil, nil, api.ErrInvalidInput
		}
		if i > 0 && (ch.StartSeconds <= prevStart || ch.StartSeconds < prevEnd) {
			return nil, nil, api.ErrInvalidInput
		}
		prevStart = ch.StartSeconds
		prevEnd = ch.EndSeconds
		outChapters = append(outChapters, chapterDoc{
			Title:        title,
			StartSeconds: ch.StartSeconds,
			EndSeconds:   ch.EndSeconds,
		})
	}
	var outSeg *partSegmentsDoc
	if segments != nil {
		hasIntroStart := segments.IntroStartSeconds != nil
		hasIntroEnd := segments.IntroEndSeconds != nil
		hasOutroStart := segments.OutroStartSeconds != nil
		hasOutroEnd := segments.OutroEndSeconds != nil
		if hasIntroStart != hasIntroEnd || hasOutroStart != hasOutroEnd {
			return nil, nil, api.ErrInvalidInput
		}
		if hasIntroStart || hasOutroStart {
			seg := &partSegmentsDoc{}
			if hasIntroStart {
				s, e := *segments.IntroStartSeconds, *segments.IntroEndSeconds
				if !validFloat(s) || !validFloat(e) || s < 0 || e <= s || (maxDuration > 0 && e > maxDuration) {
					return nil, nil, api.ErrInvalidInput
				}
				seg.IntroStartSeconds = &s
				seg.IntroEndSeconds = &e
			}
			if hasOutroStart {
				s, e := *segments.OutroStartSeconds, *segments.OutroEndSeconds
				if !validFloat(s) || !validFloat(e) || s < 0 || e <= s || (maxDuration > 0 && e > maxDuration) {
					return nil, nil, api.ErrInvalidInput
				}
				seg.OutroStartSeconds = &s
				seg.OutroEndSeconds = &e
			}
			if seg.IntroEndSeconds != nil && seg.OutroStartSeconds != nil && *seg.IntroEndSeconds > *seg.OutroStartSeconds {
				return nil, nil, api.ErrInvalidInput
			}
			outSeg = seg
		}
	}
	return outChapters, outSeg, nil
}
