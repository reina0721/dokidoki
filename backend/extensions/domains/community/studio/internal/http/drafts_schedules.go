package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
)

func (h Handlers) listDrafts(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_pagination", errs...)
		return
	}
	q := r.URL.Query()
	kind := strings.TrimSpace(q.Get("kind"))
	if kind != "" && kind != "all" {
		if _, ok := api.NormalizeDraftKind(kind); !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
			return
		}
	}
	rows, total, err := h.Store.ListDrafts(r.Context(), p.AccountID, kind, strings.TrimSpace(q.Get("status")), pg.Page, pg.PageSize)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	items := make([]DraftDTO, len(rows))
	for i, d := range rows {
		items[i] = toDraftDTO(d)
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

func (h Handlers) createDraft(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()
	var in SaveDraftRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	kind, ok := api.NormalizeDraftKind(in.Kind)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
		return
	}
	cfg := h.settings(r.Context())
	saved, err := h.Store.CreateDraft(r.Context(), api.SaveDraftInput{
		AuthorAccountID: p.AccountID,
		AuthorUID:       p.UID,
		Kind:            kind,
		Title:           in.Title,
		Summary:         in.Summary,
		Body:            in.Body,
		CoverAssetKey:   in.CoverAssetKey,
		Partition:       in.Partition,
		SubPartition:    in.SubPartition,
		Visibility:      in.Visibility,
		Tags:            in.Tags,
		MediaKeys:       in.MediaKeys,
		Metadata:        in.Metadata,
		ChangeNote:      in.ChangeNote,
		MaxVersions:     cfg.MaxDraftVersions,
		Now:             h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.Created(w, r, toDraftDTO(saved))
}

func (h Handlers) getDraft(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	draftID := strings.TrimSpace(r.PathValue("draftId"))
	if draftID == "" {
		h.writeErr(w, r, http.StatusNotFound, "studio.not_found")
		return
	}
	d, err := h.Store.GetDraft(r.Context(), draftID, p.AccountID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toDraftDTO(d))
}

func (h Handlers) updateDraft(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	draftID := strings.TrimSpace(r.PathValue("draftId"))
	if draftID == "" {
		h.writeErr(w, r, http.StatusNotFound, "studio.not_found")
		return
	}
	var in SaveDraftRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	cfg := h.settings(r.Context())
	saved, err := h.Store.UpdateDraft(r.Context(), api.SaveDraftInput{
		DraftID:         draftID,
		AuthorAccountID: p.AccountID,
		AuthorUID:       p.UID,
		Kind:            in.Kind,
		Title:           in.Title,
		Summary:         in.Summary,
		Body:            in.Body,
		CoverAssetKey:   in.CoverAssetKey,
		Partition:       in.Partition,
		SubPartition:    in.SubPartition,
		Visibility:      in.Visibility,
		Tags:            in.Tags,
		MediaKeys:       in.MediaKeys,
		Metadata:        in.Metadata,
		ChangeNote:      in.ChangeNote,
		MaxVersions:     cfg.MaxDraftVersions,
		Now:             h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toDraftDTO(saved))
}

func (h Handlers) deleteDraft(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	draftID := strings.TrimSpace(r.PathValue("draftId"))
	if draftID == "" {
		h.writeErr(w, r, http.StatusNotFound, "studio.not_found")
		return
	}
	if err := h.Store.DeleteDraft(r.Context(), draftID, p.AccountID); err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.NoContent(w, r)
}

func (h Handlers) listDraftVersions(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	draftID := strings.TrimSpace(r.PathValue("draftId"))
	if draftID == "" {
		h.writeErr(w, r, http.StatusNotFound, "studio.not_found")
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_pagination", errs...)
		return
	}
	rows, total, err := h.Store.ListDraftVersions(r.Context(), draftID, p.AccountID, pg.Page, pg.PageSize)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	items := make([]DraftVersionDTO, len(rows))
	for i, v := range rows {
		items[i] = toDraftVersionDTO(v)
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

func (h Handlers) rollbackDraft(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	draftID := strings.TrimSpace(r.PathValue("draftId"))
	if draftID == "" {
		h.writeErr(w, r, http.StatusNotFound, "studio.not_found")
		return
	}
	var in RollbackDraftRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if in.Version < 1 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
		return
	}
	cfg := h.settings(r.Context())
	restored, err := h.Store.RollbackDraft(r.Context(), draftID, p.AccountID, in.Version, cfg.MaxDraftVersions, h.nowMillis())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toDraftDTO(restored))
}

func (h Handlers) listSchedules(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_pagination", errs...)
		return
	}
	rows, total, err := h.Store.ListSchedules(r.Context(), p.AccountID, strings.TrimSpace(r.URL.Query().Get("status")), pg.Page, pg.PageSize)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	items := make([]ScheduleDTO, len(rows))
	for i, s := range rows {
		items[i] = toScheduleDTO(s)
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

func (h Handlers) createSchedule(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()
	var in CreateScheduleRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	kind, ok := api.NormalizeDraftKind(in.Kind)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
		return
	}
	schedMs, ok := parseTimestampMillis(in.ScheduledAt)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
		return
	}
	now := h.nowMillis()
	schedAt := truncateToMinuteMillis(schedMs)
	if schedAt < truncateToMinuteMillis(now) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
		return
	}
	var payload []byte
	if len(in.Payload) > 0 {
		raw, err := json.Marshal(in.Payload)
		if err != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
			return
		}
		payload = raw
	}
	created, err := h.Store.CreateSchedule(r.Context(), api.CreateScheduleInput{
		AuthorAccountID: p.AccountID,
		AuthorUID:       p.UID,
		Kind:            kind,
		TargetID:        in.TargetID,
		DraftID:         in.DraftID,
		Title:           in.Title,
		ScheduledAt:     schedAt,
		Payload:         payload,
		Now:             now,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.Created(w, r, toScheduleDTO(created))
}

func (h Handlers) updateSchedule(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	scheduleID := strings.TrimSpace(r.PathValue("scheduleId"))
	if scheduleID == "" {
		h.writeErr(w, r, http.StatusNotFound, "studio.not_found")
		return
	}
	var in UpdateScheduleRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	now := h.nowMillis()
	upd := api.UpdateScheduleInput{
		ScheduleID:      scheduleID,
		AuthorAccountID: p.AccountID,
		Title:           in.Title,
		Now:             now,
	}
	if in.ScheduledAt != nil {
		ms, ok := parseTimestampMillis(*in.ScheduledAt)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
			return
		}
		trunc := truncateToMinuteMillis(ms)
		if trunc < truncateToMinuteMillis(now) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
			return
		}
		upd.ScheduledAt = &trunc
	}
	if in.Payload != nil {
		raw, err := json.Marshal(in.Payload)
		if err != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
			return
		}
		upd.Payload = raw
		upd.HasPayload = true
	}
	saved, err := h.Store.UpdateSchedule(r.Context(), upd)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toScheduleDTO(saved))
}

func (h Handlers) deleteSchedule(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	scheduleID := strings.TrimSpace(r.PathValue("scheduleId"))
	if scheduleID == "" {
		h.writeErr(w, r, http.StatusNotFound, "studio.not_found")
		return
	}
	if err := h.Store.DeleteSchedule(r.Context(), scheduleID, p.AccountID, h.nowMillis()); err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.NoContent(w, r)
}
