// Package ladder builds adaptive video encoding ladders across 360p-2160p 60fps and supported codecs.
package ladder

import (
	"fmt"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/mediaproc"
)

const (
	MinMaxHeight     = 360
	DefaultMaxHeight = 2160
)

type rung struct {
	name      string
	width     int
	height    int
	maxFPS    int
	videoKbps int
	audioKbps int
}

var baseRungs = []rung{
	{name: "360p", width: 640, height: 360, maxFPS: 30, videoKbps: 800, audioKbps: 96},
	{name: "480p", width: 854, height: 480, maxFPS: 30, videoKbps: 1400, audioKbps: 128},
	{name: "720p", width: 1280, height: 720, maxFPS: 30, videoKbps: 2800, audioKbps: 128},
	{name: "1080p", width: 1920, height: 1080, maxFPS: 30, videoKbps: 5000, audioKbps: 128},
	{name: "1080p60", width: 1920, height: 1080, maxFPS: 60, videoKbps: 6500, audioKbps: 192},
	{name: "1440p60", width: 2560, height: 1440, maxFPS: 60, videoKbps: 12000, audioKbps: 192},
	{name: "2160p60", width: 3840, height: 2160, maxFPS: 60, videoKbps: 22000, audioKbps: 192},
}

// NormalizeCodecs validates and deduplicates requested codec names, defaulting to ["h264"].
func NormalizeCodecs(raw []string) ([]string, bool) {
	if len(raw) == 0 {
		return []string{"h264"}, true
	}
	if len(raw) > 3 {
		return nil, false
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, c := range raw {
		norm := strings.ToLower(strings.TrimSpace(c))
		switch norm {
		case "h264", "hevc", "av1":
		default:
			return nil, false
		}
		if _, dup := seen[norm]; !dup {
			seen[norm] = struct{}{}
			out = append(out, norm)
		}
	}
	return out, len(out) > 0
}

// NormalizeMaxHeight validates an optional maxHeight ceiling in [360, 2160].
func NormalizeMaxHeight(maxHeight int) (int, bool) {
	if maxHeight == 0 {
		return DefaultMaxHeight, true
	}
	if maxHeight < MinMaxHeight || maxHeight > DefaultMaxHeight {
		return 0, false
	}
	return maxHeight, true
}

// Build constructs the adaptive rendition specs for all requested codecs up to maxHeight.
// Codec bitrate scaling reflects HEVC/AV1 compression efficiency relative to H.264.
func Build(codecs []string, maxHeight int, preserveHDR bool) []mediaproc.RenditionSpec {
	normCodecs, ok := NormalizeCodecs(codecs)
	if !ok {
		normCodecs = []string{"h264"}
	}
	heightCap, ok := NormalizeMaxHeight(maxHeight)
	if !ok {
		heightCap = DefaultMaxHeight
	}
	multiCodec := len(normCodecs) > 1
	specs := make([]mediaproc.RenditionSpec, 0, len(normCodecs)*len(baseRungs))
	for _, codec := range normCodecs {
		for _, r := range baseRungs {
			if r.height > heightCap {
				continue
			}
			name := r.name
			if multiCodec {
				name = fmt.Sprintf("%s_%s", r.name, codec)
			}
			kbps := scaledBitrate(r.videoKbps, codec)
			specs = append(specs, mediaproc.RenditionSpec{
				Name:      name,
				Width:     r.width,
				Height:    r.height,
				MaxFPS:    r.maxFPS,
				VideoKbps: kbps,
				AudioKbps: r.audioKbps,
				Codec:     codec,
				HDR:       preserveHDR,
			})
		}
	}
	return specs
}

func scaledBitrate(h264Kbps int, codec string) int {
	switch codec {
	case "hevc":
		return max(300, h264Kbps*75/100)
	case "av1":
		return max(250, h264Kbps*65/100)
	default:
		return h264Kbps
	}
}
