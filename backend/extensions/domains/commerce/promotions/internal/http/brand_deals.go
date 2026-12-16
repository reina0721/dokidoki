package httpapi

import (
	"net/http"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/api"
)

func (h Handlers) createBrief(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	rel, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer rel()

	var req CreateBriefRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	brief, err := h.Store.CreateBrief(r.Context(), api.CreateBriefInput{
		BrandAccountID:          p.AccountID,
		BrandUID:                h.resolveUID(r.Context(), p),
		BrandName:               req.BrandName,
		Title:                   req.Title,
		Description:             req.Description,
		BudgetMinCents:          req.BudgetMinCents,
		BudgetMaxCents:          req.BudgetMaxCents,
		Currency:                req.Currency,
		TargetKinds:             req.TargetKinds,
		TargetPartitions:        req.TargetPartitions,
		DeliverableRequirements: req.DeliverableRequirements,
		DisclosureLabel:         req.DisclosureLabel,
		DeadlineAt:              req.DeadlineAt,
		Now:                     clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	cards := h.hydrateProfiles(r.Context(), []string{brief.BrandAccountID})
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.Created(w, r, toBrandBriefData(brief, cards))
}

func (h Handlers) listBriefs(w http.ResponseWriter, r *http.Request, p *access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	page, pageSize, ok := parsePageParams(r)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "promotions.invalid_input")
		return
	}
	q := r.URL.Query()
	query := api.ListBriefsQuery{
		Status:    strings.TrimSpace(q.Get("status")),
		Partition: strings.TrimSpace(q.Get("partition")),
		Kind:      strings.TrimSpace(q.Get("kind")),
		Page:      page,
		PageSize:  pageSize,
	}
	if strings.EqualFold(strings.TrimSpace(q.Get("mine")), "true") {
		if p == nil || p.AccountID == "" {
			h.writeErr(w, r, http.StatusForbidden, "promotions.deal_forbidden")
			return
		}
		query.BrandAccountID = p.AccountID
	}

	res, err := h.Store.ListBriefs(r.Context(), query)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	ids := make([]string, 0, len(res.Items))
	for _, b := range res.Items {
		ids = append(ids, b.BrandAccountID)
	}
	cards := h.hydrateProfiles(r.Context(), ids)
	out := make([]BrandBriefData, 0, len(res.Items))
	for _, b := range res.Items {
		out = append(out, toBrandBriefData(b, cards))
	}
	h.Responder.OK(w, r, out, buildPageMeta(page, pageSize, res.Total))
}

func (h Handlers) getBrief(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	briefID := strings.TrimSpace(r.PathValue("briefId"))
	brief, err := h.Store.GetBrief(r.Context(), briefID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	cards := h.hydrateProfiles(r.Context(), []string{brief.BrandAccountID})
	h.Responder.OK(w, r, toBrandBriefData(brief, cards))
}

func (h Handlers) updateBrief(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	rel, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer rel()

	var req UpdateBriefRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	brief, err := h.Store.UpdateBrief(r.Context(), api.UpdateBriefInput{
		BriefID:                 strings.TrimSpace(r.PathValue("briefId")),
		BrandAccountID:          p.AccountID,
		BrandName:               req.BrandName,
		Title:                   req.Title,
		Description:             req.Description,
		BudgetMinCents:          req.BudgetMinCents,
		BudgetMaxCents:          req.BudgetMaxCents,
		TargetKinds:             req.TargetKinds,
		TargetPartitions:        req.TargetPartitions,
		DeliverableRequirements: req.DeliverableRequirements,
		DisclosureLabel:         req.DisclosureLabel,
		Status:                  req.Status,
		DeadlineAt:              req.DeadlineAt,
		Now:                     clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	cards := h.hydrateProfiles(r.Context(), []string{brief.BrandAccountID})
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, toBrandBriefData(brief, cards))
}

func (h Handlers) submitQuote(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	rel, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer rel()

	var req SubmitQuoteRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	deal, err := h.Store.SubmitQuote(r.Context(), api.SubmitQuoteInput{
		BriefID:          strings.TrimSpace(r.PathValue("briefId")),
		CreatorAccountID: p.AccountID,
		CreatorUID:       h.resolveUID(r.Context(), p),
		QuotedCents:      req.QuotedCents,
		ProposalNote:     req.ProposalNote,
		Now:              clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	cards := h.hydrateProfiles(r.Context(), []string{deal.BrandAccountID, deal.CreatorAccountID})
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.Created(w, r, toBrandDealData(deal, cards))
}

func (h Handlers) listDeals(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	page, pageSize, ok := parsePageParams(r)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "promotions.invalid_input")
		return
	}
	q := r.URL.Query()
	res, err := h.Store.ListDeals(r.Context(), api.ListDealsQuery{
		AccountID: p.AccountID,
		Role:      strings.TrimSpace(q.Get("role")),
		BriefID:   strings.TrimSpace(q.Get("briefId")),
		Status:    strings.TrimSpace(q.Get("status")),
		Page:      page,
		PageSize:  pageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	ids := make([]string, 0, len(res.Items)*2)
	for _, d := range res.Items {
		ids = append(ids, d.BrandAccountID, d.CreatorAccountID)
	}
	cards := h.hydrateProfiles(r.Context(), ids)
	out := make([]BrandDealData, 0, len(res.Items))
	for _, d := range res.Items {
		out = append(out, toBrandDealData(d, cards))
	}
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, out, buildPageMeta(page, pageSize, res.Total))
}

func (h Handlers) getDeal(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	deal, err := h.Store.GetDeal(r.Context(), strings.TrimSpace(r.PathValue("dealId")))
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if deal.BrandAccountID != p.AccountID && deal.CreatorAccountID != p.AccountID {
		h.writeErr(w, r, http.StatusForbidden, "promotions.deal_forbidden")
		return
	}
	cards := h.hydrateProfiles(r.Context(), []string{deal.BrandAccountID, deal.CreatorAccountID})
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, toBrandDealData(deal, cards))
}

func (h Handlers) fundDeal(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	rel, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer rel()

	dealID := strings.TrimSpace(r.PathValue("dealId"))
	res, err := h.Store.FundDeal(r.Context(), dealID, p.AccountID, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.emitAudit(r.Context(), auditDealFund, p.AccountID, audit.Ref("brand_deal", dealID), audit.Failed)
		h.writeStoreErr(w, r, err)
		return
	}
	h.emitAudit(r.Context(), auditDealFund, p.AccountID, audit.Ref("brand_deal", res.Deal.DealID), audit.Succeeded)
	cards := h.hydrateProfiles(r.Context(), []string{res.Deal.BrandAccountID, res.Deal.CreatorAccountID})
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, DealSettlementData{
		Deal:       toBrandDealData(res.Deal, cards),
		Settlement: toSettlementSummaryData(res.Settlement),
		Idempotent: res.Idempotent,
	})
}

func (h Handlers) submitDeliverable(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	rel, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer rel()

	var req SubmitDeliverableRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	res, err := h.Store.SubmitDeliverable(r.Context(), api.SubmitDeliverableInput{
		DealID:           strings.TrimSpace(r.PathValue("dealId")),
		CreatorAccountID: p.AccountID,
		WorkKind:         req.WorkKind,
		WorkID:           req.WorkID,
		Now:              clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	cards := h.hydrateProfiles(r.Context(), []string{res.Deal.BrandAccountID, res.Deal.CreatorAccountID})
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, SubmitDeliverableData{
		Deal:    toBrandDealData(res.Deal, cards),
		WorkKey: res.WorkKey,
		Disclosure: WorkDisclosureData{
			ContainsCommercialPromotion: res.Disclosure.ContainsCommercialPromotion,
			DisclosureLabel:             res.Disclosure.DisclosureLabel,
			BrandDealID:                 res.Disclosure.BrandDealID,
			BrandName:                   res.Disclosure.BrandName,
			Locked:                      res.Disclosure.Locked,
		},
	})
}

func (h Handlers) acceptDeliverable(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	rel, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer rel()

	dealID := strings.TrimSpace(r.PathValue("dealId"))
	res, err := h.Store.AcceptDeliverable(r.Context(), dealID, p.AccountID, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.emitAudit(r.Context(), auditDealAccept, p.AccountID, audit.Ref("brand_deal", dealID), audit.Failed)
		h.writeStoreErr(w, r, err)
		return
	}
	h.emitAudit(r.Context(), auditDealAccept, p.AccountID, audit.Ref("brand_deal", res.Deal.DealID), audit.Succeeded)
	cards := h.hydrateProfiles(r.Context(), []string{res.Deal.BrandAccountID, res.Deal.CreatorAccountID})
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, DealSettlementData{
		Deal:       toBrandDealData(res.Deal, cards),
		Settlement: toSettlementSummaryData(res.Settlement),
		Idempotent: res.Idempotent,
	})
}

func (h Handlers) disputeDeal(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	rel, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer rel()

	var req DisputeDealRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	deal, err := h.Store.DisputeDeal(r.Context(), strings.TrimSpace(r.PathValue("dealId")), p.AccountID, req.Reason, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	cards := h.hydrateProfiles(r.Context(), []string{deal.BrandAccountID, deal.CreatorAccountID})
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, toBrandDealData(deal, cards))
}

func (h Handlers) cancelDeal(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	rel, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer rel()

	dealID := strings.TrimSpace(r.PathValue("dealId"))
	res, err := h.Store.CancelDeal(r.Context(), dealID, p.AccountID, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.emitAudit(r.Context(), auditDealCancel, p.AccountID, audit.Ref("brand_deal", dealID), audit.Failed)
		h.writeStoreErr(w, r, err)
		return
	}
	h.emitAudit(r.Context(), auditDealCancel, p.AccountID, audit.Ref("brand_deal", res.Deal.DealID), audit.Succeeded)
	cards := h.hydrateProfiles(r.Context(), []string{res.Deal.BrandAccountID, res.Deal.CreatorAccountID})
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, DealSettlementData{
		Deal:       toBrandDealData(res.Deal, cards),
		Settlement: toSettlementSummaryData(res.Settlement),
		Idempotent: res.Idempotent,
	})
}

func (h Handlers) adminListDeals(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	page, pageSize, ok := parsePageParams(r)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "promotions.invalid_input")
		return
	}
	q := r.URL.Query()
	res, err := h.Store.ListDeals(r.Context(), api.ListDealsQuery{
		BriefID:  strings.TrimSpace(q.Get("briefId")),
		Status:   strings.TrimSpace(q.Get("status")),
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	ids := make([]string, 0, len(res.Items)*2)
	for _, d := range res.Items {
		ids = append(ids, d.BrandAccountID, d.CreatorAccountID)
	}
	cards := h.hydrateProfiles(r.Context(), ids)
	out := make([]BrandDealData, 0, len(res.Items))
	for _, d := range res.Items {
		out = append(out, toBrandDealData(d, cards))
	}
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, out, buildPageMeta(page, pageSize, res.Total))
}

func (h Handlers) adminGetDeal(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	deal, err := h.Store.GetDeal(r.Context(), strings.TrimSpace(r.PathValue("dealId")))
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	cards := h.hydrateProfiles(r.Context(), []string{deal.BrandAccountID, deal.CreatorAccountID})
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, toBrandDealData(deal, cards))
}

func (h Handlers) adminResolveDeal(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	rel, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer rel()

	var req ResolveDealRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	dealID := strings.TrimSpace(r.PathValue("dealId"))
	res, err := h.Store.ResolveDisputedDeal(r.Context(), api.ResolveDealInput{
		DealID:         dealID,
		AdminAccountID: p.AccountID,
		Action:         req.Action,
		Note:           req.Note,
		Now:            clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		h.emitAudit(r.Context(), auditDealResolve, p.AccountID, audit.Ref("brand_deal", dealID), audit.Failed)
		h.writeStoreErr(w, r, err)
		return
	}
	h.emitAudit(r.Context(), auditDealResolve, p.AccountID, audit.Ref("brand_deal", res.Deal.DealID), audit.Succeeded)
	cards := h.hydrateProfiles(r.Context(), []string{res.Deal.BrandAccountID, res.Deal.CreatorAccountID})
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, DealSettlementData{
		Deal:       toBrandDealData(res.Deal, cards),
		Settlement: toSettlementSummaryData(res.Settlement),
		Idempotent: res.Idempotent,
	})
}
