package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/api"
)

func toAPIChapters(in []CourseChapterRequest) []api.CourseChapter {
	out := make([]api.CourseChapter, len(in))
	for i, c := range in {
		out[i] = api.CourseChapter{
			ChapterID:       c.ChapterID,
			Title:           c.Title,
			TargetKind:      c.TargetKind,
			TargetID:        c.TargetID,
			SortOrder:       c.SortOrder,
			IsTrialPreview:  c.IsTrialPreview,
			DurationSeconds: c.DurationSeconds,
		}
	}
	return out
}

func (h Handlers) createPaidOffering(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var req CreatePaidOfferingRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	created, err := h.Store.CreatePaidOffering(r.Context(), api.CreatePaidOfferingInput{
		CreatorAccountID: p.AccountID,
		CreatorUID:       p.UID,
		Kind:             req.Kind,
		Title:            req.Title,
		Summary:          req.Summary,
		CoverKey:         req.CoverKey,
		PriceCents:       req.PriceCents,
		VIPPriceCents:    req.VIPPriceCents,
		Currency:         req.Currency,
		Status:           req.Status,
		Chapters:         toAPIChapters(req.Chapters),
		Now:              h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.Created(w, r, toPaidOfferingData(created, false, true, false))
}

func (h Handlers) listCreatorPaidOfferings(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, ok := h.parsePage(w, r)
	if !ok {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	rows, total, err := h.Store.ListPaidOfferings(r.Context(), api.ListPaidOfferingsQuery{
		CreatorAccountID: p.AccountID,
		Kind:             r.URL.Query().Get("kind"),
		Status:           r.URL.Query().Get("status"),
		Page:             pg.Page,
		PageSize:         pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	out := make([]PaidOfferingData, len(rows))
	for i, o := range rows {
		out[i] = toPaidOfferingData(o, false, true, false)
	}
	h.Responder.OK(w, r, out, pageMeta(pg, total))
}

func (h Handlers) updatePaidOffering(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	offeringID := r.PathValue("offeringId")
	var req UpdatePaidOfferingRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	updIn := api.UpdatePaidOfferingInput{
		OfferingID:       offeringID,
		CreatorAccountID: p.AccountID,
		Title:            req.Title,
		Summary:          req.Summary,
		CoverKey:         req.CoverKey,
		PriceCents:       req.PriceCents,
		VIPPriceCents:    req.VIPPriceCents,
		Currency:         req.Currency,
		Status:           req.Status,
		Now:              h.nowMillis(),
	}
	if req.Chapters != nil {
		updIn.ChaptersSet = true
		updIn.Chapters = toAPIChapters(*req.Chapters)
	}
	updated, err := h.Store.UpdatePaidOffering(r.Context(), updIn)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toPaidOfferingData(updated, false, true, false))
}

func (h Handlers) deletePaidOffering(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	offeringID := r.PathValue("offeringId")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	deleted, archived, err := h.Store.DeletePaidOffering(r.Context(), p.AccountID, offeringID, h.nowMillis())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, DeleteOutcomeData{Deleted: deleted, Archived: archived})
}

func (h Handlers) listPublicPaidOfferings(w http.ResponseWriter, r *http.Request, p *access.Principal) {
	pg, ok := h.parsePage(w, r)
	if !ok {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	var creatorAccountID string
	if rawUID := strings.TrimSpace(r.URL.Query().Get("creatorUid")); rawUID != "" {
		uid, err := strconv.ParseInt(rawUID, 10, 64)
		if err != nil || uid <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "storefront.invalid_uid")
			return
		}
		acct, found := h.resolveAccountByUID(w, r, uid)
		if !found {
			return
		}
		creatorAccountID = acct.AccountID
	}

	rows, total, err := h.Store.ListPaidOfferings(r.Context(), api.ListPaidOfferingsQuery{
		CreatorAccountID: creatorAccountID,
		Kind:             r.URL.Query().Get("kind"),
		Status:           api.OfferingStatusPublished,
		Page:             pg.Page,
		PageSize:         pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	isVIP := h.viewerIsVIP(r, p)
	out := make([]PaidOfferingData, len(rows))
	for i, o := range rows {
		owned := false
		isCreator := p != nil && p.AccountID == o.CreatorAccountID
		if p != nil && !isCreator {
			owned, _ = h.Store.HasPaidOfferingAccess(r.Context(), p.AccountID, o.OfferingID)
		}
		out[i] = toPaidOfferingData(o, owned, isCreator, isVIP)
	}
	h.Responder.OK(w, r, out, pageMeta(pg, total))
}

func (h Handlers) getPaidOffering(w http.ResponseWriter, r *http.Request, p *access.Principal) {
	offeringID := r.PathValue("offeringId")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	off, found, err := h.Store.GetPaidOffering(r.Context(), offeringID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "storefront.offering_not_found")
		return
	}
	isCreator := p != nil && p.AccountID == off.CreatorAccountID
	owned := false
	if p != nil && !isCreator {
		owned, _ = h.Store.HasPaidOfferingAccess(r.Context(), p.AccountID, off.OfferingID)
	}
	if off.Status != api.OfferingStatusPublished && !isCreator && !owned {
		h.writeErr(w, r, http.StatusNotFound, "storefront.offering_not_found")
		return
	}
	isVIP := h.viewerIsVIP(r, p)
	h.Responder.OK(w, r, toPaidOfferingData(off, owned, isCreator, isVIP))
}

func (h Handlers) purchasePaidOffering(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	offeringID := r.PathValue("offeringId")
	var req PurchasePaidOfferingRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !h.Responder.Decode(w, r, &req) {
			return
		}
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	outcome, err := h.Store.PurchasePaidOffering(r.Context(), api.PurchasePaidOfferingInput{
		BuyerAccountID: p.AccountID,
		OfferingID:     offeringID,
		CouponID:       req.CouponID,
		IdempotencyKey: req.IdempotencyKey,
		Now:            h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditPaidPurchase,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("paid_offering", outcome.Purchase.OfferingID),
		Outcome: audit.Succeeded,
	})
	data := PurchasePaidOfferingData{
		Purchase:   toPaidPurchaseData(outcome.Purchase),
		Offering:   toPaidOfferingData(outcome.Offering, true, false, outcome.Purchase.VIPDiscountApplied),
		Idempotent: outcome.Idempotent,
	}
	if outcome.Idempotent {
		h.Responder.OK(w, r, data)
		return
	}
	h.Responder.Created(w, r, data)
}

func (h Handlers) listMyPaidOfferings(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, ok := h.parsePage(w, r)
	if !ok {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	views, total, err := h.Store.ListPurchasedOfferings(r.Context(), p.AccountID, pg.Page, pg.PageSize)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	isVIP := h.viewerIsVIP(r, &p)
	out := make([]PurchasedOfferingItemData, len(views))
	for i, v := range views {
		item := PurchasedOfferingItemData{
			Purchase: toPaidPurchaseData(v.Purchase),
			Offering: toPaidOfferingData(v.Offering, true, false, isVIP),
		}
		if v.Progress != nil {
			pr := toCourseProgressData(*v.Progress)
			item.Progress = &pr
		}
		out[i] = item
	}
	h.Responder.OK(w, r, out, pageMeta(pg, total))
}

func (h Handlers) updateCourseProgress(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	offeringID := r.PathValue("offeringId")
	var req UpdateCourseProgressRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	progress, err := h.Store.UpdateCourseProgress(r.Context(), api.UpdateCourseProgressInput{
		AccountID:       p.AccountID,
		OfferingID:      offeringID,
		ChapterID:       req.ChapterID,
		PositionSeconds: req.PositionSeconds,
		Completed:       req.Completed,
		Now:             h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toCourseProgressData(progress))
}

func (h Handlers) getCourseProgress(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	offeringID := r.PathValue("offeringId")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	off, found, err := h.Store.GetPaidOffering(r.Context(), offeringID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "storefront.offering_not_found")
		return
	}
	hasTrial := false
	for _, ch := range off.Chapters {
		if ch.IsTrialPreview {
			hasTrial = true
			break
		}
	}
	if off.CreatorAccountID != p.AccountID && !hasTrial {
		owned, err := h.Store.HasPaidOfferingAccess(r.Context(), p.AccountID, offeringID)
		if err != nil {
			h.writeStoreErr(w, r, err)
			return
		}
		if !owned {
			h.writeErr(w, r, http.StatusForbidden, "storefront.offering_not_owned")
			return
		}
	}
	progress, _, err := h.Store.GetCourseProgress(r.Context(), p.AccountID, offeringID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toCourseProgressData(progress))
}
