package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/internal/analytics"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/internal/worker"
)

func (h Handlers) getAnalyticsOverview(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	normRange, days, ok := api.NormalizeRange(r.URL.Query().Get("range"), api.Range7d)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_range")
		return
	}
	now := clock.Now(h.Clock).UTC()
	curStart, curEnd, prevStart, prevEnd := analytics.DateWindow(now, days)
	curRows, err := h.Store.ListDailyMetrics(r.Context(), p.AccountID, curStart, curEnd)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	prevRows, err := h.Store.ListDailyMetrics(r.Context(), p.AccountID, prevStart, prevEnd)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	ov := analytics.BuildOverview(normRange, days, curStart, curEnd, curRows, prevRows, p.AccountID)
	h.Responder.OK(w, r, toAnalyticsOverviewDTO(ov))
}

func (h Handlers) ingestAnalyticsEvents(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in AnalyticsEventRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if err := h.Store.IngestAnalyticsEvent(r.Context(), api.AnalyticsEventInput{
		AuthorAccountID: p.AccountID,
		Date:            in.Date,
		WorkKind:        in.WorkKind,
		WorkRef:         in.WorkRef,
		NewFollowers:    in.NewFollowers,
		Unfollowers:     in.Unfollowers,
		Impressions:     in.Impressions,
		Views:           in.Views,
		Reads:           in.Reads,
		Likes:           in.Likes,
		Coins:           in.Coins,
		Favorites:       in.Favorites,
		Reposts:         in.Reposts,
		Comments:        in.Comments,
		TrafficSource:   in.TrafficSource,
		Device:          in.Device,
		ActiveHour:      in.ActiveHour,
		IsReturning:     in.IsReturning,
		InterestTags:    in.InterestTags,
		RetentionBucket: in.RetentionBucket,
		WatchClicked:    in.WatchClicked,
		Now:             h.nowMillis(),
	}); err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.NoContent(w, r)
}

func (h Handlers) getWorkFunnel(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	kind, ok := api.NormalizeDraftKind(r.PathValue("kind"))
	ref := strings.TrimSpace(r.PathValue("ref"))
	if !ok || ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
		return
	}
	raw, err := h.Store.GetWorkFunnel(r.Context(), p.AccountID, kind, ref)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toWorkFunnelDTO(analytics.BuildFunnelSummary(raw)))
}

func (h Handlers) recordWorkTelemetry(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	kind, ok := api.NormalizeDraftKind(r.PathValue("kind"))
	ref := strings.TrimSpace(r.PathValue("ref"))
	if !ok || ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
		return
	}
	var in WorkTelemetryRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	authorID := strings.TrimSpace(in.AuthorAccountID)
	if authorID == "" && kind == api.DraftKindVideo && h.VideoResolver != nil {
		if resolved, found, err := h.VideoResolver.Resolve(r.Context(), ref); err == nil && found {
			authorID = resolved.AuthorAccountID
		}
	}
	if authorID == "" && viewer != nil {
		authorID = viewer.AccountID
	}
	if authorID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
		return
	}
	saved, err := h.Store.RecordWorkTelemetry(r.Context(), api.WorkTelemetryInput{
		AuthorAccountID: authorID,
		WorkKind:        kind,
		WorkRef:         ref,
		Impressions:     in.Impressions,
		Clicks:          in.Clicks,
		RetentionBucket: in.RetentionBucket,
		TrafficSource:   in.TrafficSource,
		Now:             h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toWorkFunnelDTO(analytics.BuildFunnelSummary(saved)))
}

func (h Handlers) getAudienceDemographics(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	normRange, days, ok := api.NormalizeRange(r.URL.Query().Get("range"), api.Range30d)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_range")
		return
	}
	now := clock.Now(h.Clock).UTC()
	curStart, curEnd, _, _ := analytics.DateWindow(now, days)
	rows, err := h.Store.ListAudienceProfiles(r.Context(), p.AccountID, curStart, curEnd)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	agg := analytics.AggregateAudience(normRange, days, curStart, curEnd, rows, 20)
	h.Responder.OK(w, r, toAudienceDemographicsDTO(agg))
}

func (h Handlers) createReportExport(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()
	var in CreateReportExportRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	format := strings.ToLower(strings.TrimSpace(in.Format))
	if format != api.ExportFormatCSV && format != api.ExportFormatPDF {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
		return
	}
	normRange, _, ok := api.NormalizeRange(in.Range, api.Range30d)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_range")
		return
	}
	now := h.nowMillis()
	rec, err := h.Store.CreateReportExport(r.Context(), p.AccountID, format, normRange, now)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if h.Jobs != nil {
		rawPayload, mErr := json.Marshal(worker.ExportJobPayload{ExportID: rec.ExportID})
		if mErr == nil {
			jobID, jErr := h.Jobs.Enqueue(r.Context(), jobs.Request{
				Queue:       jobs.QueueHeavy,
				Kind:        api.JobKindExportReport,
				DedupeKey:   "studio-export:" + rec.ExportID,
				Payload:     rawPayload,
				MaxAttempts: 3,
			})
			if jErr == nil && jobID != "" {
				_ = h.Store.SetReportExportJob(r.Context(), rec.ExportID, jobID, now)
				rec.JobID = jobID
			}
		}
	}
	h.Responder.Created(w, r, toReportExportDTO(rec, "", ""))
}

func (h Handlers) listReportExports(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_pagination", errs...)
		return
	}
	rows, total, err := h.Store.ListReportExports(r.Context(), p.AccountID, pg.Page, pg.PageSize)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	items := make([]ReportExportDTO, len(rows))
	for i, row := range rows {
		items[i] = toReportExportDTO(row, "", "")
	}
	h.Responder.OK(w, r, items, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pg.Page,
			PageSize: pg.PageSize,
			Total:    total,
			HasMore:  int64(pg.Page*pg.PageSize) < total,
		},
	})
}

func (h Handlers) getReportExport(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	exportID := strings.TrimSpace(r.PathValue("exportId"))
	if exportID == "" {
		h.writeErr(w, r, http.StatusNotFound, "studio.not_found")
		return
	}
	rec, err := h.Store.GetReportExport(r.Context(), exportID, p.AccountID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	var downloadURL, expiresAt string
	if rec.Status == api.ExportStatusCompleted && rec.ObjectKey != "" && h.Objects != nil {
		cfg := h.settings(r.Context())
		grant, pErr := h.Objects.PresignGet(r.Context(), objectstore.PresignInput{
			Key:         rec.ObjectKey,
			Expires:     time.Duration(cfg.ExportDownloadTTLMinutes) * time.Minute,
			ContentType: rec.ContentType,
		})
		if pErr == nil {
			downloadURL = grant.URL
			if !grant.ExpiresAt.IsZero() {
				expiresAt = grant.ExpiresAt.UTC().Format(time.RFC3339)
			}
		}
	}
	h.Responder.OK(w, r, toReportExportDTO(rec, downloadURL, expiresAt))
}
