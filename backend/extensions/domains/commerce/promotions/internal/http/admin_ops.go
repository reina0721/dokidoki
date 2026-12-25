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

func (h Handlers) adminPauseCampaign(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	rel, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer rel()

	var req RejectCampaignRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !h.Responder.Decode(w, r, &req) {
			return
		}
	}
	campID := strings.TrimSpace(r.PathValue("campaignId"))
	camp, err := h.Store.AdminPauseCampaign(r.Context(), campID, p.AccountID, req.Reason, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.emitAudit(r.Context(), auditCampaignPause, p.AccountID, audit.Ref("promotion_campaign", campID), audit.Failed)
		h.writeStoreErr(w, r, err)
		return
	}
	h.emitAudit(r.Context(), auditCampaignPause, p.AccountID, audit.Ref("promotion_campaign", camp.CampaignID), audit.Succeeded)
	cards := h.hydrateProfiles(r.Context(), []string{camp.AdvertiserAccountID})
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, toCampaignData(camp, cards))
}

func (h Handlers) adminListBriefs(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	page, pageSize, ok := parsePageParams(r)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "promotions.invalid_input")
		return
	}
	q := r.URL.Query()
	res, err := h.Store.ListBriefs(r.Context(), api.ListBriefsQuery{
		Status:     strings.TrimSpace(q.Get("status")),
		IncludeAll: true,
		Query:      strings.TrimSpace(q.Get("q")),
		Partition:  strings.TrimSpace(q.Get("partition")),
		Kind:       strings.TrimSpace(q.Get("kind")),
		Page:       page,
		PageSize:   pageSize,
	})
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
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, out, buildPageMeta(page, pageSize, res.Total))
}

func (h Handlers) adminTakedownBrief(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	rel, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer rel()

	var req RejectCampaignRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !h.Responder.Decode(w, r, &req) {
			return
		}
	}
	briefID := strings.TrimSpace(r.PathValue("briefId"))
	brief, err := h.Store.AdminTakedownBrief(r.Context(), briefID, p.AccountID, req.Reason, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.emitAudit(r.Context(), auditBriefTakedown, p.AccountID, audit.Ref("brand_brief", briefID), audit.Failed)
		h.writeStoreErr(w, r, err)
		return
	}
	h.emitAudit(r.Context(), auditBriefTakedown, p.AccountID, audit.Ref("brand_brief", brief.BriefID), audit.Succeeded)
	cards := h.hydrateProfiles(r.Context(), []string{brief.BrandAccountID})
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, toBrandBriefData(brief, cards))
}
