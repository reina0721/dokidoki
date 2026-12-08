package httpapi

import (
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/api"
)

func (h Handlers) listMallSKUs(w http.ResponseWriter, r *http.Request, p *access.Principal) {
	pg, ok := h.parsePage(w, r)
	if !ok {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	rows, total, err := h.Store.ListMallSKUs(r.Context(), api.ListMallSKUsQuery{
		BundleType:      r.URL.Query().Get("bundleType"),
		IncludeInactive: false,
		Page:            pg.Page,
		PageSize:        pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	isVIP := h.viewerIsVIP(r, p)
	out := make([]MallSKUData, len(rows))
	for i, s := range rows {
		out[i] = toMallSKUData(s, isVIP)
	}
	h.Responder.OK(w, r, out, pageMeta(pg, total))
}

func (h Handlers) getMallSKU(w http.ResponseWriter, r *http.Request, p *access.Principal) {
	skuID := r.PathValue("skuId")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	sku, found, err := h.Store.GetMallSKU(r.Context(), skuID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if !found || !sku.Active {
		h.writeErr(w, r, http.StatusNotFound, "storefront.sku_not_found")
		return
	}
	h.Responder.OK(w, r, toMallSKUData(sku, h.viewerIsVIP(r, p)))
}

func (h Handlers) purchaseMallSKU(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	skuID := r.PathValue("skuId")
	var req PurchaseMallSKURequest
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
	outcome, err := h.Store.PurchaseMallSKU(r.Context(), api.PurchaseMallSKUInput{
		BuyerAccountID: p.AccountID,
		SKUID:          skuID,
		IdempotencyKey: req.IdempotencyKey,
		Now:            h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditMallPurchase,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("mall_sku", outcome.Order.SKUID),
		Outcome: audit.Succeeded,
	})
	data := PurchaseMallSKUData{
		Order:      toMallOrderData(outcome.Order),
		Idempotent: outcome.Idempotent,
	}
	if outcome.Idempotent {
		h.Responder.OK(w, r, data)
		return
	}
	h.Responder.Created(w, r, data)
}

func (h Handlers) listMyMallOrders(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, ok := h.parsePage(w, r)
	if !ok {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	rows, total, err := h.Store.ListMallOrders(r.Context(), p.AccountID, pg.Page, pg.PageSize)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	out := make([]MallOrderData, len(rows))
	for i, o := range rows {
		out[i] = toMallOrderData(o)
	}
	h.Responder.OK(w, r, out, pageMeta(pg, total))
}

func (h Handlers) adminListMallSKUs(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, ok := h.parsePage(w, r)
	if !ok {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	rows, total, err := h.Store.ListMallSKUs(r.Context(), api.ListMallSKUsQuery{
		BundleType:      r.URL.Query().Get("bundleType"),
		IncludeInactive: true,
		Page:            pg.Page,
		PageSize:        pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	out := make([]MallSKUData, len(rows))
	for i, s := range rows {
		out[i] = toMallSKUData(s, false)
	}
	h.Responder.OK(w, r, out, pageMeta(pg, total))
}

func (h Handlers) adminCreateMallSKU(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var req CreateMallSKURequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	active := true
	if req.Active != nil {
		active = *req.Active
	}
	created, err := h.Store.CreateMallSKU(r.Context(), api.CreateMallSKUInput{
		SKUID:                   req.SKUID,
		Title:                   req.Title,
		Description:             req.Description,
		CoverKey:                req.CoverKey,
		BundleType:              req.BundleType,
		DecorationItemIDs:       req.DecorationItemIDs,
		GrantDurationDays:       req.GrantDurationDays,
		PriceCents:              req.PriceCents,
		VIPPriceCents:           req.VIPPriceCents,
		Currency:                req.Currency,
		StockLimit:              req.StockLimit,
		CoBrandCreatorAccountID: req.CoBrandCreatorAccountID,
		CoBrandSplitBps:         req.CoBrandSplitBps,
		Active:                  active,
		Now:                     h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditMallSKUCreate,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("mall_sku", created.SKUID),
		Outcome: audit.Succeeded,
	})
	h.Responder.Created(w, r, toMallSKUData(created, false))
}

func (h Handlers) adminUpdateMallSKU(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	skuID := r.PathValue("skuId")
	var req UpdateMallSKURequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	in := api.UpdateMallSKUInput{
		SKUID:                   skuID,
		Title:                   req.Title,
		Description:             req.Description,
		CoverKey:                req.CoverKey,
		BundleType:              req.BundleType,
		GrantDurationDays:       req.GrantDurationDays,
		PriceCents:              req.PriceCents,
		VIPPriceCents:           req.VIPPriceCents,
		Currency:                req.Currency,
		StockLimit:              req.StockLimit,
		CoBrandCreatorAccountID: req.CoBrandCreatorAccountID,
		CoBrandSplitBps:         req.CoBrandSplitBps,
		Active:                  req.Active,
		Now:                     h.nowMillis(),
	}
	if req.DecorationItemIDs != nil {
		in.DecorationItemIDsSet = true
		in.DecorationItemIDs = *req.DecorationItemIDs
	}
	updated, err := h.Store.UpdateMallSKU(r.Context(), in)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditMallSKUUpdate,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("mall_sku", updated.SKUID),
		Outcome: audit.Succeeded,
	})
	h.Responder.OK(w, r, toMallSKUData(updated, false))
}

func (h Handlers) adminDeleteMallSKU(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	skuID := r.PathValue("skuId")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	deleted, err := h.Store.DeleteMallSKU(r.Context(), skuID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if !deleted {
		h.writeErr(w, r, http.StatusNotFound, "storefront.sku_not_found")
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditMallSKUDelete,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("mall_sku", skuID),
		Outcome: audit.Succeeded,
	})
	h.Responder.OK(w, r, DeleteOutcomeData{Deleted: true})
}
