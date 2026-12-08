// Package csvexport renders UTF-8 BOM + RFC 4180 CSV exports for form submissions
// with spreadsheet formula-injection sanitization.
package csvexport

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/api"
)

// UTF8BOM is the byte order mark prepended so spreadsheet applications open UTF-8 cleanly.
const UTF8BOM = "\xef\xbb\xbf"

// SanitizeCell neutralizes spreadsheet formula injection (CSV/DDE injection)
// by prefixing cells beginning with '=', '+', '-', '@', '\t', or '\r' with a single quote.
func SanitizeCell(s string) string {
	if s == "" {
		return ""
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	}
	trimmed := strings.TrimLeft(s, " \t\r\n")
	if trimmed != "" {
		switch trimmed[0] {
		case '=', '+', '-', '@':
			return "'" + s
		}
	}
	return s
}

// RenderFormSubmissions produces a UTF-8 BOM + RFC 4180 CSV export for a form and its submissions.
func RenderFormSubmissions(form api.Form, submissions []api.FormSubmission) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString(UTF8BOM)

	w := csv.NewWriter(&buf)
	w.UseCRLF = true

	header := make([]string, 0, 5+len(form.Questions))
	header = append(header,
		"submissionId",
		"uid",
		"accountId",
		"status",
		"submittedAt",
	)
	for _, q := range form.Questions {
		colName := q.Label
		if colName == "" {
			colName = q.QuestionID
		} else {
			colName = q.QuestionID + ": " + colName
		}
		header = append(header, SanitizeCell(colName))
	}
	if err := w.Write(header); err != nil {
		return nil, err
	}

	for _, sub := range submissions {
		row := make([]string, 0, len(header))
		submittedAt := ""
		if sub.CreatedAt > 0 {
			submittedAt = time.UnixMilli(sub.CreatedAt).UTC().Format(time.RFC3339)
		}
		row = append(row,
			SanitizeCell(sub.SubmissionID),
			strconv.FormatInt(sub.UID, 10),
			SanitizeCell(sub.AccountID),
			SanitizeCell(sub.Status),
			SanitizeCell(submittedAt),
		)
		for _, q := range form.Questions {
			row = append(row, SanitizeCell(formatAnswer(sub.Answers[q.QuestionID])))
		}
		if err := w.Write(row); err != nil {
			return nil, err
		}
	}

	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func formatAnswer(val any) string {
	if val == nil {
		return ""
	}
	switch v := val.(type) {
	case string:
		return v
	case []string:
		return strings.Join(v, "; ")
	case []any:
		parts := make([]string, 0, len(v))
		for _, item := range v {
			parts = append(parts, fmt.Sprint(item))
		}
		return strings.Join(parts, "; ")
	case int:
		return strconv.Itoa(v)
	case int32:
		return strconv.FormatInt(int64(v), 10)
	case int64:
		return strconv.FormatInt(v, 10)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(v), 'f', -1, 32)
	case bool:
		return strconv.FormatBool(v)
	default:
		return fmt.Sprint(v)
	}
}
