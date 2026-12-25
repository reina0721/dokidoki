package store

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/api"
)

// AdminAdjustVIP grants, extends, or revokes a target user's VIP subscription for CS operations.
func (s *StorefrontStore) AdminAdjustVIP(ctx context.Context, in api.AdminGrantVIPInput) (api.VIPSubscription, error) {
	accountID := strings.TrimSpace(in.AccountID)
	action := strings.ToLower(strings.TrimSpace(in.Action))
	if accountID == "" {
		return api.VIPSubscription{}, api.ErrInvalidInput
	}
	if action == "" {
		action = "grant"
	}
	if action != "grant" && action != "extend" && action != "revoke" {
		return api.VIPSubscription{}, api.ErrInvalidInput
	}
	subCol, err := s.col(colVIPSubscriptions)
	if err != nil {
		return api.VIPSubscription{}, err
	}
	now := s.nowMillis(in.Now)

	var existing vipSubscriptionDoc
	findErr := subCol.FindOne(ctx, datastore.Eq("accountId", accountID), datastore.FindOneOptions{}, &existing)
	hasExisting := findErr == nil
	if findErr != nil && !errors.Is(findErr, datastore.ErrNotFound) {
		return api.VIPSubscription{}, findErr
	}

	if action == "revoke" {
		if !hasExisting {
			return api.VIPSubscription{}, api.ErrSubscriptionNotFound
		}
		var updated vipSubscriptionDoc
		err = subCol.FindOneAndUpdate(
			ctx,
			datastore.Eq("accountId", accountID),
			datastore.NewMutation().
				Set("status", api.VIPStatusCanceled).
				Set("autoRenew", false).
				Set("currentPeriodEnd", now).
				Set("graceEndsAt", now).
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

	days := in.Days
	if days < 1 || days > 3650 {
		return api.VIPSubscription{}, api.ErrInvalidInput
	}
	planID := strings.TrimSpace(in.PlanID)
	planName := "VIP Admin Grant"
	billingMonths := max(1, days/30)
	currency := "CNY"
	var priceCents, monthlyCoins, monthlyCouponCents int64

	if planID != "" {
		planCol, pColErr := s.col(colVIPPlans)
		if pColErr != nil {
			return api.VIPSubscription{}, pColErr
		}
		var plan vipPlanDoc
		if pErr := planCol.FindOne(ctx, datastore.Eq("planId", planID), datastore.FindOneOptions{}, &plan); pErr != nil {
			if errors.Is(pErr, datastore.ErrNotFound) {
				return api.VIPSubscription{}, api.ErrPlanNotFound
			}
			return api.VIPSubscription{}, pErr
		}
		planName = plan.Name
		billingMonths = plan.BillingMonths
		priceCents = plan.PriceCents
		currency = plan.Currency
		monthlyCoins = plan.MonthlyCoins
		monthlyCouponCents = plan.MonthlyCouponCents
	} else if hasExisting {
		planID = existing.PlanID
		planName = existing.PlanName
		billingMonths = existing.BillingMonths
		priceCents = existing.PriceCents
		currency = existing.Currency
		monthlyCoins = existing.MonthlyCoins
		monthlyCouponCents = existing.MonthlyCouponCents
	} else {
		planID = "admin-comp"
	}

	addMillis := int64(days) * millisPerDay
	periodStart := now
	periodEnd := now + addMillis
	if hasExisting && existing.CurrentPeriodEnd > now && (action == "extend" || api.IsEffectiveVIP(existing.toAPI(), now)) {
		periodStart = existing.CurrentPeriodStart
		if periodStart <= 0 {
			periodStart = now
		}
		periodEnd = existing.CurrentPeriodEnd + addMillis
	}

	var updated vipSubscriptionDoc
	mut := datastore.NewMutation().
		SetOnInsert("accountId", accountID).
		SetOnInsert("createdAt", now).
		Set("planId", planID).
		Set("planName", planName).
		Set("billingMonths", billingMonths).
		Set("priceCents", priceCents).
		Set("currency", currency).
		Set("monthlyCoins", monthlyCoins).
		Set("monthlyCouponCents", monthlyCouponCents).
		Set("status", api.VIPStatusActive).
		Set("autoRenew", false).
		Set("currentPeriodStart", periodStart).
		Set("currentPeriodEnd", periodEnd).
		Set("graceEndsAt", periodEnd).
		Set("canceledAt", int64(0)).
		Set("updatedAt", now)
	err = subCol.FindOneAndUpdate(
		ctx,
		datastore.Eq("accountId", accountID),
		mut,
		datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
		&updated,
	)
	if err != nil {
		return api.VIPSubscription{}, err
	}
	return updated.toAPI(), nil
}

// AdminTakedownPaidOffering archives a violating creator paid offering while preserving existing buyer entitlements.
func (s *StorefrontStore) AdminTakedownPaidOffering(ctx context.Context, offeringID string, now int64) (api.PaidOffering, error) {
	col, err := s.col(colPaidOfferings)
	if err != nil {
		return api.PaidOffering{}, err
	}
	id := strings.TrimSpace(offeringID)
	if id == "" {
		return api.PaidOffering{}, api.ErrOfferingNotFound
	}
	var updated paidOfferingDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.Eq("offeringId", id),
		datastore.NewMutation().
			Set("status", api.OfferingStatusArchived).
			Set("updatedAt", s.nowMillis(now)),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.PaidOffering{}, api.ErrOfferingNotFound
	}
	if err != nil {
		return api.PaidOffering{}, err
	}
	return updated.toAPI(), nil
}

// AdminTakedownShowcaseProduct force-deactivates a violating creator showcase product listing.
func (s *StorefrontStore) AdminTakedownShowcaseProduct(ctx context.Context, productID string, now int64) (api.ShowcaseProduct, error) {
	col, err := s.col(colShowcaseProducts)
	if err != nil {
		return api.ShowcaseProduct{}, err
	}
	id := strings.TrimSpace(productID)
	if id == "" {
		return api.ShowcaseProduct{}, api.ErrProductNotFound
	}
	var updated showcaseProductDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.Eq("productId", id),
		datastore.NewMutation().
			Set("active", false).
			Set("updatedAt", s.nowMillis(now)),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.ShowcaseProduct{}, api.ErrProductNotFound
	}
	if err != nil {
		return api.ShowcaseProduct{}, err
	}
	return updated.toAPI(), nil
}
