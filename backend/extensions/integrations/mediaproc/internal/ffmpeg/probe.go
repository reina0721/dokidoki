package ffmpeg

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	mediaprocport "github.com/reina0721/dokidoki/backend/contracts/infra/mediaproc"
)

const (
	MaxVideoWidth       = 7680
	MaxVideoHeight      = 4320
	MaxMediaDuration    = 24 * time.Hour
	MaxAudioTracks      = 8
	MaxContainerStreams = 32
	localInputProtocols = "file,pipe"
)

type ffprobeResponse struct {
	Format  ffprobeFormat   `json:"format"`
	Streams []ffprobeStream `json:"streams"`
}

type ffprobeFormat struct {
	FormatName string `json:"format_name"`
	Duration   string `json:"duration"`
	Size       string `json:"size"`
	BitRate    string `json:"bit_rate"`
}

type ffprobeStream struct {
	Index          int               `json:"index"`
	CodecType      string            `json:"codec_type"`
	CodecName      string            `json:"codec_name"`
	Width          int               `json:"width"`
	Height         int               `json:"height"`
	AvgFrameRate   string            `json:"avg_frame_rate"`
	RFrameRate     string            `json:"r_frame_rate"`
	BitRate        string            `json:"bit_rate"`
	Duration       string            `json:"duration"`
	PixFmt         string            `json:"pix_fmt"`
	ColorPrimaries string            `json:"color_primaries"`
	ColorTransfer  string            `json:"color_transfer"`
	ColorSpace     string            `json:"color_space"`
	Channels       int               `json:"channels"`
	SampleRate     string            `json:"sample_rate"`
	Tags           map[string]string `json:"tags"`
	Disposition    struct {
		AttachedPic int `json:"attached_pic"`
	} `json:"disposition"`
}

// Probe invokes ffprobe with explicit argv and parses video, audio, and HDR metadata.
func (e *Engine) Probe(ctx context.Context, inputPath string) (mediaprocport.MediaInfo, error) {
	if err := ctx.Err(); err != nil {
		return mediaprocport.MediaInfo{}, err
	}
	if strings.TrimSpace(inputPath) == "" {
		return mediaprocport.MediaInfo{}, fmt.Errorf("%w: empty input path", mediaprocport.ErrInvalidMedia)
	}

	args := BuildProbeArgs(inputPath)

	out, err := runCommand(ctx, e.ffprobeBin, args)
	if err != nil {
		if errors.Is(err, mediaprocport.ErrUnavailable) || ctx.Err() != nil {
			return mediaprocport.MediaInfo{}, err
		}
		return mediaprocport.MediaInfo{}, fmt.Errorf("%w: %v", mediaprocport.ErrInvalidMedia, err)
	}

	return ParseProbeJSON(out.stdout)
}

// BuildProbeArgs constructs explicit ffprobe argv with local file/pipe protocol whitelisting.
func BuildProbeArgs(inputPath string) []string {
	args := []string{
		"-v", "quiet",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
		"-protocol_whitelist", localInputProtocols,
	}
	if strings.HasPrefix(inputPath, "-") {
		args = append(args, "-i", inputPath)
	} else {
		args = append(args, inputPath)
	}
	return args
}

// ValidateMediaInfo enforces hard safety ceilings on video dimensions, total duration, and audio track count.
func ValidateMediaInfo(info mediaprocport.MediaInfo) error {
	if info.Video == nil && len(info.Audio) == 0 {
		return fmt.Errorf("%w: media contains no video or audio streams", mediaprocport.ErrInvalidMedia)
	}
	if info.Duration > MaxMediaDuration {
		return fmt.Errorf("%w: media duration %v exceeds maximum %v", mediaprocport.ErrInvalidMedia, info.Duration, MaxMediaDuration)
	}
	if info.Video != nil {
		if info.Video.Width > MaxVideoWidth || info.Video.Height > MaxVideoHeight {
			return fmt.Errorf("%w: video dimensions %dx%d exceed maximum %dx%d", mediaprocport.ErrInvalidMedia, info.Video.Width, info.Video.Height, MaxVideoWidth, MaxVideoHeight)
		}
	}
	if len(info.Audio) > MaxAudioTracks {
		return fmt.Errorf("%w: audio track count %d exceeds maximum %d", mediaprocport.ErrInvalidMedia, len(info.Audio), MaxAudioTracks)
	}
	return nil
}

// ParseProbeJSON decodes ffprobe JSON output and enforces media safety ceilings.
func ParseProbeJSON(raw []byte) (mediaprocport.MediaInfo, error) {
	var parsed ffprobeResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return mediaprocport.MediaInfo{}, fmt.Errorf("%w: invalid ffprobe json: %v", mediaprocport.ErrInvalidMedia, err)
	}
	if len(parsed.Streams) > MaxContainerStreams {
		return mediaprocport.MediaInfo{}, fmt.Errorf("%w: container stream count %d exceeds maximum %d", mediaprocport.ErrInvalidMedia, len(parsed.Streams), MaxContainerStreams)
	}

	formatBitRate := parseInt64(parsed.Format.BitRate)
	info := mediaprocport.MediaInfo{
		FormatName: strings.TrimSpace(parsed.Format.FormatName),
		Duration:   parseDurationSeconds(parsed.Format.Duration),
		SizeBytes:  parseInt64(parsed.Format.Size),
	}

	var fallbackVideo *mediaprocport.VideoStreamInfo
	var fallbackDuration time.Duration

	for _, st := range parsed.Streams {
		switch st.CodecType {
		case "video":
			v := parseVideoStream(st, formatBitRate)
			if st.Disposition.AttachedPic == 1 {
				if fallbackVideo == nil {
					fallbackVideo = &v
				}
				continue
			}
			if info.Video == nil {
				info.Video = &v
				if fallbackDuration == 0 {
					fallbackDuration = parseDurationSeconds(st.Duration)
				}
			}
		case "audio":
			title := lookupTagFold(st.Tags, "title")
			if title == "" {
				if handler := lookupTagFold(st.Tags, "handler_name"); handler != "" && !strings.EqualFold(handler, "SoundHandler") && !strings.EqualFold(handler, "VideoHandler") {
					title = handler
				}
			}
			info.Audio = append(info.Audio, mediaprocport.AudioStreamInfo{
				Index:      st.Index,
				Codec:      strings.TrimSpace(st.CodecName),
				Channels:   st.Channels,
				SampleRate: parseInt(st.SampleRate),
				BitRate:    parseInt64(st.BitRate),
				Language:   lookupTagFold(st.Tags, "language"),
				Title:      title,
			})
			if fallbackDuration == 0 {
				fallbackDuration = parseDurationSeconds(st.Duration)
			}
		}
	}

	if info.Video == nil && fallbackVideo != nil {
		info.Video = fallbackVideo
	}
	if info.Duration == 0 && fallbackDuration > 0 {
		info.Duration = fallbackDuration
	}
	if err := ValidateMediaInfo(info); err != nil {
		return mediaprocport.MediaInfo{}, err
	}
	return info, nil
}

func parseVideoStream(st ffprobeStream, formatBitRate int64) mediaprocport.VideoStreamInfo {
	fps := parseFrameRate(st.AvgFrameRate)
	if fps <= 0 {
		fps = parseFrameRate(st.RFrameRate)
	}
	bitRate := parseInt64(st.BitRate)
	if bitRate <= 0 {
		bitRate = formatBitRate
	}
	primaries := strings.TrimSpace(st.ColorPrimaries)
	transfer := strings.TrimSpace(st.ColorTransfer)
	space := strings.TrimSpace(st.ColorSpace)

	return mediaprocport.VideoStreamInfo{
		Codec:          strings.TrimSpace(st.CodecName),
		Width:          st.Width,
		Height:         st.Height,
		FPS:            fps,
		BitRate:        bitRate,
		PixFmt:         strings.TrimSpace(st.PixFmt),
		ColorPrimaries: primaries,
		ColorTransfer:  transfer,
		ColorSpace:     space,
		IsHDR:          detectHDR(primaries, transfer),
	}
}

func detectHDR(primaries, transfer string) bool {
	trc := strings.ToLower(strings.TrimSpace(transfer))
	pri := strings.ToLower(strings.TrimSpace(primaries))
	return trc == "smpte2084" || trc == "arib-std-b67" || pri == "bt2020"
}

func parseFrameRate(raw string) float64 {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "0/0" {
		return 0
	}
	if numStr, denStr, ok := strings.Cut(trimmed, "/"); ok {
		num, err1 := strconv.ParseFloat(numStr, 64)
		den, err2 := strconv.ParseFloat(denStr, 64)
		if err1 != nil || err2 != nil || den <= 0 || num <= 0 {
			return 0
		}
		v := num / den
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return 0
		}
		return v
	}
	v, err := strconv.ParseFloat(trimmed, 64)
	if err != nil || v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

func parseDurationSeconds(raw string) time.Duration {
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return time.Duration(math.Round(v * float64(time.Second)))
}

func parseInt64(raw string) int64 {
	v, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || v < 0 {
		return 0
	}
	return v
}

func parseInt(raw string) int {
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || v < 0 {
		return 0
	}
	return v
}

func lookupTagFold(tags map[string]string, target string) string {
	for k, v := range tags {
		if strings.EqualFold(strings.TrimSpace(k), target) {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
