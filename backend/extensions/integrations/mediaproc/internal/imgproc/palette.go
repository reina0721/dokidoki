package imgproc

import (
	"fmt"
	"image"

	"github.com/disintegration/imaging"
	color_extractor "github.com/marekm4/color-extractor"
)

const (
	defaultPaletteMaxColors = 5
	maxPaletteMaxColors     = 12
	maxPaletteThumbDim      = 256
)

// extractDominantColors computes up to maxColors (default 5, capped to 1..12)
// deduplicated dominant colors from src formatted as uppercase #RRGGBB strings.
func extractDominantColors(src image.Image, maxColors int) []string {
	if src == nil {
		return nil
	}
	bounds := src.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return nil
	}

	limit := normalizePaletteLimit(maxColors)
	sample := src
	if bounds.Dx() > maxPaletteThumbDim || bounds.Dy() > maxPaletteThumbDim {
		sample = imaging.Fit(src, maxPaletteThumbDim, maxPaletteThumbDim, imaging.Box)
	}

	extracted := color_extractor.ExtractColors(sample)
	if len(extracted) == 0 {
		return nil
	}

	seen := make(map[string]struct{}, min(len(extracted), limit))
	out := make([]string, 0, min(len(extracted), limit))
	for _, c := range extracted {
		if len(out) >= limit {
			break
		}
		r, g, b, _ := c.RGBA()
		hex := fmt.Sprintf("#%02X%02X%02X", uint8(r>>8), uint8(g>>8), uint8(b>>8))
		if _, exists := seen[hex]; exists {
			continue
		}
		seen[hex] = struct{}{}
		out = append(out, hex)
	}
	return out
}

func normalizePaletteLimit(maxColors int) int {
	if maxColors <= 0 {
		return defaultPaletteMaxColors
	}
	if maxColors > maxPaletteMaxColors {
		return maxPaletteMaxColors
	}
	return maxColors
}
