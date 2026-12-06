// Package template validates flair template schemas (including optional safe regex checks),
// enforces post template values against flair definitions, and computes hot ranking scores.
package template

import (
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/api"
)

const (
	MaxTemplateFields = 20
	MaxFieldKeyLen    = 40
	MaxFieldLabelLen  = 80
	MaxFieldOptions   = 50
	MaxOptionLen      = 80
	MaxPatternLen     = 160
	MaxValueRunes     = 500
)

// PatternClassifier structurally matches patterncheck.classifier@1 without cross-leaf imports.
type PatternClassifier interface {
	Classify(string) (valid, safe bool)
}

// ValidationIssue describes a single template schema or post field validation failure.
type ValidationIssue struct {
	Field string
	Code  string
}

// ValidateSchema validates and normalizes a flair's structured templateFields definitions.
func ValidateSchema(fields []api.TemplateField, classifier PatternClassifier) ([]api.TemplateField, []ValidationIssue) {
	if len(fields) == 0 {
		return []api.TemplateField{}, nil
	}
	if len(fields) > MaxTemplateFields {
		return nil, []ValidationIssue{{Field: "templateFields", Code: "too_many_fields"}}
	}
	seen := make(map[string]struct{}, len(fields))
	out := make([]api.TemplateField, 0, len(fields))
	var issues []ValidationIssue

	for idx, raw := range fields {
		prefix := "templateFields[" + strconv.Itoa(idx) + "]"
		key := strings.TrimSpace(raw.Key)
		if !validFieldKey(key) {
			issues = append(issues, ValidationIssue{Field: prefix + ".key", Code: "invalid_key"})
			continue
		}
		if _, dup := seen[key]; dup {
			issues = append(issues, ValidationIssue{Field: prefix + ".key", Code: "duplicate_key"})
			continue
		}
		seen[key] = struct{}{}

		label := strings.TrimSpace(raw.Label)
		if label == "" || utf8.RuneCountInString(label) > MaxFieldLabelLen {
			issues = append(issues, ValidationIssue{Field: prefix + ".label", Code: "invalid_label"})
		}

		kind := strings.ToLower(strings.TrimSpace(raw.Type))
		if !validFieldType(kind) {
			issues = append(issues, ValidationIssue{Field: prefix + ".type", Code: "invalid_type"})
			continue
		}

		var opts []string
		if kind == api.FieldTypeSelect {
			if len(raw.Options) == 0 || len(raw.Options) > MaxFieldOptions {
				issues = append(issues, ValidationIssue{Field: prefix + ".options", Code: "invalid_options"})
			} else {
				optSeen := make(map[string]struct{}, len(raw.Options))
				opts = make([]string, 0, len(raw.Options))
				for _, opt := range raw.Options {
					trimmed := strings.TrimSpace(opt)
					if trimmed == "" || utf8.RuneCountInString(trimmed) > MaxOptionLen {
						issues = append(issues, ValidationIssue{Field: prefix + ".options", Code: "invalid_options"})
						break
					}
					if _, dup := optSeen[trimmed]; !dup {
						optSeen[trimmed] = struct{}{}
						opts = append(opts, trimmed)
					}
				}
			}
		}

		pattern := strings.TrimSpace(raw.Pattern)
		if pattern != "" {
			if len(pattern) > MaxPatternLen {
				issues = append(issues, ValidationIssue{Field: prefix + ".pattern", Code: "pattern_too_long"})
			} else if !isSafePattern(pattern, classifier) {
				issues = append(issues, ValidationIssue{Field: prefix + ".pattern", Code: "unsafe_pattern"})
			}
		}

		out = append(out, api.TemplateField{
			Key:      key,
			Label:    label,
			Type:     kind,
			Required: raw.Required,
			Options:  opts,
			Pattern:  pattern,
		})
	}
	if len(issues) > 0 {
		return nil, issues
	}
	return out, nil
}

// ValidateValues validates submitted post templateValues strictly against schema and returns normalized values.
func ValidateValues(schema []api.TemplateField, incoming map[string]string) (map[string]string, []ValidationIssue) {
	if len(schema) == 0 {
		if len(incoming) > 0 {
			return nil, []ValidationIssue{{Field: "templateValues", Code: "unexpected_fields"}}
		}
		return map[string]string{}, nil
	}
	byKey := make(map[string]api.TemplateField, len(schema))
	for _, f := range schema {
		byKey[f.Key] = f
	}
	var issues []ValidationIssue
	for k := range incoming {
		if _, ok := byKey[k]; !ok {
			issues = append(issues, ValidationIssue{Field: "templateValues." + k, Code: "unknown_field"})
		}
	}

	normalized := make(map[string]string, len(schema))
	for _, f := range schema {
		val := strings.TrimSpace(incoming[f.Key])
		fieldPath := "templateValues." + f.Key
		if val == "" {
			if f.Required {
				issues = append(issues, ValidationIssue{Field: fieldPath, Code: "required"})
			}
			continue
		}
		if utf8.RuneCountInString(val) > MaxValueRunes {
			issues = append(issues, ValidationIssue{Field: fieldPath, Code: "too_long"})
			continue
		}
		switch f.Type {
		case api.FieldTypeText:
			// Arbitrary UTF-8 text within MaxValueRunes.
		case api.FieldTypeNumber:
			n, err := strconv.ParseFloat(val, 64)
			if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
				issues = append(issues, ValidationIssue{Field: fieldPath, Code: "invalid_number"})
				continue
			}
		case api.FieldTypeSelect:
			if !slices.Contains(f.Options, val) {
				issues = append(issues, ValidationIssue{Field: fieldPath, Code: "invalid_option"})
				continue
			}
		case api.FieldTypeURL:
			parsed, err := url.Parse(val)
			if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
				issues = append(issues, ValidationIssue{Field: fieldPath, Code: "invalid_url"})
				continue
			}
		}
		if f.Pattern != "" {
			re, err := regexp.Compile(f.Pattern)
			if err != nil || !re.MatchString(val) {
				issues = append(issues, ValidationIssue{Field: fieldPath, Code: "pattern_mismatch"})
				continue
			}
		}
		normalized[f.Key] = val
	}
	if len(issues) > 0 {
		return nil, issues
	}
	return normalized, nil
}

// ComputeHotScore computes an index-friendly hot ranking score honoring runtimecfg hotGravity.
// Higher engagement raises the score logarithmically while newer timestamps advance monotonically;
// larger hotGravity steepens age decay relative to engagement.
func ComputeHotScore(replyCount, likeCount, createdAtMillis int64, hotGravity float64) float64 {
	if hotGravity < 0.1 {
		hotGravity = 1.5
	}
	engagement := float64(1 + max(0, replyCount)*2 + max(0, likeCount))
	const epochMillis int64 = 1704067200000 // 2024-01-01T00:00:00Z
	epochSeconds := float64(createdAtMillis-epochMillis) / 1000.0
	decayWindow := 45000.0 / hotGravity
	return math.Log10(engagement) + epochSeconds/decayWindow
}

func validFieldType(kind string) bool {
	switch kind {
	case api.FieldTypeText, api.FieldTypeNumber, api.FieldTypeSelect, api.FieldTypeURL:
		return true
	default:
		return false
	}
}

func validFieldKey(key string) bool {
	if len(key) == 0 || len(key) > MaxFieldKeyLen {
		return false
	}
	first := key[0]
	if !((first >= 'a' && first <= 'z') || (first >= 'A' && first <= 'Z')) {
		return false
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-'
		if !ok {
			return false
		}
	}
	return true
}

func isSafePattern(pattern string, classifier PatternClassifier) bool {
	if classifier != nil {
		valid, safe := classifier.Classify(pattern)
		if !valid || !safe {
			return false
		}
	}
	_, err := regexp.Compile(pattern)
	return err == nil
}
