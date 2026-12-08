package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/api"
)

func (h Handlers) createCreativeUploadSession(w http.ResponseWriter, r *http.Request, p access.Principal) {
	var req CreativeUploadSessionRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	contentType := strings.ToLower(strings.TrimSpace(req.ContentType))
	if contentType == "" || !strings.HasPrefix(contentType, "image/") {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "promotions.invalid_input")
		return
	}
	maxBytes := req.MaxBytes
	if maxBytes == 0 {
		maxBytes = defaultCreativeMaxBytes
	}
	if maxBytes < 0 || maxBytes > hardCreativeMaxBytes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "promotions.invalid_input")
		return
	}
	if h.PurposeUpload == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "promotions.upload_unavailable")
		return
	}

	release, originOK, allowed, retryAfter := admission.BeginSigningWithRetry(r.Context(), h.Admission, admission.VerifiedUUID(p.AccountID))
	if !originOK {
		h.writeErr(w, r, http.StatusForbidden, "promotions.origin_denied")
		return
	}
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	grant, err := h.PurposeUpload.SignDirectUpload(r.Context(), p.AccountID, api.PurposePromoCreative, contentType, maxBytes)
	if err != nil || grant.AssetKey == "" || grant.UploadURL == "" {
		h.writeErr(w, r, http.StatusServiceUnavailable, "promotions.upload_unavailable")
		return
	}
	expiresAt := ""
	if grant.ExpiresAt > 0 {
		expiresAt = time.UnixMilli(grant.ExpiresAt).UTC().Format(time.RFC3339)
	} else {
		expiresAt = clock.Now(h.Clock).UTC().Add(660 * time.Second).Format(time.RFC3339)
	}
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.Created(w, r, CreativeUploadGrantData{
		AssetKey:  grant.AssetKey,
		UploadURL: grant.UploadURL,
		Method:    grant.Method,
		Headers:   grant.Headers,
		ExpiresAt: expiresAt,
		Purpose:   api.PurposePromoCreative,
	})
}

func (h Handlers) createCampaign(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	rel, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer rel()

	var req CreateCampaignRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	camp, err := h.Store.CreateCampaign(r.Context(), api.CreateCampaignInput{
		AdvertiserAccountID: p.AccountID,
		AdvertiserUID:       h.resolveUID(r.Context(), p),
		Title:               req.Title,
		TargetKind:          req.TargetKind,
		TargetID:            req.TargetID,
		CreativeTitle:       req.CreativeTitle,
		CreativeSummary:     req.CreativeSummary,
		CoverKey:            req.CoverKey,
		LandingURL:          req.LandingURL,
		BillingModel:        req.BillingModel,
		BidCents:            req.BidCents,
		BudgetCents:         req.BudgetCents,
		Currency:            req.Currency,
		TargetPartitions:    req.TargetPartitions,
		TargetTags:          req.TargetTags,
		TargetKinds:         req.TargetKinds,
		DailyCapPerViewer:   req.DailyCapPerViewer,
		StartAt:             req.StartAt,
		EndAt:               req.EndAt,
		Now:                 clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		h.emitAudit(r.Context(), auditCampaignCreate, p.AccountID, audit.UUID(p.AccountID), audit.Failed)
		h.writeStoreErr(w, r, err)
		return
	}
	h.emitAudit(r.Context(), auditCampaignCreate, p.AccountID, audit.Ref("promotion_campaign", camp.CampaignID), audit.Succeeded)
	cards := h.hydrateProfiles(r.Context(), []string{camp.AdvertiserAccountID})
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.Created(w, r, toCampaignData(camp, cards))
}

func (h Handlers) listMyCampaigns(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	page, pageSize, ok := parsePageParams(r)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "promotions.invalid_input")
		return
	}
	res, err := h.Store.ListCampaigns(r.Context(), api.ListCampaignsQuery{
		AdvertiserAccountID: p.AccountID,
		Status:              strings.TrimSpace(r.URL.Query().Get("status")),
		Page:                page,
		PageSize:            pageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	cards := h.hydrateProfiles(r.Context(), []string{p.AccountID})
	out := make([]CampaignData, 0, len(res.Items))
	for _, c := range res.Items {
		out = append(out, toCampaignData(c, cards))
	}
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, out, buildPageMeta(page, pageSize, res.Total))
}

func (h Handlers) getMyCampaign(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	camp, err := h.Store.GetCampaign(r.Context(), strings.TrimSpace(r.PathValue("campaignId")))
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	if camp.AdvertiserAccountID != p.AccountID {
		h.writeErr(w, r, http.StatusForbidden, "promotions.campaign_forbidden")
		return
	}
	cards := h.hydrateProfiles(r.Context(), []string{camp.AdvertiserAccountID})
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, toCampaignData(camp, cards))
}

func (h Handlers) updateCampaign(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	rel, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer rel()

	var req UpdateCampaignRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	camp, err := h.Store.UpdateCampaign(r.Context(), api.UpdateCampaignInput{
		CampaignID:          strings.TrimSpace(r.PathValue("campaignId")),
		AdvertiserAccountID: p.AccountID,
		Title:               req.Title,
		CreativeTitle:       req.CreativeTitle,
		CreativeSummary:     req.CreativeSummary,
		CoverKey:            req.CoverKey,
		LandingURL:          req.LandingURL,
		BidCents:            req.BidCents,
		TargetPartitions:    req.TargetPartitions,
		TargetTags:          req.TargetTags,
		TargetKinds:         req.TargetKinds,
		DailyCapPerViewer:   req.DailyCapPerViewer,
		StartAt:             req.StartAt,
		EndAt:               req.EndAt,
		Now:                 clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	cards := h.hydrateProfiles(r.Context(), []string{camp.AdvertiserAccountID})
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, toCampaignData(camp, cards))
}

func (h Handlers) pauseCampaign(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	rel, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer rel()

	camp, err := h.Store.PauseCampaign(r.Context(), strings.TrimSpace(r.PathValue("campaignId")), p.AccountID, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	cards := h.hydrateProfiles(r.Context(), []string{camp.AdvertiserAccountID})
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, toCampaignData(camp, cards))
}

func (h Handlers) resumeCampaign(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	rel, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer rel()

	camp, err := h.Store.ResumeCampaign(r.Context(), strings.TrimSpace(r.PathValue("campaignId")), p.AccountID, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	cards := h.hydrateProfiles(r.Context(), []string{camp.AdvertiserAccountID})
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, toCampaignData(camp, cards))
}

func (h Handlers) completeCampaign(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	rel, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer rel()

	campID := strings.TrimSpace(r.PathValue("campaignId"))
	res, err := h.Store.CompleteCampaign(r.Context(), campID, p.AccountID, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.emitAudit(r.Context(), auditCampaignComp, p.AccountID, audit.Ref("promotion_campaign", campID), audit.Failed)
		h.writeStoreErr(w, r, err)
		return
	}
	h.emitAudit(r.Context(), auditCampaignComp, p.AccountID, audit.Ref("promotion_campaign", res.Campaign.CampaignID), audit.Succeeded)
	var settleDTO *SettlementSummaryData
	if res.Settlement != nil {
		settleDTO = toSettlementSummaryData(*res.Settlement)
	}
	cards := h.hydrateProfiles(r.Context(), []string{res.Campaign.AdvertiserAccountID})
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, CampaignRefundData{
		Campaign:      toCampaignData(res.Campaign, cards),
		RefundedCents: res.RefundedCents,
		Settlement:    settleDTO,
	})
}

func (h Handlers) adminListCampaigns(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	page, pageSize, ok := parsePageParams(r)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "promotions.invalid_input")
		return
	}
	q := r.URL.Query()
	var advUID int64
	if rawUID := strings.TrimSpace(q.Get("advertiserUid")); rawUID != "" {
		v, err := strconv.ParseInt(rawUID, 10, 64)
		if err != nil || v <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "promotions.invalid_input")
			return
		}
		advUID = v
	}
	res, err := h.Store.ListCampaigns(r.Context(), api.ListCampaignsQuery{
		AdvertiserUID: advUID,
		Status:        strings.TrimSpace(q.Get("status")),
		Page:          page,
		PageSize:      pageSize,
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	ids := make([]string, 0, len(res.Items))
	for _, c := range res.Items {
		ids = append(ids, c.AdvertiserAccountID)
	}
	cards := h.hydrateProfiles(r.Context(), ids)
	out := make([]CampaignData, 0, len(res.Items))
	for _, c := range res.Items {
		out = append(out, toCampaignData(c, cards))
	}
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, out, buildPageMeta(page, pageSize, res.Total))
}

func (h Handlers) adminApproveCampaign(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	rel, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer rel()

	campID := strings.TrimSpace(r.PathValue("campaignId"))
	camp, err := h.Store.ApproveCampaign(r.Context(), campID, p.AccountID, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.emitAudit(r.Context(), auditCampaignApprove, p.AccountID, audit.Ref("promotion_campaign", campID), audit.Failed)
		h.writeStoreErr(w, r, err)
		return
	}
	h.emitAudit(r.Context(), auditCampaignApprove, p.AccountID, audit.Ref("promotion_campaign", camp.CampaignID), audit.Succeeded)
	cards := h.hydrateProfiles(r.Context(), []string{camp.AdvertiserAccountID})
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, toCampaignData(camp, cards))
}

func (h Handlers) adminRejectCampaign(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	rel, ok := h.admit(w, r, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer rel()

	var req RejectCampaignRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	campID := strings.TrimSpace(r.PathValue("campaignId"))
	res, err := h.Store.RejectCampaign(r.Context(), campID, p.AccountID, req.Reason, clock.Now(h.Clock).UnixMilli())
	if err != nil {
		h.emitAudit(r.Context(), auditCampaignReject, p.AccountID, audit.Ref("promotion_campaign", campID), audit.Failed)
		h.writeStoreErr(w, r, err)
		return
	}
	h.emitAudit(r.Context(), auditCampaignReject, p.AccountID, audit.Ref("promotion_campaign", res.Campaign.CampaignID), audit.Succeeded)
	var settleDTO *SettlementSummaryData
	if res.Settlement != nil {
		settleDTO = toSettlementSummaryData(*res.Settlement)
	}
	cards := h.hydrateProfiles(r.Context(), []string{res.Campaign.AdvertiserAccountID})
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, CampaignRefundData{
		Campaign:      toCampaignData(res.Campaign, cards),
		RefundedCents: res.RefundedCents,
		Settlement:    settleDTO,
	})
}

func (h Handlers) recordEvent(w http.ResponseWriter, r *http.Request, p *access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	subject := admission.Subject{}
	viewerID := ""
	if p != nil && p.AccountID != "" {
		viewerID = p.AccountID
		subject = admission.VerifiedUUID(viewerID)
	}
	rel, ok := h.admit(w, r, admission.Interaction, subject)
	if !ok {
		return
	}
	defer rel()

	var req RecordEventRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	res, err := h.Store.RecordEvent(r.Context(), api.RecordEventInput{
		ImpressionToken: req.ImpressionToken,
		EventType:       req.EventType,
		ViewerAccountID: viewerID,
		Now:             clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, RecordEventData{
		EventID:             res.EventID,
		CampaignID:          res.CampaignID,
		CreativeID:          res.CreativeID,
		EventType:           res.EventType,
		Recorded:            res.Recorded,
		Deduplicated:        res.Deduplicated,
		ChargedCents:        res.ChargedCents,
		RemainingBudgetCent: res.RemainingBudgetCent,
		CampaignStatus:      res.CampaignStatus,
	})
}

func (h Handlers) addNegativeFeedback(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	rel, ok := h.admit(w, r, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !ok {
		return
	}
	defer rel()

	var req CreateFeedbackRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	fb, err := h.Store.AddNegativeFeedback(r.Context(), api.CreateFeedbackInput{
		ViewerAccountID: p.AccountID,
		Scope:           req.Scope,
		TargetValue:     req.TargetValue,
		Reason:          req.Reason,
		Now:             clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.Created(w, r, toNegativeFeedbackData(fb))
}

func (h Handlers) listNegativeFeedback(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	items, err := h.Store.ListNegativeFeedback(r.Context(), p.AccountID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	out := make([]NegativeFeedbackData, 0, len(items))
	for _, it := range items {
		out = append(out, toNegativeFeedbackData(it))
	}
	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, out)
}

func (h Handlers) deleteNegativeFeedback(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if !h.requireStore(w, r) {
		return
	}
	if err := h.Store.DeleteNegativeFeedback(r.Context(), p.AccountID, strings.TrimSpace(r.PathValue("feedbackId"))); err != nil {
		h.writeStoreErr(w, r, err)
		return
	}
	h.Responder.NoContent(w, r)
}
