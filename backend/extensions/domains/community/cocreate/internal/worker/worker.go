// Package worker implements the async heavy CSV form submission export handler
// contributed to jobs.heavy-handlers@1 ("cocreate.export-form-csv").
package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/internal/csvexport"
)

const csvContentType = "text/csv; charset=utf-8"

// ExportJobPayload carries the export identifier through the heavy job queue.
// Exported field names match JSON keys case-insensitively without json tags.
type ExportJobPayload struct {
	ExportID string
}

// ExportRunner generates UTF-8 BOM + RFC 4180 formula-sanitized CSV exports for
// structured form submissions on QueueHeavy and uploads artifacts to storage.objects@1.
type ExportRunner struct {
	Store      api.Store
	Objects    objectstore.Store
	RuntimeCfg runtimecfg.Reader
	Clock      clock.Source
}

// HandlerSpec returns the jobs.heavy-handlers@1 specification for "cocreate.export-form-csv".
func (e *ExportRunner) HandlerSpec() jobs.HandlerSpec {
	return jobs.HandlerSpec{
		ID:    api.JobKindExportFormCSV,
		Queue: jobs.QueueHeavy,
		Kind:  api.JobKindExportFormCSV,
		Lease: 5 * time.Minute,
		Handle: func(ctx context.Context, job jobs.JobContext) error {
			var payload ExportJobPayload
			if err := json.Unmarshal(job.Payload, &payload); err != nil {
				return err
			}
			return e.ProcessExport(ctx, payload.ExportID, job.Heartbeat)
		},
	}
}

// ProcessExport loads submissions, renders formula-safe CSV, uploads it to object storage,
// and transitions the export record to completed (or failed on error).
func (e *ExportRunner) ProcessExport(ctx context.Context, exportID string, heartbeat func(context.Context, int, string) error) error {
	if e == nil || e.Store == nil {
		return api.ErrStorageUnavailable
	}
	exportID = strings.TrimSpace(exportID)
	if exportID == "" {
		return api.ErrInvalidInput
	}
	now := clock.Now(e.Clock).UTC().UnixMilli()

	rec, err := e.Store.GetFormExportByID(ctx, exportID)
	if err != nil {
		return err
	}
	if err := e.Store.MarkFormExportRunning(ctx, exportID, now); err != nil {
		return err
	}
	if heartbeat != nil {
		_ = heartbeat(ctx, 15, "loading_submissions")
	}

	form, err := e.Store.GetForm(ctx, rec.FormID)
	if err != nil {
		_ = e.Store.FailFormExport(ctx, exportID, "form_load_failed", now)
		return err
	}
	cfg := config.Load(ctx, e.RuntimeCfg)
	submissions, err := e.Store.ListFormSubmissionsForExport(ctx, rec.FormID, cfg.MaxFormExportRows)
	if err != nil {
		_ = e.Store.FailFormExport(ctx, exportID, "submissions_load_failed", now)
		return err
	}

	if heartbeat != nil {
		_ = heartbeat(ctx, 55, "rendering_csv")
	}
	data, err := csvexport.RenderFormSubmissions(form, submissions)
	if err != nil {
		_ = e.Store.FailFormExport(ctx, exportID, "render_failed", now)
		return err
	}

	if e.Objects == nil {
		_ = e.Store.FailFormExport(ctx, exportID, "object_storage_unavailable", now)
		return errors.New("object storage unavailable for form csv export")
	}
	if heartbeat != nil {
		_ = heartbeat(ctx, 85, "uploading_csv")
	}
	objectKey := "form-exports/" + rec.OwnerAccountID + "/" + rec.ExportID + ".csv"
	if _, err := e.Objects.PutObject(ctx, objectstore.PutInput{
		Key:          objectKey,
		Body:         bytes.NewReader(data),
		Size:         int64(len(data)),
		ContentType:  csvContentType,
		CacheControl: "no-store",
	}); err != nil {
		_ = e.Store.FailFormExport(ctx, exportID, "upload_failed", now)
		return err
	}

	doneAt := clock.Now(e.Clock).UTC().UnixMilli()
	if err := e.Store.CompleteFormExport(ctx, exportID, objectKey, csvContentType, int64(len(submissions)), int64(len(data)), doneAt); err != nil {
		return err
	}
	if heartbeat != nil {
		_ = heartbeat(ctx, 100, "completed")
	}
	return nil
}
