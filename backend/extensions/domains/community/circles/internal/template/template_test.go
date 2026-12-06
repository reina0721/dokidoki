package template_test

import (
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/internal/template"
)

type stubClassifier struct{}

func (stubClassifier) Classify(p string) (bool, bool) {
	if strings.Contains(p, "(a+)+") {
		return true, false // unsafe catastrophic backtracking
	}
	return true, true
}

func TestValidateSchemaAndValues(t *testing.T) {
	// Reject unsafe regex caught by patterncheck.classifier@1
	_, issues := template.ValidateSchema([]api.TemplateField{
		{Key: "code", Label: "Code", Type: api.FieldTypeText, Pattern: "(a+)+$"},
	}, stubClassifier{})
	if len(issues) == 0 || issues[0].Code != "unsafe_pattern" {
		t.Fatalf("expected unsafe_pattern rejection, got %+v", issues)
	}

	// Valid rich schema covering all 4 supported types: text, number, select, url
	schema, issues := template.ValidateSchema([]api.TemplateField{
		{Key: "titleCode", Label: "Model", Type: api.FieldTypeText, Required: true, Pattern: `^[A-Z]{2}-\d{3}$`},
		{Key: "price", Label: "Price", Type: api.FieldTypeNumber, Required: true},
		{Key: "region", Label: "Region", Type: api.FieldTypeSelect, Required: true, Options: []string{"JP", "CN", "US"}},
		{Key: "sourceUrl", Label: "Source", Type: api.FieldTypeURL, Required: false},
	}, stubClassifier{})
	if len(issues) != 0 || len(schema) != 4 {
		t.Fatalf("expected valid schema, got issues=%+v schema=%+v", issues, schema)
	}

	// Valid values pass cleanly
	norm, valIssues := template.ValidateValues(schema, map[string]string{
		"titleCode": "RX-782",
		"price":     "49.95",
		"region":    "JP",
		"sourceUrl": "https://example.org/kit/rx782",
	})
	if len(valIssues) != 0 || norm["titleCode"] != "RX-782" || norm["region"] != "JP" {
		t.Fatalf("expected valid values, got issues=%+v norm=%+v", valIssues, norm)
	}

	// Invalid values are caught with per-field codes
	_, badIssues := template.ValidateValues(schema, map[string]string{
		"titleCode": "bad-format",
		"price":     "not-a-number",
		"region":    "EU",
		"sourceUrl": "javascript:alert(1)",
		"extra":     "disallowed",
	})
	if len(badIssues) < 5 {
		t.Fatalf("expected 5 validation issues, got %+v", badIssues)
	}
}

func TestComputeHotScore(t *testing.T) {
	base := int64(1735689600000) // 2025-01-01T00:00:00Z
	sOld := template.ComputeHotScore(0, 0, base, 1.5)
	sNew := template.ComputeHotScore(0, 0, base+3600*1000, 1.5)
	if sNew <= sOld {
		t.Fatalf("expected newer post to score higher: old=%f new=%f", sOld, sNew)
	}
	sHotOld := template.ComputeHotScore(25, 10, base, 1.5)
	if sHotOld <= sNew {
		t.Fatalf("expected high-engagement post to outrank newer 0-reply post: hotOld=%f new=%f", sHotOld, sNew)
	}
	// Higher gravity amplifies time advantage of newer post over older post.
	diffLowG := template.ComputeHotScore(0, 0, base+3600*1000, 1.0) - template.ComputeHotScore(0, 0, base, 1.0)
	diffHighG := template.ComputeHotScore(0, 0, base+3600*1000, 2.5) - template.ComputeHotScore(0, 0, base, 2.5)
	if diffHighG <= diffLowG {
		t.Fatalf("expected higher hotGravity to increase time decay gap: low=%f high=%f", diffLowG, diffHighG)
	}
}
