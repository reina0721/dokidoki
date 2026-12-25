package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/eventbus"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

// --- System SRE Workbench DTOs ---

type SystemJobData struct {
	ID          string `json:"id"`
	Queue       string `json:"queue"`
	Kind        string `json:"kind"`
	DedupeKey   string `json:"dedupeKey,omitempty"`
	State       string `json:"state"`
	Attempts    int    `json:"attempts"`
	MaxAttempts int    `json:"maxAttempts"`
	ProgressPct int    `json:"progressPct"`
	Stage       string `json:"stage,omitempty"`
	LastError   string `json:"lastError,omitempty"`
	RunAt       string `json:"runAt"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
	FinishedAt  string `json:"finishedAt,omitempty"`
}

type SystemJobsListData struct {
	Items  []SystemJobData   `json:"items"`
	Queues []jobs.QueueStats `json:"queues"`
}

type SystemJobScheduleData struct {
	ID         string `json:"id"`
	Queue      string `json:"queue"`
	Kind       string `json:"kind"`
	IntervalMs int64  `json:"intervalMs"`
	CronExpr   string `json:"cronExpr,omitempty"`
	LastRunAt  string `json:"lastRunAt,omitempty"`
	NextRunAt  string `json:"nextRunAt"`
	LastJobID  string `json:"lastJobId,omitempty"`
	UpdatedAt  string `json:"updatedAt"`
}

type SystemTriggerScheduleData struct {
	ScheduleID string `json:"scheduleId"`
	JobID      string `json:"jobId"`
}

type SystemOutboxListData struct {
	Stats eventbus.DeliveryStats  `json:"stats"`
	Items []eventbus.OutboxRecord `json:"items"`
}

type SystemOutboxReplayRequest struct {
	IDs   []string `json:"ids"`
	Topic string   `json:"topic"`
	Limit int      `json:"limit"`
}

type SystemOutboxReplayData struct {
	Replayed int64 `json:"replayed"`
}

type SystemMaintenanceCatalogData struct {
	Available bool                `json:"available"`
	Catalog   maintenance.Catalog `json:"catalog"`
}

type SystemMaintenanceRunRequest struct {
	Mode     string `json:"mode"`
	TargetID string `json:"targetId"`
}

type SystemHotCacheFlushRequest struct {
	Namespace string `json:"namespace"`
	FlushAll  bool   `json:"flushAll"`
}

type SystemHotCacheFlushData struct {
	FlushedAll bool   `json:"flushedAll"`
	Namespace  string `json:"namespace,omitempty"`
	Found      bool   `json:"found"`
}

func toSystemJobData(rec jobs.Record) SystemJobData {
	d := SystemJobData{
		ID:          rec.ID,
		Queue:       rec.Queue,
		Kind:        rec.Kind,
		DedupeKey:   rec.DedupeKey,
		State:       string(rec.State),
		Attempts:    rec.Attempts,
		MaxAttempts: rec.MaxAttempts,
		ProgressPct: rec.ProgressPct,
		Stage:       rec.Stage,
		LastError:   rec.LastError,
		RunAt:       rec.RunAt.UTC().Format(time.RFC3339),
		CreatedAt:   rec.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:   rec.UpdatedAt.UTC().Format(time.RFC3339),
	}
	if rec.FinishedAt != nil {
		d.FinishedAt = rec.FinishedAt.UTC().Format(time.RFC3339)
	}
	return d
}

func toSystemScheduleData(rec jobs.ScheduleRecord) SystemJobScheduleData {
	d := SystemJobScheduleData{
		ID:         rec.ID,
		Queue:      rec.Queue,
		Kind:       rec.Kind,
		IntervalMs: rec.IntervalMs,
		CronExpr:   rec.CronExpr,
		NextRunAt:  rec.NextRunAt.UTC().Format(time.RFC3339),
		LastJobID:  rec.LastJobID,
		UpdatedAt:  rec.UpdatedAt.UTC().Format(time.RFC3339),
	}
	if rec.LastRunAt != nil {
		d.LastRunAt = rec.LastRunAt.UTC().Format(time.RFC3339)
	}
	return d
}

func (h Handlers) jobInspector() (jobs.Inspector, bool) {
	if h.Jobs == nil {
		return nil, false
	}
	ins, ok := h.Jobs.(jobs.Inspector)
	return ins, ok
}

func (h Handlers) cacheInspector() (hotcache.Inspector, bool) {
	if h.HotCache == nil {
		return nil, false
	}
	ins, ok := h.HotCache.(hotcache.Inspector)
	return ins, ok
}

func validJobState(s string) bool {
	switch jobs.State(s) {
	case jobs.StatePending, jobs.StateRunning, jobs.StateSucceeded, jobs.StateFailed, jobs.StateManual, jobs.StateCanceled:
		return true
	default:
		return false
	}
}

func validOutboxStatus(s string) bool {
	switch s {
	case "pending", "processing", "unrouted", "delivered", "dead_letter":
		return true
	default:
		return false
	}
}

// --- 5A. Async Jobs Queue & Schedules ---

func (h Handlers) adminListSystemJobs(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ins, ok := h.jobInspector()
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "operations.invalid_pagination", errs...)
		return
	}
	state := strings.TrimSpace(r.URL.Query().Get("state"))
	if state != "" && !validJobState(state) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "operations.invalid_input")
		return
	}
	rows, total, err := ins.ListJobs(r.Context(), jobs.ListFilter{
		Queue:    strings.TrimSpace(r.URL.Query().Get("queue")),
		Kind:     strings.TrimSpace(r.URL.Query().Get("kind")),
		State:    jobs.State(state),
		Query:    strings.TrimSpace(r.URL.Query().Get("q")),
		Page:     pg.Page,
		PageSize: pg.PageSize,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	queues, err := ins.QueueSummary(r.Context())
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	items := make([]SystemJobData, 0, len(rows))
	for _, row := range rows {
		items = append(items, toSystemJobData(row))
	}
	h.Responder.OK(w, r, SystemJobsListData{
		Items:  items,
		Queues: queues,
	}, pageMeta(pg.Page, pg.PageSize, total))
}

func (h Handlers) adminRetrySystemJob(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ins, ok := h.jobInspector()
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	jobID := strings.TrimSpace(r.PathValue("jobId"))
	if jobID == "" {
		h.writeErr(w, r, http.StatusNotFound, "operations.invalid_input")
		return
	}
	rec, err := ins.RetryJob(r.Context(), jobID)
	ev := audit.Event{
		Action:  audit.Define("operations.system_job.retry"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("system_job", jobID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		switch {
		case errors.Is(err, jobs.ErrJobNotFound):
			ev.Outcome = audit.Denied
			_ = audit.Emit(r.Context(), h.Audit, ev)
			h.writeErr(w, r, http.StatusNotFound, "operations.invalid_input")
		case errors.Is(err, jobs.ErrJobNotRetryable), errors.Is(err, jobs.ErrDuplicateJob):
			ev.Outcome = audit.Denied
			_ = audit.Emit(r.Context(), h.Audit, ev)
			h.writeErr(w, r, http.StatusConflict, "operations.invalid_input")
		default:
			ev.Outcome = audit.WriteFailure(err)
			_ = audit.Emit(r.Context(), h.Audit, ev)
			h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		}
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, ev)
	h.Responder.OK(w, r, toSystemJobData(rec))
}

func (h Handlers) adminCancelSystemJob(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ins, ok := h.jobInspector()
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	jobID := strings.TrimSpace(r.PathValue("jobId"))
	if jobID == "" {
		h.writeErr(w, r, http.StatusNotFound, "operations.invalid_input")
		return
	}
	rec, err := ins.CancelJob(r.Context(), jobID)
	ev := audit.Event{
		Action:  audit.Define("operations.system_job.cancel"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("system_job", jobID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		switch {
		case errors.Is(err, jobs.ErrJobNotFound):
			ev.Outcome = audit.Denied
			_ = audit.Emit(r.Context(), h.Audit, ev)
			h.writeErr(w, r, http.StatusNotFound, "operations.invalid_input")
		case errors.Is(err, jobs.ErrJobNotCancelable):
			ev.Outcome = audit.Denied
			_ = audit.Emit(r.Context(), h.Audit, ev)
			h.writeErr(w, r, http.StatusConflict, "operations.invalid_input")
		default:
			ev.Outcome = audit.WriteFailure(err)
			_ = audit.Emit(r.Context(), h.Audit, ev)
			h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		}
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, ev)
	h.Responder.OK(w, r, toSystemJobData(rec))
}

func (h Handlers) adminListSystemJobSchedules(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ins, ok := h.jobInspector()
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	rows, err := ins.ListSchedules(r.Context())
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	items := make([]SystemJobScheduleData, 0, len(rows))
	for _, row := range rows {
		items = append(items, toSystemScheduleData(row))
	}
	h.Responder.OK(w, r, items)
}

func (h Handlers) adminTriggerSystemJobSchedule(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ins, ok := h.jobInspector()
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	scheduleID := strings.TrimSpace(r.PathValue("scheduleId"))
	if scheduleID == "" {
		h.writeErr(w, r, http.StatusNotFound, "operations.invalid_input")
		return
	}
	jobID, err := ins.TriggerSchedule(r.Context(), scheduleID)
	ev := audit.Event{
		Action:  audit.Define("operations.system_job_schedule.trigger"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("system_job_schedule", scheduleID),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		switch {
		case errors.Is(err, jobs.ErrScheduleNotFound):
			ev.Outcome = audit.Denied
			_ = audit.Emit(r.Context(), h.Audit, ev)
			h.writeErr(w, r, http.StatusNotFound, "operations.invalid_input")
		case errors.Is(err, jobs.ErrDuplicateJob):
			ev.Outcome = audit.Denied
			_ = audit.Emit(r.Context(), h.Audit, ev)
			h.writeErr(w, r, http.StatusConflict, "operations.invalid_input")
		default:
			ev.Outcome = audit.WriteFailure(err)
			_ = audit.Emit(r.Context(), h.Audit, ev)
			h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		}
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, ev)
	h.Responder.Created(w, r, SystemTriggerScheduleData{
		ScheduleID: scheduleID,
		JobID:      jobID,
	})
}

// --- 5B. Transactional Outbox ---

func (h Handlers) adminListSystemOutbox(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.EventBusAdmin == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "operations.invalid_pagination", errs...)
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status != "" && !validOutboxStatus(status) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "operations.invalid_input")
		return
	}
	stats, err := h.EventBusAdmin.Stats(r.Context())
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	items, total, err := h.EventBusAdmin.ListOutbox(r.Context(), eventbus.OutboxFilter{
		Status:   status,
		Topic:    strings.TrimSpace(r.URL.Query().Get("topic")),
		Producer: strings.TrimSpace(r.URL.Query().Get("producer")),
		Page:     pg.Page,
		PageSize: pg.PageSize,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	h.Responder.OK(w, r, SystemOutboxListData{
		Stats: stats,
		Items: items,
	}, pageMeta(pg.Page, pg.PageSize, total))
}

func (h Handlers) adminReplaySystemOutbox(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.EventBusAdmin == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	var in SystemOutboxReplayRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	replayed, err := h.EventBusAdmin.ReplayDeadLetters(r.Context(), in.IDs, in.Topic, in.Limit)
	objKey := strings.TrimSpace(in.Topic)
	if objKey == "" {
		objKey = "dead_letter_batch"
	}
	ev := audit.Event{
		Action:  audit.Define("operations.system_outbox.replay"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("system_outbox", objKey),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		ev.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, ev)
	h.Responder.OK(w, r, SystemOutboxReplayData{Replayed: replayed})
}

// --- 5C. Online Consistency Maintenance (Inspect / Retention / Plan / Apply / Verify) ---

func (h Handlers) adminGetSystemMaintenance(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Maintenance == nil {
		h.Responder.OK(w, r, SystemMaintenanceCatalogData{
			Available: false,
			Catalog: maintenance.Catalog{
				Inspections: []string{},
				Repairs:     []string{},
				Reports:     []string{},
			},
		})
		return
	}
	h.Responder.OK(w, r, SystemMaintenanceCatalogData{
		Available: true,
		Catalog:   h.Maintenance.Catalog(),
	})
}

func (h Handlers) adminRunSystemMaintenance(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Maintenance == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	var in SystemMaintenanceRunRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	mode := strings.ToLower(strings.TrimSpace(in.Mode))
	targetID := strings.TrimSpace(in.TargetID)
	var (
		rep maintenance.Report
		err error
	)
	switch mode {
	case "inspect":
		rep, err = h.Maintenance.Inspect(r.Context(), targetID)
	case "retention":
		rep, err = h.Maintenance.Retention(r.Context(), targetID)
	case "plan", "apply", "verify":
		rep, err = h.Maintenance.RunRepairs(r.Context(), mode, targetID)
	default:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "operations.invalid_input")
		return
	}

	objName := mode
	if targetID != "" {
		objName = mode + ":" + targetID
	}
	ev := audit.Event{
		Action:  audit.Define("operations.system_maintenance.run"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("system_maintenance", objName),
		Outcome: audit.Succeeded,
	}
	if err != nil {
		switch {
		case errors.Is(err, maintenance.ErrUnknownTarget), errors.Is(err, maintenance.ErrInvalidMode):
			ev.Outcome = audit.Denied
			_ = audit.Emit(r.Context(), h.Audit, ev)
			h.writeErr(w, r, http.StatusUnprocessableEntity, "operations.invalid_input")
		case errors.Is(err, maintenance.ErrBusy):
			ev.Outcome = audit.Denied
			_ = audit.Emit(r.Context(), h.Audit, ev)
			h.writeErr(w, r, http.StatusConflict, "operations.invalid_input")
		default:
			ev.Outcome = audit.WriteFailure(err)
			_ = audit.Emit(r.Context(), h.Audit, ev)
			h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		}
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, ev)
	h.Responder.OK(w, r, rep)
}

// --- 5D. L1 HotCache Telemetry & Flush ---

func (h Handlers) adminGetSystemHotCache(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ins, ok := h.cacheInspector()
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	h.Responder.OK(w, r, ins.Stats())
}

func (h Handlers) adminFlushSystemHotCache(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ins, ok := h.cacheInspector()
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "operations.service_unavailable")
		return
	}
	var in SystemHotCacheFlushRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	ns := strings.TrimSpace(in.Namespace)
	if !in.FlushAll && ns == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "operations.invalid_input")
		return
	}
	objName := ns
	if in.FlushAll {
		objName = "all"
	}
	ev := audit.Event{
		Action:  audit.Define("operations.system_hotcache.flush"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("system_hotcache", objName),
		Outcome: audit.Succeeded,
	}
	if in.FlushAll {
		ins.FlushAll()
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.Responder.OK(w, r, SystemHotCacheFlushData{FlushedAll: true, Found: true})
		return
	}
	found := ins.FlushNamespace(ns)
	if !found {
		ev.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, ev)
		h.writeErr(w, r, http.StatusNotFound, "operations.invalid_input")
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, ev)
	h.Responder.OK(w, r, SystemHotCacheFlushData{FlushedAll: false, Namespace: ns, Found: true})
}
