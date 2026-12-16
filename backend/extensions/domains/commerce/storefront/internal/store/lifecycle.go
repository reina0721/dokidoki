package store

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/api"
)

// AssetReader scans storefront media keys across paid offerings, mall SKUs, and showcase products
// for the multi-provider assets.uses@1 orphan-GC protection slot.
type AssetReader struct {
	Store datastore.Store
}

// AssetUses streams bounded pages of storefront asset fingerprints.
func (r AssetReader) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		if r.Store == nil {
			return nil
		}
		pageSize := int64(limit)
		if pageSize <= 0 {
			pageSize = 256
		}
		if err := scanPaidOfferingCovers(ctx, r.Store, pageSize, emit); err != nil {
			return err
		}
		if err := scanMallSKUCovers(ctx, r.Store, pageSize, emit); err != nil {
			return err
		}
		return scanShowcaseProductAssets(ctx, r.Store, pageSize, emit)
	})
}

func scanPaidOfferingCovers(ctx context.Context, ds datastore.Store, pageSize int64, emit func(media.Use) error) error {
	col := ds.Collection(colPaidOfferings)
	for skip := int64(0); ; skip += pageSize {
		var rows []struct {
			OfferingID string `store:"offeringId"`
			CoverKey   string `store:"coverKey"`
		}
		if err := col.Find(ctx, datastore.Gt("coverKey", ""), datastore.FindOptions{
			Sort:       []datastore.SortField{datastore.Asc("_id")},
			Skip:       skip,
			Limit:      pageSize,
			Projection: []string{"offeringId", "coverKey"},
		}, &rows); err != nil {
			return err
		}
		for _, row := range rows {
			if row.OfferingID == "" || row.CoverKey == "" {
				continue
			}
			if err := emit(media.Use{
				Entity:      "paid-offering/" + row.OfferingID,
				Slot:        "cover",
				Fingerprint: media.Fingerprint(row.CoverKey),
			}); err != nil {
				return err
			}
		}
		if int64(len(rows)) < pageSize {
			return nil
		}
	}
}

func scanMallSKUCovers(ctx context.Context, ds datastore.Store, pageSize int64, emit func(media.Use) error) error {
	col := ds.Collection(colMallSKUs)
	for skip := int64(0); ; skip += pageSize {
		var rows []struct {
			SKUID    string `store:"skuId"`
			CoverKey string `store:"coverKey"`
		}
		if err := col.Find(ctx, datastore.Gt("coverKey", ""), datastore.FindOptions{
			Sort:       []datastore.SortField{datastore.Asc("_id")},
			Skip:       skip,
			Limit:      pageSize,
			Projection: []string{"skuId", "coverKey"},
		}, &rows); err != nil {
			return err
		}
		for _, row := range rows {
			if row.SKUID == "" || row.CoverKey == "" {
				continue
			}
			if err := emit(media.Use{
				Entity:      "mall-sku/" + row.SKUID,
				Slot:        "cover",
				Fingerprint: media.Fingerprint(row.CoverKey),
			}); err != nil {
				return err
			}
		}
		if int64(len(rows)) < pageSize {
			return nil
		}
	}
}

func scanShowcaseProductAssets(ctx context.Context, ds datastore.Store, pageSize int64, emit func(media.Use) error) error {
	col := ds.Collection(colShowcaseProducts)
	for skip := int64(0); ; skip += pageSize {
		var rows []struct {
			ProductID       string   `store:"productId"`
			ImageKeys       []string `store:"imageKeys"`
			DigitalAssetKey string   `store:"digitalAssetKey"`
		}
		if err := col.Find(ctx, datastore.Filter{}, datastore.FindOptions{
			Sort:       []datastore.SortField{datastore.Asc("_id")},
			Skip:       skip,
			Limit:      pageSize,
			Projection: []string{"productId", "imageKeys", "digitalAssetKey"},
		}, &rows); err != nil {
			return err
		}
		for _, row := range rows {
			if row.ProductID == "" {
				continue
			}
			entity := "showcase-product/" + row.ProductID
			for i, k := range row.ImageKeys {
				if k == "" {
					continue
				}
				if err := emit(media.Use{
					Entity:      entity,
					Slot:        "image-" + strconv.Itoa(i),
					Fingerprint: media.Fingerprint(k),
				}); err != nil {
					return err
				}
			}
			if row.DigitalAssetKey != "" {
				if err := emit(media.Use{
					Entity:      entity,
					Slot:        "digital-asset",
					Fingerprint: media.Fingerprint(row.DigitalAssetKey),
				}); err != nil {
					return err
				}
			}
		}
		if int64(len(rows)) < pageSize {
			return nil
		}
	}
}

// CollectAnalyticsCounters computes live point-in-time and daily storefront BI counters for analytics.collectors@1.
func (s *StorefrontStore) CollectAnalyticsCounters(ctx context.Context, dayKey string) (map[string]int64, error) {
	ds, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	dayStart, err := time.Parse("2006-01-02", strings.TrimSpace(dayKey))
	if err != nil {
		dayStart = time.UnixMilli(s.nowMillis(0)).UTC().Truncate(24 * time.Hour)
	}
	startMs := dayStart.UTC().UnixMilli()
	endMs := dayStart.UTC().Add(24 * time.Hour).UnixMilli()
	dayFilter := datastore.And(datastore.Gte("createdAt", startMs), datastore.Lt("createdAt", endMs))

	activeVIPs, err := ds.Collection(colVIPSubscriptions).Count(
		ctx,
		datastore.In("status", []string{api.VIPStatusActive, api.VIPStatusGracePeriod}),
	)
	if err != nil {
		return nil, err
	}
	publishedOfferings, err := ds.Collection(colPaidOfferings).Count(
		ctx,
		datastore.Eq("status", api.OfferingStatusPublished),
	)
	if err != nil {
		return nil, err
	}
	paidPurchasesDay, err := ds.Collection(colPaidPurchases).Count(ctx, dayFilter)
	if err != nil {
		return nil, err
	}
	mallOrdersDay, err := ds.Collection(colMallOrders).Count(
		ctx,
		datastore.And(dayFilter, datastore.Nin("status", []string{api.MallOrderStatusPending, api.MallOrderStatusFailed})),
	)
	if err != nil {
		return nil, err
	}
	mallGrantPending, err := ds.Collection(colMallOrders).Count(
		ctx,
		datastore.Eq("status", api.MallOrderStatusGrantPending),
	)
	if err != nil {
		return nil, err
	}
	showcaseOrdersDay, err := ds.Collection(colShowcaseOrders).Count(ctx, dayFilter)
	if err != nil {
		return nil, err
	}
	showcaseReserved, err := ds.Collection(colShowcaseOrders).Count(
		ctx,
		datastore.Eq("status", api.ShowcaseOrderStatusReserved),
	)
	if err != nil {
		return nil, err
	}

	return map[string]int64{
		"storefront_active_vips":              activeVIPs,
		"storefront_paid_offerings_published": publishedOfferings,
		"storefront_paid_purchases_day":       paidPurchasesDay,
		"storefront_mall_orders_day":          mallOrdersDay,
		"storefront_mall_grant_pending":       mallGrantPending,
		"storefront_showcase_orders_day":      showcaseOrdersDay,
		"storefront_showcase_orders_reserved": showcaseReserved,
	}, nil
}

// ExportAccountData exports all storefront records associated with accountID for dataexport.sources@1.
func (s *StorefrontStore) ExportAccountData(ctx context.Context, accountID string) (api.ExportBundle, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.ExportBundle{}, err
	}
	accountID = strings.TrimSpace(accountID)
	var out api.ExportBundle

	if sub, found, err := s.GetVIPSubscription(ctx, accountID); err != nil {
		return out, err
	} else if found {
		sCopy := sub
		out.VIPSubscription = &sCopy
	}

	var coupons []couponDoc
	if err := ds.Collection(colCoupons).Find(ctx, datastore.Eq("accountId", accountID), datastore.FindOptions{}, &coupons); err != nil {
		return out, err
	}
	for _, d := range coupons {
		out.Coupons = append(out.Coupons, d.toAPI())
	}

	var offerings []paidOfferingDoc
	if err := ds.Collection(colPaidOfferings).Find(ctx, datastore.Eq("creatorAccountId", accountID), datastore.FindOptions{}, &offerings); err != nil {
		return out, err
	}
	for _, d := range offerings {
		out.PaidOfferings = append(out.PaidOfferings, d.toAPI())
	}

	var purchases []paidPurchaseDoc
	if err := ds.Collection(colPaidPurchases).Find(ctx, datastore.Eq("buyerAccountId", accountID), datastore.FindOptions{}, &purchases); err != nil {
		return out, err
	}
	for _, d := range purchases {
		out.PaidPurchases = append(out.PaidPurchases, d.toAPI())
	}

	var progress []courseProgressDoc
	if err := ds.Collection(colCourseProgress).Find(ctx, datastore.Eq("accountId", accountID), datastore.FindOptions{}, &progress); err != nil {
		return out, err
	}
	for _, d := range progress {
		out.CourseProgress = append(out.CourseProgress, d.toAPI())
	}

	var mallOrders []mallOrderDoc
	if err := ds.Collection(colMallOrders).Find(ctx, datastore.Eq("buyerAccountId", accountID), datastore.FindOptions{}, &mallOrders); err != nil {
		return out, err
	}
	for _, d := range mallOrders {
		out.MallOrders = append(out.MallOrders, d.toAPI())
	}

	var products []showcaseProductDoc
	if err := ds.Collection(colShowcaseProducts).Find(ctx, datastore.Eq("creatorAccountId", accountID), datastore.FindOptions{}, &products); err != nil {
		return out, err
	}
	for _, d := range products {
		out.ShowcaseProducts = append(out.ShowcaseProducts, d.toAPI())
	}

	var buyerOrders []showcaseOrderDoc
	if err := ds.Collection(colShowcaseOrders).Find(ctx, datastore.Eq("buyerAccountId", accountID), datastore.FindOptions{}, &buyerOrders); err != nil {
		return out, err
	}
	for _, d := range buyerOrders {
		out.BuyerOrders = append(out.BuyerOrders, d.toAPI())
	}

	var creatorOrders []showcaseOrderDoc
	if err := ds.Collection(colShowcaseOrders).Find(ctx, datastore.Eq("creatorAccountId", accountID), datastore.FindOptions{}, &creatorOrders); err != nil {
		return out, err
	}
	for _, d := range creatorOrders {
		out.CreatorOrders = append(out.CreatorOrders, d.toAPI())
	}

	return out, nil
}

// CleanupAccountData cancels active renewals, archives creator listings, removes personal learning progress
// and unused coupons, and scrubs buyer shipping address PII while preserving financial reconciliation ledgers.
func (s *StorefrontStore) CleanupAccountData(ctx context.Context, accountID string) error {
	ds, err := s.requireStore()
	if err != nil {
		return err
	}
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return nil
	}
	now := s.nowMillis(0)

	if _, err := ds.Collection(colVIPSubscriptions).UpdateOne(
		ctx,
		datastore.Eq("accountId", accountID),
		datastore.NewMutation().
			Set("status", api.VIPStatusCanceled).
			Set("autoRenew", false).
			Set("canceledAt", now).
			Set("updatedAt", now),
		false,
	); err != nil {
		return err
	}
	if _, err := ds.Collection(colCoupons).DeleteMany(
		ctx,
		datastore.And(datastore.Eq("accountId", accountID), datastore.Eq("usedAt", int64(0))),
	); err != nil {
		return err
	}
	if _, err := ds.Collection(colCourseProgress).DeleteMany(ctx, datastore.Eq("accountId", accountID)); err != nil {
		return err
	}
	if _, err := ds.Collection(colPaidOfferings).UpdateMany(
		ctx,
		datastore.Eq("creatorAccountId", accountID),
		datastore.NewMutation().Set("status", api.OfferingStatusArchived).Set("updatedAt", now),
	); err != nil {
		return err
	}
	if _, err := ds.Collection(colShowcaseProducts).UpdateMany(
		ctx,
		datastore.Eq("creatorAccountId", accountID),
		datastore.NewMutation().Set("active", false).Set("updatedAt", now),
	); err != nil {
		return err
	}
	if _, err := ds.Collection(colShowcaseOrders).UpdateMany(
		ctx,
		datastore.Eq("buyerAccountId", accountID),
		datastore.NewMutation().Set("shippingAddress", "").Set("updatedAt", now),
	); err != nil {
		return err
	}
	return nil
}
