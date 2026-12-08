package httpapi

import (
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/internal/config"
)

func (h Handlers) listVIPPlans(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	plans, err := h.Store.ListVIPPlans(r.Context(), false)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	out := make([]VIPPlanData, len(plans))
	for i, p := range plans {
		out[i] = toVIPPlanData(p)
	}
	h.Responder.OK(w, r, out)
}

func (h Handlers) adminListVIPPlans(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	plans, err := h.Store.ListVIPPlans(r.Context(), true)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	out := make([]VIPPlanData, len(plans))
	for i, p := range plans {
		out[i] = toVIPPlanData(p)
	}
	h.Responder.OK(w, r, out)
}

func (h Handlers) adminCreateVIPPlan(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var req CreateVIPPlanRequest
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
	created, err := h.Store.CreateVIPPlan(r.Context(), api.CreateVIPPlanInput{
		PlanID:             req.PlanID,
		Name:               req.Name,
		BillingMonths:      req.BillingMonths,
		PriceCents:         req.PriceCents,
		Currency:           req.Currency,
		MonthlyCoins:       req.MonthlyCoins,
		MonthlyCouponCents: req.MonthlyCouponCents,
		Active:             active,
		Now:                h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditVIPPlanCreate,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("vip_plan", created.PlanID),
		Outcome: audit.Succeeded,
	})
	h.Responder.Created(w, r, toVIPPlanData(created))
}

func (h Handlers) adminUpdateVIPPlan(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	planID := r.PathValue("planId")
	var req UpdateVIPPlanRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	updated, err := h.Store.UpdateVIPPlan(r.Context(), api.UpdateVIPPlanInput{
		PlanID:             planID,
		Name:               req.Name,
		BillingMonths:      req.BillingMonths,
		PriceCents:         req.PriceCents,
		Currency:           req.Currency,
		MonthlyCoins:       req.MonthlyCoins,
		MonthlyCouponCents: req.MonthlyCouponCents,
		Active:             req.Active,
		Now:                h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditVIPPlanUpdate,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("vip_plan", updated.PlanID),
		Outcome: audit.Succeeded,
	})
	h.Responder.OK(w, r, toVIPPlanData(updated))
}

func (h Handlers) adminDeleteVIPPlan(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	planID := r.PathValue("planId")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	deleted, err := h.Store.DeleteVIPPlan(r.Context(), planID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if !deleted {
		h.writeErr(w, r, http.StatusNotFound, "storefront.plan_not_found")
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditVIPPlanDelete,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("vip_plan", planID),
		Outcome: audit.Succeeded,
	})
	h.Responder.OK(w, r, DeleteOutcomeData{Deleted: true})
}

func (h Handlers) getMyVIP(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	now := h.nowMillis()
	cfg := config.Load(r.Context(), h.RuntimeCfg)
	sub, found, err := h.Store.GetVIPSubscription(r.Context(), p.AccountID)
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
	policy := PlaybackPolicyData{
		IsVIP:          false,
		VIPMinHeight:   cfg.VIPHighBitrateMinHeight,
		VIPMinFPS:      cfg.VIPHighBitrateMinFps,
		VIPRequiresHDR: cfg.VIPRequiresHdr,
		AllowHDR:       !cfg.VIPRequiresHdr,
	}
	if isVIP {
		policy = PlaybackPolicyData{
			IsVIP:     true,
			AllowHDR:  true,
			MaxHeight: 4320,
			MaxFPS:    120,
		}
	}
	h.Responder.OK(w, r, MyVIPData{
		HasSubscription: found,
		IsEffectiveVIP:  isVIP,
		Subscription:    subData,
		PlaybackPolicy:  policy,
	})
}

func (h Handlers) subscribeVIP(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var req SubscribeVIPRequest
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
	autoRenew := true
	if req.AutoRenew != nil {
		autoRenew = *req.AutoRenew
	}
	outcome, err := h.Store.SubscribeVIP(r.Context(), api.SubscribeVIPInput{
		AccountID:      p.AccountID,
		PlanID:         req.PlanID,
		AutoRenew:      autoRenew,
		IdempotencyKey: req.IdempotencyKey,
		Now:            h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditVIPSubscribe,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("vip_plan", outcome.Subscription.PlanID),
		Outcome: audit.Succeeded,
	})
	h.Responder.OK(w, r, SubscribeVIPData{
		Subscription: toVIPSubscriptionData(outcome.Subscription),
		TxID:         outcome.TxID,
		AmountCents:  outcome.AmountCents,
		Currency:     outcome.Currency,
		Idempotent:   outcome.Idempotent,
	})
}

func (h Handlers) cancelVIP(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var req CancelVIPRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !h.Responder.Decode(w, r, &req) {
			return
		}
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	sub, err := h.Store.CancelVIP(r.Context(), api.CancelVIPInput{
		AccountID: p.AccountID,
		Immediate: req.Immediate,
		Now:       h.nowMillis(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditVIPCancel,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("vip_plan", sub.PlanID),
		Outcome: audit.Succeeded,
	})
	h.Responder.OK(w, r, toVIPSubscriptionData(sub))
}

func (h Handlers) listMyCoupons(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, ok := h.parsePage(w, r)
	if !ok {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "storefront.service_unavailable")
		return
	}
	rows, total, err := h.Store.ListCoupons(r.Context(), api.ListCouponsQuery{
		AccountID: p.AccountID,
		Status:    r.URL.Query().Get("status"),
		Now:       h.nowMillis(),
		Page:      pg.Page,
		PageSize:  pg.PageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	out := make([]DiscountCouponData, len(rows))
	for i, c := range rows {
		out[i] = toCouponData(c)
	}
	h.Responder.OK(w, r, out, pageMeta(pg, total))
}
