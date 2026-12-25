package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/internal/config"
)

func (h Handlers) adminGetUserVIP(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, ok := h.parseUID(w, r, "uid")
	if !ok {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	target, ok := h.resolveAccountByUID(w, r, uid)
	if !ok {
		return
	}
	now := h.nowMillis()
	cfg := config.Load(r.Context(), h.RuntimeCfg)
	sub, found, err := h.Store.GetVIPSubscription(r.Context(), target.AccountID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	isVIP := found && api.IsEffectiveVIP(sub, now)
	var subData *VIPSubscriptionData
	if found {
		d := toVIPSubscriptionData(sub)
		subData = &d
	}
	coupons, _, err := h.Store.ListCoupons(r.Context(), api.ListCouponsQuery{
		AccountID: target.AccountID,
		Status:    "all",
		Now:       now,
		Page:      1,
		PageSize:  20,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	couponDTOs := make([]DiscountCouponData, len(coupons))
	for i, c := range coupons {
		couponDTOs[i] = toCouponData(c)
	}
	policy := PlaybackPolicyData{
		IsVIP:          isVIP,
		VIPMinHeight:   cfg.VIPHighBitrateMinHeight,
		VIPMinFPS:      cfg.VIPHighBitrateMinFps,
		VIPRequiresHDR: cfg.VIPRequiresHdr,
		AllowHDR:       isVIP || !cfg.VIPRequiresHdr,
	}
	if isVIP {
		policy.MaxHeight = 4320
		policy.MaxFPS = 120
	}
	creator := CreatorSummaryData{UID: target.UID}
	if h.Profiles != nil {
		if cards, cErr := h.Profiles.BatchByAccountIDs(r.Context(), []string{target.AccountID}); cErr == nil {
			if card, has := cards[target.AccountID]; has {
				creator.Username = card.Username
				creator.Nickname = card.Nickname
				creator.Avatar = card.Avatar
			}
		}
	}
	h.Responder.OK(w, r, AdminUserVIPData{
		User:            creator,
		AccountID:       target.AccountID,
		HasSubscription: found,
		IsEffectiveVIP:  isVIP,
		Subscription:    subData,
		PlaybackPolicy:  policy,
		Coupons:         couponDTOs,
	})
}

func (h Handlers) adminGrantUserVIP(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, ok := h.parseUID(w, r, "uid")
	if !ok {
		return
	}
	var req AdminGrantVIPRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	target, ok := h.resolveAccountByUID(w, r, uid)
	if !ok {
		return
	}
	updated, err := h.Store.AdminAdjustVIP(r.Context(), api.AdminGrantVIPInput{
		AccountID:      target.AccountID,
		Action:         req.Action,
		PlanID:         req.PlanID,
		Days:           req.Days,
		Reason:         req.Reason,
		AdminAccountID: p.AccountID,
		Now:            h.nowMillis(),
	})
	if err != nil {
		_ = audit.Emit(r.Context(), h.Audit, audit.Event{
			Action:  auditVIPAdminGrant,
			Actor:   audit.UUID(p.AccountID),
			Object:  audit.UID(uid),
			Outcome: audit.WriteFailure(err),
		})
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditVIPAdminGrant,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.UID(uid),
		Outcome: audit.Succeeded,
	})
	h.Responder.OK(w, r, toVIPSubscriptionData(updated))
}

func (h Handlers) adminListPaidOfferings(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, ok := h.parsePage(w, r)
	if !ok {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	q := r.URL.Query()
	var creatorUID int64
	if rawUID := strings.TrimSpace(q.Get("creatorUid")); rawUID != "" {
		v, err := strconv.ParseInt(rawUID, 10, 64)
		if err != nil || v <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "storefront.invalid_uid")
			return
		}
		creatorUID = v
	}
	rows, total, err := h.Store.ListPaidOfferings(r.Context(), api.ListPaidOfferingsQuery{
		CreatorUID: creatorUID,
		Kind:       strings.TrimSpace(q.Get("kind")),
		Status:     strings.TrimSpace(q.Get("status")),
		Query:      strings.TrimSpace(q.Get("q")),
		Page:       pg.Page,
		PageSize:   pg.PageSize,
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

func (h Handlers) adminTakedownPaidOffering(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	offeringID := strings.TrimSpace(r.PathValue("offeringId"))
	var req AdminTakedownRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !h.Responder.Decode(w, r, &req) {
			return
		}
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	updated, err := h.Store.AdminTakedownPaidOffering(r.Context(), offeringID, h.nowMillis())
	if err != nil {
		_ = audit.Emit(r.Context(), h.Audit, audit.Event{
			Action:  auditPaidTakedown,
			Actor:   audit.UUID(p.AccountID),
			Object:  audit.Ref("paid_offering", offeringID),
			Outcome: audit.WriteFailure(err),
		})
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditPaidTakedown,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("paid_offering", updated.OfferingID),
		Outcome: audit.Succeeded,
	})
	h.Responder.OK(w, r, toPaidOfferingData(updated, false, true, false))
}

func (h Handlers) adminListShowcaseProducts(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, ok := h.parsePage(w, r)
	if !ok {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	q := r.URL.Query()
	var creatorUID int64
	if rawUID := strings.TrimSpace(q.Get("creatorUid")); rawUID != "" {
		v, err := strconv.ParseInt(rawUID, 10, 64)
		if err != nil || v <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "storefront.invalid_uid")
			return
		}
		creatorUID = v
	}
	var activeFilter *bool
	if rawActive := strings.TrimSpace(q.Get("active")); rawActive != "" && rawActive != "all" {
		b, err := strconv.ParseBool(rawActive)
		if err != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "storefront.invalid_input")
			return
		}
		activeFilter = &b
	}
	rows, total, err := h.Store.ListShowcaseProducts(r.Context(), api.ListShowcaseProductsQuery{
		CreatorUID:      creatorUID,
		Kind:            strings.TrimSpace(q.Get("kind")),
		Active:          activeFilter,
		Query:           strings.TrimSpace(q.Get("q")),
		IncludeInactive: true,
		Page:            pg.Page,
		PageSize:        pg.PageSize,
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

func (h Handlers) adminTakedownShowcaseProduct(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	productID := strings.TrimSpace(r.PathValue("productId"))
	var req AdminTakedownRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !h.Responder.Decode(w, r, &req) {
			return
		}
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	updated, err := h.Store.AdminTakedownShowcaseProduct(r.Context(), productID, h.nowMillis())
	if err != nil {
		_ = audit.Emit(r.Context(), h.Audit, audit.Event{
			Action:  auditShowcaseTakedown,
			Actor:   audit.UUID(p.AccountID),
			Object:  audit.Ref("showcase_product", productID),
			Outcome: audit.WriteFailure(err),
		})
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditShowcaseTakedown,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("showcase_product", updated.ProductID),
		Outcome: audit.Succeeded,
	})
	h.Responder.OK(w, r, toShowcaseProductData(updated, true))
}
