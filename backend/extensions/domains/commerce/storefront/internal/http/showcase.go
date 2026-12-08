package httpapi

import (
	"net/http"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/api"
)

func (h Handlers) createShowcaseProduct(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var req CreateShowcaseProductRequest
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
	active := true
	if req.Active != nil {
		active = *req.Active
	}
	created, err := h.Store.CreateShowcaseProduct(r.Context(), api.CreateShowcaseProductInput{
		CreatorAccountID: p.AccountID,
		CreatorUID:       p.UID,
		Kind:             req.Kind,
		Title:            req.Title,
		Description:      req.Description,
		ImageKeys:        req.ImageKeys,
		DigitalAssetKey:  req.DigitalAssetKey,
		PriceCents:       req.PriceCents,
		Currency:         req.Currency,
		TotalStock:       req.TotalStock,
		Active:           active,
		Now:              h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.Created(w, r, toShowcaseProductData(created, true))
}

func (h Handlers) listCreatorShowcaseProducts(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, ok := h.parsePage(w, r)
	if !ok {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	rows, total, err := h.Store.ListShowcaseProducts(r.Context(), api.ListShowcaseProductsQuery{
		CreatorAccountID: p.AccountID,
		Kind:             r.URL.Query().Get("kind"),
		IncludeInactive:  true,
		Page:             pg.Page,
		PageSize:         pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	out := make([]ShowcaseProductData, len(rows))
	for i, prod := range rows {
		out[i] = toShowcaseProductData(prod, true)
	}
	h.Responder.OK(w, r, out, pageMeta(pg, total))
}

func (h Handlers) updateShowcaseProduct(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	productID := r.PathValue("productId")
	var req UpdateShowcaseProductRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	in := api.UpdateShowcaseProductInput{
		ProductID:        productID,
		CreatorAccountID: p.AccountID,
		Title:            req.Title,
		Description:      req.Description,
		DigitalAssetKey:  req.DigitalAssetKey,
		PriceCents:       req.PriceCents,
		Currency:         req.Currency,
		TotalStock:       req.TotalStock,
		Active:           req.Active,
		Now:              h.nowMillis(),
	}
	if req.ImageKeys != nil {
		in.ImageKeysSet = true
		in.ImageKeys = *req.ImageKeys
	}
	updated, err := h.Store.UpdateShowcaseProduct(r.Context(), in)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toShowcaseProductData(updated, true))
}

func (h Handlers) deleteShowcaseProduct(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	productID := r.PathValue("productId")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	deleted, archived, err := h.Store.DeleteShowcaseProduct(r.Context(), p.AccountID, productID, h.nowMillis())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, DeleteOutcomeData{Deleted: deleted, Archived: archived})
}

func (h Handlers) listCreatorPublicShowcase(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	uid, ok := h.parseUID(w, r, "uid")
	if !ok {
		return
	}
	pg, ok := h.parsePage(w, r)
	if !ok {
		return
	}
	acct, ok := h.resolveAccountByUID(w, r, uid)
	if !ok {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	rows, total, err := h.Store.ListShowcaseProducts(r.Context(), api.ListShowcaseProductsQuery{
		CreatorAccountID: acct.AccountID,
		Kind:             r.URL.Query().Get("kind"),
		IncludeInactive:  false,
		Page:             pg.Page,
		PageSize:         pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	creator := CreatorSummaryData{UID: acct.UID}
	if h.Profiles != nil {
		if cards, err := h.Profiles.BatchByAccountIDs(r.Context(), []string{acct.AccountID}); err == nil {
			if card, ok := cards[acct.AccountID]; ok {
				creator.Username = card.Username
				creator.Nickname = card.Nickname
				creator.Avatar = card.Avatar
			}
		}
	}
	products := make([]ShowcaseProductData, len(rows))
	for i, prod := range rows {
		products[i] = toShowcaseProductData(prod, false)
	}
	h.Responder.OK(w, r, CreatorShowcaseData{
		Creator:  creator,
		Products: products,
	}, pageMeta(pg, total))
}

func (h Handlers) createShowcaseUploadSession(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var req ShowcaseUploadSessionRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	purpose := strings.TrimSpace(req.Purpose)
	if !api.ValidUploadPurpose(purpose) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "storefront.invalid_upload_purpose")
		return
	}
	contentType := strings.TrimSpace(req.ContentType)
	if contentType == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "storefront.invalid_input")
		return
	}
	maxCeiling := int64(api.MaxUploadBytesImage)
	if purpose == api.PurposeCommerceAsset {
		maxCeiling = api.MaxUploadBytesAsset
	}
	maxBytes := req.MaxBytes
	if maxBytes <= 0 {
		maxBytes = maxCeiling
	}
	if maxBytes > maxCeiling {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "storefront.invalid_input")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()
	if h.PurposeUpload == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.upload_unavailable")
		return
	}
	grant, err := h.PurposeUpload.SignDirectUpload(r.Context(), p.AccountID, purpose, contentType, maxBytes)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.upload_unavailable")
		return
	}
	h.Responder.Created(w, r, ShowcaseUploadSessionData{
		AssetKey:  grant.AssetKey,
		UploadURL: grant.UploadURL,
		Method:    grant.Method,
		Headers:   grant.Headers,
		ExpiresAt: grant.ExpiresAt,
	})
}

func (h Handlers) createShowcaseOrder(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var req CreateShowcaseOrderRequest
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
	order, err := h.Store.CreateShowcaseOrder(r.Context(), api.CreateShowcaseOrderInput{
		BuyerAccountID:  p.AccountID,
		ProductID:       req.ProductID,
		Quantity:        req.Quantity,
		ShippingAddress: req.ShippingAddress,
		Now:             h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.Created(w, r, toShowcaseOrderData(order))
}

func (h Handlers) listMyShowcaseOrders(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, ok := h.parsePage(w, r)
	if !ok {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	rows, total, err := h.Store.ListShowcaseOrders(r.Context(), api.ListShowcaseOrdersQuery{
		BuyerAccountID: p.AccountID,
		Status:         r.URL.Query().Get("status"),
		Page:           pg.Page,
		PageSize:       pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	out := make([]ShowcaseOrderData, len(rows))
	for i, o := range rows {
		out[i] = toShowcaseOrderData(o)
	}
	h.Responder.OK(w, r, out, pageMeta(pg, total))
}

func (h Handlers) payShowcaseOrder(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	orderID := r.PathValue("orderId")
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
	order, err := h.Store.PayShowcaseOrder(r.Context(), p.AccountID, orderID, h.nowMillis())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditShowcasePay,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("showcase_order", order.OrderID),
		Outcome: audit.Succeeded,
	})
	h.Responder.OK(w, r, toShowcaseOrderData(order))
}

func (h Handlers) cancelShowcaseOrder(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	orderID := r.PathValue("orderId")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	order, err := h.Store.CancelShowcaseOrder(r.Context(), p.AccountID, orderID, h.nowMillis())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toShowcaseOrderData(order))
}

func (h Handlers) confirmShowcaseOrderReceipt(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	orderID := r.PathValue("orderId")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	order, err := h.Store.ConfirmShowcaseOrderReceipt(r.Context(), p.AccountID, orderID, h.nowMillis())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toShowcaseOrderData(order))
}

func (h Handlers) presignShowcaseDigitalDownload(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	orderID := r.PathValue("orderId")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	grant, err := h.Store.PresignShowcaseDigitalDownload(r.Context(), p.AccountID, orderID, h.nowMillis())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, DigitalDownloadData{
		OrderID:     grant.OrderID,
		AssetKey:    grant.AssetKey,
		DownloadURL: grant.URL,
		Method:      grant.Method,
		Headers:     grant.Headers,
		ExpiresAt:   grant.ExpiresAt,
	})
}

func (h Handlers) listCreatorShowcaseOrders(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, ok := h.parsePage(w, r)
	if !ok {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	rows, total, err := h.Store.ListShowcaseOrders(r.Context(), api.ListShowcaseOrdersQuery{
		CreatorAccountID: p.AccountID,
		Status:           r.URL.Query().Get("status"),
		Page:             pg.Page,
		PageSize:         pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	out := make([]ShowcaseOrderData, len(rows))
	for i, o := range rows {
		out[i] = toShowcaseOrderData(o)
	}
	h.Responder.OK(w, r, out, pageMeta(pg, total))
}

func (h Handlers) updateShowcaseFulfillment(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	orderID := r.PathValue("orderId")
	var req UpdateFulfillmentRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	order, err := h.Store.UpdateShowcaseFulfillment(r.Context(), api.UpdateFulfillmentInput{
		OrderID:          orderID,
		CreatorAccountID: p.AccountID,
		Status:           req.Status,
		TrackingCarrier:  req.TrackingCarrier,
		TrackingNumber:   req.TrackingNumber,
		Now:              h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditShowcaseFulfill,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("showcase_order", order.OrderID),
		Outcome: audit.Succeeded,
	})
	h.Responder.OK(w, r, toShowcaseOrderData(order))
}
