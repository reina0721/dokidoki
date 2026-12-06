package rules

import (
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
)

type Stored struct {
	authors     []*string
	tags        []float64
	keywords    []string
	rawKeywords []string
	regexes     []*string
}

// RegexWork measures the stored input envelope, not PCRE match time. The old
// write condition accepts one insertion when the existing count equals Limit.
func (r *Stored) RegexWork() string {
	limit, _ := Limit(BlockRegex)
	if int64(len(r.regexes)) > limit+1 {
		return "over"
	}
	class := "within"
	for _, value := range r.regexes {
		if value == nil {
			class = "unknown"
			continue
		}
		if !FitsBlockText(*value) {
			return "over"
		}
	}
	return class
}

// Stored tag values may have a signed decimal integer prefix; invalid numbers
// remain NaN, distinct from tag ID zero.
var tagPrefix = regexp.MustCompile(`^[+-]?[0-9]+`)

func (r *Stored) Add(kind BlockKind, value *string) error {
	switch kind {
	case BlockUser, BlockHide:
		r.authors = append(r.authors, copyText(value))
	case BlockKeyword:
		if value == nil {
			return errors.New("block keyword is missing a text value")
		}
		r.keywords = append(r.keywords, regexp.QuoteMeta(*value))
		if trimmed := strings.TrimSpace(*value); trimmed != "" {
			r.rawKeywords = append(r.rawKeywords, strings.ToLower(trimmed))
		}
	case BlockRegex:
		r.regexes = append(r.regexes, copyText(value))
	case BlockTag:
		tag := float64(-1)
		if value != nil {
			n, err := strconv.ParseFloat(tagPrefix.FindString(strings.TrimSpace(*value)), 64)
			if err != nil {
				n = math.NaN()
			}
			tag = n
		}
		r.tags = append(r.tags, tag)
	}
	return nil
}

func copyText(value *string) *string {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func (r *Stored) Facts(viewer string) api.RuleSet {
	return api.RuleSet{
		Viewer:      viewer,
		Authors:     append([]*string{}, r.authors...),
		Tags:        r.tags,
		Keywords:    r.keywords,
		Expressions: append([]*string{}, r.regexes...),
	}
}

func (r *Stored) RawKeywords() []string {
	return append([]string{}, r.rawKeywords...)
}
