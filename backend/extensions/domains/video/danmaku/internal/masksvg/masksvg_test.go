package masksvg

import (
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
)

func TestSanitizeAcceptsValidMaskAndRejectsMaliciousSVG(t *testing.T) {
	valid := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1920 1080"><defs><mask id="m1"><rect x="0" y="0" width="1920" height="1080" fill="#FFFFFF"/><path d="M100 100 L400 100 L400 400 Z" fill="#000000"/></mask></defs><g mask="url(#m1)"><circle cx="960" cy="540" r="200" fill="#000000"/></g></svg>`
	if _, err := Sanitize(valid); err != nil {
		t.Fatalf("expected valid SVG mask to pass, got %v", err)
	}

	malicious := []struct {
		name string
		svg  string
	}{
		{"script tag", `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`},
		{"mixed-case script", `<svg xmlns="http://www.w3.org/2000/svg"><ScRiPt>alert(1)</ScRiPt></svg>`},
		{"onload handler", `<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"><rect width="10" height="10"/></svg>`},
		{"onclick on rect", `<svg xmlns="http://www.w3.org/2000/svg"><rect width="10" height="10" onclick="evil()"/></svg>`},
		{"external href on use", `<svg xmlns="http://www.w3.org/2000/svg"><use href="https://evil.example/a.svg#x"/></svg>`},
		{"xlink href", `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"><image xlink:href="https://evil.example/x.png"/></svg>`},
		{"foreignObject", `<svg xmlns="http://www.w3.org/2000/svg"><foreignObject><div/></foreignObject></svg>`},
		{"doctype xxe", `<!DOCTYPE svg [<!ENTITY xxe SYSTEM "file:///etc/passwd">]><svg xmlns="http://www.w3.org/2000/svg"/>`},
		{"external mask url", `<svg xmlns="http://www.w3.org/2000/svg"><g mask="url(https://evil.example/m.svg#x)"/></svg>`},
		{"non-svg root", `<html><body><svg/></body></html>`},
		{"text payload", `<svg xmlns="http://www.w3.org/2000/svg"><g>hello</g></svg>`},
	}

	for _, tc := range malicious {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Sanitize(tc.svg); !errors.Is(err, ErrUnsafeSVG) && !errors.Is(err, ErrMalformedSVG) {
				t.Fatalf("case %q: expected unsafe/malformed rejection, got %v", tc.name, err)
			}
		})
	}
}

func TestGenerateBaselineModesDeterministicAndValid(t *testing.T) {
	for _, mode := range []string{api.MaskModeSubtitleSafe, api.MaskModeCenterPortrait, api.MaskModeCombined} {
		segs, err := GenerateBaseline(25000, mode)
		if err != nil {
			t.Fatalf("mode %s failed: %v", mode, err)
		}
		if len(segs) != 3 {
			t.Fatalf("mode %s: expected 3 segments for 25000ms, got %d", mode, len(segs))
		}
		if segs[0].StartMs != 0 || segs[0].EndMs != 10000 || segs[2].StartMs != 20000 || segs[2].EndMs != 25000 {
			t.Fatalf("mode %s: unexpected segment bounds %+v", mode, segs)
		}
		validated, err := ValidateSegments(api.MaskFormatSVG, segs)
		if err != nil || len(validated) != 3 {
			t.Fatalf("mode %s: generated segments failed validator: %v", mode, err)
		}
		etag1 := ComputeETag("vid-1", 1, 2, validated)
		etag2 := ComputeETag("vid-1", 1, 2, validated)
		if etag1 == "" || etag1 != etag2 {
			t.Fatalf("expected deterministic ETag, got %q vs %q", etag1, etag2)
		}
	}
}
