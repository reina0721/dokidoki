// Package hashtag provides NFKC-normalized #TopicName# extraction and name
// normalization utilities shared across topic creation, lookup, and cross-leaf tagging.
package hashtag

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const (
	MinNameRunes          = 1
	MaxNameRunes          = 50
	DefaultMaxTopicsLimit = 10
	HardMaxTopicsLimit    = 20
)

// ParsedTopic holds the display name and canonical lookup key of one extracted #Topic#.
type ParsedTopic struct {
	Name           string
	NormalizedName string
}

// NormalizeName applies Unicode NFKC normalization, strips surrounding whitespace
// and '#' delimiters, collapses internal whitespace, and verifies length 1..50 runes.
func NormalizeName(raw string) (display string, normalized string, ok bool) {
	if raw == "" {
		return "", "", false
	}
	s := norm.NFKC.String(raw)
	s = strings.TrimSpace(s)
	s = strings.Trim(s, "#")
	s = strings.TrimSpace(s)
	if s == "" {
		return "", "", false
	}
	if strings.Contains(s, "#") || strings.Contains(s, "://") {
		return "", "", false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return "", "", false
		}
	}
	display = strings.Join(strings.Fields(s), " ")
	runeCount := utf8.RuneCountInString(display)
	if runeCount < MinNameRunes || runeCount > MaxNameRunes {
		return "", "", false
	}
	normalized = strings.ToLower(display)
	return display, normalized, true
}

// Extract scans text for #TopicName# hashtags using the default limit of 10 unique topics.
func Extract(text string) []ParsedTopic {
	return ExtractLimit(text, DefaultMaxTopicsLimit)
}

// ExtractLimit scans text for #TopicName# hashtags, applies NFKC normalization,
// validates 1..50 runes, deduplicates case-insensitively, and caps results at limit.
func ExtractLimit(text string, limit int) []ParsedTopic {
	if text == "" {
		return nil
	}
	if limit <= 0 {
		limit = DefaultMaxTopicsLimit
	}
	if limit > HardMaxTopicsLimit {
		limit = HardMaxTopicsLimit
	}
	normalizedText := norm.NFKC.String(text)
	out := make([]ParsedTopic, 0, min(limit, DefaultMaxTopicsLimit))
	seen := make(map[string]struct{}, limit)

	for i := 0; i < len(normalizedText) && len(out) < limit; {
		openIdx := strings.IndexByte(normalizedText[i:], '#')
		if openIdx < 0 {
			break
		}
		openPos := i + openIdx

		// Skip URL fragments such as "https://example.com/#anchor".
		if openPos > 0 && normalizedText[openPos-1] == '/' {
			i = openPos + 1
			continue
		}

		rest := normalizedText[openPos+1:]
		closeRel := strings.IndexByte(rest, '#')
		if closeRel < 0 {
			break
		}
		closePos := openPos + 1 + closeRel
		segment := normalizedText[openPos+1 : closePos]

		// Unclosed hashtags never span line breaks; resume scanning from the next character
		// so a '#' on a subsequent line can still open a valid hashtag.
		if strings.ContainsAny(segment, "\r\n") {
			i = openPos + 1
			continue
		}

		display, key, ok := NormalizeName(segment)
		if !ok {
			// Do not consume closePos so sequences like "##Valid#" or "#too long... #Valid#"
			// treat closePos as a candidate opening '#' on the next iteration.
			i = closePos
			continue
		}
		if _, dup := seen[key]; !dup {
			seen[key] = struct{}{}
			out = append(out, ParsedTopic{
				Name:           display,
				NormalizedName: key,
			})
		}
		i = closePos + 1
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// NormalizeBatch accepts either explicit topic names (with or without '#' wrappers)
// or free-form text containing multiple #Topic# tokens, returning deduplicated topics
// capped at limit.
func NormalizeBatch(rawItems []string, limit int) []ParsedTopic {
	if len(rawItems) == 0 {
		return nil
	}
	if limit <= 0 {
		limit = DefaultMaxTopicsLimit
	}
	if limit > HardMaxTopicsLimit {
		limit = HardMaxTopicsLimit
	}
	out := make([]ParsedTopic, 0, min(len(rawItems), limit))
	seen := make(map[string]struct{}, limit)
	add := func(t ParsedTopic) {
		if len(out) >= limit {
			return
		}
		if _, dup := seen[t.NormalizedName]; dup {
			return
		}
		seen[t.NormalizedName] = struct{}{}
		out = append(out, t)
	}

	for _, raw := range rawItems {
		if len(out) >= limit {
			break
		}
		// If an entry embeds multiple #...# tokens, extract each one.
		if strings.Count(norm.NFKC.String(raw), "#") >= 2 {
			extracted := ExtractLimit(raw, limit-len(out))
			if len(extracted) > 0 {
				for _, t := range extracted {
					add(t)
				}
				continue
			}
		}
		if display, key, ok := NormalizeName(raw); ok {
			add(ParsedTopic{Name: display, NormalizedName: key})
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
