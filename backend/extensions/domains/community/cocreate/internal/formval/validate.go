// Package formval validates structured questionnaire / event registration schemas
// and enforces strict server-side answer validation against form question definitions.
package formval

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/api"
)

const (
	maxQuestionLabelRunes   = 200
	maxOptionTextRunes      = 120
	maxQuestionOptionsCount = 50
	defaultTextMaxLength    = 4000
	hardTextMaxLength       = 20000
	defaultRatingMin        = 1.0
	defaultRatingMax        = 5.0
)

// Semantic field-error codes returned by formval (never human prose).
const (
	CodeRequired            = "required"
	CodeTooManyQuestions    = "too_many_questions"
	CodeInvalidID           = "invalid_id"
	CodeDuplicateID         = "duplicate_id"
	CodeUnsupportedType     = "unsupported_type"
	CodeInvalidLabel        = "invalid_label"
	CodeNonFinite           = "non_finite"
	CodeMinGreaterThanMax   = "min_gt_max"
	CodeOutOfRange          = "out_of_range"
	CodeInvalidOption       = "invalid_option"
	CodeInvalidOptionsCount = "invalid_options_count"
	CodeInvalidMin          = "invalid_min"
	CodeInvalidMax          = "invalid_max"
	CodeInvalidRatingScale  = "invalid_rating_scale"
	CodeUnknownQuestion     = "unknown_question"
	CodeInvalidType         = "invalid_type"
	CodeTooFewSelections    = "too_few_selections"
	CodeTooManySelections   = "too_many_selections"
	CodeTooLong             = "too_long"
	CodeBelowMin            = "below_min"
	CodeAboveMax            = "above_max"
	CodeInvalidDate         = "invalid_date"
	CodeInvalidInteger      = "invalid_integer"
	CodeInvalidFileKey      = "invalid_file_key"
)

var questionIDRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

// ValidationIssue describes one field-level schema or answer error using a semantic code.
type ValidationIssue struct {
	Field string
	Code  string
}

// ValidateQuestions validates and normalizes a form's question schema list.
func ValidateQuestions(questions []api.FormQuestion, maxQuestions int) ([]api.FormQuestion, []ValidationIssue) {
	var issues []ValidationIssue
	if len(questions) == 0 {
		return nil, []ValidationIssue{{Field: "questions", Code: CodeRequired}}
	}
	if maxQuestions > 0 && len(questions) > maxQuestions {
		return nil, []ValidationIssue{{Field: "questions", Code: CodeTooManyQuestions}}
	}

	seenIDs := make(map[string]struct{}, len(questions))
	out := make([]api.FormQuestion, 0, len(questions))
	for i, q := range questions {
		prefix := fmt.Sprintf("questions[%d]", i)
		qid := strings.TrimSpace(q.QuestionID)
		if qid == "" || !questionIDRe.MatchString(qid) {
			issues = append(issues, ValidationIssue{Field: prefix + ".questionId", Code: CodeInvalidID})
			continue
		}
		if _, dup := seenIDs[qid]; dup {
			issues = append(issues, ValidationIssue{Field: prefix + ".questionId", Code: CodeDuplicateID})
			continue
		}
		seenIDs[qid] = struct{}{}

		qtype, ok := api.NormalizeQuestionType(q.Type)
		if !ok {
			issues = append(issues, ValidationIssue{Field: prefix + ".type", Code: CodeUnsupportedType})
			continue
		}
		label := strings.TrimSpace(q.Label)
		if label == "" || utf8.RuneCountInString(label) > maxQuestionLabelRunes {
			issues = append(issues, ValidationIssue{Field: prefix + ".label", Code: CodeInvalidLabel})
			continue
		}

		norm := api.FormQuestion{
			QuestionID: qid,
			Type:       qtype,
			Label:      label,
			Required:   q.Required,
			Min:        cloneFloatPtr(q.Min),
			Max:        cloneFloatPtr(q.Max),
			MaxLength:  q.MaxLength,
		}

		if norm.Min != nil && (math.IsNaN(*norm.Min) || math.IsInf(*norm.Min, 0)) {
			issues = append(issues, ValidationIssue{Field: prefix + ".min", Code: CodeNonFinite})
		}
		if norm.Max != nil && (math.IsNaN(*norm.Max) || math.IsInf(*norm.Max, 0)) {
			issues = append(issues, ValidationIssue{Field: prefix + ".max", Code: CodeNonFinite})
		}
		if norm.Min != nil && norm.Max != nil && *norm.Min > *norm.Max {
			issues = append(issues, ValidationIssue{Field: prefix + ".max", Code: CodeMinGreaterThanMax})
		}
		if norm.MaxLength < 0 || norm.MaxLength > hardTextMaxLength {
			issues = append(issues, ValidationIssue{Field: prefix + ".maxLength", Code: CodeOutOfRange})
		}

		switch qtype {
		case api.QuestionTypeSingleChoice, api.QuestionTypeMultiChoice:
			opts := make([]string, 0, len(q.Options))
			for _, rawOpt := range q.Options {
				trimmed := strings.TrimSpace(rawOpt)
				if trimmed == "" || utf8.RuneCountInString(trimmed) > maxOptionTextRunes {
					issues = append(issues, ValidationIssue{Field: prefix + ".options", Code: CodeInvalidOption})
					break
				}
				if !slices.Contains(opts, trimmed) {
					opts = append(opts, trimmed)
				}
			}
			if len(opts) < 1 || len(opts) > maxQuestionOptionsCount {
				issues = append(issues, ValidationIssue{Field: prefix + ".options", Code: CodeInvalidOptionsCount})
			}
			norm.Options = opts
			if qtype == api.QuestionTypeMultiChoice {
				if norm.Min != nil && (*norm.Min < 0 || *norm.Min > float64(len(opts))) {
					issues = append(issues, ValidationIssue{Field: prefix + ".min", Code: CodeInvalidMin})
				}
				if norm.Max != nil && (*norm.Max < 1 || *norm.Max > float64(len(opts))) {
					issues = append(issues, ValidationIssue{Field: prefix + ".max", Code: CodeInvalidMax})
				}
			}
		case api.QuestionTypeRating:
			if norm.Min == nil {
				v := defaultRatingMin
				norm.Min = &v
			}
			if norm.Max == nil {
				v := defaultRatingMax
				norm.Max = &v
			}
			if *norm.Min < 1 || *norm.Max > 10 || *norm.Min > *norm.Max {
				issues = append(issues, ValidationIssue{Field: prefix + ".max", Code: CodeInvalidRatingScale})
			}
		}

		out = append(out, norm)
	}
	if len(issues) > 0 {
		return nil, issues
	}
	return out, nil
}

// ValidateAnswers validates and normalizes user-submitted answers against a form's questions.
func ValidateAnswers(questions []api.FormQuestion, answers map[string]any) (map[string]any, []ValidationIssue) {
	var issues []ValidationIssue
	known := make(map[string]api.FormQuestion, len(questions))
	for _, q := range questions {
		known[q.QuestionID] = q
	}

	for key := range answers {
		if _, ok := known[key]; !ok {
			issues = append(issues, ValidationIssue{Field: "answers." + key, Code: CodeUnknownQuestion})
		}
	}

	normalized := make(map[string]any, len(questions))
	for _, q := range questions {
		field := "answers." + q.QuestionID
		raw, present := answers[q.QuestionID]
		if !present || raw == nil {
			if q.Required {
				issues = append(issues, ValidationIssue{Field: field, Code: CodeRequired})
			}
			continue
		}

		switch q.Type {
		case api.QuestionTypeSingleChoice:
			s, ok := raw.(string)
			if !ok {
				issues = append(issues, ValidationIssue{Field: field, Code: CodeInvalidType})
				continue
			}
			s = strings.TrimSpace(s)
			if s == "" {
				if q.Required {
					issues = append(issues, ValidationIssue{Field: field, Code: CodeRequired})
				}
				continue
			}
			if !slices.Contains(q.Options, s) {
				issues = append(issues, ValidationIssue{Field: field, Code: CodeInvalidOption})
				continue
			}
			normalized[q.QuestionID] = s

		case api.QuestionTypeMultiChoice:
			vals, ok := toStringSlice(raw)
			if !ok {
				issues = append(issues, ValidationIssue{Field: field, Code: CodeInvalidType})
				continue
			}
			dedup := make([]string, 0, len(vals))
			badOption := false
			for _, item := range vals {
				trimmed := strings.TrimSpace(item)
				if !slices.Contains(q.Options, trimmed) {
					badOption = true
					break
				}
				if !slices.Contains(dedup, trimmed) {
					dedup = append(dedup, trimmed)
				}
			}
			if badOption {
				issues = append(issues, ValidationIssue{Field: field, Code: CodeInvalidOption})
				continue
			}
			if len(dedup) == 0 {
				if q.Required {
					issues = append(issues, ValidationIssue{Field: field, Code: CodeRequired})
				}
				continue
			}
			if q.Min != nil && float64(len(dedup)) < *q.Min {
				issues = append(issues, ValidationIssue{Field: field, Code: CodeTooFewSelections})
				continue
			}
			if q.Max != nil && float64(len(dedup)) > *q.Max {
				issues = append(issues, ValidationIssue{Field: field, Code: CodeTooManySelections})
				continue
			}
			normalized[q.QuestionID] = dedup

		case api.QuestionTypeText:
			s, ok := raw.(string)
			if !ok {
				issues = append(issues, ValidationIssue{Field: field, Code: CodeInvalidType})
				continue
			}
			trimmed := strings.TrimSpace(s)
			if trimmed == "" {
				if q.Required {
					issues = append(issues, ValidationIssue{Field: field, Code: CodeRequired})
				}
				continue
			}
			limit := q.MaxLength
			if limit <= 0 {
				limit = defaultTextMaxLength
			}
			if utf8.RuneCountInString(trimmed) > limit {
				issues = append(issues, ValidationIssue{Field: field, Code: CodeTooLong})
				continue
			}
			normalized[q.QuestionID] = trimmed

		case api.QuestionTypeNumber:
			num, ok := toFiniteFloat(raw)
			if !ok {
				issues = append(issues, ValidationIssue{Field: field, Code: CodeInvalidType})
				continue
			}
			if q.Min != nil && num < *q.Min {
				issues = append(issues, ValidationIssue{Field: field, Code: CodeBelowMin})
				continue
			}
			if q.Max != nil && num > *q.Max {
				issues = append(issues, ValidationIssue{Field: field, Code: CodeAboveMax})
				continue
			}
			normalized[q.QuestionID] = num

		case api.QuestionTypeDate:
			s, ok := raw.(string)
			if !ok {
				issues = append(issues, ValidationIssue{Field: field, Code: CodeInvalidType})
				continue
			}
			trimmed := strings.TrimSpace(s)
			if trimmed == "" {
				if q.Required {
					issues = append(issues, ValidationIssue{Field: field, Code: CodeRequired})
				}
				continue
			}
			if _, err := time.Parse("2006-01-02", trimmed); err != nil {
				issues = append(issues, ValidationIssue{Field: field, Code: CodeInvalidDate})
				continue
			}
			normalized[q.QuestionID] = trimmed

		case api.QuestionTypeRating:
			num, ok := toFiniteFloat(raw)
			if !ok || math.Trunc(num) != num {
				issues = append(issues, ValidationIssue{Field: field, Code: CodeInvalidInteger})
				continue
			}
			minVal := defaultRatingMin
			maxVal := defaultRatingMax
			if q.Min != nil {
				minVal = *q.Min
			}
			if q.Max != nil {
				maxVal = *q.Max
			}
			if num < minVal || num > maxVal {
				issues = append(issues, ValidationIssue{Field: field, Code: CodeOutOfRange})
				continue
			}
			normalized[q.QuestionID] = int64(num)

		case api.QuestionTypeFile:
			s, ok := raw.(string)
			if !ok {
				issues = append(issues, ValidationIssue{Field: field, Code: CodeInvalidType})
				continue
			}
			trimmed := strings.TrimSpace(s)
			if trimmed == "" {
				if q.Required {
					issues = append(issues, ValidationIssue{Field: field, Code: CodeRequired})
				}
				continue
			}
			if !objectstore.ValidObjectKey(trimmed) {
				issues = append(issues, ValidationIssue{Field: field, Code: CodeInvalidFileKey})
				continue
			}
			normalized[q.QuestionID] = trimmed
		}
	}

	if len(issues) > 0 {
		return nil, issues
	}
	return normalized, nil
}

func cloneFloatPtr(p *float64) *float64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func toStringSlice(raw any) ([]string, bool) {
	switch v := raw.(type) {
	case []string:
		return v, true
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			s, ok := item.(string)
			if !ok {
				return nil, false
			}
			out = append(out, s)
		}
		return out, true
	default:
		return nil, false
	}
}

func toFiniteFloat(raw any) (float64, bool) {
	switch v := raw.(type) {
	case float64:
		return v, !math.IsNaN(v) && !math.IsInf(v, 0)
	case float32:
		f := float64(v)
		return f, !math.IsNaN(f) && !math.IsInf(f, 0)
	case int:
		return float64(v), true
	case int32:
		return float64(v), true
	case int64:
		return float64(v), true
	default:
		return 0, false
	}
}
