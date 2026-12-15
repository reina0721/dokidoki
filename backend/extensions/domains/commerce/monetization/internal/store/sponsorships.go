package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/billing"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/api"
)

const (
	maxTierNameRunes        = 64
	maxTierDescRunes        = 500
	maxTierPerksCount       = 20
	maxTierPerkRunes        = 120
	sponsorshipPeriodMillis = sponsorshipDays * millisPerDay
)

func normalizePerks(raw []string) ([]string, error) {
	if len(raw) > maxTierPerksCount {
		return nil, api.ErrInvalidInput
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		if utf8.RuneCountInString(trimmed) > maxTierPerkRunes {
			return nil, api.ErrInvalidInput
		}
		out = append(out, trimmed)
	}
	return out, nil
}

// CreateSponsorshipTier creates a new monthly creator sponsorship tier enforcing max tier cap and unique rank.
func (s *MonetizationStore) CreateSponsorshipTier(ctx context.Context, in api.CreateTierInput) (api.SponsorshipTier, error) {
	cfg := s.settings(ctx)
	if !cfg.Enabled {
		return api.SponsorshipTier{}, api.ErrFeatureDisabled
	}
	creator := strings.TrimSpace(in.CreatorAccountID)
	name := strings.TrimSpace(in.Name)
	desc := strings.TrimSpace(in.Description)
	if creator == "" || name == "" || utf8.RuneCountInString(name) > maxTierNameRunes || utf8.RuneCountInString(desc) > maxTierDescRunes {
		return api.SponsorshipTier{}, api.ErrInvalidInput
	}
	if in.PriceCents <= 0 || in.Rank < 1 {
		return api.SponsorshipTier{}, api.ErrInvalidInput
	}
	perks, err := normalizePerks(in.Perks)
	if err != nil {
		return api.SponsorshipTier{}, err
	}
	cur, err := s.resolveCurrency(ctx, in.Currency)
	if err != nil {
		return api.SponsorshipTier{}, err
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}

	col, err := s.col(colSponsorshipTiers)
	if err != nil {
		return api.SponsorshipTier{}, err
	}

	var out api.SponsorshipTier
	err = s.withTx(ctx, func(txCtx context.Context) error {
		count, countErr := col.Count(txCtx, datastore.Eq("creatorAccountId", creator))
		if countErr != nil {
			return countErr
		}
		if int(count) >= cfg.MaxSponsorshipTiers {
			return api.ErrTierLimitReached
		}

		now := s.nowMilli(in.Now)
		tierID, idErr := newID(now)
		if idErr != nil {
			return idErr
		}
		doc := sponsorshipTierDoc{
			ID:                    tierID,
			TierID:                tierID,
			CreatorAccountID:      creator,
			CreatorUID:            in.CreatorUID,
			Name:                  name,
			Description:           desc,
			PriceCents:            in.PriceCents,
			Currency:              cur,
			Rank:                  in.Rank,
			AllowOriginalDownload: in.AllowOriginalDownload,
			Perks:                 perks,
			Active:                active,
			CreatedAt:             now,
			UpdatedAt:             now,
		}
		if insErr := col.InsertOne(txCtx, doc); insErr != nil {
			if errors.Is(insErr, datastore.ErrDuplicateKey) {
				return api.ErrTierRankConflict
			}
			return insErr
		}
		out = toSponsorshipTier(doc)
		return nil
	})
	if err != nil {
		return api.SponsorshipTier{}, err
	}
	return out, nil
}

// ListCreatorTiers lists a creator's sponsorship tiers ordered by rank ascending.
func (s *MonetizationStore) ListCreatorTiers(ctx context.Context, creatorAccountID string, activeOnly bool) ([]api.SponsorshipTier, error) {
	creator := strings.TrimSpace(creatorAccountID)
	if creator == "" {
		return nil, api.ErrInvalidInput
	}
	col, err := s.col(colSponsorshipTiers)
	if err != nil {
		return nil, err
	}
	filter := datastore.Eq("creatorAccountId", creator)
	if activeOnly {
		filter = datastore.And(filter, datastore.Eq("active", true))
	}
	var docs []sponsorshipTierDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort: []datastore.SortField{datastore.Asc("rank"), datastore.Asc("createdAt")},
	}, &docs); err != nil {
		return nil, err
	}
	out := make([]api.SponsorshipTier, 0, len(docs))
	for _, d := range docs {
		out = append(out, toSponsorshipTier(d))
	}
	return out, nil
}

// GetSponsorshipTier loads one sponsorship tier by tierId.
func (s *MonetizationStore) GetSponsorshipTier(ctx context.Context, tierID string) (api.SponsorshipTier, bool, error) {
	id := strings.TrimSpace(tierID)
	if id == "" {
		return api.SponsorshipTier{}, false, api.ErrInvalidInput
	}
	col, err := s.col(colSponsorshipTiers)
	if err != nil {
		return api.SponsorshipTier{}, false, err
	}
	var doc sponsorshipTierDoc
	err = col.FindOne(ctx, datastore.Eq("_id", id), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.SponsorshipTier{}, false, nil
	}
	if err != nil {
		return api.SponsorshipTier{}, false, err
	}
	return toSponsorshipTier(doc), true, nil
}

// UpdateSponsorshipTier applies owner-scoped partial updates to an existing sponsorship tier.
func (s *MonetizationStore) UpdateSponsorshipTier(ctx context.Context, in api.UpdateTierInput) (api.SponsorshipTier, error) {
	tierID := strings.TrimSpace(in.TierID)
	creator := strings.TrimSpace(in.CreatorAccountID)
	if tierID == "" || creator == "" {
		return api.SponsorshipTier{}, api.ErrInvalidInput
	}
	mut := datastore.NewMutation().Set("updatedAt", s.nowMilli(in.Now))
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" || utf8.RuneCountInString(name) > maxTierNameRunes {
			return api.SponsorshipTier{}, api.ErrInvalidInput
		}
		mut = mut.Set("name", name)
	}
	if in.Description != nil {
		desc := strings.TrimSpace(*in.Description)
		if utf8.RuneCountInString(desc) > maxTierDescRunes {
			return api.SponsorshipTier{}, api.ErrInvalidInput
		}
		mut = mut.Set("description", desc)
	}
	if in.PriceCents != nil {
		if *in.PriceCents <= 0 {
			return api.SponsorshipTier{}, api.ErrInvalidAmount
		}
		mut = mut.Set("priceCents", *in.PriceCents)
	}
	if in.Rank != nil {
		if *in.Rank < 1 {
			return api.SponsorshipTier{}, api.ErrInvalidInput
		}
		mut = mut.Set("rank", *in.Rank)
	}
	if in.AllowOriginalDownload != nil {
		mut = mut.Set("allowOriginalDownload", *in.AllowOriginalDownload)
	}
	if in.Perks != nil {
		perks, err := normalizePerks(*in.Perks)
		if err != nil {
			return api.SponsorshipTier{}, err
		}
		mut = mut.Set("perks", perks)
	}
	if in.Active != nil {
		mut = mut.Set("active", *in.Active)
	}

	col, err := s.col(colSponsorshipTiers)
	if err != nil {
		return api.SponsorshipTier{}, err
	}
	var existing sponsorshipTierDoc
	findErr := col.FindOne(ctx, datastore.Eq("_id", tierID), datastore.FindOneOptions{}, &existing)
	if errors.Is(findErr, datastore.ErrNotFound) {
		return api.SponsorshipTier{}, api.ErrTierNotFound
	}
	if findErr != nil {
		return api.SponsorshipTier{}, findErr
	}
	if existing.CreatorAccountID != creator {
		return api.SponsorshipTier{}, api.ErrForbidden
	}

	var updated sponsorshipTierDoc
	upErr := col.FindOneAndUpdate(
		ctx,
		datastore.And(datastore.Eq("_id", tierID), datastore.Eq("creatorAccountId", creator)),
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if upErr != nil {
		if errors.Is(upErr, datastore.ErrDuplicateKey) {
			return api.SponsorshipTier{}, api.ErrTierRankConflict
		}
		return api.SponsorshipTier{}, upErr
	}
	return toSponsorshipTier(updated), nil
}

// DeleteSponsorshipTier removes a creator's sponsorship tier when no active/grace subscribers depend on it.
func (s *MonetizationStore) DeleteSponsorshipTier(ctx context.Context, creatorAccountID, tierID string) error {
	creator := strings.TrimSpace(creatorAccountID)
	id := strings.TrimSpace(tierID)
	if creator == "" || id == "" {
		return api.ErrInvalidInput
	}
	tierCol, err := s.col(colSponsorshipTiers)
	if err != nil {
		return err
	}
	subCol, err := s.col(colSponsorships)
	if err != nil {
		return err
	}
	var existing sponsorshipTierDoc
	findErr := tierCol.FindOne(ctx, datastore.Eq("_id", id), datastore.FindOneOptions{}, &existing)
	if errors.Is(findErr, datastore.ErrNotFound) {
		return api.ErrTierNotFound
	}
	if findErr != nil {
		return findErr
	}
	if existing.CreatorAccountID != creator {
		return api.ErrForbidden
	}

	activeCount, err := subCol.Count(ctx, datastore.And(
		datastore.Eq("tierId", id),
		datastore.In("status", []string{api.SponsorshipStatusActive, api.SponsorshipStatusGracePeriod}),
	))
	if err != nil {
		return err
	}
	if activeCount > 0 {
		return api.ErrTierHasSubscribers
	}
	_, err = tierCol.DeleteOne(ctx, datastore.And(datastore.Eq("_id", id), datastore.Eq("creatorAccountId", creator)))
	return err
}

// SubscribeSponsorship atomically charges the subscriber and creates or upgrades their monthly sponsorship.
func (s *MonetizationStore) SubscribeSponsorship(ctx context.Context, in api.SubscribeInput) (api.SponsorshipOutcome, error) {
	cfg := s.settings(ctx)
	if !cfg.Enabled {
		return api.SponsorshipOutcome{}, api.ErrFeatureDisabled
	}
	subscriber := strings.TrimSpace(in.SubscriberAccountID)
	creator := strings.TrimSpace(in.CreatorAccountID)
	tierID := strings.TrimSpace(in.TierID)
	idemKey := strings.TrimSpace(in.IdempotencyKey)
	if subscriber == "" || creator == "" || tierID == "" {
		return api.SponsorshipOutcome{}, api.ErrInvalidInput
	}
	if subscriber == creator {
		return api.SponsorshipOutcome{}, api.ErrCannotSponsorSelf
	}
	if idemKey == "" || utf8.RuneCountInString(idemKey) > maxKeyRunes {
		return api.SponsorshipOutcome{}, api.ErrInvalidIdempotencyKey
	}

	var out api.SponsorshipOutcome
	err := s.withTxRetry(ctx, func(txCtx context.Context) error {
		out = api.SponsorshipOutcome{}
		tierCol, colErr := s.col(colSponsorshipTiers)
		if colErr != nil {
			return colErr
		}
		subCol, colErr := s.col(colSponsorships)
		if colErr != nil {
			return colErr
		}
		orderCol, colErr := s.col(colPaymentOrders)
		if colErr != nil {
			return colErr
		}

		// Account-scoped idempotent replay check before charging.
		var existingOrder paymentOrderDoc
		ordErr := orderCol.FindOne(
			txCtx,
			datastore.And(datastore.Eq("buyerAccountId", subscriber), datastore.Eq("idempotencyKey", idemKey)),
			datastore.FindOneOptions{},
			&existingOrder,
		)
		if ordErr == nil {
			if existingOrder.BuyerAccountID != subscriber || existingOrder.RecipientAccountID != creator || existingOrder.Category != api.CategorySponsorship ||
				(existingOrder.WorkID != "" && existingOrder.WorkID != tierID) {
				return api.ErrIdempotencyConflict
			}
			var existingSub sponsorshipDoc
			if err := subCol.FindOne(
				txCtx,
				datastore.And(datastore.Eq("subscriberAccountId", subscriber), datastore.Eq("creatorAccountId", creator)),
				datastore.FindOneOptions{},
				&existingSub,
			); err != nil {
				return err
			}
			if existingSub.TierID != tierID || existingSub.AutoRenew != in.AutoRenew {
				return api.ErrIdempotencyConflict
			}
			out = api.SponsorshipOutcome{
				Sponsorship:       toSponsorship(existingSub),
				TxID:              existingOrder.TxID,
				OrderID:           existingOrder.OrderID,
				GrossCents:        existingOrder.GrossCents,
				PlatformFeeCents:  existingOrder.PlatformFeeCents,
				NetCents:          existingOrder.NetCents,
				BuyerBalanceAfter: existingOrder.BuyerBalanceAfter,
				Idempotent:        true,
			}
			return nil
		}
		if !errors.Is(ordErr, datastore.ErrNotFound) {
			return ordErr
		}

		var tier sponsorshipTierDoc
		tErr := tierCol.FindOne(txCtx, datastore.Eq("_id", tierID), datastore.FindOneOptions{}, &tier)
		if errors.Is(tErr, datastore.ErrNotFound) {
			return api.ErrTierNotFound
		}
		if tErr != nil {
			return tErr
		}
		if tier.CreatorAccountID != creator {
			return api.ErrTierNotFound
		}
		if !tier.Active {
			return api.ErrTierInactive
		}

		feeCents, netCents, feeErr := billing.ComputeFee(tier.PriceCents, cfg.PlatformCommissionBps)
		if feeErr != nil {
			return api.ErrInvalidInput
		}
		now := s.nowMilli(in.Now)
		settleRes, sErr := s.chargeBuyerTx(txCtx, chargeBuyerParams{
			buyerAccountID:     subscriber,
			recipientAccountID: creator,
			workKind:           "sponsorship_tier",
			workID:             tierID,
			category:           api.CategorySponsorship,
			amountCents:        tier.PriceCents,
			feeCents:           feeCents,
			netCents:           netCents,
			commissionBps:      cfg.PlatformCommissionBps,
			currency:           tier.Currency,
			idempotencyKey:     idemKey,
			now:                now,
		})
		if sErr != nil {
			return sErr
		}

		var prev sponsorshipDoc
		prevErr := subCol.FindOne(
			txCtx,
			datastore.And(datastore.Eq("subscriberAccountId", subscriber), datastore.Eq("creatorAccountId", creator)),
			datastore.FindOneOptions{},
			&prev,
		)
		if prevErr != nil && !errors.Is(prevErr, datastore.ErrNotFound) {
			return prevErr
		}

		if errors.Is(prevErr, datastore.ErrNotFound) {
			subID, idErr := newID(now)
			if idErr != nil {
				return idErr
			}
			doc := sponsorshipDoc{
				ID:                    subID,
				SponsorshipID:         subID,
				SubscriberAccountID:   subscriber,
				SubscriberUID:         in.SubscriberUID,
				CreatorAccountID:      creator,
				CreatorUID:            in.CreatorUID,
				TierID:                tier.TierID,
				TierName:              tier.Name,
				TierRank:              tier.Rank,
				PriceCents:            tier.PriceCents,
				Currency:              tier.Currency,
				AllowOriginalDownload: tier.AllowOriginalDownload,
				Status:                api.SponsorshipStatusActive,
				AutoRenew:             in.AutoRenew,
				CurrentPeriodStart:    now,
				CurrentPeriodEnd:      now + sponsorshipPeriodMillis,
				GraceEndsAt:           0,
				CanceledAt:            0,
				LastOrderID:           settleRes.OrderID,
				RenewalCount:          0,
				CreatedAt:             now,
				UpdatedAt:             now,
			}
			if insErr := subCol.InsertOne(txCtx, doc); insErr != nil {
				return insErr
			}
			out = api.SponsorshipOutcome{
				Sponsorship:       toSponsorship(doc),
				TxID:              settleRes.TxID,
				OrderID:           settleRes.OrderID,
				GrossCents:        settleRes.GrossCents,
				PlatformFeeCents:  settleRes.PlatformFeeCents,
				NetCents:          settleRes.NetCents,
				BuyerBalanceAfter: settleRes.BuyerBalanceAfter,
				Idempotent:        false,
			}
			return nil
		}

		// Upgrade, extend, or reactivate existing sponsorship relationship.
		periodStart := now
		periodEnd := now + sponsorshipPeriodMillis
		if prev.Status == api.SponsorshipStatusActive && prev.CurrentPeriodEnd > now && prev.TierID == tier.TierID {
			periodStart = prev.CurrentPeriodStart
			periodEnd = prev.CurrentPeriodEnd + sponsorshipPeriodMillis
		}
		var updated sponsorshipDoc
		upErr := subCol.FindOneAndUpdate(
			txCtx,
			datastore.Eq("_id", prev.ID),
			datastore.NewMutation().
				Set("tierId", tier.TierID).
				Set("tierName", tier.Name).
				Set("tierRank", tier.Rank).
				Set("priceCents", tier.PriceCents).
				Set("currency", tier.Currency).
				Set("allowOriginalDownload", tier.AllowOriginalDownload).
				Set("status", api.SponsorshipStatusActive).
				Set("autoRenew", in.AutoRenew).
				Set("currentPeriodStart", periodStart).
				Set("currentPeriodEnd", periodEnd).
				Set("graceEndsAt", int64(0)).
				Set("canceledAt", int64(0)).
				Set("lastOrderId", settleRes.OrderID).
				Set("updatedAt", now).
				Inc("renewalCount", int64(1)),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		)
		if upErr != nil {
			return upErr
		}

		out = api.SponsorshipOutcome{
			Sponsorship:       toSponsorship(updated),
			TxID:              settleRes.TxID,
			OrderID:           settleRes.OrderID,
			GrossCents:        settleRes.GrossCents,
			PlatformFeeCents:  settleRes.PlatformFeeCents,
			NetCents:          settleRes.NetCents,
			BuyerBalanceAfter: settleRes.BuyerBalanceAfter,
			Idempotent:        false,
		}
		return nil
	})
	if err != nil {
		return api.SponsorshipOutcome{}, err
	}

	if !out.Idempotent {
		s.notifyBestEffort(ctx, NoticeEvent{
			RecipientAccountID: creator,
			Category:           "subscription",
			EventType:          "system_notice",
			ActorAccountID:     subscriber,
			ActorUID:           in.SubscriberUID,
			TargetKind:         "sponsorship",
			TargetID:           out.Sponsorship.SponsorshipID,
			Title:              "New creator sponsorship",
			Summary:            fmt.Sprintf("%s (%d %s)", out.Sponsorship.TierName, out.GrossCents, out.Sponsorship.Currency),
			LinkPath:           "/creator/sponsorships",
			Priority:           "normal",
		})
	}
	return out, nil
}

// CancelSponsorship disables auto-renewal and marks the subscriber's sponsorship canceled.
func (s *MonetizationStore) CancelSponsorship(ctx context.Context, subscriberAccountID, sponsorshipID string, now int64) (api.Sponsorship, error) {
	subscriber := strings.TrimSpace(subscriberAccountID)
	id := strings.TrimSpace(sponsorshipID)
	if subscriber == "" || id == "" {
		return api.Sponsorship{}, api.ErrInvalidInput
	}
	col, err := s.col(colSponsorships)
	if err != nil {
		return api.Sponsorship{}, err
	}
	var existing sponsorshipDoc
	findErr := col.FindOne(ctx, datastore.Eq("_id", id), datastore.FindOneOptions{}, &existing)
	if errors.Is(findErr, datastore.ErrNotFound) {
		return api.Sponsorship{}, api.ErrSponsorshipNotFound
	}
	if findErr != nil {
		return api.Sponsorship{}, findErr
	}
	if existing.SubscriberAccountID != subscriber {
		return api.Sponsorship{}, api.ErrForbidden
	}

	ts := s.nowMilli(now)
	var updated sponsorshipDoc
	upErr := col.FindOneAndUpdate(
		ctx,
		datastore.And(datastore.Eq("_id", id), datastore.Eq("subscriberAccountId", subscriber)),
		datastore.NewMutation().
			Set("status", api.SponsorshipStatusCanceled).
			Set("autoRenew", false).
			Set("graceEndsAt", int64(0)).
			Set("canceledAt", ts).
			Set("updatedAt", ts),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if upErr != nil {
		return api.Sponsorship{}, upErr
	}
	return toSponsorship(updated), nil
}

// RenewSponsorship manually renews or reactivates a subscriber's sponsorship via atomic settlement.
func (s *MonetizationStore) RenewSponsorship(ctx context.Context, subscriberAccountID, sponsorshipID, idempotencyKey string, now int64) (api.SponsorshipOutcome, error) {
	cfg := s.settings(ctx)
	if !cfg.Enabled {
		return api.SponsorshipOutcome{}, api.ErrFeatureDisabled
	}
	subscriber := strings.TrimSpace(subscriberAccountID)
	id := strings.TrimSpace(sponsorshipID)
	idemKey := strings.TrimSpace(idempotencyKey)
	if subscriber == "" || id == "" {
		return api.SponsorshipOutcome{}, api.ErrInvalidInput
	}
	if idemKey == "" || utf8.RuneCountInString(idemKey) > maxKeyRunes {
		return api.SponsorshipOutcome{}, api.ErrInvalidIdempotencyKey
	}

	var out api.SponsorshipOutcome
	err := s.withTxRetry(ctx, func(txCtx context.Context) error {
		out = api.SponsorshipOutcome{}
		subCol, colErr := s.col(colSponsorships)
		if colErr != nil {
			return colErr
		}
		tierCol, colErr := s.col(colSponsorshipTiers)
		if colErr != nil {
			return colErr
		}
		orderCol, colErr := s.col(colPaymentOrders)
		if colErr != nil {
			return colErr
		}

		var existing sponsorshipDoc
		findErr := subCol.FindOne(txCtx, datastore.Eq("_id", id), datastore.FindOneOptions{}, &existing)
		if errors.Is(findErr, datastore.ErrNotFound) {
			return api.ErrSponsorshipNotFound
		}
		if findErr != nil {
			return findErr
		}
		if existing.SubscriberAccountID != subscriber {
			return api.ErrForbidden
		}

		// Account-scoped idempotent replay check.
		var existingOrder paymentOrderDoc
		ordErr := orderCol.FindOne(
			txCtx,
			datastore.And(datastore.Eq("buyerAccountId", subscriber), datastore.Eq("idempotencyKey", idemKey)),
			datastore.FindOneOptions{},
			&existingOrder,
		)
		if ordErr == nil {
			if existingOrder.BuyerAccountID != subscriber || existingOrder.RecipientAccountID != existing.CreatorAccountID ||
				existingOrder.Category != api.CategorySponsorship || (existingOrder.WorkID != "" && existingOrder.WorkID != id) {
				return api.ErrIdempotencyConflict
			}
			out = api.SponsorshipOutcome{
				Sponsorship:       toSponsorship(existing),
				TxID:              existingOrder.TxID,
				OrderID:           existingOrder.OrderID,
				GrossCents:        existingOrder.GrossCents,
				PlatformFeeCents:  existingOrder.PlatformFeeCents,
				NetCents:          existingOrder.NetCents,
				BuyerBalanceAfter: existingOrder.BuyerBalanceAfter,
				Idempotent:        true,
			}
			return nil
		}
		if !errors.Is(ordErr, datastore.ErrNotFound) {
			return ordErr
		}

		var tier sponsorshipTierDoc
		tErr := tierCol.FindOne(txCtx, datastore.Eq("_id", existing.TierID), datastore.FindOneOptions{}, &tier)
		if errors.Is(tErr, datastore.ErrNotFound) {
			return api.ErrTierNotFound
		}
		if tErr != nil {
			return tErr
		}
		if !tier.Active {
			return api.ErrTierInactive
		}

		feeCents, netCents, feeErr := billing.ComputeFee(tier.PriceCents, cfg.PlatformCommissionBps)
		if feeErr != nil {
			return api.ErrInvalidInput
		}
		ts := s.nowMilli(now)
		settleRes, sErr := s.chargeBuyerTx(txCtx, chargeBuyerParams{
			buyerAccountID:     subscriber,
			recipientAccountID: existing.CreatorAccountID,
			workKind:           "sponsorship_renew",
			workID:             id,
			category:           api.CategorySponsorship,
			amountCents:        tier.PriceCents,
			feeCents:           feeCents,
			netCents:           netCents,
			commissionBps:      cfg.PlatformCommissionBps,
			currency:           tier.Currency,
			idempotencyKey:     idemKey,
			now:                ts,
		})
		if sErr != nil {
			return sErr
		}

		start := ts
		end := ts + sponsorshipPeriodMillis
		if existing.Status == api.SponsorshipStatusActive && existing.CurrentPeriodEnd > ts {
			start = existing.CurrentPeriodStart
			end = existing.CurrentPeriodEnd + sponsorshipPeriodMillis
		}
		var updated sponsorshipDoc
		upErr := subCol.FindOneAndUpdate(
			txCtx,
			datastore.And(datastore.Eq("_id", id), datastore.Eq("subscriberAccountId", subscriber)),
			datastore.NewMutation().
				Set("tierName", tier.Name).
				Set("tierRank", tier.Rank).
				Set("priceCents", tier.PriceCents).
				Set("currency", tier.Currency).
				Set("allowOriginalDownload", tier.AllowOriginalDownload).
				Set("status", api.SponsorshipStatusActive).
				Set("autoRenew", true).
				Set("currentPeriodStart", start).
				Set("currentPeriodEnd", end).
				Set("graceEndsAt", int64(0)).
				Set("canceledAt", int64(0)).
				Set("lastOrderId", settleRes.OrderID).
				Set("updatedAt", ts).
				Inc("renewalCount", int64(1)),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		)
		if upErr != nil {
			return upErr
		}

		out = api.SponsorshipOutcome{
			Sponsorship:       toSponsorship(updated),
			TxID:              settleRes.TxID,
			OrderID:           settleRes.OrderID,
			GrossCents:        settleRes.GrossCents,
			PlatformFeeCents:  settleRes.PlatformFeeCents,
			NetCents:          settleRes.NetCents,
			BuyerBalanceAfter: settleRes.BuyerBalanceAfter,
			Idempotent:        false,
		}
		return nil
	})
	if err != nil {
		return api.SponsorshipOutcome{}, err
	}
	return out, nil
}

// ListMySponsorships lists paginated sponsorships held by a subscriber.
func (s *MonetizationStore) ListMySponsorships(ctx context.Context, q api.SponsorshipListQuery) ([]api.Sponsorship, int64, error) {
	acct := strings.TrimSpace(q.AccountID)
	if acct == "" {
		return nil, 0, api.ErrInvalidInput
	}
	page, pageSize := normalizePagination(q.Page, q.PageSize)
	col, err := s.col(colSponsorships)
	if err != nil {
		return nil, 0, err
	}
	filter := datastore.Eq("subscriberAccountId", acct)
	if st := strings.TrimSpace(q.Status); st != "" {
		filter = datastore.And(filter, datastore.Eq("status", st))
	}
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []sponsorshipDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("updatedAt")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Sponsorship, 0, len(docs))
	for _, d := range docs {
		out = append(out, toSponsorship(d))
	}
	return out, total, nil
}

// ListCreatorSubscribers lists paginated subscribers supporting a creator.
func (s *MonetizationStore) ListCreatorSubscribers(ctx context.Context, q api.SponsorshipListQuery) ([]api.Sponsorship, int64, error) {
	acct := strings.TrimSpace(q.AccountID)
	if acct == "" {
		return nil, 0, api.ErrInvalidInput
	}
	page, pageSize := normalizePagination(q.Page, q.PageSize)
	col, err := s.col(colSponsorships)
	if err != nil {
		return nil, 0, err
	}
	filters := []datastore.Filter{datastore.Eq("creatorAccountId", acct)}
	if st := strings.TrimSpace(q.Status); st != "" {
		filters = append(filters, datastore.Eq("status", st))
	}
	if tid := strings.TrimSpace(q.TierID); tid != "" {
		filters = append(filters, datastore.Eq("tierId", tid))
	}
	filter := datastore.And(filters...)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []sponsorshipDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("updatedAt")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Sponsorship, 0, len(docs))
	for _, d := range docs {
		out = append(out, toSponsorship(d))
	}
	return out, total, nil
}

// GetActiveSponsorshipForAccess evaluates whether subscriber currently holds an active or
// within-grace sponsorship for creator at timestamp now.
func (s *MonetizationStore) GetActiveSponsorshipForAccess(ctx context.Context, subscriberAccountID, creatorAccountID string, now int64) (api.Sponsorship, bool, error) {
	subscriber := strings.TrimSpace(subscriberAccountID)
	creator := strings.TrimSpace(creatorAccountID)
	if subscriber == "" || creator == "" {
		return api.Sponsorship{}, false, nil
	}
	col, err := s.col(colSponsorships)
	if err != nil {
		return api.Sponsorship{}, false, err
	}
	var doc sponsorshipDoc
	err = col.FindOne(
		ctx,
		datastore.And(datastore.Eq("subscriberAccountId", subscriber), datastore.Eq("creatorAccountId", creator)),
		datastore.FindOneOptions{},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Sponsorship{}, false, nil
	}
	if err != nil {
		return api.Sponsorship{}, false, err
	}
	ts := s.nowMilli(now)
	switch doc.Status {
	case api.SponsorshipStatusActive:
		if doc.CurrentPeriodEnd > ts {
			return toSponsorship(doc), true, nil
		}
		return api.Sponsorship{}, false, nil
	case api.SponsorshipStatusGracePeriod:
		if doc.GraceEndsAt > ts {
			return toSponsorship(doc), true, nil
		}
		return api.Sponsorship{}, false, nil
	default:
		return api.Sponsorship{}, false, nil
	}
}

// SweepExpiringSponsorships advances expired active sponsorships via auto-renew or grace_period,
// and transitions grace_period sponsorships past graceEndsAt to expired.
func (s *MonetizationStore) SweepExpiringSponsorships(ctx context.Context, now int64) (api.SponsorshipSweepSummary, error) {
	cfg := s.settings(ctx)
	ts := s.nowMilli(now)
	subCol, err := s.col(colSponsorships)
	if err != nil {
		return api.SponsorshipSweepSummary{}, err
	}
	tierCol, err := s.col(colSponsorshipTiers)
	if err != nil {
		return api.SponsorshipSweepSummary{}, err
	}

	var summary api.SponsorshipSweepSummary

	// Phase 1: Active sponsorships whose currentPeriodEnd <= now.
	var dueActive []sponsorshipDoc
	if err := subCol.Find(
		ctx,
		datastore.And(
			datastore.Eq("status", api.SponsorshipStatusActive),
			datastore.Lte("currentPeriodEnd", ts),
		),
		datastore.FindOptions{},
		&dueActive,
	); err != nil {
		return summary, err
	}

	graceDuration := int64(cfg.SponsorshipGraceDays) * millisPerDay
	for _, sub := range dueActive {
		if ctx.Err() != nil {
			return summary, ctx.Err()
		}
		renewed := false
		if sub.AutoRenew && cfg.Enabled {
			var tier sponsorshipTierDoc
			tErr := tierCol.FindOne(
				ctx,
				datastore.And(datastore.Eq("_id", sub.TierID), datastore.Eq("active", true)),
				datastore.FindOneOptions{},
				&tier,
			)
			if tErr == nil {
				idemKey := "sponsorship-autorenew:" + sub.SponsorshipID + ":" + strconv.FormatInt(sub.CurrentPeriodEnd, 10)
				txErr := s.withTxRetry(ctx, func(txCtx context.Context) error {
					feeCents, netCents, feeErr := billing.ComputeFee(tier.PriceCents, cfg.PlatformCommissionBps)
					if feeErr != nil {
						return feeErr
					}
					settleRes, chargeErr := s.chargeBuyerTx(txCtx, chargeBuyerParams{
						buyerAccountID:     sub.SubscriberAccountID,
						recipientAccountID: sub.CreatorAccountID,
						category:           api.CategorySponsorship,
						amountCents:        tier.PriceCents,
						feeCents:           feeCents,
						netCents:           netCents,
						commissionBps:      cfg.PlatformCommissionBps,
						currency:           tier.Currency,
						idempotencyKey:     idemKey,
						now:                ts,
					})
					if chargeErr != nil {
						return chargeErr
					}
					newStart := sub.CurrentPeriodEnd
					newEnd := newStart + sponsorshipPeriodMillis
					if newEnd <= ts {
						newStart = ts
						newEnd = ts + sponsorshipPeriodMillis
					}
					_, upErr := subCol.UpdateOne(
						txCtx,
						datastore.And(
							datastore.Eq("_id", sub.ID),
							datastore.Eq("status", api.SponsorshipStatusActive),
							datastore.Eq("currentPeriodEnd", sub.CurrentPeriodEnd),
						),
						datastore.NewMutation().
							Set("tierName", tier.Name).
							Set("tierRank", tier.Rank).
							Set("priceCents", tier.PriceCents).
							Set("currency", tier.Currency).
							Set("allowOriginalDownload", tier.AllowOriginalDownload).
							Set("currentPeriodStart", newStart).
							Set("currentPeriodEnd", newEnd).
							Set("graceEndsAt", int64(0)).
							Set("lastOrderId", settleRes.OrderID).
							Set("updatedAt", ts).
							Inc("renewalCount", int64(1)),
						false,
					)
					return upErr
				})
				if txErr == nil {
					renewed = true
					summary.AutoRenewed++
				} else if !errors.Is(txErr, api.ErrInsufficientFunds) {
					summary.Failed++
					continue
				}
			}
		}

		if !renewed {
			if graceDuration > 0 {
				res, upErr := subCol.UpdateOne(
					ctx,
					datastore.And(
						datastore.Eq("_id", sub.ID),
						datastore.Eq("status", api.SponsorshipStatusActive),
						datastore.Eq("currentPeriodEnd", sub.CurrentPeriodEnd),
					),
					datastore.NewMutation().
						Set("status", api.SponsorshipStatusGracePeriod).
						Set("graceEndsAt", ts+graceDuration).
						Set("updatedAt", ts),
					false,
				)
				if upErr != nil {
					summary.Failed++
					continue
				}
				if res.Modified > 0 {
					summary.MovedToGrace++
				}
			} else {
				res, upErr := subCol.UpdateOne(
					ctx,
					datastore.And(
						datastore.Eq("_id", sub.ID),
						datastore.Eq("status", api.SponsorshipStatusActive),
						datastore.Eq("currentPeriodEnd", sub.CurrentPeriodEnd),
					),
					datastore.NewMutation().
						Set("status", api.SponsorshipStatusExpired).
						Set("graceEndsAt", int64(0)).
						Set("updatedAt", ts),
					false,
				)
				if upErr != nil {
					summary.Failed++
					continue
				}
				if res.Modified > 0 {
					summary.Expired++
				}
			}
		}
	}

	// Phase 2: Grace-period sponsorships whose graceEndsAt <= now -> expired.
	expRes, err := subCol.UpdateMany(
		ctx,
		datastore.And(
			datastore.Eq("status", api.SponsorshipStatusGracePeriod),
			datastore.Lte("graceEndsAt", ts),
		),
		datastore.NewMutation().
			Set("status", api.SponsorshipStatusExpired).
			Set("updatedAt", ts),
	)
	if err != nil {
		return summary, err
	}
	summary.Expired += int(expRes.Modified)
	return summary, nil
}
