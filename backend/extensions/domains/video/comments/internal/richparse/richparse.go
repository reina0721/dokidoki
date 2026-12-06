package richparse

import (
	"math"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
)

const (
	MaxTimestamps = 20
	MaxMentions   = 10

	hotScoreEpochSeconds = 1700000000.0
	hotScoreDecaySeconds = 45000.0
)

// ComputeHotScore returns a monotonic Reddit/HN-style gravity score combining
// net votes, reply count, author interaction boosts, and creation timestamp.
// Because creation time enters linearly, stored scores remain comparable across
// age without periodic table-wide decay rewrites.
func ComputeHotScore(upvotes, downvotes, replyCount int64, authorLiked, authorReplied bool, createdAtMillis int64) float64 {
	s := float64(upvotes-downvotes) + float64(replyCount)*1.5
	if authorLiked {
		s += 15.0
	}
	if authorReplied {
		s += 20.0
	}
	order := math.Log10(math.Max(math.Abs(s), 1.0))
	var sign float64
	switch {
	case s > 0:
		sign = 1
	case s < 0:
		sign = -1
	}
	seconds := (float64(createdAtMillis) / 1000.0) - hotScoreEpochSeconds
	return sign*order + seconds/hotScoreDecaySeconds
}

func isASCIIAlphaNum(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isASCIIDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func isTimestampLeftBoundary(text string, idx int) bool {
	if idx <= 0 {
		return true
	}
	prev := text[idx-1]
	if isASCIIAlphaNum(prev) || prev == ':' || prev == '/' || prev == '.' || prev == '_' || prev == '-' {
		return false
	}
	return true
}

func isTimestampRightBoundary(text string, end int) bool {
	if end >= len(text) {
		return true
	}
	next := text[end]
	if isASCIIAlphaNum(next) || next == ':' {
		return false
	}
	return true
}

// ParseTimestamps extracts valid MM:SS and HH:MM:SS tokens bounded within
// [0, maxDurationSeconds] (up to MaxTimestamps). Returns nil when
// maxDurationSeconds <= 0.
func ParseTimestamps(text string, maxDurationSeconds float64) []api.Timestamp {
	if maxDurationSeconds <= 0 || text == "" {
		return nil
	}
	var out []api.Timestamp
	n := len(text)
	for i := 0; i < n && len(out) < MaxTimestamps; {
		if !isASCIIDigit(text[i]) || !isTimestampLeftBoundary(text, i) {
			i++
			continue
		}
		start := i
		// Parse up to 3 colon-separated numeric segments: MM:SS or HH:MM:SS.
		j := i
		for j < n && isASCIIDigit(text[j]) {
			j++
		}
		seg1 := text[start:j]
		if len(seg1) < 1 || len(seg1) > 3 || j >= n || text[j] != ':' {
			i = j
			if i == start {
				i++
			}
			continue
		}
		j++ // skip ':'
		s2Start := j
		for j < n && isASCIIDigit(text[j]) {
			j++
		}
		seg2 := text[s2Start:j]
		if len(seg2) != 2 {
			i = j
			continue
		}
		var (
			raw     string
			seconds float64
			end     int
			valid   bool
		)
		if j < n && text[j] == ':' {
			// Candidate HH:MM:SS
			j++ // skip second ':'
			s3Start := j
			for j < n && isASCIIDigit(text[j]) {
				j++
			}
			seg3 := text[s3Start:j]
			if len(seg1) <= 2 && len(seg3) == 2 && isTimestampRightBoundary(text, j) {
				hh, err1 := strconv.Atoi(seg1)
				mm, err2 := strconv.Atoi(seg2)
				ss, err3 := strconv.Atoi(seg3)
				if err1 == nil && err2 == nil && err3 == nil && mm >= 0 && mm < 60 && ss >= 0 && ss < 60 {
					seconds = float64(hh*3600 + mm*60 + ss)
					end = j
					raw = text[start:end]
					valid = true
				}
			}
		} else if isTimestampRightBoundary(text, j) {
			// Candidate MM:SS
			mm, err1 := strconv.Atoi(seg1)
			ss, err2 := strconv.Atoi(seg2)
			if err1 == nil && err2 == nil && ss >= 0 && ss < 60 {
				seconds = float64(mm*60 + ss)
				end = j
				raw = text[start:end]
				valid = true
			}
		}
		if valid && seconds >= 0 && seconds <= maxDurationSeconds {
			out = append(out, api.Timestamp{
				Raw:     raw,
				Seconds: seconds,
				Offset:  start,
				Length:  end - start,
			})
			i = end
			continue
		}
		i = j
	}
	return out
}

func isMentionLeadBoundary(text string, atIdx int) bool {
	if atIdx <= 0 {
		return true
	}
	prev := text[atIdx-1]
	// Reject email-like addresses (user@domain.com) and embedded alphanumerics.
	if isASCIIAlphaNum(prev) || prev == '_' || prev == '.' || prev == '-' {
		return false
	}
	return true
}

func isHandleStart(b byte) bool {
	return isASCIIAlphaNum(b) || b == '_'
}

func isHandleBody(b byte) bool {
	return isASCIIAlphaNum(b) || b == '_' || b == '-' || b == '.'
}

// ExtractMentionHandles parses deduplicated lowercase @handle mentions from text,
// capped at limit (defaults to MaxMentions when limit <= 0).
func ExtractMentionHandles(text string, limit int) []string {
	if text == "" {
		return nil
	}
	if limit <= 0 || limit > MaxMentions {
		limit = MaxMentions
	}
	var out []string
	seen := make(map[string]struct{}, limit)
	n := len(text)
	for i := 0; i < n && len(out) < limit; i++ {
		if text[i] != '@' || !isMentionLeadBoundary(text, i) {
			continue
		}
		start := i + 1
		if start >= n || !isHandleStart(text[start]) {
			continue
		}
		j := start
		for j < n && isHandleBody(text[j]) && j-start < 32 {
			j++
		}
		handle := strings.TrimRight(text[start:j], ".-")
		if handle == "" {
			i = j - 1
			continue
		}
		lower := strings.ToLower(handle)
		if _, dup := seen[lower]; !dup {
			seen[lower] = struct{}{}
			out = append(out, lower)
		}
		i = j - 1
	}
	return out
}
