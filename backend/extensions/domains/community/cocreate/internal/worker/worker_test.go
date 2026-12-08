package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/internal/csvexport"
)

type fixedClock time.Time

func (c fixedClock) Now() time.Time { return time.Time(c) }

type stubExportStore struct {
	api.Store
	form        api.Form
	submissions []api.FormSubmission
	exportRec   api.FormExport
	running     bool
	completed   bool
	failed      string
}

func (s *stubExportStore) GetFormExportByID(_ context.Context, exportID string) (api.FormExport, error) {
	if exportID != s.exportRec.ExportID {
		return api.FormExport{}, api.ErrNotFound
	}
	return s.exportRec, nil
}
func (s *stubExportStore) MarkFormExportRunning(_ context.Context, _ string, _ int64) error {
	s.running = true
	s.exportRec.Status = api.ExportStatusRunning
	return nil
}
func (s *stubExportStore) GetForm(_ context.Context, formID string) (api.Form, error) {
	if formID != s.form.FormID {
		return api.Form{}, api.ErrNotFound
	}
	return s.form, nil
}
func (s *stubExportStore) ListFormSubmissionsForExport(_ context.Context, _ string, _ int) ([]api.FormSubmission, error) {
	return s.submissions, nil
}
func (s *stubExportStore) CompleteFormExport(_ context.Context, _, objectKey, contentType string, rowCount, sizeBytes, now int64) error {
	s.completed = true
	s.exportRec.Status = api.ExportStatusCompleted
	s.exportRec.ObjectKey = objectKey
	s.exportRec.ContentType = contentType
	s.exportRec.RowCount = rowCount
	s.exportRec.SizeBytes = sizeBytes
	s.exportRec.CompletedAt = now
	return nil
}
func (s *stubExportStore) FailFormExport(_ context.Context, _, reason string, _ int64) error {
	s.failed = reason
	s.exportRec.Status = api.ExportStatusFailed
	s.exportRec.ErrorReason = reason
	return nil
}

type stubObjectStore struct {
	objectstore.Store
	putKey          string
	putContentType  string
	putCacheControl string
	putBytes        []byte
	putErr          error
}

func (o *stubObjectStore) PutObject(_ context.Context, in objectstore.PutInput) (objectstore.ObjectInfo, error) {
	if o.putErr != nil {
		return objectstore.ObjectInfo{}, o.putErr
	}
	data, err := io.ReadAll(in.Body)
	if err != nil {
		return objectstore.ObjectInfo{}, err
	}
	o.putKey = in.Key
	o.putContentType = in.ContentType
	o.putCacheControl = in.CacheControl
	o.putBytes = data
	return objectstore.ObjectInfo{Key: in.Key, Size: int64(len(data)), ContentType: in.ContentType}, nil
}

func TestExportRunnerHeavyCSVExportAndSanitization(t *testing.T) {
	st := &stubExportStore{
		form: api.Form{
			FormID:         "form-42",
			OwnerAccountID: "owner-1",
			Title:          "Winter Comiket",
			Questions: []api.FormQuestion{
				{QuestionID: "nick", Type: api.QuestionTypeText, Label: "Nickname"},
				{QuestionID: "note", Type: api.QuestionTypeText, Label: "Note"},
			},
		},
		submissions: []api.FormSubmission{
			{
				SubmissionID: "sub-1",
				FormID:       "form-42",
				AccountID:    "u-1",
				UID:          101,
				Status:       api.SubmissionStatusSubmitted,
				Answers:      map[string]any{"nick": "=2+2", "note": "@HYPERLINK"},
				CreatedAt:    1765110000000,
			},
		},
		exportRec: api.FormExport{
			ExportID:       "exp-99",
			FormID:         "form-42",
			OwnerAccountID: "owner-1",
			Status:         api.ExportStatusPending,
		},
	}
	objs := &stubObjectStore{}
	runner := &ExportRunner{
		Store:   st,
		Objects: objs,
		Clock:   fixedClock(time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)),
	}

	spec := runner.HandlerSpec()
	if spec.Queue != jobs.QueueHeavy || spec.Kind != api.JobKindExportFormCSV {
		t.Fatalf("unexpected handler spec: %+v", spec)
	}

	var stages []string
	rawPayload, _ := json.Marshal(ExportJobPayload{ExportID: "exp-99"})
	err := spec.Handle(t.Context(), jobs.JobContext{
		JobID:   "job-1",
		Queue:   jobs.QueueHeavy,
		Kind:    api.JobKindExportFormCSV,
		Payload: rawPayload,
		Heartbeat: func(_ context.Context, _ int, stage string) error {
			stages = append(stages, stage)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("HandlerSpec.Handle failed: %v", err)
	}
	if !st.running || !st.completed {
		t.Fatalf("expected running+completed state: %+v", st.exportRec)
	}
	if objs.putKey != "form-exports/owner-1/exp-99.csv" {
		t.Fatalf("putKey = %q, want form-exports/owner-1/exp-99.csv", objs.putKey)
	}
	if objs.putCacheControl != "no-store" || objs.putContentType != "text/csv; charset=utf-8" {
		t.Fatalf("unexpected headers: ct=%q cc=%q", objs.putContentType, objs.putCacheControl)
	}
	if !bytes.HasPrefix(objs.putBytes, []byte(csvexport.UTF8BOM)) {
		t.Fatal("missing UTF-8 BOM in uploaded CSV")
	}
	text := string(objs.putBytes[len(csvexport.UTF8BOM):])
	if !strings.Contains(text, "'=2+2") || !strings.Contains(text, "'@HYPERLINK") {
		t.Fatalf("formula injection sanitization missing in CSV: %q", text)
	}
	if st.exportRec.RowCount != 1 || st.exportRec.SizeBytes != int64(len(objs.putBytes)) {
		t.Fatalf("unexpected export metrics: %+v", st.exportRec)
	}
	if len(stages) != 4 || stages[3] != "completed" {
		t.Fatalf("unexpected heartbeat stages: %v", stages)
	}

	// Failure path marks export failed.
	objs.putErr = errors.New("bucket full")
	if err := runner.ProcessExport(t.Context(), "exp-99", nil); err == nil {
		t.Fatal("expected upload failure")
	}
	if st.failed != "upload_failed" {
		t.Fatalf("failed reason = %q, want upload_failed", st.failed)
	}
}
