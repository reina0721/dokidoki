package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/internal/analytics"
)

func (h Handlers) createSourceReplacement(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	videoRef := strings.TrimSpace(r.PathValue("videoRef"))
	if videoRef == "" {
		h.writeErr(w, r, http.StatusNotFound, "studio.not_found")
		return
	}
	if h.VideoResolver == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "studio.video_service_unavailable")
		return
	}
	resolved, found, err := h.VideoResolver.Resolve(r.Context(), videoRef)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "studio.video_service_unavailable")
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "studio.not_found")
		return
	}
	if resolved.AuthorAccountID != p.AccountID {
		h.writeErr(w, r, http.StatusForbidden, "studio.forbidden")
		return
	}
	var in CreateSourceReplacementRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if len(in.Parts) == 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
		return
	}
	parts := make([]api.PartSource, len(in.Parts))
	for i, pt := range in.Parts {
		parts[i] = api.PartSource{
			PartID:   pt.PartID,
			Title:    pt.Title,
			Link:     pt.Link,
			Duration: pt.Duration,
		}
	}
	created, err := h.Store.CreateSourceReplacement(r.Context(), api.CreateSourceReplacementInput{
		VideoUUID:       resolved.VideoUUID,
		VideoID:         resolved.VideoID,
		ShortCode:       resolved.ShortCode,
		AuthorAccountID: p.AccountID,
		AuthorUID:       p.UID,
		Parts:           parts,
		ChangeSummary:   in.Reason,
		Now:             h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.Created(w, r, toSourceReplacementDTO(created))
}

func (h Handlers) listVideoSourceReplacements(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	videoRef := strings.TrimSpace(r.PathValue("videoRef"))
	if videoRef == "" {
		h.writeErr(w, r, http.StatusNotFound, "studio.not_found")
		return
	}
	if h.VideoResolver == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "studio.video_service_unavailable")
		return
	}
	resolved, found, err := h.VideoResolver.Resolve(r.Context(), videoRef)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "studio.video_service_unavailable")
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "studio.not_found")
		return
	}
	if resolved.AuthorAccountID != p.AccountID {
		h.writeErr(w, r, http.StatusForbidden, "studio.forbidden")
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_pagination", errs...)
		return
	}
	rows, total, err := h.Store.ListVideoSourceReplacements(r.Context(), resolved.VideoUUID, p.AccountID, pg.Page, pg.PageSize)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	items := make([]SourceReplacementDTO, len(rows))
	for i, row := range rows {
		items[i] = toSourceReplacementDTO(row)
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

func (h Handlers) adminListSourceReplacements(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_pagination", errs...)
		return
	}
	rows, total, err := h.Store.ListAdminSourceReplacements(r.Context(), strings.TrimSpace(r.URL.Query().Get("status")), pg.Page, pg.PageSize)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	items := make([]SourceReplacementDTO, len(rows))
	for i, row := range rows {
		items[i] = toSourceReplacementDTO(row)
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

func (h Handlers) adminApproveSourceReplacement(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	repID := strings.TrimSpace(r.PathValue("replacementId"))
	if repID == "" {
		h.writeErr(w, r, http.StatusNotFound, "studio.not_found")
		return
	}
	if h.VideoStudio == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "studio.video_service_unavailable")
		return
	}
	var in ReviewDecisionRequest
	if !decodeOptionalBody(h, w, r, &in) {
		return
	}
	event := audit.Event{
		Action:  audit.Define("studio.source_replacement.approve"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("source_replacement", repID),
		Outcome: audit.Succeeded,
	}
	cur, err := h.Store.GetSourceReplacement(r.Context(), repID)
	if err != nil {
		event.Outcome = audit.Denied
		// Audit emission is non-fatal when lookup fails before state mutation.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeStoreErr(w, r, err)
		return
	}
	if cur.Status != api.ReplacementStatusPending {
		event.Outcome = audit.Denied
		// Audit emission is non-fatal for duplicate approval attempts.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "studio.invalid_state")
		return
	}
	now := h.nowMillis()
	videoID, swapErr := h.VideoStudio.ReplaceStreamSource(r.Context(), cur.VideoUUID, cur.Parts, now)
	if swapErr != nil {
		event.Outcome = audit.WriteFailure(swapErr)
		// Audit emission is non-fatal when video source swap fails.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "studio.video_service_unavailable")
		return
	}
	approved, err := h.Store.MarkSourceReplacementApproved(r.Context(), repID, p.AccountID, in.Note, videoID, now)
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		// Audit emission is non-fatal when replacement state persistence fails.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeStoreErr(w, r, err)
		return
	}
	// Audit emission is non-fatal after lossless replacement approval succeeds.
	_ = audit.Emit(r.Context(), h.Audit, event)
	h.Responder.OK(w, r, toSourceReplacementDTO(approved))
}

func (h Handlers) adminRejectSourceReplacement(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	repID := strings.TrimSpace(r.PathValue("replacementId"))
	if repID == "" {
		h.writeErr(w, r, http.StatusNotFound, "studio.not_found")
		return
	}
	var in ReviewDecisionRequest
	if !decodeOptionalBody(h, w, r, &in) {
		return
	}
	rejected, err := h.Store.MarkSourceReplacementRejected(r.Context(), repID, p.AccountID, in.Note, h.nowMillis())
	event := audit.Event{
		Action:  audit.Define("studio.source_replacement.reject"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("source_replacement", repID),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		// Audit emission is non-fatal after replacement rejection commits.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.Responder.OK(w, r, toSourceReplacementDTO(rejected))
	case errors.Is(err, api.ErrNotFound), errors.Is(err, api.ErrInvalidState):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal for denied rejection attempts.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeStoreErr(w, r, err)
	default:
		event.Outcome = audit.WriteFailure(err)
		// Audit emission is non-fatal on rejection persistence errors.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeStoreErr(w, r, err)
	}
}

func (h Handlers) createCoverExperiment(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	kind, ok := api.NormalizeDraftKind(r.PathValue("kind"))
	ref := strings.TrimSpace(r.PathValue("ref"))
	if !ok || ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
		return
	}
	var in CreateCoverExperimentRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	cfg := h.settings(r.Context())
	sampleSize := in.TargetSampleSize
	if sampleSize <= 0 {
		sampleSize = int64(cfg.DefaultExperimentSampleSize)
	}
	created, err := h.Store.CreateCoverExperiment(r.Context(), api.CreateCoverExperimentInput{
		AuthorAccountID:  p.AccountID,
		AuthorUID:        p.UID,
		WorkKind:         kind,
		WorkRef:          ref,
		VariantACoverKey: in.VariantACoverKey,
		VariantBCoverKey: in.VariantBCoverKey,
		TargetSampleSize: sampleSize,
		Now:              h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.Created(w, r, toCoverExperimentDTO(created))
}

func (h Handlers) listCoverExperiments(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	kind, ok := api.NormalizeDraftKind(r.PathValue("kind"))
	ref := strings.TrimSpace(r.PathValue("ref"))
	if !ok || ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
		return
	}
	rows, err := h.Store.ListCoverExperiments(r.Context(), p.AccountID, kind, ref)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	items := make([]CoverExperimentDTO, len(rows))
	for i, row := range rows {
		items[i] = toCoverExperimentDTO(row)
	}
	h.Responder.OK(w, r, items)
}

func (h Handlers) deleteCoverExperiments(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	kind, ok := api.NormalizeDraftKind(r.PathValue("kind"))
	ref := strings.TrimSpace(r.PathValue("ref"))
	if !ok || ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
		return
	}
	if _, err := h.Store.DeleteCoverExperiments(r.Context(), p.AccountID, kind, ref, h.nowMillis()); err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.NoContent(w, r)
}

func (h Handlers) assignCoverExperiment(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	expID := strings.TrimSpace(r.PathValue("experimentId"))
	if expID == "" {
		h.writeErr(w, r, http.StatusNotFound, "studio.not_found")
		return
	}
	var in AssignCoverRequest
	if !decodeOptionalBody(h, w, r, &in) {
		return
	}
	viewerKey := strings.TrimSpace(in.ViewerKey)
	if viewerKey == "" && viewer != nil {
		viewerKey = viewer.AccountID
	}
	if viewerKey == "" {
		viewerKey = strings.TrimSpace(r.RemoteAddr)
	}
	if viewerKey == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
		return
	}
	variant := analytics.AssignExperimentVariant(expID, viewerKey)
	exp, err := h.Store.RecordCoverExposure(r.Context(), expID, variant, h.nowMillis())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	coverKey := exp.VariantACoverKey
	exposures := exp.ExposuresA
	if variant == api.VariantB {
		coverKey = exp.VariantBCoverKey
		exposures = exp.ExposuresB
	}
	h.Responder.OK(w, r, CoverAssignmentDTO{
		ExperimentID: exp.ExperimentID,
		Variant:      variant,
		CoverKey:     coverKey,
		Exposures:    exposures,
	})
}

func (h Handlers) clickCoverExperiment(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	expID := strings.TrimSpace(r.PathValue("experimentId"))
	if expID == "" {
		h.writeErr(w, r, http.StatusNotFound, "studio.not_found")
		return
	}
	var in ClickCoverRequest
	if !decodeOptionalBody(h, w, r, &in) {
		return
	}
	variant := strings.ToUpper(strings.TrimSpace(in.Variant))
	if variant != api.VariantA && variant != api.VariantB {
		viewerKey := strings.TrimSpace(in.ViewerKey)
		if viewerKey == "" && viewer != nil {
			viewerKey = viewer.AccountID
		}
		if viewerKey == "" {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
			return
		}
		variant = analytics.AssignExperimentVariant(expID, viewerKey)
	}
	exp, err := h.Store.RecordCoverClick(r.Context(), expID, variant, h.nowMillis())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toCoverExperimentDTO(exp))
}

func (h Handlers) concludeCoverExperiment(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	expID := strings.TrimSpace(r.PathValue("experimentId"))
	if expID == "" {
		h.writeErr(w, r, http.StatusNotFound, "studio.not_found")
		return
	}
	cur, err := h.Store.GetCoverExperiment(r.Context(), expID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if cur.AuthorAccountID != p.AccountID {
		h.writeErr(w, r, http.StatusForbidden, "studio.forbidden")
		return
	}
	outcome := analytics.EvaluateExperiment(cur.ExposuresA, cur.ClicksA, cur.ExposuresB, cur.ClicksB)
	concluded, err := h.Store.ConcludeCoverExperiment(
		r.Context(),
		expID,
		p.AccountID,
		outcome.Winner,
		outcome.CTRA,
		outcome.CTRB,
		outcome.ZScore,
		outcome.Confidence,
		h.nowMillis(),
	)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toCoverExperimentDTO(concluded))
}

func (h Handlers) getWatermarkTemplate(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	tpl, err := h.Store.GetWatermarkTemplate(r.Context(), p.AccountID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, WatermarkTemplateDTO{
		Enabled:       tpl.Enabled,
		Position:      tpl.Position,
		Text:          tpl.Text,
		ImageAssetKey: tpl.ImageAssetKey,
		Opacity:       tpl.Opacity,
		Scale:         tpl.Scale,
		UpdatedAt:     formatMillis(tpl.UpdatedAt),
	})
}

func (h Handlers) putWatermarkTemplate(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in WatermarkTemplateDTO
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	pos, ok := api.NormalizeWatermarkPosition(in.Position)
	if !ok || in.Opacity < 0.1 || in.Opacity > 1.0 || in.Scale < 0.1 || in.Scale > 2.0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
		return
	}
	saved, err := h.Store.UpsertWatermarkTemplate(r.Context(), api.WatermarkTemplate{
		AuthorAccountID: p.AccountID,
		Enabled:         in.Enabled,
		Position:        pos,
		Text:            in.Text,
		ImageAssetKey:   in.ImageAssetKey,
		Opacity:         in.Opacity,
		Scale:           in.Scale,
		UpdatedAt:       h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, WatermarkTemplateDTO{
		Enabled:       saved.Enabled,
		Position:      saved.Position,
		Text:          saved.Text,
		ImageAssetKey: saved.ImageAssetKey,
		Opacity:       saved.Opacity,
		Scale:         saved.Scale,
		UpdatedAt:     formatMillis(saved.UpdatedAt),
	})
}

func (h Handlers) createWatermarkUploadSession(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.PurposeUpload == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "studio.upload_unavailable")
		return
	}
	var in WatermarkUploadSessionRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	ct := strings.TrimSpace(in.ContentType)
	if ct == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
		return
	}
	maxBytes := in.MaxBytes
	if maxBytes <= 0 {
		maxBytes = defaultWatermarkMaxBytes
	}
	if maxBytes > hardWatermarkMaxBytes {
		maxBytes = hardWatermarkMaxBytes
	}
	grant, err := h.PurposeUpload.SignDirectUpload(r.Context(), strconv.FormatInt(p.UID, 10), "watermark-image", ct, maxBytes)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "studio.upload_unavailable")
		return
	}
	h.Responder.Created(w, r, DirectUploadSessionDTO{
		AssetKey:  grant.AssetKey,
		UploadURL: grant.UploadURL,
		Method:    grant.Method,
		Headers:   grant.Headers,
		ExpiresAt: formatMillis(grant.ExpiresAt),
	})
}

func (h Handlers) batchUpdateWorks(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()
	if h.VideoStudio == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "studio.video_service_unavailable")
		return
	}
	var in BatchWorksRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if len(in.VideoUUIDs) == 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
		return
	}
	cfg := h.settings(r.Context())
	if len(in.VideoUUIDs) > cfg.BatchMaxItems {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.limit_exceeded")
		return
	}
	updatedCount, err := h.VideoStudio.BatchUpdate(r.Context(), p.AccountID, in.VideoUUIDs, api.BatchVideoPatch{
		AddTags:      in.AddTags,
		RemoveTags:   in.RemoveTags,
		Partition:    in.Partition,
		SubPartition: in.SubPartition,
		Visibility:   in.Visibility,
	}, h.nowMillis())
	if err != nil {
		switch {
		case strings.Contains(strings.ToLower(err.Error()), "forbidden"):
			h.writeErr(w, r, http.StatusForbidden, "studio.forbidden")
		case strings.Contains(strings.ToLower(err.Error()), "not found"):
			h.writeErr(w, r, http.StatusNotFound, "studio.not_found")
		case strings.Contains(strings.ToLower(err.Error()), "invalid"):
			h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
		default:
			h.writeErr(w, r, http.StatusServiceUnavailable, "studio.video_service_unavailable")
		}
		return
	}
	h.Responder.OK(w, r, BatchWorksResultDTO{UpdatedCount: updatedCount})
}
