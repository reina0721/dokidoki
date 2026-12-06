package client

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/asr"
)

// ParseWebVTT parses a WebVTT payload into structured subtitle cues and returns a
// normalized WebVTT document string.
func ParseWebVTT(raw string) (string, []asr.Cue, error) {
	cleaned := strings.TrimPrefix(raw, "\uFEFF")
	cleaned = strings.ReplaceAll(cleaned, "\r\n", "\n")
	cleaned = strings.ReplaceAll(cleaned, "\r", "\n")
	trimmed := strings.TrimSpace(cleaned)
	if trimmed == "" {
		return "", nil, fmt.Errorf("empty WebVTT response")
	}

	blocks := splitVTTBlocks(trimmed)
	var cues []asr.Cue
	hasHeader := false

	for i, block := range blocks {
		lines := strings.Split(block, "\n")
		if len(lines) == 0 {
			continue
		}
		first := strings.TrimSpace(lines[0])
		if i == 0 && strings.HasPrefix(first, "WEBVTT") {
			hasHeader = true
			continue
		}
		if strings.HasPrefix(first, "NOTE") || strings.HasPrefix(first, "STYLE") || strings.HasPrefix(first, "REGION") {
			continue
		}

		timingIdx := -1
		for idx, line := range lines {
			if strings.Contains(line, "-->") {
				timingIdx = idx
				break
			}
		}
		if timingIdx < 0 {
			continue
		}

		start, end, err := parseVTTTimingLine(lines[timingIdx])
		if err != nil {
			return "", nil, err
		}
		textLines := make([]string, 0, len(lines)-timingIdx-1)
		for _, line := range lines[timingIdx+1:] {
			textLines = append(textLines, strings.TrimSpace(line))
		}
		text := strings.TrimSpace(strings.Join(textLines, "\n"))
		if text == "" {
			continue
		}
		cues = append(cues, asr.Cue{
			Start: start,
			End:   end,
			Text:  text,
		})
	}

	if !hasHeader && len(cues) == 0 {
		return "", nil, fmt.Errorf("response is not valid WebVTT")
	}
	normalized := trimmed + "\n"
	if !hasHeader {
		normalized = "WEBVTT\n\n" + normalized
	}
	return normalized, cues, nil
}

func splitVTTBlocks(text string) []string {
	var blocks []string
	var cur []string
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == "" {
			if len(cur) > 0 {
				blocks = append(blocks, strings.Join(cur, "\n"))
				cur = cur[:0]
			}
			continue
		}
		cur = append(cur, line)
	}
	if len(cur) > 0 {
		blocks = append(blocks, strings.Join(cur, "\n"))
	}
	return blocks
}

func parseVTTTimingLine(line string) (time.Duration, time.Duration, error) {
	left, right, ok := strings.Cut(line, "-->")
	if !ok {
		return 0, 0, fmt.Errorf("malformed WebVTT timing line %q", line)
	}
	start, err := parseVTTTimestamp(strings.TrimSpace(left))
	if err != nil {
		return 0, 0, err
	}
	rightFields := strings.Fields(strings.TrimSpace(right))
	if len(rightFields) == 0 {
		return 0, 0, fmt.Errorf("missing end timestamp in %q", line)
	}
	end, err := parseVTTTimestamp(rightFields[0])
	if err != nil {
		return 0, 0, err
	}
	if end < start {
		return 0, 0, fmt.Errorf("WebVTT cue end precedes start in %q", line)
	}
	return start, end, nil
}

func parseVTTTimestamp(raw string) (time.Duration, error) {
	normalized := strings.ReplaceAll(strings.TrimSpace(raw), ",", ".")
	parts := strings.Split(normalized, ":")
	if len(parts) != 2 && len(parts) != 3 {
		return 0, fmt.Errorf("invalid WebVTT timestamp %q", raw)
	}

	var hours int64
	var mins int64
	var secPart string
	var err error

	if len(parts) == 3 {
		hours, err = strconv.ParseInt(parts[0], 10, 64)
		if err != nil || hours < 0 {
			return 0, fmt.Errorf("invalid WebVTT hours in %q", raw)
		}
		mins, err = strconv.ParseInt(parts[1], 10, 64)
		if err != nil || mins < 0 || mins >= 60 {
			return 0, fmt.Errorf("invalid WebVTT minutes in %q", raw)
		}
		secPart = parts[2]
	} else {
		mins, err = strconv.ParseInt(parts[0], 10, 64)
		if err != nil || mins < 0 {
			return 0, fmt.Errorf("invalid WebVTT minutes in %q", raw)
		}
		secPart = parts[1]
	}

	secStr, msStr, hasFrac := strings.Cut(secPart, ".")
	secs, err := strconv.ParseInt(secStr, 10, 64)
	if err != nil || secs < 0 || secs >= 60 {
		return 0, fmt.Errorf("invalid WebVTT seconds in %q", raw)
	}

	var millis int64
	if hasFrac {
		if len(msStr) == 0 {
			return 0, fmt.Errorf("empty WebVTT milliseconds in %q", raw)
		}
		// Normalize 1-3+ fractional digits to milliseconds.
		for len(msStr) < 3 {
			msStr += "0"
		}
		if len(msStr) > 3 {
			msStr = msStr[:3]
		}
		millis, err = strconv.ParseInt(msStr, 10, 64)
		if err != nil || millis < 0 {
			return 0, fmt.Errorf("invalid WebVTT milliseconds in %q", raw)
		}
	}

	return time.Duration(hours)*time.Hour +
		time.Duration(mins)*time.Minute +
		time.Duration(secs)*time.Second +
		time.Duration(millis)*time.Millisecond, nil
}
