package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/internal/fingerprint"
)

func (h Handlers) getCopyrightDeclaration(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	kind, ok := api.NormalizeDraftKind(r.PathValue("kind"))
	ref := strings.TrimSpace(r.PathValue("ref"))
	if !ok || ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
		return
	}
	decl, found, err := h.Store.GetCopyrightDeclaration(r.Context(), kind, ref)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "studio.not_found")
		return
	}
	h.Responder.OK(w, r, CopyrightDeclarationDTO{
		WorkKind:     decl.WorkKind,
		WorkRef:      decl.WorkRef,
		Declaration:  decl.Declaration,
		CCLicense:    decl.CCLicense,
		SourceAuthor: decl.SourceAuthor,
		SourceURL:    decl.SourceURL,
		UpdatedAt:    formatMillis(decl.UpdatedAt),
	})
}

func (h Handlers) putCopyrightDeclaration(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	kind, ok := api.NormalizeDraftKind(r.PathValue("kind"))
	ref := strings.TrimSpace(r.PathValue("ref"))
	if !ok || ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
		return
	}
	var in UpsertCopyrightRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	declKind, ok := api.NormalizeCopyrightDeclaration(in.Declaration)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
		return
	}
	cc, ok := api.NormalizeCCLicense(in.CCLicense)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
		return
	}
	saved, err := h.Store.UpsertCopyrightDeclaration(r.Context(), api.CopyrightDeclaration{
		AuthorAccountID: p.AccountID,
		WorkKind:        kind,
		WorkRef:         ref,
		Declaration:     declKind,
		CCLicense:       cc,
		SourceAuthor:    in.SourceAuthor,
		SourceURL:       in.SourceURL,
		UpdatedAt:       h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, CopyrightDeclarationDTO{
		WorkKind:     saved.WorkKind,
		WorkRef:      saved.WorkRef,
		Declaration:  saved.Declaration,
		CCLicense:    saved.CCLicense,
		SourceAuthor: saved.SourceAuthor,
		SourceURL:    saved.SourceURL,
		UpdatedAt:    formatMillis(saved.UpdatedAt),
	})
}

func (h Handlers) checkFingerprint(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in FingerprintCheckRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	kind, ok := api.NormalizeDraftKind(in.WorkKind)
	ref := strings.TrimSpace(in.WorkRef)
	if !ok || ref == "" || (len(in.KeyframeHashes) == 0 && len(in.AudioSignature) == 0) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_fingerprint")
		return
	}
	canonHashes, err := fingerprint.NormalizeHashes(in.KeyframeHashes)
	if err != nil {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_fingerprint")
		return
	}
	now := h.nowMillis()
	rec, err := h.Store.UpsertFingerprint(r.Context(), api.FingerprintRecord{
		AuthorAccountID: p.AccountID,
		WorkKind:        kind,
		WorkRef:         ref,
		KeyframeHashes:  canonHashes,
		AudioSignature:  in.AudioSignature,
		UpdatedAt:       now,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}

	candidates, err := h.Store.ListOtherFingerprints(r.Context(), kind, ref, 500)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	cfg := h.settings(r.Context())
	alerts := make([]CollisionAlertDTO, 0)
	for _, cand := range candidates {
		matched, minHamming, audioSim := fingerprint.EvaluateCollision(
			canonHashes, in.AudioSignature,
			cand.KeyframeHashes, cand.AudioSignature,
			cfg.FingerprintMaxHamming,
		)
		if !matched {
			continue
		}
		alert, aErr := h.Store.CreateCollisionAlert(r.Context(), api.CollisionAlert{
			OwnerAccountID:         p.AccountID,
			SourceWorkKind:         kind,
			SourceWorkRef:          ref,
			MatchedWorkKind:        cand.WorkKind,
			MatchedWorkRef:         cand.WorkRef,
			MatchedAuthorAccountID: cand.AuthorAccountID,
			MinHammingDistance:     minHamming,
			AudioSimilarity:        audioSim,
			Status:                 api.AlertStatusOpen,
			CreatedAt:              now,
		})
		if aErr != nil {
			h.writeStoreErr(w, r, aErr)
			return
		}
		alerts = append(alerts, toCollisionAlertDTO(alert))
	}
	if canonHashes == nil {
		canonHashes = []string{}
	}
	h.Responder.OK(w, r, FingerprintCheckResultDTO{
		FingerprintID:  rec.FingerprintID,
		WorkKind:       rec.WorkKind,
		WorkRef:        rec.WorkRef,
		KeyframeHashes: canonHashes,
		CollisionFound: len(alerts) > 0,
		Alerts:         alerts,
	})
}

func (h Handlers) listCollisionAlerts(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_pagination", errs...)
		return
	}
	rows, total, err := h.Store.ListCollisionAlerts(r.Context(), p.AccountID, pg.Page, pg.PageSize)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	items := make([]CollisionAlertDTO, len(rows))
	for i, row := range rows {
		items[i] = toCollisionAlertDTO(row)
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

func (h Handlers) createDMCAClaim(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID)
	if !ok {
		return
	}
	defer release()
	var in CreateDMCAClaimRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	kind, ok := api.NormalizeDraftKind(in.TargetWorkKind)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_input")
		return
	}
	created, err := h.Store.CreateDMCAClaim(r.Context(), api.CreateDMCAClaimInput{
		ClaimantAccountID:     p.AccountID,
		ClaimantUID:           p.UID,
		ClaimantName:          in.ClaimantName,
		ClaimantContact:       in.ClaimantContact,
		TargetWorkKind:        kind,
		TargetWorkRef:         in.TargetWorkRef,
		TargetAuthorAccountID: in.TargetAuthorAccountID,
		ClaimBasis:            in.ClaimBasis,
		EvidenceSnapshot:      in.EvidenceSnapshot,
		AttachmentKeys:        in.AttachmentKeys,
		Now:                   h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.Created(w, r, toDMCAClaimDTO(created))
}

func (h Handlers) listMyDMCAClaims(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_pagination", errs...)
		return
	}
	rows, total, err := h.Store.ListMyDMCAClaims(r.Context(), p.AccountID, pg.Page, pg.PageSize)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	items := make([]DMCAClaimDTO, len(rows))
	for i, row := range rows {
		items[i] = toDMCAClaimDTO(row)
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

func (h Handlers) adminListDMCAClaims(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_pagination", errs...)
		return
	}
	rows, total, err := h.Store.ListAdminDMCAClaims(r.Context(), strings.TrimSpace(r.URL.Query().Get("status")), pg.Page, pg.PageSize)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	items := make([]DMCAClaimDTO, len(rows))
	for i, row := range rows {
		items[i] = toDMCAClaimDTO(row)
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

func (h Handlers) adminResolveDMCAClaim(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	claimID := strings.TrimSpace(r.PathValue("claimId"))
	if claimID == "" {
		h.writeErr(w, r, http.StatusNotFound, "studio.not_found")
		return
	}
	var in ResolveDMCAClaimRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	resolved, err := h.Store.ResolveDMCAClaim(r.Context(), claimID, in.Status, in.Note, p.AccountID, h.nowMillis())
	event := audit.Event{
		Action:  audit.Define("studio.dmca.resolve"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("dmca_claim", claimID),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		// Reconcile target work visibility on DMCA takedown or restoration via narrow video studio port.
		if resolved.TargetWorkKind == api.DraftKindVideo && h.VideoStudio != nil {
			if dmcaLinker, ok := h.VideoStudio.(videoDMCALinker); ok {
				switch resolved.Status {
				case api.DMCAStatusUpheld, api.DMCAStatusUpheldFinal:
					_ = dmcaLinker.SetDMCAStatus(r.Context(), resolved.TargetWorkRef, true, resolved.ResolutionNote, p.AccountID, h.nowMillis())
				case api.DMCAStatusRestored:
					_ = dmcaLinker.SetDMCAStatus(r.Context(), resolved.TargetWorkRef, false, resolved.ResolutionNote, p.AccountID, h.nowMillis())
				}
			}
		}
		// Audit emission is non-fatal after DMCA claim resolution commits.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.Responder.OK(w, r, toDMCAClaimDTO(resolved))
	case errors.Is(err, api.ErrNotFound), errors.Is(err, api.ErrInvalidInput), errors.Is(err, api.ErrInvalidState):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal for denied DMCA resolution attempts.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeStoreErr(w, r, err)
	default:
		event.Outcome = audit.WriteFailure(err)
		// Audit emission is non-fatal on DMCA persistence errors.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeStoreErr(w, r, err)
	}
}

type videoDMCALinker interface {
	SetDMCAStatus(ctx context.Context, videoRef string, takedown bool, reason, actorID string, now int64) error
}

type adminCollisionAlertStore interface {
	ListAdminCollisionAlerts(ctx context.Context, status string, page, pageSize int) ([]api.CollisionAlert, int64, error)
	UpdateCollisionAlertStatus(ctx context.Context, alertID, status string) (api.CollisionAlert, error)
}

func (h Handlers) adminListCollisionAlerts(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	as, ok := h.Store.(adminCollisionAlertStore)
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "studio.service_unavailable")
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "studio.invalid_pagination", errs...)
		return
	}
	rows, total, err := as.ListAdminCollisionAlerts(r.Context(), strings.TrimSpace(r.URL.Query().Get("status")), pg.Page, pg.PageSize)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	items := make([]CollisionAlertDTO, len(rows))
	for i, row := range rows {
		items[i] = toCollisionAlertDTO(row)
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

func (h Handlers) adminUpdateCollisionAlert(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	as, ok := h.Store.(adminCollisionAlertStore)
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "studio.service_unavailable")
		return
	}
	alertID := strings.TrimSpace(r.PathValue("alertId"))
	if alertID == "" {
		h.writeErr(w, r, http.StatusNotFound, "studio.not_found")
		return
	}
	var in UpdateCollisionAlertRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	updated, err := as.UpdateCollisionAlertStatus(r.Context(), alertID, in.Status)
	event := audit.Event{
		Action:  audit.Define("studio.copyright_alert.update"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("collision_alert", alertID),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.Responder.OK(w, r, toCollisionAlertDTO(updated))
	case errors.Is(err, api.ErrNotFound), errors.Is(err, api.ErrInvalidInput):
		event.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeStoreErr(w, r, err)
	default:
		event.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeStoreErr(w, r, err)
	}
}
