// Package queryparser parses structured search queries supporting from:<uid>,
// "exact phrase", -excluded, #topic operators, and direct numeric ID or DK1 short-code jumps.
package queryparser

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

const (
	DirectJumpVideoID          = "video_id"
	DirectJumpShortCode        = "short_code"
	DirectJumpArticleNo        = "article_no"
	DirectJumpArticleShortCode = "article_short_code"
)

var (
	rePositiveInt = regexp.MustCompile(`^[1-9][0-9]{0,17}$`)
	reDKShortCode = regexp.MustCompile(`^DK1[A-Za-z0-9]{9}$`)
	reCVArticleNo = regexp.MustCompile(`(?i)^cv([1-9][0-9]{0,17})$`)
	reDAShortCode = regexp.MustCompile(`^DA1[A-Za-z0-9]{9}$`)
)

// DirectJump identifies a direct-navigation video ID, cv<articleNo>, or 12-char DK1/DA1 short-code query.
type DirectJump struct {
	Kind      string
	Ref       string
	NumericID int64
}

// ParsedQuery holds the structured result of parsing a raw user search string.
type ParsedQuery struct {
	Raw          string
	Keyword      string
	Terms        []string
	AuthorUID    *int64
	ExactPhrases []string
	ExcludeTerms []string
	Topics       []string
	DirectJump   *DirectJump
}

// DetectDirectJump checks whether the entire trimmed query is a positive numeric ID,
// a cv<articleNo> article code, or a 12-character DK1/DA1 short-code.
func DetectDirectJump(raw string) *DirectJump {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	if rePositiveInt.MatchString(trimmed) {
		id, err := strconv.ParseInt(trimmed, 10, 64)
		if err == nil && id > 0 {
			return &DirectJump{
				Kind:      DirectJumpVideoID,
				Ref:       trimmed,
				NumericID: id,
			}
		}
	}
	if m := reCVArticleNo.FindStringSubmatch(trimmed); len(m) == 2 {
		id, err := strconv.ParseInt(m[1], 10, 64)
		if err == nil && id > 0 {
			return &DirectJump{
				Kind:      DirectJumpArticleNo,
				Ref:       "cv" + m[1],
				NumericID: id,
			}
		}
	}
	if reDKShortCode.MatchString(trimmed) {
		return &DirectJump{
			Kind: DirectJumpShortCode,
			Ref:  trimmed,
		}
	}
	if reDAShortCode.MatchString(trimmed) {
		return &DirectJump{
			Kind: DirectJumpArticleShortCode,
			Ref:  trimmed,
		}
	}
	return nil
}

// Parse decomposes a raw search query string into structured operators, free-text terms,
// and an optional direct jump target.
func Parse(raw string) ParsedQuery {
	trimmed := strings.TrimSpace(raw)
	out := ParsedQuery{
		Raw:        raw,
		DirectJump: DetectDirectJump(trimmed),
	}
	if trimmed == "" {
		return out
	}

	seenPhrase := map[string]bool{}
	seenExclude := map[string]bool{}
	seenTopic := map[string]bool{}

	runes := []rune(trimmed)
	n := len(runes)
	i := 0
	for i < n {
		for i < n && unicode.IsSpace(runes[i]) {
			i++
		}
		if i >= n {
			break
		}

		// Excluded quoted phrase: -"some phrase"
		if runes[i] == '-' && i+1 < n && runes[i+1] == '"' {
			phrase, next := readQuoted(runes, i+1)
			i = next
			phrase = strings.TrimSpace(phrase)
			if phrase != "" {
				key := strings.ToLower(phrase)
				if !seenExclude[key] {
					seenExclude[key] = true
					out.ExcludeTerms = append(out.ExcludeTerms, phrase)
				}
			}
			continue
		}

		// Exact quoted phrase: "some phrase"
		if runes[i] == '"' {
			phrase, next := readQuoted(runes, i)
			i = next
			phrase = strings.TrimSpace(phrase)
			if phrase != "" {
				key := strings.ToLower(phrase)
				if !seenPhrase[key] {
					seenPhrase[key] = true
					out.ExactPhrases = append(out.ExactPhrases, phrase)
				}
			}
			continue
		}

		// Unquoted token until next whitespace.
		start := i
		for i < n && !unicode.IsSpace(runes[i]) {
			i++
		}
		tok := string(runes[start:i])

		// Operator: from:<uid>
		if len(tok) > 5 && strings.EqualFold(tok[:5], "from:") {
			rawUID := strings.TrimSpace(tok[5:])
			if rePositiveInt.MatchString(rawUID) {
				if uid, err := strconv.ParseInt(rawUID, 10, 64); err == nil && uid > 0 {
					v := uid
					out.AuthorUID = &v
					continue
				}
			}
		}

		// Operator: -excluded
		if strings.HasPrefix(tok, "-") && len(tok) > 1 {
			excl := strings.TrimSpace(tok[1:])
			if excl != "" {
				key := strings.ToLower(excl)
				if !seenExclude[key] {
					seenExclude[key] = true
					out.ExcludeTerms = append(out.ExcludeTerms, excl)
				}
				continue
			}
		}

		// Operator: #topic (support trailing # trimmed for hashtag style like #anime#)
		if strings.HasPrefix(tok, "#") && len(tok) > 1 {
			topic := strings.Trim(tok[1:], "#")
			topic = strings.TrimSpace(topic)
			if topic != "" {
				key := strings.ToLower(topic)
				if !seenTopic[key] {
					seenTopic[key] = true
					out.Topics = append(out.Topics, topic)
				}
				continue
			}
		}

		out.Terms = append(out.Terms, tok)
	}

	out.Keyword = strings.Join(out.Terms, " ")
	return out
}

func readQuoted(runes []rune, start int) (string, int) {
	n := len(runes)
	var b strings.Builder
	i := start + 1
	for i < n {
		if runes[i] == '\\' && i+1 < n && (runes[i+1] == '"' || runes[i+1] == '\\') {
			b.WriteRune(runes[i+1])
			i += 2
			continue
		}
		if runes[i] == '"' {
			i++
			break
		}
		b.WriteRune(runes[i])
		i++
	}
	return b.String(), i
}
