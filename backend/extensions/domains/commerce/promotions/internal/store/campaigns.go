package store

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/billing"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/internal/token"
)

const (
	maxCampaignTitleRunes   = 140
	maxCreativeTitleRunes   = 120
	maxCreativeSummaryRunes = 400
	maxCampaignTargets      = 24
	maxFeedbackTargetRunes  = 160
	maxFeedbackReasonRunes  = 300
	maxCandidateCampaigns   = 200
	impressionTokenTTLMs    = int64(24 * time.Hour / time.Millisecond)
)

// CreateCampaign creates a self-serve native promotion campaign, freezes its full budget
// in escrow via commerce.settlement@1.0.0, and binds any creative cover asset reference.
func (s *PromotionStore) CreateCampaign(ctx context.Context, in api.CreateCampaignInput) (api.Campaign, error) {
	cfg := s.settings(ctx)
	if !cfg.Enabled {
		return api.Campaign{}, api.ErrDisabled
	}
	if !cfg.NativeAdsEnabled {
		return api.Campaign{}, api.ErrNativeAdsDisabled
	}
	if s.Settlement == nil {
		return api.Campaign{}, api.ErrSettlementUnavailable
	}

	advID := strings.TrimSpace(in.AdvertiserAccountID)
	title := strings.TrimSpace(in.Title)
	creativeTitle := strings.TrimSpace(in.CreativeTitle)
	creativeSummary := strings.TrimSpace(in.CreativeSummary)
	coverKey := strings.TrimSpace(in.CoverKey)
	targetKind := strings.ToLower(strings.TrimSpace(in.TargetKind))
	targetID := strings.TrimSpace(in.TargetID)
	model := strings.ToLower(strings.TrimSpace(in.BillingModel))

	if advID == "" || title == "" || creativeTitle == "" {
		return api.Campaign{}, api.ErrInvalidInput
	}
	if utf8.RuneCountInString(title) > maxCampaignTitleRunes ||
		utf8.RuneCountInString(creativeTitle) > maxCreativeTitleRunes ||
		utf8.RuneCountInString(creativeSummary) > maxCreativeSummaryRunes ||
		len(coverKey) > 512 || len(targetID) > 128 {
		return api.Campaign{}, api.ErrInvalidInput
	}
	if targetKind != "" && !api.ValidWorkKind(targetKind) {
		return api.Campaign{}, api.ErrInvalidWorkRef
	}
	if (targetKind == "") != (targetID == "") {
		return api.Campaign{}, api.ErrInvalidWorkRef
	}
	landingURL, err := api.ValidateLandingURL(in.LandingURL)
	if err != nil {
		return api.Campaign{}, err
	}
	if !api.ValidBillingModel(model) {
		return api.Campaign{}, api.ErrInvalidInput
	}
	if model == api.BillingModelCPM && in.BidCents < cfg.MinCpmCents {
		return api.Campaign{}, api.ErrInvalidBid
	}
	if model == api.BillingModelCPC && in.BidCents <= 0 {
		return api.Campaign{}, api.ErrInvalidBid
	}
	unitCost := api.UnitCostCents(model, in.BidCents)
	if in.BudgetCents < cfg.MinCampaignBudgetCents || in.BudgetCents < unitCost {
		return api.Campaign{}, api.ErrInvalidBudget
	}
	rawCur := strings.TrimSpace(in.Currency)
	if rawCur == "" {
		rawCur = api.DefaultCurrency
	}
	cur, err := billing.NormalizeCurrency(rawCur)
	if err != nil {
		return api.Campaign{}, api.ErrInvalidCurrency
	}

	targetKinds, err := validateBriefKinds(in.TargetKinds)
	if err != nil {
		return api.Campaign{}, err
	}
	targetPartitions := api.NormalizeSlugList(in.TargetPartitions, maxCampaignTargets)
	targetTags := api.NormalizeSlugList(in.TargetTags, maxCampaignTargets)

	now := s.nowMilli(in.Now)
	startAt := in.StartAt
	if startAt <= 0 {
		startAt = now
	}
	if in.EndAt > 0 && in.EndAt <= startAt {
		return api.Campaign{}, api.ErrInvalidSchedule
	}
	dailyCap := in.DailyCapPerViewer
	if dailyCap < 0 {
		return api.Campaign{}, api.ErrInvalidInput
	}
	if dailyCap == 0 {
		dailyCap = cfg.DefaultViewerDailyCapPerCampaign
	}

	campaignID, err := s.newID(now)
	if err != nil {
		return api.Campaign{}, err
	}
	creativeID, err := s.newID(now)
	if err != nil {
		return api.Campaign{}, err
	}
	escrowID := "promo:" + campaignID

	if _, sErr := s.Settlement.FreezeEscrow(s.detachTx(ctx), api.EscrowFreezeInput{
		EscrowID:       escrowID,
		PayerAccountID: advID,
		Category:       "native_promotion",
		RefID:          campaignID,
		AmountCents:    in.BudgetCents,
		Currency:       cur,
		IdempotencyKey: "promo-campaign-freeze:" + campaignID,
		Now:            now,
	}); sErr != nil {
		return api.Campaign{}, s.mapFreezeError(ctx, advID, cur, in.BudgetCents, sErr)
	}

	status := api.CampaignStatusActive
	if cfg.RequireCampaignReview {
		status = api.CampaignStatusPendingReview
	}

	doc := campaignDoc{
		CampaignID:          campaignID,
		AdvertiserAccountID: advID,
		AdvertiserUID:       in.AdvertiserUID,
		Title:               title,
		CreativeID:          creativeID,
		TargetKind:          targetKind,
		TargetID:            targetID,
		CreativeTitle:       creativeTitle,
		CreativeSummary:     creativeSummary,
		CoverKey:            coverKey,
		LandingURL:          landingURL,
		BillingModel:        model,
		BidCents:            in.BidCents,
		BudgetCents:         in.BudgetCents,
		SpentCents:          0,
		Currency:            cur,
		EscrowID:            escrowID,
		TargetPartitions:    targetPartitions,
		TargetTags:          targetTags,
		TargetKinds:         targetKinds,
		DailyCapPerViewer:   dailyCap,
		Status:              status,
		StartAt:             startAt,
		EndAt:               in.EndAt,
		Impressions:         0,
		Clicks:              0,
		CreatedAt:           now,
		UpdatedAt:           now,
	}

	col, err := s.col(colCampaigns)
	if err != nil {
		s.compensateCampaignFreeze(ctx, escrowID, campaignID, in.BudgetCents, now)
		return api.Campaign{}, err
	}
	if err := col.InsertOne(ctx, doc); err != nil {
		s.compensateCampaignFreeze(ctx, escrowID, campaignID, in.BudgetCents, now)
		return api.Campaign{}, err
	}

	if coverKey != "" && s.AssetRefs != nil {
		// Asset attachment is idempotently reconciled with orphan GC and must not undo a funded campaign.
		_ = s.AssetRefs.Attach(s.detachTx(ctx), advID, api.PurposePromoCreative, "campaign/"+campaignID, "cover", coverKey)
	}
	return doc.toAPI(), nil
}

func (s *PromotionStore) compensateCampaignFreeze(ctx context.Context, escrowID, campaignID string, amountCents, now int64) {
	if s.Settlement == nil || amountCents <= 0 {
		return
	}
	// Best-effort Saga compensation refund if local campaign insert fails after escrow freeze.
	_, _ = s.Settlement.RefundEscrow(s.detachTx(ctx), api.EscrowRefundInput{
		EscrowID:       escrowID,
		AmountCents:    amountCents,
		IdempotencyKey: "promo-campaign-rollback:" + campaignID,
		Now:            now,
	})
}

// GetCampaign loads one campaign by campaignId.
func (s *PromotionStore) GetCampaign(ctx context.Context, campaignID string) (api.Campaign, error) {
	id := strings.TrimSpace(campaignID)
	if id == "" {
		return api.Campaign{}, api.ErrCampaignNotFound
	}
	col, err := s.col(colCampaigns)
	if err != nil {
		return api.Campaign{}, err
	}
	var doc campaignDoc
	err = col.FindOne(ctx, datastore.Eq("campaignId", id), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Campaign{}, api.ErrCampaignNotFound
	}
	if err != nil {
		return api.Campaign{}, err
	}
	return doc.toAPI(), nil
}

// ListCampaigns lists campaigns filtered by owner, advertiserUid, and status.
func (s *PromotionStore) ListCampaigns(ctx context.Context, q api.ListCampaignsQuery) (api.CampaignPage, error) {
	col, err := s.col(colCampaigns)
	if err != nil {
		return api.CampaignPage{}, err
	}
	page, pageSize := clampPage(q.Page, q.PageSize)
	var conds []datastore.Filter
	if adv := strings.TrimSpace(q.AdvertiserAccountID); adv != "" {
		conds = append(conds, datastore.Eq("advertiserAccountId", adv))
	}
	if q.AdvertiserUID > 0 {
		conds = append(conds, datastore.Eq("advertiserUid", q.AdvertiserUID))
	}
	if st := strings.ToLower(strings.TrimSpace(q.Status)); st != "" {
		conds = append(conds, datastore.Eq("status", st))
	}
	filter := datastore.And(conds...)

	total, err := col.Count(ctx, filter)
	if err != nil {
		return api.CampaignPage{}, err
	}
	skip := int64((page - 1) * pageSize)
	var docs []campaignDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("campaignId")},
		Skip:  skip,
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return api.CampaignPage{}, err
	}
	items := make([]api.Campaign, 0, len(docs))
	for _, d := range docs {
		items = append(items, d.toAPI())
	}
	return api.CampaignPage{Items: items, Total: total}, nil
}

// UpdateCampaign updates editable targeting, schedule, bid, and creative fields on an owned campaign.
// Mutating creative text, cover, or landingUrl re-triggers pending_review when requireCampaignReview is enabled.
func (s *PromotionStore) UpdateCampaign(ctx context.Context, in api.UpdateCampaignInput) (api.Campaign, error) {
	id := strings.TrimSpace(in.CampaignID)
	advID := strings.TrimSpace(in.AdvertiserAccountID)
	if id == "" || advID == "" {
		return api.Campaign{}, api.ErrInvalidInput
	}
	col, err := s.col(colCampaigns)
	if err != nil {
		return api.Campaign{}, err
	}
	var cur campaignDoc
	err = col.FindOne(ctx, datastore.Eq("campaignId", id), datastore.FindOneOptions{}, &cur)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Campaign{}, api.ErrCampaignNotFound
	}
	if err != nil {
		return api.Campaign{}, err
	}
	if cur.AdvertiserAccountID != advID {
		return api.Campaign{}, api.ErrCampaignForbidden
	}
	if cur.Status == api.CampaignStatusCompleted || cur.Status == api.CampaignStatusRejected || cur.Status == api.CampaignStatusExhausted {
		return api.Campaign{}, api.ErrInvalidCampaignState
	}

	cfg := s.settings(ctx)
	now := s.nowMilli(in.Now)
	mut := datastore.NewMutation().Set("updatedAt", now)
	creativeChanged := false
	newCoverKey := ""

	if in.Title != nil {
		v := strings.TrimSpace(*in.Title)
		if v == "" || utf8.RuneCountInString(v) > maxCampaignTitleRunes {
			return api.Campaign{}, api.ErrInvalidInput
		}
		mut = mut.Set("title", v)
	}
	if in.CreativeTitle != nil {
		v := strings.TrimSpace(*in.CreativeTitle)
		if v == "" || utf8.RuneCountInString(v) > maxCreativeTitleRunes {
			return api.Campaign{}, api.ErrInvalidInput
		}
		mut = mut.Set("creativeTitle", v)
		creativeChanged = true
	}
	if in.CreativeSummary != nil {
		v := strings.TrimSpace(*in.CreativeSummary)
		if utf8.RuneCountInString(v) > maxCreativeSummaryRunes {
			return api.Campaign{}, api.ErrInvalidInput
		}
		mut = mut.Set("creativeSummary", v)
		creativeChanged = true
	}
	if in.CoverKey != nil {
		v := strings.TrimSpace(*in.CoverKey)
		if len(v) > 512 {
			return api.Campaign{}, api.ErrInvalidInput
		}
		mut = mut.Set("coverKey", v)
		newCoverKey = v
		creativeChanged = true
	}
	if in.LandingURL != nil {
		u, uErr := api.ValidateLandingURL(*in.LandingURL)
		if uErr != nil {
			return api.Campaign{}, uErr
		}
		mut = mut.Set("landingUrl", u)
		creativeChanged = true
	}
	if in.BidCents != nil {
		bid := *in.BidCents
		if cur.BillingModel == api.BillingModelCPM && bid < cfg.MinCpmCents {
			return api.Campaign{}, api.ErrInvalidBid
		}
		if cur.BillingModel == api.BillingModelCPC && bid <= 0 {
			return api.Campaign{}, api.ErrInvalidBid
		}
		mut = mut.Set("bidCents", bid)
	}
	if in.TargetPartitions != nil {
		mut = mut.Set("targetPartitions", api.NormalizeSlugList(*in.TargetPartitions, maxCampaignTargets))
	}
	if in.TargetTags != nil {
		mut = mut.Set("targetTags", api.NormalizeSlugList(*in.TargetTags, maxCampaignTargets))
	}
	if in.TargetKinds != nil {
		kinds, kErr := validateBriefKinds(*in.TargetKinds)
		if kErr != nil {
			return api.Campaign{}, kErr
		}
		mut = mut.Set("targetKinds", kinds)
	}
	if in.DailyCapPerViewer != nil {
		if *in.DailyCapPerViewer <= 0 {
			return api.Campaign{}, api.ErrInvalidInput
		}
		mut = mut.Set("dailyCapPerViewer", *in.DailyCapPerViewer)
	}
	startAt := cur.StartAt
	endAt := cur.EndAt
	if in.StartAt != nil {
		startAt = *in.StartAt
		mut = mut.Set("startAt", startAt)
	}
	if in.EndAt != nil {
		endAt = *in.EndAt
		mut = mut.Set("endAt", endAt)
	}
	if endAt > 0 && endAt <= startAt {
		return api.Campaign{}, api.ErrInvalidSchedule
	}
	if creativeChanged && cfg.RequireCampaignReview && cur.Status == api.CampaignStatusActive {
		mut = mut.Set("status", api.CampaignStatusPendingReview)
	}

	var updated campaignDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.And(datastore.Eq("campaignId", id), datastore.Eq("advertiserAccountId", advID)),
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Campaign{}, api.ErrCampaignNotFound
	}
	if err != nil {
		return api.Campaign{}, err
	}
	if newCoverKey != "" && s.AssetRefs != nil {
		// Asset reference updates reconcile with orphan GC asynchronously without blocking campaign edits.
		_ = s.AssetRefs.Attach(s.detachTx(ctx), advID, api.PurposePromoCreative, "campaign/"+id, "cover", newCoverKey)
	}
	return updated.toAPI(), nil
}

// PauseCampaign pauses an active campaign owned by advertiserAccountID.
func (s *PromotionStore) PauseCampaign(ctx context.Context, campaignID, advertiserAccountID string, now int64) (api.Campaign, error) {
	return s.transitionOwnedCampaign(ctx, campaignID, advertiserAccountID, api.CampaignStatusActive, api.CampaignStatusPaused, now)
}

// ResumeCampaign resumes a paused campaign that still has sufficient remaining budget.
func (s *PromotionStore) ResumeCampaign(ctx context.Context, campaignID, advertiserAccountID string, now int64) (api.Campaign, error) {
	id := strings.TrimSpace(campaignID)
	advID := strings.TrimSpace(advertiserAccountID)
	if id == "" || advID == "" {
		return api.Campaign{}, api.ErrInvalidInput
	}
	col, err := s.col(colCampaigns)
	if err != nil {
		return api.Campaign{}, err
	}
	var cur campaignDoc
	err = col.FindOne(ctx, datastore.Eq("campaignId", id), datastore.FindOneOptions{}, &cur)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Campaign{}, api.ErrCampaignNotFound
	}
	if err != nil {
		return api.Campaign{}, err
	}
	if cur.AdvertiserAccountID != advID {
		return api.Campaign{}, api.ErrCampaignForbidden
	}
	if cur.Status != api.CampaignStatusPaused {
		return api.Campaign{}, api.ErrInvalidCampaignState
	}
	now = s.nowMilli(now)
	if cur.EndAt > 0 && now >= cur.EndAt {
		return api.Campaign{}, api.ErrInvalidSchedule
	}
	unitCost := api.UnitCostCents(cur.BillingModel, cur.BidCents)
	if cur.BudgetCents-cur.SpentCents < unitCost {
		return api.Campaign{}, api.ErrBudgetExhausted
	}
	return s.transitionOwnedCampaign(ctx, id, advID, api.CampaignStatusPaused, api.CampaignStatusActive, now)
}

func (s *PromotionStore) transitionOwnedCampaign(ctx context.Context, campaignID, advertiserAccountID, fromStatus, toStatus string, now int64) (api.Campaign, error) {
	id := strings.TrimSpace(campaignID)
	advID := strings.TrimSpace(advertiserAccountID)
	if id == "" || advID == "" {
		return api.Campaign{}, api.ErrInvalidInput
	}
	now = s.nowMilli(now)
	col, err := s.col(colCampaigns)
	if err != nil {
		return api.Campaign{}, err
	}
	var cur campaignDoc
	err = col.FindOne(ctx, datastore.Eq("campaignId", id), datastore.FindOneOptions{}, &cur)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Campaign{}, api.ErrCampaignNotFound
	}
	if err != nil {
		return api.Campaign{}, err
	}
	if cur.AdvertiserAccountID != advID {
		return api.Campaign{}, api.ErrCampaignForbidden
	}
	if cur.Status != fromStatus {
		return api.Campaign{}, api.ErrInvalidCampaignState
	}
	var updated campaignDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("campaignId", id),
			datastore.Eq("advertiserAccountId", advID),
			datastore.Eq("status", fromStatus),
		),
		datastore.NewMutation().Set("status", toStatus).Set("updatedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Campaign{}, api.ErrInvalidCampaignState
	}
	if err != nil {
		return api.Campaign{}, err
	}
	return updated.toAPI(), nil
}

// CompleteCampaign stops an active, paused, pending_review, or exhausted campaign and refunds
// any unspent escrowed budget (budgetCents - spentCents) via commerce.settlement@1.0.0.
func (s *PromotionStore) CompleteCampaign(ctx context.Context, campaignID, advertiserAccountID string, now int64) (api.CampaignRefundOutcome, error) {
	id := strings.TrimSpace(campaignID)
	advID := strings.TrimSpace(advertiserAccountID)
	if id == "" || advID == "" {
		return api.CampaignRefundOutcome{}, api.ErrInvalidInput
	}
	now = s.nowMilli(now)
	col, err := s.col(colCampaigns)
	if err != nil {
		return api.CampaignRefundOutcome{}, err
	}
	var cur campaignDoc
	err = col.FindOne(ctx, datastore.Eq("campaignId", id), datastore.FindOneOptions{}, &cur)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.CampaignRefundOutcome{}, api.ErrCampaignNotFound
	}
	if err != nil {
		return api.CampaignRefundOutcome{}, err
	}
	if cur.AdvertiserAccountID != advID {
		return api.CampaignRefundOutcome{}, api.ErrCampaignForbidden
	}
	if cur.Status == api.CampaignStatusCompleted && cur.EscrowRefunded {
		return api.CampaignRefundOutcome{Campaign: cur.toAPI()}, nil
	}
	if cur.Status == api.CampaignStatusRejected {
		return api.CampaignRefundOutcome{}, api.ErrInvalidCampaignState
	}
	if cur.BudgetCents > cur.SpentCents && s.Settlement == nil {
		return api.CampaignRefundOutcome{}, api.ErrSettlementUnavailable
	}

	// Atomically freeze campaign status FIRST so concurrent impression/click billing cannot spend more cents.
	var finalized campaignDoc
	if cur.Status == api.CampaignStatusCompleted {
		finalized = cur
	} else {
		err = col.FindOneAndUpdate(
			ctx,
			datastore.And(
				datastore.Eq("campaignId", id),
				datastore.Eq("advertiserAccountId", advID),
				datastore.In("status", []string{
					api.CampaignStatusPendingReview,
					api.CampaignStatusActive,
					api.CampaignStatusPaused,
					api.CampaignStatusExhausted,
				}),
			),
			datastore.NewMutation().Set("status", api.CampaignStatusCompleted).Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&finalized,
		)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.CampaignRefundOutcome{}, api.ErrInvalidCampaignState
		}
		if err != nil {
			return api.CampaignRefundOutcome{}, err
		}
	}

	unspent := finalized.BudgetCents - finalized.SpentCents
	if unspent <= 0 {
		_, _ = col.UpdateOne(
			ctx,
			datastore.Eq("campaignId", finalized.CampaignID),
			datastore.NewMutation().Set("escrowRefunded", true).Set("updatedAt", now),
			false,
		)
		return api.CampaignRefundOutcome{Campaign: finalized.toAPI(), RefundedCents: 0}, nil
	}
	res, sErr := s.Settlement.RefundEscrow(s.detachTx(ctx), api.EscrowRefundInput{
		EscrowID:       finalized.EscrowID,
		AmountCents:    unspent,
		IdempotencyKey: "promo-campaign-refund:" + finalized.CampaignID,
		Now:            now,
	})
	if sErr != nil {
		return api.CampaignRefundOutcome{}, mapSettlementError(sErr)
	}
	_, _ = col.UpdateOne(
		ctx,
		datastore.Eq("campaignId", finalized.CampaignID),
		datastore.NewMutation().Set("escrowRefunded", true).Set("updatedAt", now),
		false,
	)
	return api.CampaignRefundOutcome{
		Campaign:      finalized.toAPI(),
		RefundedCents: unspent,
		Settlement:    &res,
	}, nil
}

// ApproveCampaign transitions a pending_review campaign into active serving state.
func (s *PromotionStore) ApproveCampaign(ctx context.Context, campaignID, adminAccountID string, now int64) (api.Campaign, error) {
	id := strings.TrimSpace(campaignID)
	if id == "" {
		return api.Campaign{}, api.ErrInvalidInput
	}
	now = s.nowMilli(now)
	col, err := s.col(colCampaigns)
	if err != nil {
		return api.Campaign{}, err
	}
	var cur campaignDoc
	err = col.FindOne(ctx, datastore.Eq("campaignId", id), datastore.FindOneOptions{}, &cur)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Campaign{}, api.ErrCampaignNotFound
	}
	if err != nil {
		return api.Campaign{}, err
	}
	if cur.Status != api.CampaignStatusPendingReview {
		return api.Campaign{}, api.ErrInvalidCampaignState
	}
	var updated campaignDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.And(datastore.Eq("campaignId", id), datastore.Eq("status", api.CampaignStatusPendingReview)),
		datastore.NewMutation().
			Set("status", api.CampaignStatusActive).
			Set("rejectionReason", "").
			Set("updatedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Campaign{}, api.ErrInvalidCampaignState
	}
	if err != nil {
		return api.Campaign{}, err
	}
	s.notifySystem(ctx, updated.AdvertiserAccountID, adminAccountID, 0, "promotion_campaign", updated.CampaignID, "promotions.notice_campaign_approved", updated.Title, "/promotions/campaigns/"+updated.CampaignID)
	return updated.toAPI(), nil
}

// RejectCampaign rejects a pending_review campaign and refunds its full frozen unspent escrow.
func (s *PromotionStore) RejectCampaign(ctx context.Context, campaignID, adminAccountID, reason string, now int64) (api.CampaignRefundOutcome, error) {
	id := strings.TrimSpace(campaignID)
	trimmedReason := strings.TrimSpace(reason)
	if id == "" || utf8.RuneCountInString(trimmedReason) > maxDisputeReasonRunes {
		return api.CampaignRefundOutcome{}, api.ErrInvalidInput
	}
	now = s.nowMilli(now)
	col, err := s.col(colCampaigns)
	if err != nil {
		return api.CampaignRefundOutcome{}, err
	}
	var cur campaignDoc
	err = col.FindOne(ctx, datastore.Eq("campaignId", id), datastore.FindOneOptions{}, &cur)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.CampaignRefundOutcome{}, api.ErrCampaignNotFound
	}
	if err != nil {
		return api.CampaignRefundOutcome{}, err
	}
	if cur.Status == api.CampaignStatusRejected && cur.EscrowRefunded {
		return api.CampaignRefundOutcome{Campaign: cur.toAPI()}, nil
	}
	if cur.Status != api.CampaignStatusPendingReview && cur.Status != api.CampaignStatusRejected {
		return api.CampaignRefundOutcome{}, api.ErrInvalidCampaignState
	}
	if cur.BudgetCents > cur.SpentCents && s.Settlement == nil {
		return api.CampaignRefundOutcome{}, api.ErrSettlementUnavailable
	}

	var rejected campaignDoc
	if cur.Status == api.CampaignStatusRejected {
		rejected = cur
	} else {
		err = col.FindOneAndUpdate(
			ctx,
			datastore.And(datastore.Eq("campaignId", id), datastore.Eq("status", api.CampaignStatusPendingReview)),
			datastore.NewMutation().
				Set("status", api.CampaignStatusRejected).
				Set("rejectionReason", trimmedReason).
				Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&rejected,
		)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.CampaignRefundOutcome{}, api.ErrInvalidCampaignState
		}
		if err != nil {
			return api.CampaignRefundOutcome{}, err
		}
	}

	unspent := rejected.BudgetCents - rejected.SpentCents
	var resPtr *api.SettlementResult
	if unspent > 0 {
		res, sErr := s.Settlement.RefundEscrow(s.detachTx(ctx), api.EscrowRefundInput{
			EscrowID:       rejected.EscrowID,
			AmountCents:    unspent,
			IdempotencyKey: "promo-campaign-refund:" + rejected.CampaignID,
			Now:            now,
		})
		if sErr != nil {
			return api.CampaignRefundOutcome{}, mapSettlementError(sErr)
		}
		resPtr = &res
	}
	_, _ = col.UpdateOne(
		ctx,
		datastore.Eq("campaignId", rejected.CampaignID),
		datastore.NewMutation().Set("escrowRefunded", true).Set("updatedAt", now),
		false,
	)
	s.notifySystem(ctx, rejected.AdvertiserAccountID, adminAccountID, 0, "promotion_campaign", rejected.CampaignID, "promotions.notice_campaign_rejected", trimmedReason, "/promotions/campaigns/"+rejected.CampaignID)
	return api.CampaignRefundOutcome{
		Campaign:      rejected.toAPI(),
		RefundedCents: unspent,
		Settlement:    resPtr,
	}, nil
}

// SelectSlots implements promotions.feed-injector@1.0.0 with youth/VIP suppression,
// targeting, negative-feedback filtering, atomic per-viewer frequency capping, and
// HMAC-SHA256 impression token minting.
func (s *PromotionStore) SelectSlots(ctx context.Context, req api.PromotionRequest) ([]api.PromotedSlot, error) {
	cfg := s.settings(ctx)
	if !cfg.Enabled || !cfg.NativeAdsEnabled {
		return nil, nil
	}
	if req.YouthOnly && cfg.SuppressAdsInYouthMode {
		return nil, nil
	}
	if req.ViewerIsVIP && cfg.SuppressAdsForVip {
		return nil, nil
	}
	if cfg.AdInjectEveryNOrganic <= 0 || cfg.MaxAdsPerPage <= 0 {
		return nil, nil
	}
	if len(req.OrganicKeys) < cfg.AdInjectEveryNOrganic {
		return nil, nil
	}

	possibleSlots := len(req.OrganicKeys) / cfg.AdInjectEveryNOrganic
	want := min(possibleSlots, cfg.MaxAdsPerPage)
	if want <= 0 {
		return nil, nil
	}

	now := s.nowMilli(0)
	dayKey := utcDayKey(now)
	viewerID := strings.TrimSpace(req.ViewerAccountID)

	totalToday := 0
	perCampaignCount := map[string]int{}
	fbCreative := map[string]bool{}
	fbCampaign := map[string]bool{}
	fbAdvertiser := map[string]bool{}
	fbCategory := map[string]bool{}

	var freqCol datastore.Collection
	if viewerID != "" {
		var err error
		freqCol, err = s.col(colViewerFreq)
		if err != nil {
			return nil, err
		}
		var freqRows []viewerFreqDoc
		if err := freqCol.Find(
			ctx,
			datastore.And(datastore.Eq("viewerAccountId", viewerID), datastore.Eq("dayKey", dayKey)),
			datastore.FindOptions{},
			&freqRows,
		); err != nil {
			return nil, err
		}
		for _, r := range freqRows {
			perCampaignCount[r.CampaignID] = r.Count
			totalToday += r.Count
		}
		if cfg.DefaultViewerDailyTotalCap > 0 && totalToday >= cfg.DefaultViewerDailyTotalCap {
			return nil, nil
		}

		fbCol, err := s.col(colNegativeFeedback)
		if err != nil {
			return nil, err
		}
		var fbRows []negativeFeedbackDoc
		if err := fbCol.Find(ctx, datastore.Eq("viewerAccountId", viewerID), datastore.FindOptions{}, &fbRows); err != nil {
			return nil, err
		}
		for _, fb := range fbRows {
			val := strings.ToLower(strings.TrimSpace(fb.TargetValue))
			switch fb.Scope {
			case api.FeedbackScopeCreative:
				fbCreative[fb.TargetValue] = true
				fbCreative[val] = true
			case api.FeedbackScopeCampaign:
				fbCampaign[fb.TargetValue] = true
				fbCampaign[val] = true
			case api.FeedbackScopeAdvertiser:
				fbAdvertiser[fb.TargetValue] = true
				fbAdvertiser[val] = true
			case api.FeedbackScopeCategory:
				fbCategory[val] = true
			}
		}
	}

	campCol, err := s.col(colCampaigns)
	if err != nil {
		return nil, err
	}
	var candidates []campaignDoc
	if err := campCol.Find(
		ctx,
		datastore.And(
			datastore.Eq("status", api.CampaignStatusActive),
			datastore.Lte("startAt", now),
			datastore.Or(
				datastore.Exists("endAt", false),
				datastore.Eq("endAt", int64(0)),
				datastore.Gt("endAt", now),
			),
		),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("bidCents"), datastore.Desc("createdAt"), datastore.Asc("campaignId")},
			Limit: maxCandidateCampaigns,
		},
		&candidates,
	); err != nil {
		return nil, err
	}
	if len(candidates) == 0 {
		return nil, nil
	}

	reqPartition := strings.ToLower(strings.TrimSpace(req.Partition))
	reqKind := strings.ToLower(strings.TrimSpace(req.Kind))
	organicSet := toLowerSet(req.OrganicKeys)
	excludedSet := toLowerSet(req.ExcludedKeys)
	blockedAuthors := toLowerSet(req.BlockedAuthors)
	blockedTags := toLowerSet(req.BlockedTags)
	blockedTopics := toLowerSet(req.BlockedTopics)
	disclosureText := defaultSponsoredDisclosure()

	slots := make([]api.PromotedSlot, 0, want)
	for _, c := range candidates {
		if len(slots) >= want {
			break
		}
		if viewerID != "" && cfg.DefaultViewerDailyTotalCap > 0 && totalToday+len(slots) >= cfg.DefaultViewerDailyTotalCap {
			break
		}

		// Budget check.
		unitCost := api.UnitCostCents(c.BillingModel, c.BidCents)
		if c.BudgetCents-c.SpentCents < unitCost {
			continue
		}

		// Partition & kind targeting.
		if len(c.TargetPartitions) > 0 && reqPartition != "" && !containsFold(c.TargetPartitions, reqPartition) {
			continue
		}
		if len(c.TargetKinds) > 0 && reqKind != "" && !containsFold(c.TargetKinds, reqKind) {
			continue
		}

		// Deduplicate against organic items and explicit exclusions.
		targetKey := api.FormatWorkKey(c.TargetKind, c.TargetID)
		if targetKey != "" && (organicSet[targetKey] || excludedSet[targetKey]) {
			continue
		}
		if excludedSet[strings.ToLower(c.CampaignID)] || excludedSet[strings.ToLower(c.CreativeID)] {
			continue
		}

		// Blocked authors, tags, and topics.
		advUIDStr := strconv.FormatInt(c.AdvertiserUID, 10)
		if blockedAuthors[strings.ToLower(c.AdvertiserAccountID)] || (c.AdvertiserUID > 0 && blockedAuthors[advUIDStr]) {
			continue
		}
		if intersectsSet(c.TargetTags, blockedTags) || intersectsSet(c.TargetTags, blockedTopics) || intersectsSet(c.TargetPartitions, blockedTopics) {
			continue
		}

		// Viewer negative feedback exclusions.
		if viewerID != "" {
			if fbCampaign[c.CampaignID] || fbCampaign[strings.ToLower(c.CampaignID)] ||
				fbCreative[c.CreativeID] || fbCreative[strings.ToLower(c.CreativeID)] ||
				fbAdvertiser[c.AdvertiserAccountID] || fbAdvertiser[strings.ToLower(c.AdvertiserAccountID)] ||
				(c.AdvertiserUID > 0 && fbAdvertiser[advUIDStr]) {
				continue
			}
			if (c.TargetKind != "" && fbCategory[strings.ToLower(c.TargetKind)]) ||
				intersectsSet(c.TargetPartitions, fbCategory) ||
				intersectsSet(c.TargetTags, fbCategory) {
				continue
			}
		}

		// Per-campaign daily viewer frequency cap.
		capPerCampaign := c.DailyCapPerViewer
		if capPerCampaign <= 0 {
			capPerCampaign = cfg.DefaultViewerDailyCapPerCampaign
		}
		if viewerID != "" && capPerCampaign > 0 && perCampaignCount[c.CampaignID] >= capPerCampaign {
			continue
		}

		// Atomically reserve frequency slot when viewer is authenticated.
		if viewerID != "" && freqCol != nil {
			var freqAfter viewerFreqDoc
			incErr := freqCol.FindOneAndUpdate(
				ctx,
				datastore.And(
					datastore.Eq("viewerAccountId", viewerID),
					datastore.Eq("dayKey", dayKey),
					datastore.Eq("campaignId", c.CampaignID),
				),
				datastore.NewMutation().
					Inc("count", 1).
					Set("updatedAt", now).
					SetOnInsert("createdAt", now),
				datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
				&freqAfter,
			)
			if incErr != nil {
				return nil, incErr
			}
			if capPerCampaign > 0 && freqAfter.Count > capPerCampaign {
				// Concurrent call crossed the per-campaign cap; roll back this excess increment and skip.
				_, _ = freqCol.UpdateOne(
					ctx,
					datastore.And(
						datastore.Eq("viewerAccountId", viewerID),
						datastore.Eq("dayKey", dayKey),
						datastore.Eq("campaignId", c.CampaignID),
					),
					datastore.NewMutation().Inc("count", -1),
					false,
				)
				continue
			}
			perCampaignCount[c.CampaignID] = freqAfter.Count
		}

		tokenID, idErr := s.newID(now)
		if idErr != nil {
			return nil, idErr
		}
		signedTok, signErr := token.Sign(cfg.ImpressionSigningSecret, token.Claims{
			TokenID:         tokenID,
			CampaignID:      c.CampaignID,
			CreativeID:      c.CreativeID,
			ViewerAccountID: viewerID,
			BillingModel:    c.BillingModel,
			BidCents:        c.BidCents,
			IssuedAt:        now,
			ExpiresAt:       now + impressionTokenTTLMs,
		})
		if signErr != nil {
			return nil, signErr
		}

		slots = append(slots, api.PromotedSlot{
			InsertIndex:     (len(slots) + 1) * cfg.AdInjectEveryNOrganic,
			CampaignID:      c.CampaignID,
			CreativeID:      c.CreativeID,
			AdvertiserUID:   c.AdvertiserUID,
			TargetKind:      c.TargetKind,
			TargetID:        c.TargetID,
			Title:           c.CreativeTitle,
			Summary:         c.CreativeSummary,
			CoverURL:        c.CoverKey,
			LandingURL:      c.LandingURL,
			Badge:           api.BadgeSponsored,
			DisclosureText:  disclosureText,
			ImpressionToken: signedTok,
		})
	}

	return slots, nil
}

// RecordEvent verifies the HMAC-signed impressionToken, deduplicates by eventId, atomically
// charges spentCents without exceeding budgetCents, and transitions exhausted campaigns.
func (s *PromotionStore) RecordEvent(ctx context.Context, in api.RecordEventInput) (api.RecordEventOutcome, error) {
	evType := strings.ToLower(strings.TrimSpace(in.EventType))
	if !api.ValidEventType(evType) {
		return api.RecordEventOutcome{}, api.ErrInvalidEventType
	}
	now := s.nowMilli(in.Now)
	cfg := s.settings(ctx)
	claims, err := token.Verify(cfg.ImpressionSigningSecret, in.ImpressionToken, now)
	if err != nil {
		return api.RecordEventOutcome{}, err
	}
	viewerID := strings.TrimSpace(in.ViewerAccountID)
	if claims.ViewerAccountID != "" && viewerID != "" && claims.ViewerAccountID != viewerID {
		return api.RecordEventOutcome{}, api.ErrInvalidImpressionTok
	}

	eventID := claims.TokenID + ":" + evType
	dayKey := utcDayKey(now)
	eventsCol, err := s.col(colEvents)
	if err != nil {
		return api.RecordEventOutcome{}, err
	}
	campCol, err := s.col(colCampaigns)
	if err != nil {
		return api.RecordEventOutcome{}, err
	}

	var errDuplicateEvent = errors.New("promotions: duplicate event")
	var outcome api.RecordEventOutcome
	err = s.withTx(ctx, func(txCtx context.Context) error {
		var camp campaignDoc
		findErr := campCol.FindOne(txCtx, datastore.Eq("campaignId", claims.CampaignID), datastore.FindOneOptions{}, &camp)
		if errors.Is(findErr, datastore.ErrNotFound) {
			return api.ErrCampaignNotFound
		}
		if findErr != nil {
			return findErr
		}

		// Fast-path replay check inside transaction so normal replays never trigger a duplicate-key abort.
		var existing promotionEventDoc
		if exErr := eventsCol.FindOne(txCtx, datastore.Eq("eventId", eventID), datastore.FindOneOptions{}, &existing); exErr == nil {
			outcome = api.RecordEventOutcome{
				EventID:             eventID,
				CampaignID:          camp.CampaignID,
				CreativeID:          claims.CreativeID,
				EventType:           evType,
				Recorded:            false,
				Deduplicated:        true,
				ChargedCents:        0,
				RemainingBudgetCent: max(camp.BudgetCents-camp.SpentCents, 0),
				CampaignStatus:      camp.Status,
			}
			return nil
		} else if !errors.Is(exErr, datastore.ErrNotFound) {
			return exErr
		}

		cost := api.EventCostCents(camp.BillingModel, evType, camp.BidCents)
		unitCost := api.UnitCostCents(camp.BillingModel, camp.BidCents)
		counterField := "impressions"
		if evType == api.EventTypeClick {
			counterField = "clicks"
		}

		// Insert unique eventId record; if a concurrent writer raced ahead, return a non-nil sentinel
		// so the transaction cleanly aborts and the outer path reports deduplication.
		evDoc := promotionEventDoc{
			EventID:         eventID,
			TokenID:         claims.TokenID,
			CampaignID:      camp.CampaignID,
			CreativeID:      claims.CreativeID,
			ViewerAccountID: claims.ViewerAccountID,
			EventType:       evType,
			ChargedCents:    0,
			DayKey:          dayKey,
			CreatedAt:       now,
		}
		if insErr := eventsCol.InsertOne(txCtx, evDoc); insErr != nil {
			if errors.Is(insErr, datastore.ErrDuplicateKey) {
				return errDuplicateEvent
			}
			return insErr
		}

		var updated campaignDoc
		var charged int64
		if cost > 0 {
			updErr := campCol.FindOneAndUpdate(
				txCtx,
				datastore.And(
					datastore.Eq("campaignId", camp.CampaignID),
					datastore.Eq("status", api.CampaignStatusActive),
					datastore.Lte("spentCents", camp.BudgetCents-cost),
				),
				datastore.NewMutation().
					Inc("spentCents", cost).
					Inc(counterField, int64(1)).
					Set("updatedAt", now),
				datastore.FindOneAndUpdateOptions{ReturnAfter: true},
				&updated,
			)
			if errors.Is(updErr, datastore.ErrNotFound) {
				// Campaign is inactive or insufficient remaining budget for another billable unit.
				if camp.Status == api.CampaignStatusActive && camp.BudgetCents-camp.SpentCents < unitCost {
					_, _ = campCol.UpdateOne(
						txCtx,
						datastore.And(datastore.Eq("campaignId", camp.CampaignID), datastore.Eq("status", api.CampaignStatusActive)),
						datastore.NewMutation().Set("status", api.CampaignStatusExhausted).Set("updatedAt", now),
						false,
					)
					camp.Status = api.CampaignStatusExhausted
				}
				outcome = api.RecordEventOutcome{
					EventID:             eventID,
					CampaignID:          camp.CampaignID,
					CreativeID:          claims.CreativeID,
					EventType:           evType,
					Recorded:            true,
					Deduplicated:        false,
					ChargedCents:        0,
					RemainingBudgetCent: max(camp.BudgetCents-camp.SpentCents, 0),
					CampaignStatus:      camp.Status,
				}
				return nil
			}
			if updErr != nil {
				return updErr
			}
			charged = cost
			if _, evUpdErr := eventsCol.UpdateOne(
				txCtx,
				datastore.Eq("eventId", eventID),
				datastore.NewMutation().Set("chargedCents", charged),
				false,
			); evUpdErr != nil {
				return evUpdErr
			}
			if updated.BudgetCents-updated.SpentCents < unitCost {
				if _, exErr := campCol.UpdateOne(
					txCtx,
					datastore.And(datastore.Eq("campaignId", updated.CampaignID), datastore.Eq("status", api.CampaignStatusActive)),
					datastore.NewMutation().Set("status", api.CampaignStatusExhausted).Set("updatedAt", now),
					false,
				); exErr != nil {
					return exErr
				}
				updated.Status = api.CampaignStatusExhausted
			}
		} else {
			updErr := campCol.FindOneAndUpdate(
				txCtx,
				datastore.Eq("campaignId", camp.CampaignID),
				datastore.NewMutation().Inc(counterField, int64(1)).Set("updatedAt", now),
				datastore.FindOneAndUpdateOptions{ReturnAfter: true},
				&updated,
			)
			if updErr != nil {
				return updErr
			}
		}

		outcome = api.RecordEventOutcome{
			EventID:             eventID,
			CampaignID:          updated.CampaignID,
			CreativeID:          claims.CreativeID,
			EventType:           evType,
			Recorded:            true,
			Deduplicated:        false,
			ChargedCents:        charged,
			RemainingBudgetCent: max(updated.BudgetCents-updated.SpentCents, 0),
			CampaignStatus:      updated.Status,
		}
		return nil
	})
	if errors.Is(err, errDuplicateEvent) {
		var camp campaignDoc
		if fErr := campCol.FindOne(ctx, datastore.Eq("campaignId", claims.CampaignID), datastore.FindOneOptions{}, &camp); fErr != nil {
			return api.RecordEventOutcome{}, fErr
		}
		return api.RecordEventOutcome{
			EventID:             eventID,
			CampaignID:          camp.CampaignID,
			CreativeID:          claims.CreativeID,
			EventType:           evType,
			Recorded:            false,
			Deduplicated:        true,
			ChargedCents:        0,
			RemainingBudgetCent: max(camp.BudgetCents-camp.SpentCents, 0),
			CampaignStatus:      camp.Status,
		}, nil
	}
	if err != nil {
		return api.RecordEventOutcome{}, err
	}
	return outcome, nil
}

// AddNegativeFeedback stores an idempotent viewer exclusion rule for native promoted slots.
func (s *PromotionStore) AddNegativeFeedback(ctx context.Context, in api.CreateFeedbackInput) (api.NegativeFeedback, error) {
	viewerID := strings.TrimSpace(in.ViewerAccountID)
	scope := strings.ToLower(strings.TrimSpace(in.Scope))
	target := strings.TrimSpace(in.TargetValue)
	reason := strings.TrimSpace(in.Reason)
	if viewerID == "" || target == "" || utf8.RuneCountInString(target) > maxFeedbackTargetRunes || utf8.RuneCountInString(reason) > maxFeedbackReasonRunes {
		return api.NegativeFeedback{}, api.ErrInvalidInput
	}
	if !api.ValidFeedbackScope(scope) {
		return api.NegativeFeedback{}, api.ErrInvalidFeedbackScope
	}
	if scope == api.FeedbackScopeCategory {
		target = strings.ToLower(target)
	}
	now := s.nowMilli(in.Now)
	feedbackID, err := s.newID(now)
	if err != nil {
		return api.NegativeFeedback{}, err
	}
	col, err := s.col(colNegativeFeedback)
	if err != nil {
		return api.NegativeFeedback{}, err
	}
	var doc negativeFeedbackDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("viewerAccountId", viewerID),
			datastore.Eq("scope", scope),
			datastore.Eq("targetValue", target),
		),
		datastore.NewMutation().
			SetOnInsert("feedbackId", feedbackID).
			SetOnInsert("viewerAccountId", viewerID).
			SetOnInsert("scope", scope).
			SetOnInsert("targetValue", target).
			SetOnInsert("createdAt", now).
			Set("reason", reason),
		datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
		&doc,
	)
	if err != nil {
		return api.NegativeFeedback{}, err
	}
	return doc.toAPI(), nil
}

// ListNegativeFeedback returns all negative feedback exclusion rules owned by viewerAccountID.
func (s *PromotionStore) ListNegativeFeedback(ctx context.Context, viewerAccountID string) ([]api.NegativeFeedback, error) {
	viewerID := strings.TrimSpace(viewerAccountID)
	if viewerID == "" {
		return nil, api.ErrInvalidInput
	}
	col, err := s.col(colNegativeFeedback)
	if err != nil {
		return nil, err
	}
	var docs []negativeFeedbackDoc
	if err := col.Find(
		ctx,
		datastore.Eq("viewerAccountId", viewerID),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("createdAt")}},
		&docs,
	); err != nil {
		return nil, err
	}
	out := make([]api.NegativeFeedback, 0, len(docs))
	for _, d := range docs {
		out = append(out, d.toAPI())
	}
	return out, nil
}

// DeleteNegativeFeedback deletes one viewer-owned negative feedback rule by feedbackId.
func (s *PromotionStore) DeleteNegativeFeedback(ctx context.Context, viewerAccountID, feedbackID string) error {
	viewerID := strings.TrimSpace(viewerAccountID)
	id := strings.TrimSpace(feedbackID)
	if viewerID == "" || id == "" {
		return api.ErrInvalidInput
	}
	col, err := s.col(colNegativeFeedback)
	if err != nil {
		return err
	}
	deleted, err := col.DeleteOne(ctx, datastore.And(datastore.Eq("feedbackId", id), datastore.Eq("viewerAccountId", viewerID)))
	if err != nil {
		return err
	}
	if deleted == 0 {
		return api.ErrFeedbackNotFound
	}
	return nil
}

// CollectAnalytics computes live and daily counters for analytics.collectors@1.
// Uses multi-segment keys (containing two dots) so they integrate with analytics revenue
// rollups ("promotions.revenue.gross_cents") without colliding with leaf locale keys.
func (s *PromotionStore) CollectAnalytics(ctx context.Context, dayKey string) (map[string]int64, error) {
	out := map[string]int64{}
	briefsCol, err := s.col(colBrandBriefs)
	if err != nil {
		return nil, err
	}
	dealsCol, err := s.col(colBrandDeals)
	if err != nil {
		return nil, err
	}
	campCol, err := s.col(colCampaigns)
	if err != nil {
		return nil, err
	}
	eventsCol, err := s.col(colEvents)
	if err != nil {
		return nil, err
	}

	openBriefs, err := briefsCol.Count(ctx, datastore.Eq("status", api.BriefStatusOpen))
	if err != nil {
		return nil, err
	}
	activeEscrowDeals, err := dealsCol.Count(ctx, datastore.In("status", []string{api.DealStatusEscrowFunded, api.DealStatusSubmitted}))
	if err != nil {
		return nil, err
	}
	disputedDeals, err := dealsCol.Count(ctx, datastore.Eq("status", api.DealStatusDisputed))
	if err != nil {
		return nil, err
	}
	activeCampaigns, err := campCol.Count(ctx, datastore.Eq("status", api.CampaignStatusActive))
	if err != nil {
		return nil, err
	}
	pendingCampaigns, err := campCol.Count(ctx, datastore.Eq("status", api.CampaignStatusPendingReview))
	if err != nil {
		return nil, err
	}

	var dailyImpressions, dailyClicks, dailyAdSpend, dailyDealGross int64
	if start, end, ok := dayBoundsMillis(dayKey); ok {
		var evRows []promotionEventDoc
		if evErr := eventsCol.Find(ctx, datastore.Eq("dayKey", strings.TrimSpace(dayKey)), datastore.FindOptions{}, &evRows); evErr != nil {
			return nil, evErr
		}
		for _, r := range evRows {
			if r.EventType == api.EventTypeImpression {
				dailyImpressions++
			} else if r.EventType == api.EventTypeClick {
				dailyClicks++
			}
			dailyAdSpend += r.ChargedCents
		}

		var settledDeals []brandDealDoc
		if dErr := dealsCol.Find(
			ctx,
			datastore.And(
				datastore.Eq("status", api.DealStatusAcceptedSettled),
				datastore.Gte("settledAt", start),
				datastore.Lt("settledAt", end),
			),
			datastore.FindOptions{},
			&settledDeals,
		); dErr != nil {
			return nil, dErr
		}
		for _, d := range settledDeals {
			dailyDealGross += d.QuotedCents
		}
	}

	out["promotions.brand_deals.open_briefs"] = openBriefs
	out["promotions.brand_deals.escrow_funded"] = activeEscrowDeals
	out["promotions.brand_deals.disputed"] = disputedDeals
	out["promotions.campaigns.active"] = activeCampaigns
	out["promotions.campaigns.pending_review"] = pendingCampaigns
	out["promotions.events.daily_impressions"] = dailyImpressions
	out["promotions.events.daily_clicks"] = dailyClicks
	out["promotions.events.daily_spend_cents"] = dailyAdSpend
	out["promotions.revenue.gross_cents"] = dailyAdSpend + dailyDealGross
	return out, nil
}

// ExportAccountData gathers all promotions records associated with accountID for dataexport.sources@1.
func (s *PromotionStore) ExportAccountData(ctx context.Context, accountID string) (api.ExportBundle, error) {
	id := strings.TrimSpace(accountID)
	if id == "" {
		return api.ExportBundle{}, nil
	}
	briefPage, err := s.ListBriefs(ctx, api.ListBriefsQuery{BrandAccountID: id, Page: 1, PageSize: maxPageSize})
	if err != nil {
		return api.ExportBundle{}, err
	}
	dealPage, err := s.ListDeals(ctx, api.ListDealsQuery{AccountID: id, Role: "all", Page: 1, PageSize: maxPageSize})
	if err != nil {
		return api.ExportBundle{}, err
	}
	campPage, err := s.ListCampaigns(ctx, api.ListCampaignsQuery{AdvertiserAccountID: id, Page: 1, PageSize: maxPageSize})
	if err != nil {
		return api.ExportBundle{}, err
	}
	feedback, err := s.ListNegativeFeedback(ctx, id)
	if err != nil {
		return api.ExportBundle{}, err
	}
	return api.ExportBundle{
		Briefs:           briefPage.Items,
		BrandDeals:       dealPage.Items,
		Campaigns:        campPage.Items,
		NegativeFeedback: feedback,
	}, nil
}

// CleanupAccountData anonymizes or deletes private viewer tracking and feedback data on account closure
// while preserving mandatory commercial disclosure records and settled escrow audit trails.
func (s *PromotionStore) CleanupAccountData(ctx context.Context, accountID string) error {
	id := strings.TrimSpace(accountID)
	if id == "" {
		return nil
	}
	fbCol, err := s.col(colNegativeFeedback)
	if err != nil {
		return err
	}
	if _, err := fbCol.DeleteMany(ctx, datastore.Eq("viewerAccountId", id)); err != nil {
		return err
	}
	freqCol, err := s.col(colViewerFreq)
	if err != nil {
		return err
	}
	if _, err := freqCol.DeleteMany(ctx, datastore.Eq("viewerAccountId", id)); err != nil {
		return err
	}
	briefsCol, err := s.col(colBrandBriefs)
	if err != nil {
		return err
	}
	if _, err := briefsCol.UpdateMany(
		ctx,
		datastore.And(datastore.Eq("brandAccountId", id), datastore.Eq("status", api.BriefStatusOpen)),
		datastore.NewMutation().Set("status", api.BriefStatusArchived).Set("updatedAt", s.nowMilli(0)),
	); err != nil {
		return err
	}
	campCol, err := s.col(colCampaigns)
	if err != nil {
		return err
	}
	_, err = campCol.UpdateMany(
		ctx,
		datastore.And(
			datastore.Eq("advertiserAccountId", id),
			datastore.In("status", []string{api.CampaignStatusPendingReview, api.CampaignStatusActive}),
		),
		datastore.NewMutation().Set("status", api.CampaignStatusPaused).Set("updatedAt", s.nowMilli(0)),
	)
	return err
}

func toLowerSet(items []string) map[string]bool {
	out := make(map[string]bool, len(items))
	for _, it := range items {
		v := strings.ToLower(strings.TrimSpace(it))
		if v != "" {
			out[v] = true
		}
	}
	return out
}

func containsFold(items []string, targetLower string) bool {
	for _, it := range items {
		if strings.ToLower(strings.TrimSpace(it)) == targetLower {
			return true
		}
	}
	return false
}

func intersectsSet(items []string, set map[string]bool) bool {
	if len(set) == 0 || len(items) == 0 {
		return false
	}
	for _, it := range items {
		if set[strings.ToLower(strings.TrimSpace(it))] {
			return true
		}
	}
	return false
}
