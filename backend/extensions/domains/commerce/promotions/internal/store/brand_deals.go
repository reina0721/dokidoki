package store

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/billing"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/api"
)

const (
	maxBrandNameRunes       = 120
	maxBriefTitleRunes      = 160
	maxBriefDescRunes       = 4000
	maxDeliverableReqRunes  = 2000
	maxDisclosureLabelRunes = 80
	maxProposalNoteRunes    = 2000
	maxDisputeReasonRunes   = 1000
	maxBriefTargets         = 20
	defaultPageSize         = 20
	maxPageSize             = 100
	maxAutoAcceptBatch      = 200
)

type dealAcceptedEvent struct {
	DealID              string `json:"dealId"`
	BriefID             string `json:"briefId"`
	BrandAccountID      string `json:"brandAccountId"`
	CreatorAccountID    string `json:"creatorAccountId"`
	QuotedCents         int64  `json:"quotedCents"`
	Currency            string `json:"currency"`
	EscrowID            string `json:"escrowId,omitempty"`
	DeliverableWorkKind string `json:"deliverableWorkKind,omitempty"`
	DeliverableWorkID   string `json:"deliverableWorkId,omitempty"`
	SettlementTxID      string `json:"settlementTxId,omitempty"`
	PlatformFeeCents    int64  `json:"platformFeeCents"`
	NetCents            int64  `json:"netCents"`
	ActorAccountID      string `json:"actorAccountId,omitempty"`
	SettledAt           int64  `json:"settledAt"`
}

func clampPage(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = defaultPageSize
	}
	if pageSize > maxPageSize {
		pageSize = maxPageSize
	}
	return page, pageSize
}

func validateBriefKinds(kinds []string) ([]string, error) {
	norm := api.NormalizeSlugList(kinds, maxBriefTargets)
	for _, k := range norm {
		if !api.ValidWorkKind(k) {
			return nil, api.ErrInvalidInput
		}
	}
	return norm, nil
}

// CreateBrief publishes a new official brand sponsorship brief.
func (s *PromotionStore) CreateBrief(ctx context.Context, in api.CreateBriefInput) (api.BrandBrief, error) {
	cfg := s.settings(ctx)
	if !cfg.Enabled {
		return api.BrandBrief{}, api.ErrDisabled
	}
	brandAccountID := strings.TrimSpace(in.BrandAccountID)
	brandName := strings.TrimSpace(in.BrandName)
	title := strings.TrimSpace(in.Title)
	desc := strings.TrimSpace(in.Description)
	reqs := strings.TrimSpace(in.DeliverableRequirements)
	label := strings.TrimSpace(in.DisclosureLabel)
	if brandAccountID == "" || brandName == "" || title == "" || desc == "" {
		return api.BrandBrief{}, api.ErrInvalidInput
	}
	if utf8.RuneCountInString(brandName) > maxBrandNameRunes ||
		utf8.RuneCountInString(title) > maxBriefTitleRunes ||
		utf8.RuneCountInString(desc) > maxBriefDescRunes ||
		utf8.RuneCountInString(reqs) > maxDeliverableReqRunes ||
		utf8.RuneCountInString(label) > maxDisclosureLabelRunes {
		return api.BrandBrief{}, api.ErrInvalidInput
	}
	if in.BudgetMinCents <= 0 || in.BudgetMaxCents < in.BudgetMinCents {
		return api.BrandBrief{}, api.ErrInvalidBudget
	}
	rawCur := strings.TrimSpace(in.Currency)
	if rawCur == "" {
		rawCur = api.DefaultCurrency
	}
	cur, err := billing.NormalizeCurrency(rawCur)
	if err != nil {
		return api.BrandBrief{}, api.ErrInvalidCurrency
	}
	kinds, err := validateBriefKinds(in.TargetKinds)
	if err != nil {
		return api.BrandBrief{}, err
	}
	partitions := api.NormalizeSlugList(in.TargetPartitions, maxBriefTargets)
	now := s.nowMilli(in.Now)
	if in.DeadlineAt != 0 && in.DeadlineAt <= now {
		return api.BrandBrief{}, api.ErrInvalidSchedule
	}
	if label == "" {
		label = defaultDisclosureLabel()
	}

	briefID, err := s.newID(now)
	if err != nil {
		return api.BrandBrief{}, err
	}
	col, err := s.col(colBrandBriefs)
	if err != nil {
		return api.BrandBrief{}, err
	}
	doc := brandBriefDoc{
		BriefID:                 briefID,
		BrandAccountID:          brandAccountID,
		BrandUID:                in.BrandUID,
		BrandName:               brandName,
		Title:                   title,
		Description:             desc,
		BudgetMinCents:          in.BudgetMinCents,
		BudgetMaxCents:          in.BudgetMaxCents,
		Currency:                cur,
		TargetKinds:             kinds,
		TargetPartitions:        partitions,
		DeliverableRequirements: reqs,
		DisclosureLabel:         label,
		Status:                  api.BriefStatusOpen,
		DeadlineAt:              in.DeadlineAt,
		CreatedAt:               now,
		UpdatedAt:               now,
	}
	if err := col.InsertOne(ctx, doc); err != nil {
		return api.BrandBrief{}, err
	}
	return doc.toAPI(), nil
}

// GetBrief loads one brand brief by briefId.
func (s *PromotionStore) GetBrief(ctx context.Context, briefID string) (api.BrandBrief, error) {
	id := strings.TrimSpace(briefID)
	if id == "" {
		return api.BrandBrief{}, api.ErrBriefNotFound
	}
	col, err := s.col(colBrandBriefs)
	if err != nil {
		return api.BrandBrief{}, err
	}
	var doc brandBriefDoc
	err = col.FindOne(ctx, datastore.Eq("briefId", id), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.BrandBrief{}, api.ErrBriefNotFound
	}
	if err != nil {
		return api.BrandBrief{}, err
	}
	return doc.toAPI(), nil
}

// ListBriefs lists brand sponsorship briefs with optional status, partition, kind, and owner filters.
func (s *PromotionStore) ListBriefs(ctx context.Context, q api.ListBriefsQuery) (api.BrandBriefPage, error) {
	col, err := s.col(colBrandBriefs)
	if err != nil {
		return api.BrandBriefPage{}, err
	}
	page, pageSize := clampPage(q.Page, q.PageSize)
	var conds []datastore.Filter
	if st := strings.ToLower(strings.TrimSpace(q.Status)); st != "" {
		if !api.ValidBriefStatus(st) {
			return api.BrandBriefPage{}, api.ErrInvalidInput
		}
		conds = append(conds, datastore.Eq("status", st))
	} else if !q.IncludeAll && strings.TrimSpace(q.BrandAccountID) == "" {
		conds = append(conds, datastore.Eq("status", api.BriefStatusOpen))
	}
	if owner := strings.TrimSpace(q.BrandAccountID); owner != "" {
		conds = append(conds, datastore.Eq("brandAccountId", owner))
	}
	if part := strings.ToLower(strings.TrimSpace(q.Partition)); part != "" {
		conds = append(conds, datastore.Eq("targetPartitions", part))
	}
	if kind := strings.ToLower(strings.TrimSpace(q.Kind)); kind != "" {
		if !api.ValidWorkKind(kind) {
			return api.BrandBriefPage{}, api.ErrInvalidInput
		}
		conds = append(conds, datastore.Eq("targetKinds", kind))
	}
	filter := datastore.And(conds...)

	keyword := strings.ToLower(strings.TrimSpace(q.Query))
	if keyword != "" {
		var allDocs []brandBriefDoc
		if err := col.Find(ctx, filter, datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("briefId")},
			Limit: 1000,
		}, &allDocs); err != nil {
			return api.BrandBriefPage{}, err
		}
		matched := make([]api.BrandBrief, 0, len(allDocs))
		for _, d := range allDocs {
			if strings.Contains(strings.ToLower(d.Title), keyword) ||
				strings.Contains(strings.ToLower(d.BrandName), keyword) ||
				strings.Contains(strings.ToLower(d.BriefID), keyword) {
				matched = append(matched, d.toAPI())
			}
		}
		total := int64(len(matched))
		skip := (page - 1) * pageSize
		if skip >= len(matched) {
			return api.BrandBriefPage{Items: []api.BrandBrief{}, Total: total}, nil
		}
		end := min(skip+pageSize, len(matched))
		return api.BrandBriefPage{Items: matched[skip:end], Total: total}, nil
	}

	total, err := col.Count(ctx, filter)
	if err != nil {
		return api.BrandBriefPage{}, err
	}
	skip := int64((page - 1) * pageSize)
	var docs []brandBriefDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("briefId")},
		Skip:  skip,
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return api.BrandBriefPage{}, err
	}
	items := make([]api.BrandBrief, 0, len(docs))
	for _, d := range docs {
		items = append(items, d.toAPI())
	}
	return api.BrandBriefPage{Items: items, Total: total}, nil
}

// UpdateBrief edits fields or lifecycle status of an owned brand brief.
func (s *PromotionStore) UpdateBrief(ctx context.Context, in api.UpdateBriefInput) (api.BrandBrief, error) {
	briefID := strings.TrimSpace(in.BriefID)
	brandID := strings.TrimSpace(in.BrandAccountID)
	if briefID == "" || brandID == "" {
		return api.BrandBrief{}, api.ErrInvalidInput
	}
	col, err := s.col(colBrandBriefs)
	if err != nil {
		return api.BrandBrief{}, err
	}
	var cur brandBriefDoc
	err = col.FindOne(ctx, datastore.Eq("briefId", briefID), datastore.FindOneOptions{}, &cur)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.BrandBrief{}, api.ErrBriefNotFound
	}
	if err != nil {
		return api.BrandBrief{}, err
	}
	if cur.BrandAccountID != brandID {
		return api.BrandBrief{}, api.ErrDealForbidden
	}

	now := s.nowMilli(in.Now)
	mut := datastore.NewMutation().Set("updatedAt", now)
	minB := cur.BudgetMinCents
	maxB := cur.BudgetMaxCents
	if in.BrandName != nil {
		v := strings.TrimSpace(*in.BrandName)
		if v == "" || utf8.RuneCountInString(v) > maxBrandNameRunes {
			return api.BrandBrief{}, api.ErrInvalidInput
		}
		mut = mut.Set("brandName", v)
	}
	if in.Title != nil {
		v := strings.TrimSpace(*in.Title)
		if v == "" || utf8.RuneCountInString(v) > maxBriefTitleRunes {
			return api.BrandBrief{}, api.ErrInvalidInput
		}
		mut = mut.Set("title", v)
	}
	if in.Description != nil {
		v := strings.TrimSpace(*in.Description)
		if v == "" || utf8.RuneCountInString(v) > maxBriefDescRunes {
			return api.BrandBrief{}, api.ErrInvalidInput
		}
		mut = mut.Set("description", v)
	}
	if in.BudgetMinCents != nil {
		minB = *in.BudgetMinCents
		mut = mut.Set("budgetMinCents", minB)
	}
	if in.BudgetMaxCents != nil {
		maxB = *in.BudgetMaxCents
		mut = mut.Set("budgetMaxCents", maxB)
	}
	if minB <= 0 || maxB < minB {
		return api.BrandBrief{}, api.ErrInvalidBudget
	}
	if in.TargetKinds != nil {
		kinds, kErr := validateBriefKinds(*in.TargetKinds)
		if kErr != nil {
			return api.BrandBrief{}, kErr
		}
		mut = mut.Set("targetKinds", kinds)
	}
	if in.TargetPartitions != nil {
		mut = mut.Set("targetPartitions", api.NormalizeSlugList(*in.TargetPartitions, maxBriefTargets))
	}
	if in.DeliverableRequirements != nil {
		v := strings.TrimSpace(*in.DeliverableRequirements)
		if utf8.RuneCountInString(v) > maxDeliverableReqRunes {
			return api.BrandBrief{}, api.ErrInvalidInput
		}
		mut = mut.Set("deliverableRequirements", v)
	}
	if in.DisclosureLabel != nil {
		v := strings.TrimSpace(*in.DisclosureLabel)
		if utf8.RuneCountInString(v) > maxDisclosureLabelRunes {
			return api.BrandBrief{}, api.ErrInvalidInput
		}
		if v == "" {
			v = defaultDisclosureLabel()
		}
		mut = mut.Set("disclosureLabel", v)
	}
	if in.Status != nil {
		st := strings.ToLower(strings.TrimSpace(*in.Status))
		if !api.ValidBriefStatus(st) {
			return api.BrandBrief{}, api.ErrInvalidInput
		}
		mut = mut.Set("status", st)
	}
	if in.DeadlineAt != nil {
		if *in.DeadlineAt != 0 && *in.DeadlineAt <= now {
			return api.BrandBrief{}, api.ErrInvalidSchedule
		}
		mut = mut.Set("deadlineAt", *in.DeadlineAt)
	}

	var updated brandBriefDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.And(datastore.Eq("briefId", briefID), datastore.Eq("brandAccountId", brandID)),
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.BrandBrief{}, api.ErrBriefNotFound
	}
	if err != nil {
		return api.BrandBrief{}, err
	}
	return updated.toAPI(), nil
}

// SubmitQuote creates a creator quote deal against an open brand sponsorship brief.
func (s *PromotionStore) SubmitQuote(ctx context.Context, in api.SubmitQuoteInput) (api.BrandDeal, error) {
	cfg := s.settings(ctx)
	if !cfg.Enabled {
		return api.BrandDeal{}, api.ErrDisabled
	}
	briefID := strings.TrimSpace(in.BriefID)
	creatorID := strings.TrimSpace(in.CreatorAccountID)
	note := strings.TrimSpace(in.ProposalNote)
	if briefID == "" || creatorID == "" || utf8.RuneCountInString(note) > maxProposalNoteRunes {
		return api.BrandDeal{}, api.ErrInvalidInput
	}
	if in.QuotedCents <= 0 {
		return api.BrandDeal{}, api.ErrInvalidBudget
	}

	briefsCol, err := s.col(colBrandBriefs)
	if err != nil {
		return api.BrandDeal{}, err
	}
	var brief brandBriefDoc
	err = briefsCol.FindOne(ctx, datastore.Eq("briefId", briefID), datastore.FindOneOptions{}, &brief)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.BrandDeal{}, api.ErrBriefNotFound
	}
	if err != nil {
		return api.BrandDeal{}, err
	}
	now := s.nowMilli(in.Now)
	if brief.Status != api.BriefStatusOpen || (brief.DeadlineAt > 0 && now > brief.DeadlineAt) {
		return api.BrandDeal{}, api.ErrBriefNotOpen
	}
	if brief.BrandAccountID == creatorID {
		return api.BrandDeal{}, api.ErrSelfQuoteNotAllowed
	}

	dealID, err := s.newID(now)
	if err != nil {
		return api.BrandDeal{}, err
	}
	label := brief.DisclosureLabel
	if label == "" {
		label = defaultDisclosureLabel()
	}
	doc := brandDealDoc{
		DealID:           dealID,
		BriefID:          brief.BriefID,
		BrandAccountID:   brief.BrandAccountID,
		BrandName:        brief.BrandName,
		CreatorAccountID: creatorID,
		CreatorUID:       in.CreatorUID,
		QuotedCents:      in.QuotedCents,
		Currency:         brief.Currency,
		ProposalNote:     note,
		Status:           api.DealStatusQuoted,
		DisclosureLabel:  label,
		DisclosureLocked: false,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	dealsCol, err := s.col(colBrandDeals)
	if err != nil {
		return api.BrandDeal{}, err
	}
	if err := dealsCol.InsertOne(ctx, doc); err != nil {
		return api.BrandDeal{}, err
	}
	s.notifySystem(ctx, brief.BrandAccountID, creatorID, in.CreatorUID, "brand_deal", dealID, "promotions.notice_quote_submitted", brief.Title, "/brand-deals/"+dealID)
	return doc.toAPI(), nil
}

// GetDeal fetches one brand deal by dealId.
func (s *PromotionStore) GetDeal(ctx context.Context, dealID string) (api.BrandDeal, error) {
	id := strings.TrimSpace(dealID)
	if id == "" {
		return api.BrandDeal{}, api.ErrDealNotFound
	}
	col, err := s.col(colBrandDeals)
	if err != nil {
		return api.BrandDeal{}, err
	}
	var doc brandDealDoc
	err = col.FindOne(ctx, datastore.Eq("dealId", id), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.BrandDeal{}, api.ErrDealNotFound
	}
	if err != nil {
		return api.BrandDeal{}, err
	}
	return doc.toAPI(), nil
}

// ListDeals returns paginated brand deals filtered by participant account, role, briefId, and status.
func (s *PromotionStore) ListDeals(ctx context.Context, q api.ListDealsQuery) (api.BrandDealPage, error) {
	col, err := s.col(colBrandDeals)
	if err != nil {
		return api.BrandDealPage{}, err
	}
	page, pageSize := clampPage(q.Page, q.PageSize)
	var conds []datastore.Filter
	acct := strings.TrimSpace(q.AccountID)
	role := strings.ToLower(strings.TrimSpace(q.Role))
	if acct != "" {
		switch role {
		case "brand":
			conds = append(conds, datastore.Eq("brandAccountId", acct))
		case "creator":
			conds = append(conds, datastore.Eq("creatorAccountId", acct))
		case "", "all":
			conds = append(conds, datastore.Or(
				datastore.Eq("brandAccountId", acct),
				datastore.Eq("creatorAccountId", acct),
			))
		default:
			return api.BrandDealPage{}, api.ErrInvalidInput
		}
	}
	if bID := strings.TrimSpace(q.BriefID); bID != "" {
		conds = append(conds, datastore.Eq("briefId", bID))
	}
	if st := strings.ToLower(strings.TrimSpace(q.Status)); st != "" {
		conds = append(conds, datastore.Eq("status", st))
	}
	filter := datastore.And(conds...)

	total, err := col.Count(ctx, filter)
	if err != nil {
		return api.BrandDealPage{}, err
	}
	skip := int64((page - 1) * pageSize)
	var docs []brandDealDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("dealId")},
		Skip:  skip,
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return api.BrandDealPage{}, err
	}
	items := make([]api.BrandDeal, 0, len(docs))
	for _, d := range docs {
		items = append(items, d.toAPI())
	}
	return api.BrandDealPage{Items: items, Total: total}, nil
}

// FundDeal signs a brand deal contract and freezes escrow via commerce.settlement@1.0.0.
func (s *PromotionStore) FundDeal(ctx context.Context, dealID, brandAccountID string, now int64) (api.DealSettlementOutcome, error) {
	cfg := s.settings(ctx)
	if !cfg.Enabled {
		return api.DealSettlementOutcome{}, api.ErrDisabled
	}
	if s.Settlement == nil {
		return api.DealSettlementOutcome{}, api.ErrSettlementUnavailable
	}
	id := strings.TrimSpace(dealID)
	brandID := strings.TrimSpace(brandAccountID)
	if id == "" || brandID == "" {
		return api.DealSettlementOutcome{}, api.ErrInvalidInput
	}
	now = s.nowMilli(now)

	col, err := s.col(colBrandDeals)
	if err != nil {
		return api.DealSettlementOutcome{}, err
	}
	var deal brandDealDoc
	err = col.FindOne(ctx, datastore.Eq("dealId", id), datastore.FindOneOptions{}, &deal)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.DealSettlementOutcome{}, api.ErrDealNotFound
	}
	if err != nil {
		return api.DealSettlementOutcome{}, err
	}
	if deal.BrandAccountID != brandID {
		return api.DealSettlementOutcome{}, api.ErrDealForbidden
	}
	if deal.Status == api.DealStatusEscrowFunded {
		return api.DealSettlementOutcome{Deal: deal.toAPI(), Idempotent: true}, nil
	}
	if deal.Status != api.DealStatusQuoted && deal.Status != api.DealStatusContracted {
		return api.DealSettlementOutcome{}, api.ErrInvalidDealState
	}

	escrowID := "bdeal:" + deal.DealID
	// Reserve the deal into "contracted" state before calling external settlement.
	var contracted brandDealDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("dealId", id),
			datastore.Eq("brandAccountId", brandID),
			datastore.In("status", []string{api.DealStatusQuoted, api.DealStatusContracted}),
		),
		datastore.NewMutation().
			Set("status", api.DealStatusContracted).
			Set("escrowId", escrowID).
			Set("updatedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&contracted,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.DealSettlementOutcome{}, api.ErrInvalidDealState
	}
	if err != nil {
		return api.DealSettlementOutcome{}, err
	}

	res, sErr := s.Settlement.FreezeEscrow(s.detachTx(ctx), api.EscrowFreezeInput{
		EscrowID:       escrowID,
		PayerAccountID: brandID,
		Category:       "brand_deal",
		RefID:          deal.DealID,
		AmountCents:    deal.QuotedCents,
		Currency:       deal.Currency,
		IdempotencyKey: "brand-deal-freeze:" + deal.DealID,
		Now:            now,
	})
	if sErr != nil {
		mapped := s.mapFreezeError(ctx, brandID, deal.Currency, deal.QuotedCents, sErr)
		// Revert back to quoted when freeze was cleanly rejected (for example insufficient funds).
		if errors.Is(mapped, api.ErrInsufficientBalance) {
			_, _ = col.UpdateOne(
				ctx,
				datastore.And(datastore.Eq("dealId", id), datastore.Eq("status", api.DealStatusContracted)),
				datastore.NewMutation().Set("status", api.DealStatusQuoted).Set("updatedAt", now),
				false,
			)
		}
		return api.DealSettlementOutcome{}, mapped
	}

	var funded brandDealDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.And(datastore.Eq("dealId", id), datastore.Eq("status", api.DealStatusContracted)),
		datastore.NewMutation().
			Set("status", api.DealStatusEscrowFunded).
			Set("escrowId", escrowID).
			Set("updatedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&funded,
	)
	if err != nil {
		return api.DealSettlementOutcome{}, err
	}
	s.notifySystem(ctx, funded.CreatorAccountID, brandID, 0, "brand_deal", funded.DealID, "promotions.notice_deal_funded", funded.BrandName, "/brand-deals/"+funded.DealID)
	return api.DealSettlementOutcome{
		Deal:       funded.toAPI(),
		Settlement: res,
		Idempotent: res.Idempotent,
	}, nil
}

// SubmitDeliverable binds a creator's work to a funded brand deal and atomically writes
// a permanently locked commercial disclosure record to promotions-work-disclosures.
func (s *PromotionStore) SubmitDeliverable(ctx context.Context, in api.SubmitDeliverableInput) (api.SubmitDeliverableOutcome, error) {
	cfg := s.settings(ctx)
	if !cfg.Enabled {
		return api.SubmitDeliverableOutcome{}, api.ErrDisabled
	}
	dealID := strings.TrimSpace(in.DealID)
	creatorID := strings.TrimSpace(in.CreatorAccountID)
	workKind := strings.ToLower(strings.TrimSpace(in.WorkKind))
	workID := strings.TrimSpace(in.WorkID)
	if dealID == "" || creatorID == "" {
		return api.SubmitDeliverableOutcome{}, api.ErrInvalidInput
	}
	if !api.ValidWorkKind(workKind) || workID == "" || len(workID) > 128 {
		return api.SubmitDeliverableOutcome{}, api.ErrInvalidWorkRef
	}
	workKey := api.FormatWorkKey(workKind, workID)
	now := s.nowMilli(in.Now)
	autoAcceptAt := now + int64(cfg.BrandDealAutoAcceptDays)*millisPerDay

	dealsCol, err := s.col(colBrandDeals)
	if err != nil {
		return api.SubmitDeliverableOutcome{}, err
	}
	discCol, err := s.col(colWorkDisclosures)
	if err != nil {
		return api.SubmitDeliverableOutcome{}, err
	}

	var updatedDeal brandDealDoc
	var discDoc workDisclosureDoc
	err = s.withTx(ctx, func(txCtx context.Context) error {
		var cur brandDealDoc
		findErr := dealsCol.FindOne(txCtx, datastore.Eq("dealId", dealID), datastore.FindOneOptions{}, &cur)
		if errors.Is(findErr, datastore.ErrNotFound) {
			return api.ErrDealNotFound
		}
		if findErr != nil {
			return findErr
		}
		if cur.CreatorAccountID != creatorID {
			return api.ErrDealForbidden
		}
		if cur.Status != api.DealStatusEscrowFunded {
			return api.ErrInvalidDealState
		}

		label := cur.DisclosureLabel
		if label == "" {
			label = defaultDisclosureLabel()
		}
		discDoc = workDisclosureDoc{
			WorkKey:         workKey,
			BrandDealID:     cur.DealID,
			BrandName:       cur.BrandName,
			DisclosureLabel: label,
			Locked:          true,
			CreatedAt:       now,
		}
		if insErr := discCol.InsertOne(txCtx, discDoc); insErr != nil {
			if errors.Is(insErr, datastore.ErrDuplicateKey) {
				return api.ErrWorkAlreadyDisclosed
			}
			return insErr
		}

		updErr := dealsCol.FindOneAndUpdate(
			txCtx,
			datastore.And(
				datastore.Eq("dealId", dealID),
				datastore.Eq("creatorAccountId", creatorID),
				datastore.Eq("status", api.DealStatusEscrowFunded),
			),
			datastore.NewMutation().
				Set("status", api.DealStatusSubmitted).
				Set("deliverableWorkKind", workKind).
				Set("deliverableWorkId", workID).
				Set("disclosureLabel", label).
				Set("disclosureLocked", true).
				Set("submittedAt", now).
				Set("autoAcceptAt", autoAcceptAt).
				Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updatedDeal,
		)
		if errors.Is(updErr, datastore.ErrNotFound) {
			return api.ErrInvalidDealState
		}
		return updErr
	})
	if err != nil {
		return api.SubmitDeliverableOutcome{}, err
	}

	// Invalidate any cached negative entry so BatchWorkDisclosures immediately surfaces the locked badge.
	s.invalidateDisclosure(workKey)
	s.notifySystem(ctx, updatedDeal.BrandAccountID, creatorID, updatedDeal.CreatorUID, "brand_deal", updatedDeal.DealID, "promotions.notice_deal_submitted", workKey, "/brand-deals/"+updatedDeal.DealID)
	return api.SubmitDeliverableOutcome{
		Deal:       updatedDeal.toAPI(),
		WorkKey:    workKey,
		Disclosure: discDoc.toAPI(defaultDisclosureLabel()),
	}, nil
}

// AcceptDeliverable accepts a submitted deliverable and releases escrowed funds to the creator
// with WorkKind/WorkID and brandDealCommissionBps so downstream co-creator splits apply automatically.
func (s *PromotionStore) AcceptDeliverable(ctx context.Context, dealID, brandAccountID string, now int64) (api.DealSettlementOutcome, error) {
	if s.Settlement == nil {
		return api.DealSettlementOutcome{}, api.ErrSettlementUnavailable
	}
	id := strings.TrimSpace(dealID)
	brandID := strings.TrimSpace(brandAccountID)
	if id == "" || brandID == "" {
		return api.DealSettlementOutcome{}, api.ErrInvalidInput
	}
	now = s.nowMilli(now)
	cfg := s.settings(ctx)

	col, err := s.col(colBrandDeals)
	if err != nil {
		return api.DealSettlementOutcome{}, err
	}
	var deal brandDealDoc
	err = col.FindOne(ctx, datastore.Eq("dealId", id), datastore.FindOneOptions{}, &deal)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.DealSettlementOutcome{}, api.ErrDealNotFound
	}
	if err != nil {
		return api.DealSettlementOutcome{}, err
	}
	if deal.BrandAccountID != brandID {
		return api.DealSettlementOutcome{}, api.ErrDealForbidden
	}
	if deal.Status == api.DealStatusAcceptedSettled {
		return api.DealSettlementOutcome{Deal: deal.toAPI(), Idempotent: true}, nil
	}
	if deal.Status != api.DealStatusSubmitted {
		return api.DealSettlementOutcome{}, api.ErrInvalidDealState
	}

	return s.releaseSubmittedDeal(ctx, col, deal, cfg.BrandDealCommissionBps, now, brandID)
}

func (s *PromotionStore) releaseSubmittedDeal(ctx context.Context, col datastore.Collection, deal brandDealDoc, commissionBps int, now int64, actorID string) (api.DealSettlementOutcome, error) {
	res, sErr := s.Settlement.ReleaseEscrow(s.detachTx(ctx), api.EscrowReleaseInput{
		EscrowID:           deal.EscrowID,
		RecipientAccountID: deal.CreatorAccountID,
		WorkKind:           deal.DeliverableWorkKind,
		WorkID:             deal.DeliverableWorkID,
		CommissionBps:      commissionBps,
		AmountCents:        deal.QuotedCents,
		IdempotencyKey:     "brand-deal-release:" + deal.DealID,
		Now:                now,
	})
	if sErr != nil {
		return api.DealSettlementOutcome{}, mapSettlementError(sErr)
	}

	var updated brandDealDoc
	var idempotent bool
	err := s.withTx(ctx, func(txCtx context.Context) error {
		updErr := col.FindOneAndUpdate(
			txCtx,
			datastore.And(
				datastore.Eq("dealId", deal.DealID),
				datastore.In("status", []string{api.DealStatusSubmitted, api.DealStatusDisputed}),
			),
			datastore.NewMutation().
				Set("status", api.DealStatusAcceptedSettled).
				Set("settledAt", now).
				Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		)
		if errors.Is(updErr, datastore.ErrNotFound) {
			// Re-fetch to report idempotent completion if settled concurrently.
			if fErr := col.FindOne(txCtx, datastore.Eq("dealId", deal.DealID), datastore.FindOneOptions{}, &updated); fErr == nil && updated.Status == api.DealStatusAcceptedSettled {
				idempotent = true
				return nil
			}
			return api.ErrInvalidDealState
		}
		if updErr != nil {
			return updErr
		}
		return s.publishEvent(txCtx, topicDealAccepted, updated.DealID, now, dealAcceptedEvent{
			DealID:              updated.DealID,
			BriefID:             updated.BriefID,
			BrandAccountID:      updated.BrandAccountID,
			CreatorAccountID:    updated.CreatorAccountID,
			QuotedCents:         updated.QuotedCents,
			Currency:            updated.Currency,
			EscrowID:            updated.EscrowID,
			DeliverableWorkKind: updated.DeliverableWorkKind,
			DeliverableWorkID:   updated.DeliverableWorkID,
			SettlementTxID:      res.TxID,
			PlatformFeeCents:    res.PlatformFeeCents,
			NetCents:            res.NetCents,
			ActorAccountID:      actorID,
			SettledAt:           now,
		})
	})
	if err != nil {
		return api.DealSettlementOutcome{}, err
	}
	if idempotent {
		return api.DealSettlementOutcome{Deal: updated.toAPI(), Settlement: res, Idempotent: true}, nil
	}
	s.notifySystem(ctx, updated.CreatorAccountID, actorID, 0, "brand_deal", updated.DealID, "promotions.notice_deal_accepted", updated.BrandName, "/brand-deals/"+updated.DealID)
	return api.DealSettlementOutcome{
		Deal:       updated.toAPI(),
		Settlement: res,
		Idempotent: res.Idempotent,
	}, nil
}

// DisputeDeal moves an escrow-funded or submitted deal into "disputed" state, pausing auto-acceptance.
func (s *PromotionStore) DisputeDeal(ctx context.Context, dealID, actorAccountID, reason string, now int64) (api.BrandDeal, error) {
	id := strings.TrimSpace(dealID)
	actor := strings.TrimSpace(actorAccountID)
	trimmedReason := strings.TrimSpace(reason)
	if id == "" || actor == "" || trimmedReason == "" || utf8.RuneCountInString(trimmedReason) > maxDisputeReasonRunes {
		return api.BrandDeal{}, api.ErrInvalidInput
	}
	now = s.nowMilli(now)
	col, err := s.col(colBrandDeals)
	if err != nil {
		return api.BrandDeal{}, err
	}
	var deal brandDealDoc
	err = col.FindOne(ctx, datastore.Eq("dealId", id), datastore.FindOneOptions{}, &deal)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.BrandDeal{}, api.ErrDealNotFound
	}
	if err != nil {
		return api.BrandDeal{}, err
	}
	if deal.BrandAccountID != actor && deal.CreatorAccountID != actor {
		return api.BrandDeal{}, api.ErrDealForbidden
	}
	if deal.Status != api.DealStatusEscrowFunded && deal.Status != api.DealStatusSubmitted {
		return api.BrandDeal{}, api.ErrInvalidDealState
	}

	var updated brandDealDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("dealId", id),
			datastore.In("status", []string{api.DealStatusEscrowFunded, api.DealStatusSubmitted}),
		),
		datastore.NewMutation().
			Set("status", api.DealStatusDisputed).
			Set("disputeReason", trimmedReason).
			Set("updatedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.BrandDeal{}, api.ErrInvalidDealState
	}
	if err != nil {
		return api.BrandDeal{}, err
	}
	counterparty := updated.CreatorAccountID
	if actor == updated.CreatorAccountID {
		counterparty = updated.BrandAccountID
	}
	s.notifySystem(ctx, counterparty, actor, 0, "brand_deal", updated.DealID, "promotions.notice_deal_disputed", trimmedReason, "/brand-deals/"+updated.DealID)
	return updated.toAPI(), nil
}

// CancelDeal cancels a pre-submission deal; if escrow was funded, refunds full escrow to the brand.
func (s *PromotionStore) CancelDeal(ctx context.Context, dealID, brandAccountID string, now int64) (api.DealSettlementOutcome, error) {
	id := strings.TrimSpace(dealID)
	brandID := strings.TrimSpace(brandAccountID)
	if id == "" || brandID == "" {
		return api.DealSettlementOutcome{}, api.ErrInvalidInput
	}
	now = s.nowMilli(now)
	col, err := s.col(colBrandDeals)
	if err != nil {
		return api.DealSettlementOutcome{}, err
	}
	var deal brandDealDoc
	err = col.FindOne(ctx, datastore.Eq("dealId", id), datastore.FindOneOptions{}, &deal)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.DealSettlementOutcome{}, api.ErrDealNotFound
	}
	if err != nil {
		return api.DealSettlementOutcome{}, err
	}
	if deal.BrandAccountID != brandID {
		return api.DealSettlementOutcome{}, api.ErrDealForbidden
	}

	switch deal.Status {
	case api.DealStatusCanceled, api.DealStatusRefunded:
		return api.DealSettlementOutcome{Deal: deal.toAPI(), Idempotent: true}, nil
	case api.DealStatusQuoted, api.DealStatusContracted:
		var updated brandDealDoc
		err = col.FindOneAndUpdate(
			ctx,
			datastore.And(
				datastore.Eq("dealId", id),
				datastore.Eq("brandAccountId", brandID),
				datastore.Eq("status", deal.Status),
			),
			datastore.NewMutation().Set("status", api.DealStatusCanceled).Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.DealSettlementOutcome{}, api.ErrInvalidDealState
		}
		if err != nil {
			return api.DealSettlementOutcome{}, err
		}
		return api.DealSettlementOutcome{Deal: updated.toAPI()}, nil
	case api.DealStatusEscrowFunded:
		if s.Settlement == nil {
			return api.DealSettlementOutcome{}, api.ErrSettlementUnavailable
		}
		res, sErr := s.Settlement.RefundEscrow(s.detachTx(ctx), api.EscrowRefundInput{
			EscrowID:       deal.EscrowID,
			AmountCents:    deal.QuotedCents,
			IdempotencyKey: "brand-deal-refund:" + deal.DealID,
			Now:            now,
		})
		if sErr != nil {
			return api.DealSettlementOutcome{}, mapSettlementError(sErr)
		}
		var updated brandDealDoc
		err = col.FindOneAndUpdate(
			ctx,
			datastore.And(
				datastore.Eq("dealId", id),
				datastore.Eq("brandAccountId", brandID),
				datastore.Eq("status", api.DealStatusEscrowFunded),
			),
			datastore.NewMutation().
				Set("status", api.DealStatusRefunded).
				Set("settledAt", now).
				Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.DealSettlementOutcome{}, api.ErrInvalidDealState
		}
		if err != nil {
			return api.DealSettlementOutcome{}, err
		}
		s.notifySystem(ctx, updated.CreatorAccountID, brandID, 0, "brand_deal", updated.DealID, "promotions.notice_deal_canceled", updated.BrandName, "/brand-deals/"+updated.DealID)
		return api.DealSettlementOutcome{Deal: updated.toAPI(), Settlement: res, Idempotent: res.Idempotent}, nil
	default:
		return api.DealSettlementOutcome{}, api.ErrInvalidDealState
	}
}

// ResolveDisputedDeal resolves a disputed deal by releasing escrow to the creator or refunding the brand.
func (s *PromotionStore) ResolveDisputedDeal(ctx context.Context, in api.ResolveDealInput) (api.DealSettlementOutcome, error) {
	if s.Settlement == nil {
		return api.DealSettlementOutcome{}, api.ErrSettlementUnavailable
	}
	dealID := strings.TrimSpace(in.DealID)
	action := strings.ToLower(strings.TrimSpace(in.Action))
	note := strings.TrimSpace(in.Note)
	if dealID == "" || (action != api.ResolveActionRelease && action != api.ResolveActionRefund) || utf8.RuneCountInString(note) > maxDisputeReasonRunes {
		return api.DealSettlementOutcome{}, api.ErrInvalidInput
	}
	now := s.nowMilli(in.Now)
	cfg := s.settings(ctx)

	col, err := s.col(colBrandDeals)
	if err != nil {
		return api.DealSettlementOutcome{}, err
	}
	var deal brandDealDoc
	err = col.FindOne(ctx, datastore.Eq("dealId", dealID), datastore.FindOneOptions{}, &deal)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.DealSettlementOutcome{}, api.ErrDealNotFound
	}
	if err != nil {
		return api.DealSettlementOutcome{}, err
	}
	if deal.Status != api.DealStatusDisputed {
		return api.DealSettlementOutcome{}, api.ErrInvalidDealState
	}

	if action == api.ResolveActionRelease {
		res, sErr := s.Settlement.ReleaseEscrow(s.detachTx(ctx), api.EscrowReleaseInput{
			EscrowID:           deal.EscrowID,
			RecipientAccountID: deal.CreatorAccountID,
			WorkKind:           deal.DeliverableWorkKind,
			WorkID:             deal.DeliverableWorkID,
			CommissionBps:      cfg.BrandDealCommissionBps,
			AmountCents:        deal.QuotedCents,
			IdempotencyKey:     "brand-deal-release:" + deal.DealID,
			Now:                now,
		})
		if sErr != nil {
			return api.DealSettlementOutcome{}, mapSettlementError(sErr)
		}
		var updated brandDealDoc
		err = s.withTx(ctx, func(txCtx context.Context) error {
			updErr := col.FindOneAndUpdate(
				txCtx,
				datastore.And(datastore.Eq("dealId", dealID), datastore.Eq("status", api.DealStatusDisputed)),
				datastore.NewMutation().
					Set("status", api.DealStatusAcceptedSettled).
					Set("resolutionNote", note).
					Set("settledAt", now).
					Set("updatedAt", now),
				datastore.FindOneAndUpdateOptions{ReturnAfter: true},
				&updated,
			)
			if errors.Is(updErr, datastore.ErrNotFound) {
				return api.ErrInvalidDealState
			}
			if updErr != nil {
				return updErr
			}
			return s.publishEvent(txCtx, topicDealAccepted, updated.DealID, now, dealAcceptedEvent{
				DealID:              updated.DealID,
				BriefID:             updated.BriefID,
				BrandAccountID:      updated.BrandAccountID,
				CreatorAccountID:    updated.CreatorAccountID,
				QuotedCents:         updated.QuotedCents,
				Currency:            updated.Currency,
				EscrowID:            updated.EscrowID,
				DeliverableWorkKind: updated.DeliverableWorkKind,
				DeliverableWorkID:   updated.DeliverableWorkID,
				SettlementTxID:      res.TxID,
				PlatformFeeCents:    res.PlatformFeeCents,
				NetCents:            res.NetCents,
				ActorAccountID:      in.AdminAccountID,
				SettledAt:           now,
			})
		})
		if err != nil {
			return api.DealSettlementOutcome{}, err
		}
		s.notifySystem(ctx, updated.CreatorAccountID, in.AdminAccountID, 0, "brand_deal", updated.DealID, "promotions.notice_deal_resolved", note, "/brand-deals/"+updated.DealID)
		s.notifySystem(ctx, updated.BrandAccountID, in.AdminAccountID, 0, "brand_deal", updated.DealID, "promotions.notice_deal_resolved", note, "/brand-deals/"+updated.DealID)
		return api.DealSettlementOutcome{Deal: updated.toAPI(), Settlement: res, Idempotent: res.Idempotent}, nil
	}

	res, sErr := s.Settlement.RefundEscrow(s.detachTx(ctx), api.EscrowRefundInput{
		EscrowID:       deal.EscrowID,
		AmountCents:    deal.QuotedCents,
		IdempotencyKey: "brand-deal-refund:" + deal.DealID,
		Now:            now,
	})
	if sErr != nil {
		return api.DealSettlementOutcome{}, mapSettlementError(sErr)
	}
	var updated brandDealDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.And(datastore.Eq("dealId", dealID), datastore.Eq("status", api.DealStatusDisputed)),
		datastore.NewMutation().
			Set("status", api.DealStatusRefunded).
			Set("resolutionNote", note).
			Set("settledAt", now).
			Set("updatedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.DealSettlementOutcome{}, api.ErrInvalidDealState
	}
	if err != nil {
		return api.DealSettlementOutcome{}, err
	}
	s.notifySystem(ctx, updated.CreatorAccountID, in.AdminAccountID, 0, "brand_deal", updated.DealID, "promotions.notice_deal_resolved", note, "/brand-deals/"+updated.DealID)
	s.notifySystem(ctx, updated.BrandAccountID, in.AdminAccountID, 0, "brand_deal", updated.DealID, "promotions.notice_deal_resolved", note, "/brand-deals/"+updated.DealID)
	return api.DealSettlementOutcome{Deal: updated.toAPI(), Settlement: res, Idempotent: res.Idempotent}, nil
}

// AutoAcceptOverdueDeals releases escrow for submitted brand deals whose autoAcceptAt deadline has elapsed.
func (s *PromotionStore) AutoAcceptOverdueDeals(ctx context.Context, now int64, limit int) (api.AutoAcceptSummary, error) {
	if s.Settlement == nil {
		return api.AutoAcceptSummary{}, nil
	}
	now = s.nowMilli(now)
	cfg := s.settings(ctx)
	if limit <= 0 || limit > maxAutoAcceptBatch {
		limit = maxAutoAcceptBatch
	}
	col, err := s.col(colBrandDeals)
	if err != nil {
		return api.AutoAcceptSummary{}, err
	}
	var overdue []brandDealDoc
	if err := col.Find(
		ctx,
		datastore.And(
			datastore.Eq("status", api.DealStatusSubmitted),
			datastore.Gt("autoAcceptAt", int64(0)),
			datastore.Lte("autoAcceptAt", now),
		),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Asc("autoAcceptAt")},
			Limit: int64(limit),
		},
		&overdue,
	); err != nil {
		return api.AutoAcceptSummary{}, err
	}
	summary := api.AutoAcceptSummary{Scanned: len(overdue)}
	for _, deal := range overdue {
		if ctx.Err() != nil {
			return summary, ctx.Err()
		}
		if _, rErr := s.releaseSubmittedDeal(ctx, col, deal, cfg.BrandDealCommissionBps, now, "system:auto-accept"); rErr != nil {
			summary.Failed++
			continue
		}
		summary.Accepted++
	}
	return summary, nil
}

// BatchWorkDisclosures implements promotions.disclosures@1.0.0 with bounded L1 hotcache lookup.
func (s *PromotionStore) BatchWorkDisclosures(ctx context.Context, keys []string) (map[string]api.WorkDisclosure, error) {
	out := make(map[string]api.WorkDisclosure)
	if len(keys) == 0 {
		return out, nil
	}

	normalized := make([]string, 0, len(keys))
	seen := make(map[string]bool, len(keys))
	for _, raw := range keys {
		kind, id, ok := strings.Cut(strings.TrimSpace(raw), ":")
		if !ok {
			continue
		}
		k := api.FormatWorkKey(kind, id)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		normalized = append(normalized, k)
	}
	if len(normalized) == 0 {
		return out, nil
	}

	missing := make([]string, 0, len(normalized))
	for _, k := range normalized {
		if s.disclosureCache != nil {
			if cached, hit := s.disclosureCache.Get(ctx, k); hit {
				if wd, ok := cached.(api.WorkDisclosure); ok && wd.ContainsCommercialPromotion {
					out[k] = wd
				}
				continue
			}
		}
		missing = append(missing, k)
	}
	if len(missing) == 0 {
		return out, nil
	}

	col, err := s.col(colWorkDisclosures)
	if err != nil {
		return nil, err
	}
	var docs []workDisclosureDoc
	if err := col.Find(ctx, datastore.In("workKey", missing), datastore.FindOptions{}, &docs); err != nil {
		return nil, err
	}
	fallback := defaultDisclosureLabel()
	foundSet := make(map[string]bool, len(docs))
	for _, d := range docs {
		wd := d.toAPI(fallback)
		out[d.WorkKey] = wd
		foundSet[d.WorkKey] = true
		if s.disclosureCache != nil {
			s.disclosureCache.Set(ctx, d.WorkKey, hotcache.Entry{Value: wd})
		}
	}
	if s.disclosureCache != nil {
		for _, k := range missing {
			if !foundSet[k] {
				s.disclosureCache.Set(ctx, k, hotcache.Entry{Value: api.WorkDisclosure{}})
			}
		}
	}
	return out, nil
}
