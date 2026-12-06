// Package vision decodes PNG/JPEG/GIF/WebP images, computes 64-bit perceptual (pHash)
// and difference (dHash) fingerprints via goimagehash, and ranks visual search matches
// using Hamming distance and optional dense feature vector cosine similarity.
package vision

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math/bits"
	"strconv"
	"strings"

	"github.com/corona10/goimagehash"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/textnorm"
	"golang.org/x/image/webp"
)

const (
	MaxImageBytes     = 10 << 20 // 10 MiB upload/base64 cap
	MaxImageDimension = 8192
)

var (
	ErrUnsupportedFormat = errors.New("unsupported image format; expected png, jpeg, gif, or webp")
	ErrImageTooLarge     = errors.New("image payload exceeds size or dimension limits")
	ErrInvalidHash       = errors.New("invalid perceptual image hash format")
)

// Hashes holds the 64-bit perceptual and difference hashes computed for an image.
type Hashes struct {
	PHash    uint64
	DHash    uint64
	PHashHex string
	DHashHex string
	Combined string
	Format   string
	Width    int
	Height   int
}

// VisualMatchScore captures visual similarity metrics between a query and an indexed document.
type VisualMatchScore struct {
	Distance         int
	PHashDistance    int
	DHashDistance    int
	FeatureCosine    float64
	CombinedScore    float64
	MatchedByHash    bool
	MatchedByFeature bool
}

// DecodeImage sniffs magic bytes and decodes PNG, JPEG, GIF, or WebP payloads safely.
func DecodeImage(data []byte) (image.Image, string, error) {
	if len(data) < 8 {
		return nil, "", ErrUnsupportedFormat
	}
	if len(data) > MaxImageBytes {
		return nil, "", ErrImageTooLarge
	}

	format := sniffFormat(data)
	if format == "" {
		return nil, "", ErrUnsupportedFormat
	}

	var (
		cfg image.Config
		err error
	)
	switch format {
	case "png":
		cfg, err = png.DecodeConfig(bytes.NewReader(data))
	case "jpeg":
		cfg, err = jpeg.DecodeConfig(bytes.NewReader(data))
	case "gif":
		cfg, err = gif.DecodeConfig(bytes.NewReader(data))
	case "webp":
		cfg, err = webp.DecodeConfig(bytes.NewReader(data))
	default:
		return nil, "", ErrUnsupportedFormat
	}
	if err != nil {
		return nil, "", err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > MaxImageDimension || cfg.Height > MaxImageDimension {
		return nil, "", ErrImageTooLarge
	}

	var img image.Image
	switch format {
	case "png":
		img, err = png.Decode(bytes.NewReader(data))
	case "jpeg":
		img, err = jpeg.Decode(bytes.NewReader(data))
	case "gif":
		img, err = gif.Decode(bytes.NewReader(data))
	case "webp":
		img, err = webp.Decode(bytes.NewReader(data))
	}
	if err != nil {
		return nil, "", err
	}
	return img, format, nil
}

func sniffFormat(data []byte) string {
	switch {
	case len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}):
		return "png"
	case len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff:
		return "jpeg"
	case len(data) >= 6 && (bytes.Equal(data[:6], []byte("GIF87a")) || bytes.Equal(data[:6], []byte("GIF89a"))):
		return "gif"
	case len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")):
		return "webp"
	default:
		return ""
	}
}

// ComputeHashes computes 64-bit PerceptionHash (pHash) and DifferenceHash (dHash) via goimagehash.
func ComputeHashes(img image.Image) (Hashes, error) {
	if img == nil {
		return Hashes{}, ErrUnsupportedFormat
	}
	pHashObj, err := goimagehash.PerceptionHash(img)
	if err != nil {
		return Hashes{}, err
	}
	dHashObj, err := goimagehash.DifferenceHash(img)
	if err != nil {
		return Hashes{}, err
	}
	pVal := pHashObj.GetHash()
	dVal := dHashObj.GetHash()
	pHex := fmt.Sprintf("%016x", pVal)
	dHex := fmt.Sprintf("%016x", dVal)
	bounds := img.Bounds()
	return Hashes{
		PHash:    pVal,
		DHash:    dVal,
		PHashHex: pHex,
		DHashHex: dHex,
		Combined: FormatCombinedHash(pVal, true, dVal, true),
		Width:    bounds.Dx(),
		Height:   bounds.Dy(),
	}, nil
}

// ComputeHashesFromBytes decodes a PNG/JPEG/GIF/WebP payload and computes pHash + dHash.
func ComputeHashesFromBytes(data []byte) (Hashes, error) {
	img, format, err := DecodeImage(data)
	if err != nil {
		return Hashes{}, err
	}
	h, err := ComputeHashes(img)
	if err != nil {
		return Hashes{}, err
	}
	h.Format = format
	return h, nil
}

// ComputeHashesFromBase64 decodes standard/raw base64 (with optional data-URI prefix) and computes hashes.
func ComputeHashesFromBase64(raw string) (Hashes, error) {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return Hashes{}, ErrUnsupportedFormat
	}
	if comma := strings.Index(cleaned, ","); comma >= 0 && strings.HasPrefix(strings.ToLower(cleaned[:comma]), "data:") {
		cleaned = cleaned[comma+1:]
	}
	cleaned = strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, cleaned)
	// Reject grossly oversized encoded strings before allocating decode buffer.
	if len(cleaned) > (MaxImageBytes*4)/3+16 {
		return Hashes{}, ErrImageTooLarge
	}
	data, err := base64.StdEncoding.DecodeString(cleaned)
	if err != nil {
		data, err = base64.RawStdEncoding.DecodeString(cleaned)
		if err != nil {
			return Hashes{}, err
		}
	}
	return ComputeHashesFromBytes(data)
}

// FormatCombinedHash encodes available pHash and dHash values in canonical "p:<hex>|d:<hex>" form.
func FormatCombinedHash(pHash uint64, hasP bool, dHash uint64, hasD bool) string {
	switch {
	case hasP && hasD:
		return fmt.Sprintf("p:%016x|d:%016x", pHash, dHash)
	case hasP:
		return fmt.Sprintf("p:%016x", pHash)
	case hasD:
		return fmt.Sprintf("d:%016x", dHash)
	default:
		return ""
	}
}

// ParseImageHash parses canonical "p:<hex>|d:<hex>", goimagehash.ToString() ("p:<hex>"/"d:<hex>"),
// or bare 16-hex pHash strings.
func ParseImageHash(raw string) (pHash uint64, hasP bool, dHash uint64, hasD bool, err error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, false, 0, false, ErrInvalidHash
	}
	if strings.Contains(trimmed, "|") || strings.Contains(trimmed, ":") {
		parts := strings.Split(trimmed, "|")
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			prefix, hexVal, ok := strings.Cut(part, ":")
			if !ok {
				return 0, false, 0, false, ErrInvalidHash
			}
			val, parseErr := strconv.ParseUint(strings.TrimSpace(hexVal), 16, 64)
			if parseErr != nil {
				return 0, false, 0, false, ErrInvalidHash
			}
			switch strings.ToLower(strings.TrimSpace(prefix)) {
			case "p", "phash":
				pHash = val
				hasP = true
			case "d", "dhash":
				dHash = val
				hasD = true
			default:
				return 0, false, 0, false, ErrInvalidHash
			}
		}
		if !hasP && !hasD {
			return 0, false, 0, false, ErrInvalidHash
		}
		return pHash, hasP, dHash, hasD, nil
	}

	val, parseErr := strconv.ParseUint(trimmed, 16, 64)
	if parseErr != nil {
		return 0, false, 0, false, ErrInvalidHash
	}
	return val, true, 0, false, nil
}

// HammingDistance returns the 64-bit Hamming distance between two perceptual hashes.
func HammingDistance(a, b uint64) int {
	return bits.OnesCount64(a ^ b)
}

// ScoreDocument compares query perceptual hashes and optional dense feature vector
// against an indexed document's stored hashes and feature vector.
func ScoreDocument(
	queryPHash uint64,
	hasQP bool,
	queryDHash uint64,
	hasQD bool,
	queryFeature []float32,
	doc api.SearchDocument,
	maxDistance int,
) (VisualMatchScore, bool) {
	if maxDistance < 0 {
		maxDistance = 0
	}
	if maxDistance > 64 {
		maxDistance = 64
	}

	docP, docHasP := doc.PHash, doc.HasPHash
	docD, docHasD := doc.DHash, doc.HasDHash
	if (!docHasP && !docHasD) && strings.TrimSpace(doc.ImageHash) != "" {
		if p, hp, d, hd, err := ParseImageHash(doc.ImageHash); err == nil {
			docP, docHasP, docD, docHasD = p, hp, d, hd
		}
	}

	var res VisualMatchScore
	res.PHashDistance = -1
	res.DHashDistance = -1
	res.Distance = 64

	hashScore := 0.0
	hasHashComparison := false
	if hasQP && docHasP {
		pDist := HammingDistance(queryPHash, docP)
		res.PHashDistance = pDist
		res.Distance = pDist
		hasHashComparison = true
		hashScore = 1.0 - float64(pDist)/64.0
	}
	if hasQD && docHasD {
		dDist := HammingDistance(queryDHash, docD)
		res.DHashDistance = dDist
		if !hasHashComparison {
			res.Distance = dDist
			hashScore = 1.0 - float64(dDist)/64.0
			hasHashComparison = true
		} else {
			// Blend pHash (65%) and dHash (35%) similarity while keeping pHash as primary distance.
			dSim := 1.0 - float64(dDist)/64.0
			hashScore = 0.65*hashScore + 0.35*dSim
		}
	}

	if hasHashComparison && res.Distance <= maxDistance {
		res.MatchedByHash = true
	}

	if len(queryFeature) > 0 && len(doc.FeatureVector) > 0 {
		sim := textnorm.CosineSimilarity(queryFeature, doc.FeatureVector)
		res.FeatureCosine = sim
		if sim > 0 {
			res.MatchedByFeature = true
		}
	}

	if hasHashComparison {
		if !res.MatchedByHash {
			return VisualMatchScore{}, false
		}
		if res.MatchedByFeature {
			res.CombinedScore = 0.65*hashScore + 0.35*res.FeatureCosine
		} else {
			res.CombinedScore = hashScore
		}
		return res, true
	}

	if res.MatchedByFeature {
		res.CombinedScore = res.FeatureCosine
		return res, true
	}
	return VisualMatchScore{}, false
}
