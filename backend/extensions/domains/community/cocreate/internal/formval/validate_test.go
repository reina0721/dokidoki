package formval

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/api"
)

func floatPtr(v float64) *float64 { return &v }

func TestValidateQuestionsAndAllSevenAnswerTypes(t *testing.T) {
	questions := []api.FormQuestion{
		{QuestionID: "q_role", Type: api.QuestionTypeSingleChoice, Label: "Role", Required: true, Options: []string{"Artist", "Musician"}},
		{QuestionID: "q_tracks", Type: api.QuestionTypeMultiChoice, Label: "Tracks", Required: true, Options: []string{"AMV", "MAD", "Cover"}, Min: floatPtr(1), Max: floatPtr(2)},
		{QuestionID: "q_bio", Type: api.QuestionTypeText, Label: "Bio", Required: true, MaxLength: 20},
		{QuestionID: "q_age", Type: api.QuestionTypeNumber, Label: "Years", Required: true, Min: floatPtr(0), Max: floatPtr(50)},
		{QuestionID: "q_date", Type: api.QuestionTypeDate, Label: "Arrival Date", Required: true},
		{QuestionID: "q_rate", Type: api.QuestionTypeRating, Label: "Excitement", Required: true, Min: floatPtr(1), Max: floatPtr(5)},
		{QuestionID: "q_file", Type: api.QuestionTypeFile, Label: "Portfolio", Required: false},
	}

	normQs, issues := ValidateQuestions(questions, 50)
	if len(issues) > 0 || len(normQs) != 7 {
		t.Fatalf("ValidateQuestions unexpected issues=%+v len=%d", issues, len(normQs))
	}

	// Valid answers across all 7 types.
	normAns, ansIssues := ValidateAnswers(normQs, map[string]any{
		"q_role":   "Artist",
		"q_tracks": []any{"AMV", "Cover", "AMV"}, // deduplicates cleanly
		"q_bio":    "Hello DokiDoki!",
		"q_age":    float64(3.5),
		"q_date":   "2026-12-25",
		"q_rate":   float64(5),
		"q_file":   "uploads/u1/portfolio.pdf",
	})
	if len(ansIssues) > 0 {
		t.Fatalf("expected valid answers, got issues: %+v", ansIssues)
	}
	tracks, ok := normAns["q_tracks"].([]string)
	if !ok || len(tracks) != 2 {
		t.Fatalf("expected deduplicated multi_choice slice, got %#v", normAns["q_tracks"])
	}
	if normAns["q_rate"] != int64(5) {
		t.Fatalf("expected int64(5) rating, got %#v", normAns["q_rate"])
	}

	// Invalid answers produce structured field-level issues.
	_, badIssues := ValidateAnswers(normQs, map[string]any{
		"q_unknown": "surprise",
		"q_role":    "InvalidRole",
		"q_tracks":  []any{"AMV", "MAD", "Cover"}, // > max 2
		"q_bio":     "This biography text is way longer than twenty runes!",
		"q_age":     float64(99),
		"q_date":    "25/12/2026",
		"q_rate":    float64(3.5), // non-integer rating
		"q_file":    "../etc/passwd",
	})
	if len(badIssues) != 8 {
		t.Fatalf("expected 8 validation issues, got %d: %+v", len(badIssues), badIssues)
	}

	// Reject duplicate question IDs and > maxQuestions.
	_, dupIssues := ValidateQuestions([]api.FormQuestion{
		{QuestionID: "dup", Type: api.QuestionTypeText, Label: "A"},
		{QuestionID: "dup", Type: api.QuestionTypeText, Label: "B"},
	}, 50)
	if len(dupIssues) == 0 {
		t.Fatal("expected duplicate questionId validation error")
	}
	_, capIssues := ValidateQuestions(questions, 3)
	if len(capIssues) == 0 {
		t.Fatal("expected maxQuestions cap validation error")
	}
}
