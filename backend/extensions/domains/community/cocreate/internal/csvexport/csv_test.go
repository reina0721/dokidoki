package csvexport

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/api"
)

func TestSanitizeCellFormulaInjection(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"=SUM(A1:A2)", "'=SUM(A1:A2)"},
		{"+cmd|' /C calc'!A0", "'+cmd|' /C calc'!A0"},
		{"-2+3+cmd|' /C calc'!A0", "'-2+3+cmd|' /C calc'!A0"},
		{"@SUM(1+1)*cmd|' /C calc'!A0", "'@SUM(1+1)*cmd|' /C calc'!A0"},
		{"\t=1+1", "'\t=1+1"},
		{"\r=1+1", "'\r=1+1"},
		{"  =HYPERLINK(\"http://evil\")", "'  =HYPERLINK(\"http://evil\")"},
		{"normal text", "normal text"},
		{"42", "42"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := SanitizeCell(tc.in); got != tc.want {
			t.Errorf("SanitizeCell(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestRenderFormSubmissionsBOMAndRFC4180Sanitization(t *testing.T) {
	form := api.Form{
		FormID: "form-1",
		Title:  "Event Signup",
		Questions: []api.FormQuestion{
			{QuestionID: "q1", Type: api.QuestionTypeText, Label: "Name"},
			{QuestionID: "q2", Type: api.QuestionTypeText, Label: "=EvilHeader"},
			{QuestionID: "q3", Type: api.QuestionTypeMultiChoice, Label: "Tracks"},
		},
	}
	subs := []api.FormSubmission{
		{
			SubmissionID: "sub-1",
			FormID:       "form-1",
			AccountID:    "acct-1",
			UID:          1001,
			Status:       api.SubmissionStatusSubmitted,
			Answers: map[string]any{
				"q1": "=CMD|' /C calc'!A0",
				"q2": "+1-2-3, \"quoted\"\nline2",
				"q3": []string{"AMV", "Cover"},
			},
			CreatedAt: 1765110000000,
		},
	}

	raw, err := RenderFormSubmissions(form, subs)
	if err != nil {
		t.Fatalf("RenderFormSubmissions: %v", err)
	}
	if !bytes.HasPrefix(raw, []byte(UTF8BOM)) {
		t.Fatalf("missing UTF-8 BOM prefix: got %x", raw[:min(len(raw), 4)])
	}
	body := raw[len(UTF8BOM):]
	if !bytes.Contains(body, []byte("\r\n")) {
		t.Fatal("expected RFC 4180 CRLF line endings")
	}

	rows, err := csv.NewReader(bytes.NewReader(body)).ReadAll()
	if err != nil {
		t.Fatalf("parse rendered CSV: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected header + 1 data row, got %d", len(rows))
	}
	if !strings.HasPrefix(rows[1][5], "'=CMD") {
		t.Fatalf("q1 cell not formula-sanitized: %q", rows[1][5])
	}
	if !strings.HasPrefix(rows[1][6], "'+1-2-3") {
		t.Fatalf("q2 cell not formula-sanitized: %q", rows[1][6])
	}
	if rows[1][7] != "AMV; Cover" {
		t.Fatalf("q3 multi-choice cell = %q, want %q", rows[1][7], "AMV; Cover")
	}
}
