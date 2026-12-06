// Package fingerprint computes perceptual image hashes via goimagehash and
// evaluates keyframe Hamming + audio energy signature collisions.
package fingerprint

import (
	"errors"
	"image"
	"math"
	"strconv"
	"strings"

	"github.com/corona10/goimagehash"
)

const (
	defaultAudioCollisionSimilarity = 0.85
)

var ErrInvalidHash = errors.New("invalid perceptual image hash")

// ComputeImageHash computes a 64-bit perceptual hash ("p:<16-hex>") for img via goimagehash.
func ComputeImageHash(img image.Image) (string, error) {
	if img == nil {
		return "", ErrInvalidHash
	}
	h, err := goimagehash.PerceptionHash(img)
	if err != nil {
		return "", err
	}
	return h.ToString(), nil
}

// ParseHash parses either a goimagehash string ("p:<hex>", "d:<hex>", "a:<hex>")
// or a raw 64-bit hexadecimal digest (interpreted as PerceptionHash).
func ParseHash(raw string) (*goimagehash.ImageHash, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, ErrInvalidHash
	}
	if strings.Contains(trimmed, ":") {
		h, err := goimagehash.ImageHashFromString(trimmed)
		if err != nil {
			return nil, ErrInvalidHash
		}
		return h, nil
	}
	cleaned := strings.TrimPrefix(strings.ToLower(trimmed), "0x")
	if len(cleaned) == 0 || len(cleaned) > 16 {
		return nil, ErrInvalidHash
	}
	val, err := strconv.ParseUint(cleaned, 16, 64)
	if err != nil {
		return nil, ErrInvalidHash
	}
	return goimagehash.NewImageHash(val, goimagehash.PHash), nil
}

// NormalizeHashes validates and canonicalizes a slice of keyframe perceptual hashes.
func NormalizeHashes(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, r := range raw {
		h, err := ParseHash(r)
		if err != nil {
			return nil, err
		}
		canon := h.ToString()
		if _, dup := seen[canon]; dup {
			continue
		}
		seen[canon] = struct{}{}
		out = append(out, canon)
	}
	return out, nil
}

// HammingDistance returns the perceptual Hamming distance between two hashes via goimagehash.
func HammingDistance(a, b string) (int, error) {
	ha, err := ParseHash(a)
	if err != nil {
		return 0, err
	}
	hb, err := ParseHash(b)
	if err != nil {
		return 0, err
	}
	if ha.GetKind() != hb.GetKind() {
		// Compare underlying 64-bit hashes consistently when mixed hash kinds appear.
		ha = goimagehash.NewImageHash(ha.GetHash(), goimagehash.PHash)
		hb = goimagehash.NewImageHash(hb.GetHash(), goimagehash.PHash)
	}
	return ha.Distance(hb)
}

// AudioSignatureSimilarity computes cosine similarity in [0, 1] between two audio energy signatures.
func AudioSignatureSimilarity(a, b []float64) float64 {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	if n == 0 {
		return 0
	}
	var dot, normA, normB float64
	for i := range n {
		va, vb := a[i], b[i]
		if math.IsNaN(va) || math.IsInf(va, 0) || math.IsNaN(vb) || math.IsInf(vb, 0) {
			return 0
		}
		dot += va * vb
		normA += va * va
		normB += vb * vb
	}
	if normA <= 0 || normB <= 0 {
		return 0
	}
	sim := dot / (math.Sqrt(normA) * math.Sqrt(normB))
	if sim < 0 {
		return 0
	}
	if sim > 1 {
		return 1
	}
	return math.Round(sim*10000) / 10000
}

// EvaluateCollision compares candidate keyframe hashes and optional audio energy signature against
// an existing fingerprint record. A collision is flagged when the minimum perceptual Hamming distance
// is <= maxHamming (or when audio-only signatures exceed high cosine similarity).
func EvaluateCollision(candidateHashes []string, candidateAudio []float64, existingHashes []string, existingAudio []float64, maxHamming int) (matched bool, minHamming int, audioSim float64) {
	minHamming = 64
	hasVisualComparison := false
	for _, ch := range candidateHashes {
		for _, eh := range existingHashes {
			dist, err := HammingDistance(ch, eh)
			if err != nil {
				continue
			}
			hasVisualComparison = true
			if dist < minHamming {
				minHamming = dist
			}
		}
	}
	audioSim = AudioSignatureSimilarity(candidateAudio, existingAudio)
	if hasVisualComparison {
		if minHamming <= maxHamming {
			return true, minHamming, audioSim
		}
		return false, minHamming, audioSim
	}
	if len(candidateAudio) > 0 && len(existingAudio) > 0 && audioSim >= defaultAudioCollisionSimilarity {
		return true, 0, audioSim
	}
	return false, minHamming, audioSim
}
