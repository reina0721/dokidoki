package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/billing"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/internal/config"
)

const millisPerDay = int64(24 * time.Hour / time.Millisecond)

type vipGrantedEvent struct {
	AccountID          string `json:"accountId"`
	PlanID             string `json:"planId"`
	PlanName           string `json:"planName"`
	BillingMonths      int    `json:"billingMonths"`
	AmountCents        int64  `json:"amountCents"`
	Currency           string `json:"currency"`
	CurrentPeriodStart int64  `json:"currentPeriodStart"`
	CurrentPeriodEnd   int64  `json:"currentPeriodEnd"`
	TxID               string `json:"txId,omitempty"`
	Renewal            bool   `json:"renewal"`
	GrantedAt          int64  `json:"grantedAt"`
}

type vipPlanDoc struct {
	PlanID             string `store:"planId"`
	Name               string `store:"name"`
	BillingMonths      int    `store:"billingMonths"`
	PriceCents         int64  `store:"priceCents"`
	Currency           string `store:"currency"`
	MonthlyCoins       int64  `store:"monthlyCoins"`
	MonthlyCouponCents int64  `store:"monthlyCouponCents"`
	Active             bool   `store:"active"`
	CreatedAt          int64  `store:"createdAt"`
	UpdatedAt          int64  `store:"updatedAt"`
}

func (d vipPlanDoc) toAPI() api.VIPPlan {
	return api.VIPPlan{
		PlanID:             d.PlanID,
		Name:               d.Name,
		BillingMonths:      d.BillingMonths,
		PriceCents:         d.PriceCents,
		Currency:           d.Currency,
		MonthlyCoins:       d.MonthlyCoins,
		MonthlyCouponCents: d.MonthlyCouponCents,
		Active:             d.Active,
		CreatedAt:          d.CreatedAt,
		UpdatedAt:          d.UpdatedAt,
	}
}

type vipSubscriptionDoc struct {
	AccountID          string `store:"accountId"`
	PlanID             string `store:"planId"`
	PlanName           string `store:"planName"`
	BillingMonths      int    `store:"billingMonths"`
	PriceCents         int64  `store:"priceCents"`
	Currency           string `store:"currency"`
	MonthlyCoins       int64  `store:"monthlyCoins"`
	MonthlyCouponCents int64  `store:"monthlyCouponCents"`
	Status             string `store:"status"`
	AutoRenew          bool   `store:"autoRenew"`
	CurrentPeriodStart int64  `store:"currentPeriodStart"`
	CurrentPeriodEnd   int64  `store:"currentPeriodEnd"`
	GraceEndsAt        int64  `store:"graceEndsAt"`
	LastBenefitMonth   string `store:"lastBenefitMonth"`
	LastIdempotencyKey string `store:"lastIdempotencyKey,omitempty"`
	LastTxID           string `store:"lastTxId,omitempty"`
	LastPaidCents      int64  `store:"lastPaidCents,omitempty"`
	CanceledAt         int64  `store:"canceledAt"`
	CreatedAt          int64  `store:"createdAt"`
	UpdatedAt          int64  `store:"updatedAt"`
}

func (d vipSubscriptionDoc) toAPI() api.VIPSubscription {
	return api.VIPSubscription{
		AccountID:          d.AccountID,
		PlanID:             d.PlanID,
		PlanName:           d.PlanName,
		BillingMonths:      d.BillingMonths,
		PriceCents:         d.PriceCents,
		Currency:           d.Currency,
		MonthlyCoins:       d.MonthlyCoins,
		MonthlyCouponCents: d.MonthlyCouponCents,
		Status:             d.Status,
		AutoRenew:          d.AutoRenew,
		CurrentPeriodStart: d.CurrentPeriodStart,
		CurrentPeriodEnd:   d.CurrentPeriodEnd,
		GraceEndsAt:        d.GraceEndsAt,
		LastBenefitMonth:   d.LastBenefitMonth,
		CanceledAt:         d.CanceledAt,
		CreatedAt:          d.CreatedAt,
		UpdatedAt:          d.UpdatedAt,
	}
}

type couponDoc struct {
	CouponID    string `store:"couponId"`
	AccountID   string `store:"accountId"`
	AmountCents int64  `store:"amountCents"`
	Currency    string `store:"currency"`
	Source      string `store:"source"`
	MonthKey    string `store:"monthKey,omitempty"`
	ExpiresAt   int64  `store:"expiresAt"`
	UsedAt      int64  `store:"usedAt"`
	UsedOrderID string `store:"usedOrderId"`
	CreatedAt   int64  `store:"createdAt"`
}

func (d couponDoc) toAPI() api.DiscountCoupon {
	return api.DiscountCoupon{
		CouponID:    d.CouponID,
		AccountID:   d.AccountID,
		AmountCents: d.AmountCents,
		Currency:    d.Currency,
		Source:      d.Source,
		MonthKey:    d.MonthKey,
		ExpiresAt:   d.ExpiresAt,
		UsedAt:      d.UsedAt,
		UsedOrderID: d.UsedOrderID,
		CreatedAt:   d.CreatedAt,
	}
}

// ListVIPPlans returns active VIP plans (or all plans when includeInactive is true).
func (s *StorefrontStore) ListVIPPlans(ctx context.Context, includeInactive bool) ([]api.VIPPlan, error) {
	col, err := s.col(colVIPPlans)
	if err != nil {
		return nil, err
	}
	var filter datastore.Filter
	if !includeInactive {
		filter = datastore.Eq("active", true)
	}
	var docs []vipPlanDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort: []datastore.SortField{datastore.Asc("billingMonths"), datastore.Asc("priceCents")},
	}, &docs); err != nil {
		return nil, err
	}
	out := make([]api.VIPPlan, 0, len(docs))
	for _, d := range docs {
		out = append(out, d.toAPI())
	}
	return out, nil
}

// CreateVIPPlan creates a new VIP subscription plan.
func (s *StorefrontStore) CreateVIPPlan(ctx context.Context, in api.CreateVIPPlanInput) (api.VIPPlan, error) {
	col, err := s.col(colVIPPlans)
	if err != nil {
		return api.VIPPlan{}, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > api.MaxTitleRunes {
		return api.VIPPlan{}, api.ErrInvalidInput
	}
	if in.BillingMonths < 1 || in.BillingMonths > 60 || in.PriceCents <= 0 || in.MonthlyCoins < 0 || in.MonthlyCouponCents < 0 {
		return api.VIPPlan{}, api.ErrInvalidInput
	}
	cur, err := billing.NormalizeCurrency(in.Currency)
	if err != nil {
		return api.VIPPlan{}, api.ErrInvalidInput
	}
	now := s.nowMillis(in.Now)
	planID := strings.TrimSpace(in.PlanID)
	if planID == "" {
		planID, err = s.newUUID(now)
		if err != nil {
			return api.VIPPlan{}, err
		}
	}
	doc := vipPlanDoc{
		PlanID:             planID,
		Name:               name,
		BillingMonths:      in.BillingMonths,
		PriceCents:         in.PriceCents,
		Currency:           cur,
		MonthlyCoins:       in.MonthlyCoins,
		MonthlyCouponCents: in.MonthlyCouponCents,
		Active:             in.Active,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	if err := col.InsertOne(ctx, doc); err != nil {
		if isDuplicateKeyErr(err) {
			return api.VIPPlan{}, api.ErrInvalidInput
		}
		return api.VIPPlan{}, err
	}
	return doc.toAPI(), nil
}

// UpdateVIPPlan updates an existing VIP subscription plan.
func (s *StorefrontStore) UpdateVIPPlan(ctx context.Context, in api.UpdateVIPPlanInput) (api.VIPPlan, error) {
	col, err := s.col(colVIPPlans)
	if err != nil {
		return api.VIPPlan{}, err
	}
	planID := strings.TrimSpace(in.PlanID)
	if planID == "" {
		return api.VIPPlan{}, api.ErrInvalidInput
	}
	mut := datastore.NewMutation().Set("updatedAt", s.nowMillis(in.Now))
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" || utf8.RuneCountInString(n) > api.MaxTitleRunes {
			return api.VIPPlan{}, api.ErrInvalidInput
		}
		mut = mut.Set("name", n)
	}
	if in.BillingMonths != nil {
		if *in.BillingMonths < 1 || *in.BillingMonths > 60 {
			return api.VIPPlan{}, api.ErrInvalidInput
		}
		mut = mut.Set("billingMonths", *in.BillingMonths)
	}
	if in.PriceCents != nil {
		if *in.PriceCents <= 0 {
			return api.VIPPlan{}, api.ErrInvalidInput
		}
		mut = mut.Set("priceCents", *in.PriceCents)
	}
	if in.Currency != nil {
		cur, err := billing.NormalizeCurrency(*in.Currency)
		if err != nil {
			return api.VIPPlan{}, api.ErrInvalidInput
		}
		mut = mut.Set("currency", cur)
	}
	if in.MonthlyCoins != nil {
		if *in.MonthlyCoins < 0 {
			return api.VIPPlan{}, api.ErrInvalidInput
		}
		mut = mut.Set("monthlyCoins", *in.MonthlyCoins)
	}
	if in.MonthlyCouponCents != nil {
		if *in.MonthlyCouponCents < 0 {
			return api.VIPPlan{}, api.ErrInvalidInput
		}
		mut = mut.Set("monthlyCouponCents", *in.MonthlyCouponCents)
	}
	if in.Active != nil {
		mut = mut.Set("active", *in.Active)
	}
	var updated vipPlanDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.Eq("planId", planID),
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.VIPPlan{}, api.ErrPlanNotFound
	}
	if err != nil {
		return api.VIPPlan{}, err
	}
	return updated.toAPI(), nil
}

// DeleteVIPPlan deletes a VIP plan by planID.
func (s *StorefrontStore) DeleteVIPPlan(ctx context.Context, planID string) (bool, error) {
	col, err := s.col(colVIPPlans)
	if err != nil {
		return false, err
	}
	planID = strings.TrimSpace(planID)
	if planID == "" {
		return false, api.ErrInvalidInput
	}
	deleted, err := col.DeleteOne(ctx, datastore.Eq("planId", planID))
	if err != nil {
		return false, err
	}
	return deleted > 0, nil
}

// GetVIPSubscription fetches an account's VIP subscription record.
func (s *StorefrontStore) GetVIPSubscription(ctx context.Context, accountID string) (api.VIPSubscription, bool, error) {
	col, err := s.col(colVIPSubscriptions)
	if err != nil {
		return api.VIPSubscription{}, false, err
	}
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return api.VIPSubscription{}, false, nil
	}
	var doc vipSubscriptionDoc
	err = col.FindOne(ctx, datastore.Eq("accountId", accountID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.VIPSubscription{}, false, nil
	}
	if err != nil {
		return api.VIPSubscription{}, false, err
	}
	return doc.toAPI(), true, nil
}

// IsAccountEffectiveVIP reports whether accountID currently holds active or grace-period VIP privileges.
func (s *StorefrontStore) IsAccountEffectiveVIP(ctx context.Context, accountID string, nowMillis int64) (bool, error) {
	if strings.TrimSpace(accountID) == "" {
		return false, nil
	}
	sub, found, err := s.GetVIPSubscription(ctx, accountID)
	if err != nil || !found {
		return false, err
	}
	return api.IsEffectiveVIP(sub, s.nowMillis(nowMillis)), nil
}

// SubscribeVIP charges the buyer via commerce.settlement@1, activates or extends VIP, and dispatches
// the current month's VIP coin and coupon benefits if not yet granted.
func (s *StorefrontStore) SubscribeVIP(ctx context.Context, in api.SubscribeVIPInput) (api.SubscribeVIPOutcome, error) {
	cfg, err := s.requireEnabled(ctx)
	if err != nil {
		return api.SubscribeVIPOutcome{}, err
	}
	ds, err := s.requireStore()
	if err != nil {
		return api.SubscribeVIPOutcome{}, err
	}
	accountID := strings.TrimSpace(in.AccountID)
	planID := strings.TrimSpace(in.PlanID)
	if accountID == "" || planID == "" {
		return api.SubscribeVIPOutcome{}, api.ErrInvalidInput
	}
	now := s.nowMillis(in.Now)
	idemKey := strings.TrimSpace(in.IdempotencyKey)

	// Check idempotent replay first.
	var existing vipSubscriptionDoc
	existErr := ds.Collection(colVIPSubscriptions).FindOne(ctx, datastore.Eq("accountId", accountID), datastore.FindOneOptions{}, &existing)
	hasExisting := existErr == nil
	if existErr != nil && !errors.Is(existErr, datastore.ErrNotFound) {
		return api.SubscribeVIPOutcome{}, existErr
	}
	if hasExisting && idemKey != "" && existing.LastIdempotencyKey == idemKey {
		return api.SubscribeVIPOutcome{
			Subscription: existing.toAPI(),
			TxID:         existing.LastTxID,
			AmountCents:  existing.LastPaidCents,
			Currency:     existing.Currency,
			Idempotent:   true,
		}, nil
	}

	var plan vipPlanDoc
	if err := ds.Collection(colVIPPlans).FindOne(ctx, datastore.Eq("planId", planID), datastore.FindOneOptions{}, &plan); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.SubscribeVIPOutcome{}, api.ErrPlanNotFound
		}
		return api.SubscribeVIPOutcome{}, err
	}
	if !plan.Active {
		return api.SubscribeVIPOutcome{}, api.ErrPlanInactive
	}
	if s.Deps.Settlement == nil {
		return api.SubscribeVIPOutcome{}, api.ErrSettlementFailed
	}

	orderID, err := s.newUUID(now)
	if err != nil {
		return api.SubscribeVIPOutcome{}, err
	}
	chargeKey := idemKey
	if chargeKey == "" {
		chargeKey = "vip:subscribe:" + orderID
	} else {
		chargeKey = "vip:subscribe:" + accountID + ":" + chargeKey
	}

	// Settle payment outside any local datastore transaction.
	res, err := s.Deps.Settlement.ChargeBuyer(s.detachTx(ctx), api.ChargeBuyerInput{
		OrderID:            orderID,
		BuyerAccountID:     accountID,
		RecipientAccountID: api.SettlementRecipientPlatform,
		WorkKind:           "vip_plan",
		WorkID:             plan.PlanID,
		Category:           api.SettlementCategoryVIP,
		AmountCents:        plan.PriceCents,
		Currency:           plan.Currency,
		CommissionBps:      0,
		IdempotencyKey:     chargeKey,
		Now:                now,
	})
	if err != nil {
		return api.SubscribeVIPOutcome{}, mapSettlementErr(err)
	}

	// Calculate new billing period (extend seamlessly when already active).
	periodStart := now
	if hasExisting && existing.CurrentPeriodEnd > now && (existing.Status == api.VIPStatusActive || existing.Status == api.VIPStatusCanceled) {
		periodStart = existing.CurrentPeriodStart
		if periodStart <= 0 {
			periodStart = now
		}
	}
	baseForEnd := now
	if hasExisting && existing.CurrentPeriodEnd > now && (existing.Status == api.VIPStatusActive || existing.Status == api.VIPStatusCanceled) {
		baseForEnd = existing.CurrentPeriodEnd
	}
	periodEnd := addBillingMonthsUTC(baseForEnd, plan.BillingMonths)

	createdAt := now
	lastBenefitMonth := ""
	if hasExisting {
		createdAt = existing.CreatedAt
		lastBenefitMonth = existing.LastBenefitMonth
	}

	subDoc := vipSubscriptionDoc{
		AccountID:          accountID,
		PlanID:             plan.PlanID,
		PlanName:           plan.Name,
		BillingMonths:      plan.BillingMonths,
		PriceCents:         plan.PriceCents,
		Currency:           plan.Currency,
		MonthlyCoins:       plan.MonthlyCoins,
		MonthlyCouponCents: plan.MonthlyCouponCents,
		Status:             api.VIPStatusActive,
		AutoRenew:          in.AutoRenew,
		CurrentPeriodStart: periodStart,
		CurrentPeriodEnd:   periodEnd,
		GraceEndsAt:        0,
		LastBenefitMonth:   lastBenefitMonth,
		LastIdempotencyKey: idemKey,
		LastTxID:           res.TxID,
		LastPaidCents:      plan.PriceCents,
		CanceledAt:         0,
		CreatedAt:          createdAt,
		UpdatedAt:          now,
	}

	err = s.withTx(ctx, func(txCtx context.Context) error {
		if _, err := ds.Collection(colVIPSubscriptions).ReplaceOne(
			txCtx,
			datastore.Eq("accountId", accountID),
			subDoc,
			true,
		); err != nil {
			return err
		}
		return s.publishEvent(txCtx, topicVIPGranted, accountID, now, vipGrantedEvent{
			AccountID:          accountID,
			PlanID:             plan.PlanID,
			PlanName:           plan.Name,
			BillingMonths:      plan.BillingMonths,
			AmountCents:        plan.PriceCents,
			Currency:           plan.Currency,
			CurrentPeriodStart: periodStart,
			CurrentPeriodEnd:   periodEnd,
			TxID:               res.TxID,
			Renewal:            false,
			GrantedAt:          now,
		})
	})
	if err != nil {
		return api.SubscribeVIPOutcome{}, err
	}

	// Idempotently dispatch current month's VIP benefits right away if not yet dispatched.
	currMonth := monthKeyUTC(now)
	if subDoc.LastBenefitMonth != currMonth {
		if dispatched, _ := s.dispatchMonthlyVIPBenefits(ctx, ds, subDoc, cfg, currMonth, now); dispatched {
			subDoc.LastBenefitMonth = currMonth
		}
	}

	return api.SubscribeVIPOutcome{
		Subscription: subDoc.toAPI(),
		TxID:         res.TxID,
		AmountCents:  plan.PriceCents,
		Currency:     plan.Currency,
		Idempotent:   res.Idempotent,
	}, nil
}

// CancelVIP disables auto-renewal on an account's VIP subscription.
func (s *StorefrontStore) CancelVIP(ctx context.Context, in api.CancelVIPInput) (api.VIPSubscription, error) {
	col, err := s.col(colVIPSubscriptions)
	if err != nil {
		return api.VIPSubscription{}, err
	}
	accountID := strings.TrimSpace(in.AccountID)
	if accountID == "" {
		return api.VIPSubscription{}, api.ErrInvalidInput
	}
	now := s.nowMillis(in.Now)

	var existing vipSubscriptionDoc
	err = col.FindOne(ctx, datastore.Eq("accountId", accountID), datastore.FindOneOptions{}, &existing)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.VIPSubscription{}, api.ErrSubscriptionNotFound
	}
	if err != nil {
		return api.VIPSubscription{}, err
	}

	nextStatus := api.VIPStatusCanceled
	nextPeriodEnd := existing.CurrentPeriodEnd
	nextGraceEnds := int64(0)
	if in.Immediate || existing.Status == api.VIPStatusGracePeriod || existing.CurrentPeriodEnd <= now {
		if in.Immediate {
			nextPeriodEnd = now
		}
		if existing.Status == api.VIPStatusExpired {
			nextStatus = api.VIPStatusExpired
		}
	}

	var updated vipSubscriptionDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.Eq("accountId", accountID),
		datastore.NewMutation().
			Set("status", nextStatus).
			Set("autoRenew", false).
			Set("currentPeriodEnd", nextPeriodEnd).
			Set("graceEndsAt", nextGraceEnds).
			Set("canceledAt", now).
			Set("updatedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if err != nil {
		return api.VIPSubscription{}, err
	}
	return updated.toAPI(), nil
}

// ListCoupons lists an account's discount coupons filtered by availability status.
func (s *StorefrontStore) ListCoupons(ctx context.Context, q api.ListCouponsQuery) ([]api.DiscountCoupon, int64, error) {
	col, err := s.col(colCoupons)
	if err != nil {
		return nil, 0, err
	}
	accountID := strings.TrimSpace(q.AccountID)
	if accountID == "" {
		return nil, 0, api.ErrInvalidInput
	}
	now := s.nowMillis(q.Now)
	_, pageSize, skip := normalizePage(q.Page, q.PageSize)

	conds := []datastore.Filter{datastore.Eq("accountId", accountID)}
	switch strings.ToLower(strings.TrimSpace(q.Status)) {
	case "", "all":
	case "available":
		conds = append(conds, datastore.Eq("usedAt", int64(0)), datastore.Gt("expiresAt", now))
	case "used":
		conds = append(conds, datastore.Gt("usedAt", int64(0)))
	case "expired":
		conds = append(conds, datastore.Eq("usedAt", int64(0)), datastore.Lte("expiresAt", now))
	default:
		return nil, 0, api.ErrInvalidInput
	}
	filter := datastore.And(conds...)

	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []couponDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("couponId")},
		Skip:  skip,
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}

	out := make([]api.DiscountCoupon, 0, len(docs))
	for _, d := range docs {
		out = append(out, d.toAPI())
	}
	return out, total, nil
}

// reserveCoupon atomically marks an unused, unexpired coupon matching currency as used by orderID.
func (s *StorefrontStore) reserveCoupon(ctx context.Context, ds datastore.Store, accountID, couponID, currency, orderID string, now int64) (couponDoc, error) {
	var reserved couponDoc
	err := ds.Collection(colCoupons).FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("couponId", couponID),
			datastore.Eq("accountId", accountID),
			datastore.Eq("currency", currency),
			datastore.Eq("usedAt", int64(0)),
			datastore.Gt("expiresAt", now),
		),
		datastore.NewMutation().Set("usedAt", now).Set("usedOrderId", orderID),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&reserved,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		// Distinguish not-found vs unavailable (used/expired/wrong currency).
		var probe couponDoc
		probeErr := ds.Collection(colCoupons).FindOne(
			ctx,
			datastore.And(datastore.Eq("couponId", couponID), datastore.Eq("accountId", accountID)),
			datastore.FindOneOptions{},
			&probe,
		)
		if errors.Is(probeErr, datastore.ErrNotFound) {
			return couponDoc{}, api.ErrCouponNotFound
		}
		if probeErr != nil {
			return couponDoc{}, probeErr
		}
		return couponDoc{}, api.ErrCouponUnavailable
	}
	if err != nil {
		return couponDoc{}, err
	}
	return reserved, nil
}

// releaseCoupon rolls back a reserved coupon when payment settlement fails.
func (s *StorefrontStore) releaseCoupon(ctx context.Context, ds datastore.Store, accountID, couponID, orderID string) {
	_, _ = ds.Collection(colCoupons).UpdateOne(
		ctx,
		datastore.And(
			datastore.Eq("couponId", couponID),
			datastore.Eq("accountId", accountID),
			datastore.Eq("usedOrderId", orderID),
		),
		datastore.NewMutation().Set("usedAt", int64(0)).Set("usedOrderId", ""),
		false,
	)
}

// SweepVIPSubscriptions advances due VIP renewals, grace periods, expirations, and idempotently
// dispatches monthly virtual coins and discount coupons to all active VIP subscribers.
func (s *StorefrontStore) SweepVIPSubscriptions(ctx context.Context, nowMillis int64) (api.VIPSweepSummary, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.VIPSweepSummary{}, err
	}
	cfg := s.loadConfig(ctx)
	if !cfg.Enabled {
		return api.VIPSweepSummary{}, nil
	}
	now := s.nowMillis(nowMillis)
	var summary api.VIPSweepSummary

	// 1. Process due active subscriptions (currentPeriodEnd <= now).
	var dueSubs []vipSubscriptionDoc
	if err := ds.Collection(colVIPSubscriptions).Find(
		ctx,
		datastore.And(
			datastore.Eq("status", api.VIPStatusActive),
			datastore.Lte("currentPeriodEnd", now),
		),
		datastore.FindOptions{Limit: 500},
		&dueSubs,
	); err != nil {
		return summary, err
	}

	graceDuration := int64(cfg.VIPGracePeriodDays) * millisPerDay
	for _, sub := range dueSubs {
		if ctx.Err() != nil {
			return summary, ctx.Err()
		}
		if !sub.AutoRenew {
			if _, err := ds.Collection(colVIPSubscriptions).UpdateOne(
				ctx,
				datastore.And(
					datastore.Eq("accountId", sub.AccountID),
					datastore.Eq("status", api.VIPStatusActive),
					datastore.Eq("currentPeriodEnd", sub.CurrentPeriodEnd),
				),
				datastore.NewMutation().Set("status", api.VIPStatusExpired).Set("updatedAt", now),
				false,
			); err == nil {
				summary.ExpiredCount++
			}
			continue
		}

		// Resolve latest plan pricing if plan still exists & active; else use subscription snapshot.
		chargeCents := sub.PriceCents
		chargeCur := sub.Currency
		billingMonths := sub.BillingMonths
		monthlyCoins := sub.MonthlyCoins
		monthlyCoupon := sub.MonthlyCouponCents
		var plan vipPlanDoc
		if err := ds.Collection(colVIPPlans).FindOne(ctx, datastore.Eq("planId", sub.PlanID), datastore.FindOneOptions{}, &plan); err == nil && plan.Active {
			chargeCents = plan.PriceCents
			chargeCur = plan.Currency
			billingMonths = plan.BillingMonths
			monthlyCoins = plan.MonthlyCoins
			monthlyCoupon = plan.MonthlyCouponCents
		}

		renewOrderID, idErr := s.newUUID(now)
		if idErr != nil {
			return summary, idErr
		}
		var chargeErr error
		var chargeRes api.SettlementResult
		if s.Deps.Settlement == nil {
			chargeErr = api.ErrSettlementFailed
		} else {
			chargeRes, chargeErr = s.Deps.Settlement.ChargeBuyer(s.detachTx(ctx), api.ChargeBuyerInput{
				OrderID:            renewOrderID,
				BuyerAccountID:     sub.AccountID,
				RecipientAccountID: api.SettlementRecipientPlatform,
				WorkKind:           "vip_plan",
				WorkID:             sub.PlanID,
				Category:           api.SettlementCategoryVIP,
				AmountCents:        chargeCents,
				Currency:           chargeCur,
				CommissionBps:      0,
				IdempotencyKey:     fmt.Sprintf("vip:renew:%s:%d", sub.AccountID, sub.CurrentPeriodEnd),
				Now:                now,
			})
		}

		if chargeErr == nil {
			nextStart := sub.CurrentPeriodEnd
			if nextStart <= 0 {
				nextStart = now
			}
			nextEnd := addBillingMonthsUTC(nextStart, billingMonths)
			if nextEnd <= now {
				nextEnd = addBillingMonthsUTC(now, billingMonths)
			}
			var renewed bool
			txErr := s.withTx(ctx, func(txCtx context.Context) error {
				updRes, uErr := ds.Collection(colVIPSubscriptions).UpdateOne(
					txCtx,
					datastore.And(
						datastore.Eq("accountId", sub.AccountID),
						datastore.Eq("status", api.VIPStatusActive),
						datastore.Eq("currentPeriodEnd", sub.CurrentPeriodEnd),
					),
					datastore.NewMutation().
						Set("priceCents", chargeCents).
						Set("currency", chargeCur).
						Set("billingMonths", billingMonths).
						Set("monthlyCoins", monthlyCoins).
						Set("monthlyCouponCents", monthlyCoupon).
						Set("currentPeriodStart", nextStart).
						Set("currentPeriodEnd", nextEnd).
						Set("graceEndsAt", int64(0)).
						Set("lastTxId", chargeRes.TxID).
						Set("lastPaidCents", chargeCents).
						Set("updatedAt", now),
					false,
				)
				if uErr != nil {
					return uErr
				}
				if updRes.Modified == 0 {
					return nil
				}
				if err := s.publishEvent(txCtx, topicVIPGranted, sub.AccountID, now, vipGrantedEvent{
					AccountID:          sub.AccountID,
					PlanID:             sub.PlanID,
					PlanName:           sub.PlanName,
					BillingMonths:      billingMonths,
					AmountCents:        chargeCents,
					Currency:           chargeCur,
					CurrentPeriodStart: nextStart,
					CurrentPeriodEnd:   nextEnd,
					TxID:               chargeRes.TxID,
					Renewal:            true,
					GrantedAt:          now,
				}); err != nil {
					return err
				}
				renewed = true
				return nil
			})
			if txErr == nil && renewed {
				summary.RenewedCount++
				s.notifyBestEffort(ctx, api.NoticeEvent{
					RecipientAccountID: sub.AccountID,
					Category:           "system",
					EventType:          "system_notice",
					TargetKind:         "vip_subscription",
					TargetID:           sub.PlanID,
					Title:              "VIP Subscription Renewed",
					Summary:            sub.PlanName,
					LinkPath:           "/me/vip",
					Priority:           "normal",
				})
			}
		} else {
			graceEnds := sub.CurrentPeriodEnd + graceDuration
			if graceEnds <= now {
				graceEnds = now + graceDuration
			}
			if _, err := ds.Collection(colVIPSubscriptions).UpdateOne(
				ctx,
				datastore.And(
					datastore.Eq("accountId", sub.AccountID),
					datastore.Eq("status", api.VIPStatusActive),
					datastore.Eq("currentPeriodEnd", sub.CurrentPeriodEnd),
				),
				datastore.NewMutation().
					Set("status", api.VIPStatusGracePeriod).
					Set("graceEndsAt", graceEnds).
					Set("updatedAt", now),
				false,
			); err == nil {
				summary.EnteredGraceCount++
				s.notifyBestEffort(ctx, api.NoticeEvent{
					RecipientAccountID: sub.AccountID,
					Category:           "system",
					EventType:          "system_notice",
					TargetKind:         "vip_subscription",
					TargetID:           sub.PlanID,
					Title:              "VIP Renewal Payment Failed",
					Summary:            sub.PlanName,
					LinkPath:           "/me/vip",
					Priority:           "critical",
				})
			}
		}
	}

	// 2. Expire grace_period subscriptions past graceEndsAt.
	expGraceRes, err := ds.Collection(colVIPSubscriptions).UpdateMany(
		ctx,
		datastore.And(
			datastore.Eq("status", api.VIPStatusGracePeriod),
			datastore.Lte("graceEndsAt", now),
		),
		datastore.NewMutation().Set("status", api.VIPStatusExpired).Set("updatedAt", now),
	)
	if err != nil {
		return summary, err
	}
	summary.ExpiredCount += int(expGraceRes.Modified)

	// 3. Expire canceled subscriptions whose paid period has ended.
	expCancelRes, err := ds.Collection(colVIPSubscriptions).UpdateMany(
		ctx,
		datastore.And(
			datastore.Eq("status", api.VIPStatusCanceled),
			datastore.Lte("currentPeriodEnd", now),
		),
		datastore.NewMutation().Set("status", api.VIPStatusExpired).Set("updatedAt", now),
	)
	if err != nil {
		return summary, err
	}
	summary.ExpiredCount += int(expCancelRes.Modified)

	// 4. Monthly VIP benefit auto-dispatch for every active VIP whose lastBenefitMonth != currentYYYYMM.
	currMonth := monthKeyUTC(now)
	var benefitSubs []vipSubscriptionDoc
	if err := ds.Collection(colVIPSubscriptions).Find(
		ctx,
		datastore.And(
			datastore.Eq("status", api.VIPStatusActive),
			datastore.Gt("currentPeriodEnd", now),
			datastore.Ne("lastBenefitMonth", currMonth),
		),
		datastore.FindOptions{Limit: 500},
		&benefitSubs,
	); err != nil {
		return summary, err
	}

	for _, sub := range benefitSubs {
		if ctx.Err() != nil {
			return summary, ctx.Err()
		}
		dispatched, dispErr := s.dispatchMonthlyVIPBenefits(ctx, ds, sub, cfg, currMonth, now)
		if dispErr != nil {
			summary.BenefitFailureCount++
			continue
		}
		if dispatched {
			summary.BenefitsDispatched++
		}
	}

	return summary, nil
}

func (s *StorefrontStore) dispatchMonthlyVIPBenefits(ctx context.Context, ds datastore.Store, sub vipSubscriptionDoc, cfg config.Settings, currMonth string, now int64) (bool, error) {
	coinsAmount := cfg.VIPMonthlyCoins
	if sub.MonthlyCoins > 0 {
		coinsAmount = sub.MonthlyCoins
	}
	couponCents := cfg.VIPMonthlyCouponCents
	if sub.MonthlyCouponCents > 0 {
		couponCents = sub.MonthlyCouponCents
	}
	currency := sub.Currency
	if currency == "" {
		currency = "CNY"
	}

	// Step A: Idempotently credit monthly coins via growth.coins@1 (outside any local DB tx).
	if coinsAmount > 0 && s.Deps.Coins != nil {
		_, err := s.Deps.Coins.Credit(s.detachTx(ctx), api.CoinTransferInput{
			AccountID:      sub.AccountID,
			Counterparty:   api.CoinCounterpartyTreasury,
			Amount:         coinsAmount,
			Reason:         api.CoinReasonVIPMonthlyGrant,
			RefKind:        "vip_subscription",
			RefID:          sub.PlanID,
			IdempotencyKey: "vip:monthly-coin:" + sub.AccountID + ":" + currMonth,
			Now:            now,
		})
		if err != nil {
			return false, err
		}
	}

	// Step B: Idempotently issue monthly discount coupon (unique on (accountId, monthKey, source)).
	if couponCents > 0 {
		couponID, err := s.newUUID(now)
		if err != nil {
			return false, err
		}
		doc := couponDoc{
			CouponID:    couponID,
			AccountID:   sub.AccountID,
			AmountCents: couponCents,
			Currency:    currency,
			Source:      api.CouponSourceVIPMonthly,
			MonthKey:    currMonth,
			ExpiresAt:   now + 30*millisPerDay,
			UsedAt:      0,
			UsedOrderID: "",
			CreatedAt:   now,
		}
		if err := ds.Collection(colCoupons).InsertOne(ctx, doc); err != nil && !isDuplicateKeyErr(err) {
			return false, err
		}
	}

	// Step C: Advance lastBenefitMonth only after both coin credit and coupon issuance succeed.
	if _, err := ds.Collection(colVIPSubscriptions).UpdateOne(
		ctx,
		datastore.Eq("accountId", sub.AccountID),
		datastore.NewMutation().Set("lastBenefitMonth", currMonth).Set("updatedAt", now),
		false,
	); err != nil {
		return false, err
	}
	return true, nil
}
