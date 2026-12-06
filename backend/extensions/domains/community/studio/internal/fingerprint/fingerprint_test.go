package fingerprint

import (
	"image"
	"image/color"
	"testing"
)

func makeGradientImage(w, h int, shift uint8, invert bool) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint8(((x*255)/w + (y*128)/h + int(shift)) % 256)
			if invert {
				v = 255 - v
			}
			img.SetRGBA(x, y, color.RGBA{R: v, G: v, B: v, A: 255})
		}
	}
	return img
}

func makeCheckerboardImage(w, h, cell int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint8(240)
			if ((x/cell)+(y/cell))%2 == 0 {
				v = 15
			}
			img.SetRGBA(x, y, color.RGBA{R: v, G: v, B: v, A: 255})
		}
	}
	return img
}

func TestPerceptualHashAndCollisionDetection(t *testing.T) {
	imgA := makeGradientImage(64, 64, 0, false)
	imgNear := makeGradientImage(64, 64, 2, false)
	imgDifferent := makeCheckerboardImage(64, 64, 8)

	hashA, err := ComputeImageHash(imgA)
	if err != nil {
		t.Fatalf("ComputeImageHash A: %v", err)
	}
	hashNear, err := ComputeImageHash(imgNear)
	if err != nil {
		t.Fatalf("ComputeImageHash Near: %v", err)
	}
	hashDiff, err := ComputeImageHash(imgDifferent)
	if err != nil {
		t.Fatalf("ComputeImageHash Diff: %v", err)
	}

	distSame, err := HammingDistance(hashA, hashA)
	if err != nil || distSame != 0 {
		t.Fatalf("expected distance 0 for identical image, got %d err=%v", distSame, err)
	}
	distNear, err := HammingDistance(hashA, hashNear)
	if err != nil || distNear > 10 {
		t.Fatalf("expected small Hamming distance for near-identical frame, got %d err=%v", distNear, err)
	}
	distDiff, err := HammingDistance(hashA, hashDiff)
	if err != nil || distDiff <= 10 {
		t.Fatalf("expected large Hamming distance (>10) for distinct frame, got %d err=%v", distDiff, err)
	}

	matched, minH, audioSim := EvaluateCollision(
		[]string{hashNear}, []float64{0.8, 0.5, 0.2},
		[]string{hashA}, []float64{0.81, 0.49, 0.21},
		10,
	)
	if !matched || minH > 10 || audioSim < 0.99 {
		t.Fatalf("expected collision match, got matched=%v minH=%d audioSim=%v", matched, minH, audioSim)
	}

	matchedDiff, _, _ := EvaluateCollision(
		[]string{hashDiff}, nil,
		[]string{hashA}, nil,
		10,
	)
	if matchedDiff {
		t.Fatalf("expected no collision for distinct frames (dist=%d)", distDiff)
	}

	// Audio-only collision detection.
	audioMatched, _, sim := EvaluateCollision(nil, []float64{1, 2, 3}, nil, []float64{1, 2, 3}, 10)
	if !audioMatched || sim != 1.0 {
		t.Fatalf("expected audio-only collision match with sim=1.0, got matched=%v sim=%v", audioMatched, sim)
	}

	// Raw hex normalization & invalid hash rejection.
	canon, err := NormalizeHashes([]string{"0x0123456789abcdef", hashA})
	if err != nil || len(canon) != 2 {
		t.Fatalf("NormalizeHashes: %v err=%v", canon, err)
	}
	if _, err := NormalizeHashes([]string{"not-a-hash!!!"}); err == nil {
		t.Fatal("expected invalid hash error")
	}
}
