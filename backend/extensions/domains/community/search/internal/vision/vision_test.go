package vision_test

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/vision"
)

func makePatternPNG(t *testing.T, mode string) []byte {
	t.Helper()
	const w, h = 64, 64
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			switch mode {
			case "diagonal":
				// Bright upper-left triangle + dark lower-right + diagonal gradient.
				v := uint8((x*2 + y*2) % 255)
				if x+y < 64 {
					img.SetRGBA(x, y, color.RGBA{R: 230, G: 220, B: v, A: 255})
				} else {
					img.SetRGBA(x, y, color.RGBA{R: 20, G: 30, B: 40, A: 255})
				}
			case "diagonal_tweaked":
				// Nearly identical image with minor luminance tweak and 2px border change.
				v := uint8((x*2 + y*2) % 255)
				if x < 2 && y < 2 {
					img.SetRGBA(x, y, color.RGBA{R: 180, G: 180, B: 180, A: 255})
				} else if x+y < 64 {
					img.SetRGBA(x, y, color.RGBA{R: 224, G: 215, B: v, A: 255})
				} else {
					img.SetRGBA(x, y, color.RGBA{R: 24, G: 34, B: 44, A: 255})
				}
			case "checker_opposite":
				// High-frequency vertical/checkerboard contrast with inverted quadrants.
				if ((x / 4) + (y / 8)) % 2 == 0 {
					img.SetRGBA(x, y, color.RGBA{R: 10, G: 10, B: 10, A: 255})
				} else {
					img.SetRGBA(x, y, color.RGBA{R: 250, G: 250, B: 250, A: 255})
				}
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestPerceptualHashSimilarVsDissimilarPNG(t *testing.T) {
	origBytes := makePatternPNG(t, "diagonal")
	simBytes := makePatternPNG(t, "diagonal_tweaked")
	diffBytes := makePatternPNG(t, "checker_opposite")

	hOrig, err := vision.ComputeHashesFromBytes(origBytes)
	if err != nil {
		t.Fatalf("orig hashes: %v", err)
	}
	hSim, err := vision.ComputeHashesFromBase64("data:image/png;base64," + base64.StdEncoding.EncodeToString(simBytes))
	if err != nil {
		t.Fatalf("similar hashes: %v", err)
	}
	hDiff, err := vision.ComputeHashesFromBytes(diffBytes)
	if err != nil {
		t.Fatalf("dissimilar hashes: %v", err)
	}

	simDist := vision.HammingDistance(hOrig.PHash, hSim.PHash)
	diffDist := vision.HammingDistance(hOrig.PHash, hDiff.PHash)
	if simDist > 6 {
		t.Fatalf("expected small Hamming distance for similar PNGs, got %d (orig=%s sim=%s)", simDist, hOrig.PHashHex, hSim.PHashHex)
	}
	if diffDist <= simDist+10 {
		t.Fatalf("expected dissimilar PNG to have much larger Hamming distance than similar PNG: simDist=%d diffDist=%d", simDist, diffDist)
	}

	// Verify hash parsing round-trip.
	p, hp, d, hd, err := vision.ParseImageHash(hOrig.Combined)
	if err != nil || !hp || !hd || p != hOrig.PHash || d != hOrig.DHash {
		t.Fatalf("ParseImageHash(%q) = (%x,%v,%x,%v,%v)", hOrig.Combined, p, hp, d, hd, err)
	}

	// Verify ScoreDocument matches similar doc and rejects dissimilar doc at maxDistance=10.
	simDoc := api.SearchDocument{
		ID:            "img-sim",
		Kind:          api.KindVideo,
		ImageHash:     hSim.Combined,
		PHash:         hSim.PHash,
		HasPHash:      true,
		DHash:         hSim.DHash,
		HasDHash:      true,
		FeatureVector: []float32{0.9, 0.1, 0.0},
	}
	diffDoc := api.SearchDocument{
		ID:            "img-diff",
		Kind:          api.KindVideo,
		ImageHash:     hDiff.Combined,
		PHash:         hDiff.PHash,
		HasPHash:      true,
		DHash:         hDiff.DHash,
		HasDHash:      true,
		FeatureVector: []float32{0.0, 0.1, 0.9},
	}

	score, matched := vision.ScoreDocument(hOrig.PHash, true, hOrig.DHash, true, []float32{1, 0, 0}, simDoc, 10)
	if !matched || score.Distance > 6 || score.FeatureCosine <= 0.8 || score.CombinedScore <= 0.8 {
		t.Fatalf("expected strong match for similar doc, got score=%+v matched=%v", score, matched)
	}
	if _, matchedDiff := vision.ScoreDocument(hOrig.PHash, true, hOrig.DHash, true, []float32{1, 0, 0}, diffDoc, 10); matchedDiff {
		t.Fatalf("expected dissimilar doc (dist=%d) to be rejected at maxDistance=10", diffDist)
	}
}
