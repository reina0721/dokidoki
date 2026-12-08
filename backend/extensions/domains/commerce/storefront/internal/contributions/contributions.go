// Package contributions constructs passive entitlement, analytics, data export,
// and account cleanup contributors owned by domains.storefront.
package contributions

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/internal/config"
)

// NewEntitlementProvider builds the passive commerce.entitlement-providers@1 contributor
// handling VIP playback policy, VIP-only work gates, and paid columns/courses/PPV gates
// (allowing trial preview chapters through for all viewers).
func NewEntitlementProvider(st api.Store, rtCfg runtimecfg.Reader, clk clock.Source) entitlement.Provider {
	return entitlement.Provider{
		Name: "storefront",
		GetPlaybackPolicy: func(ctx context.Context, viewerAccountID, _ string, _ string) (entitlement.PlaybackPolicy, bool, error) {
			cfg := config.Load(ctx, rtCfg)
			now := clock.Now(clk).UnixMilli()
			if st != nil && strings.TrimSpace(viewerAccountID) != "" {
				isVIP, err := st.IsAccountEffectiveVIP(ctx, viewerAccountID, now)
				if err != nil {
					return entitlement.PlaybackPolicy{}, true, err
				}
				if isVIP {
					return entitlement.PlaybackPolicy{
						IsVIP:     true,
						AllowHDR:  true,
						MaxHeight: 4320,
						MaxFPS:    120,
					}, true, nil
				}
			}
			return entitlement.PlaybackPolicy{
				IsVIP:          false,
				VIPMinHeight:   cfg.VIPHighBitrateMinHeight,
				VIPMinFPS:      cfg.VIPHighBitrateMinFps,
				VIPRequiresHDR: cfg.VIPRequiresHdr,
				AllowHDR:       !cfg.VIPRequiresHdr,
			}, true, nil
		},
		CheckWorkAccess: func(ctx context.Context, req entitlement.WorkAccessRequest) (entitlement.WorkAccessDecision, bool, error) {
			switch req.RequiredGate {
			case entitlement.GateVIPOnly, entitlement.GatePaid:
			default:
				return entitlement.WorkAccessDecision{}, false, nil
			}

			// Creator always retains access to their own works.
			if req.ViewerAccountID != "" && req.CreatorAccountID != "" && req.ViewerAccountID == req.CreatorAccountID {
				return entitlement.WorkAccessDecision{
					Allowed:       true,
					Reason:        "owner",
					MatchedSource: "owner",
				}, true, nil
			}

			// Trial preview chapters are openly accessible to every viewer.
			if req.IsTrialPreview {
				return entitlement.WorkAccessDecision{
					Allowed:       true,
					Reason:        "trial_preview",
					MatchedSource: "trial",
				}, true, nil
			}

			if st == nil {
				return entitlement.WorkAccessDecision{
					Allowed: false,
					Reason:  "entitlement_unavailable",
				}, true, nil
			}

			now := clock.Now(clk).UnixMilli()
			if req.RequiredGate == entitlement.GateVIPOnly {
				if strings.TrimSpace(req.ViewerAccountID) == "" {
					return entitlement.WorkAccessDecision{
						Allowed: false,
						Reason:  "vip_required",
					}, true, nil
				}
				isVIP, err := st.IsAccountEffectiveVIP(ctx, req.ViewerAccountID, now)
				if err != nil {
					return entitlement.WorkAccessDecision{}, true, err
				}
				if isVIP {
					return entitlement.WorkAccessDecision{
						Allowed:       true,
						Reason:        "ok",
						MatchedSource: "vip",
					}, true, nil
				}
				return entitlement.WorkAccessDecision{
					Allowed: false,
					Reason:  "vip_required",
				}, true, nil
			}

			// GatePaid evaluation against storefront-paid-offerings and storefront-paid-purchases.
			offering, found, err := st.FindOfferingByWork(ctx, req.WorkKind, req.WorkID)
			if err != nil {
				return entitlement.WorkAccessDecision{}, true, err
			}
			if found {
				if req.ViewerAccountID != "" && offering.CreatorAccountID == req.ViewerAccountID {
					return entitlement.WorkAccessDecision{
						Allowed:            true,
						Reason:             "owner",
						MatchedSource:      "owner",
						RequiredOfferingID: offering.OfferingID,
					}, true, nil
				}
				// Check whether the targeted chapter is marked as a free trial preview.
				for _, ch := range offering.Chapters {
					matchedChapter := (req.ChapterID != "" && ch.ChapterID == req.ChapterID) ||
						(req.ChapterID == "" && ch.TargetID == req.WorkID && (req.WorkKind == "" || req.WorkKind == "course_chapter" || ch.TargetKind == req.WorkKind))
					if matchedChapter && ch.IsTrialPreview {
						return entitlement.WorkAccessDecision{
							Allowed:            true,
							Reason:             "trial_preview",
							MatchedSource:      "trial",
							RequiredOfferingID: offering.OfferingID,
						}, true, nil
					}
				}
				if strings.TrimSpace(req.ViewerAccountID) != "" {
					owned, err := st.HasPaidOfferingAccess(ctx, req.ViewerAccountID, offering.OfferingID)
					if err != nil {
						return entitlement.WorkAccessDecision{}, true, err
					}
					if owned {
						return entitlement.WorkAccessDecision{
							Allowed:            true,
							Reason:             "ok",
							MatchedSource:      "paid_purchase",
							RequiredOfferingID: offering.OfferingID,
						}, true, nil
					}
				}
				return entitlement.WorkAccessDecision{
					Allowed:            false,
					Reason:             "purchase_required",
					RequiredOfferingID: offering.OfferingID,
				}, true, nil
			}

			// Direct offering-id purchase check fallback when offering lookup did not match.
			if strings.TrimSpace(req.ViewerAccountID) != "" && strings.TrimSpace(req.WorkID) != "" {
				owned, err := st.HasPaidOfferingAccess(ctx, req.ViewerAccountID, req.WorkID)
				if err != nil {
					return entitlement.WorkAccessDecision{}, true, err
				}
				if owned {
					return entitlement.WorkAccessDecision{
						Allowed:            true,
						Reason:             "ok",
						MatchedSource:      "paid_purchase",
						RequiredOfferingID: req.WorkID,
					}, true, nil
				}
			}

			return entitlement.WorkAccessDecision{
				Allowed: false,
				Reason:  "purchase_required",
			}, true, nil
		},
	}
}

// NewAnalyticsCollector builds the passive analytics.collectors@1 contributor for domains.storefront.
func NewAnalyticsCollector(st api.Store) api.AnalyticsCollectorSpec {
	return api.AnalyticsCollectorSpec{
		Name: "storefront",
		Collect: func(ctx context.Context, dayKey string) (map[string]int64, error) {
			if st == nil {
				return map[string]int64{}, nil
			}
			return st.CollectAnalyticsCounters(ctx, dayKey)
		},
	}
}

// NewExportSource builds the dataexport.sources@1 contributor for ID "storefront".
func NewExportSource(st api.Store) content.ExportSource {
	return content.ExportSource{
		ID:       "storefront",
		Filename: "storefront-export.json",
		Export: func(ctx context.Context, accountID string) ([]byte, error) {
			if st == nil {
				return []byte(`{"coupons":[],"paidOfferings":[],"paidPurchases":[],"courseProgress":[],"mallOrders":[],"showcaseProducts":[],"buyerOrders":[],"creatorOrders":[]}`), nil
			}
			bundle, err := st.ExportAccountData(ctx, accountID)
			if err != nil {
				return nil, err
			}
			return marshalExportBundle(bundle)
		},
	}
}

// NewCleanupHook builds the accounts.cleanup@1 contributor for ID "storefront".
func NewCleanupHook(st api.Store) content.CleanupHook {
	return content.CleanupHook{
		ID: "storefront",
		AnonymizeAccount: func(ctx context.Context, accountID string) error {
			if st == nil {
				return nil
			}
			return st.CleanupAccountData(ctx, accountID)
		},
	}
}

func marshalExportBundle(b api.ExportBundle) ([]byte, error) {
	var vipSub map[string]any
	if b.VIPSubscription != nil {
		vipSub = map[string]any{
			"planId":             b.VIPSubscription.PlanID,
			"planName":           b.VIPSubscription.PlanName,
			"status":             b.VIPSubscription.Status,
			"autoRenew":          b.VIPSubscription.AutoRenew,
			"currentPeriodStart": b.VIPSubscription.CurrentPeriodStart,
			"currentPeriodEnd":   b.VIPSubscription.CurrentPeriodEnd,
			"graceEndsAt":        b.VIPSubscription.GraceEndsAt,
			"lastBenefitMonth":   b.VIPSubscription.LastBenefitMonth,
		}
	}

	coupons := make([]map[string]any, 0, len(b.Coupons))
	for _, c := range b.Coupons {
		coupons = append(coupons, map[string]any{
			"couponId":    c.CouponID,
			"amountCents": c.AmountCents,
			"currency":    c.Currency,
			"source":      c.Source,
			"monthKey":    c.MonthKey,
			"expiresAt":   c.ExpiresAt,
			"usedAt":      c.UsedAt,
			"usedOrderId": c.UsedOrderID,
		})
	}

	offerings := make([]map[string]any, 0, len(b.PaidOfferings))
	for _, o := range b.PaidOfferings {
		offerings = append(offerings, map[string]any{
			"offeringId":    o.OfferingID,
			"kind":          o.Kind,
			"title":         o.Title,
			"priceCents":    o.PriceCents,
			"vipPriceCents": o.VIPPriceCents,
			"currency":      o.Currency,
			"status":        o.Status,
			"purchaseCount": o.PurchaseCount,
			"createdAt":     o.CreatedAt,
		})
	}

	purchases := make([]map[string]any, 0, len(b.PaidPurchases))
	for _, p := range b.PaidPurchases {
		purchases = append(purchases, map[string]any{
			"purchaseId":          p.PurchaseID,
			"offeringId":          p.OfferingID,
			"grossPriceCents":     p.GrossPriceCents,
			"vipDiscountApplied":  p.VIPDiscountApplied,
			"couponId":            p.CouponID,
			"couponDiscountCents": p.CouponDiscountCents,
			"paidCents":           p.PaidCents,
			"currency":            p.Currency,
			"createdAt":           p.CreatedAt,
		})
	}

	progress := make([]map[string]any, 0, len(b.CourseProgress))
	for _, pr := range b.CourseProgress {
		progress = append(progress, map[string]any{
			"offeringId":        pr.OfferingID,
			"completionPercent": pr.CompletionPercent,
			"lastChapterId":     pr.LastChapterID,
			"updatedAt":         pr.UpdatedAt,
		})
	}

	mallOrders := make([]map[string]any, 0, len(b.MallOrders))
	for _, m := range b.MallOrders {
		mallOrders = append(mallOrders, map[string]any{
			"orderId":           m.OrderID,
			"skuId":             m.SKUID,
			"skuTitle":          m.SKUTitle,
			"amountCents":       m.AmountCents,
			"currency":          m.Currency,
			"coBrandShareCents": m.CoBrandShareCents,
			"status":            m.Status,
			"createdAt":         m.CreatedAt,
		})
	}

	products := make([]map[string]any, 0, len(b.ShowcaseProducts))
	for _, sp := range b.ShowcaseProducts {
		products = append(products, map[string]any{
			"productId":     sp.ProductID,
			"kind":          sp.Kind,
			"title":         sp.Title,
			"priceCents":    sp.PriceCents,
			"currency":      sp.Currency,
			"totalStock":    sp.TotalStock,
			"reservedStock": sp.ReservedStock,
			"soldStock":     sp.SoldStock,
			"active":        sp.Active,
		})
	}

	formatOrder := func(o api.ShowcaseOrder) map[string]any {
		return map[string]any{
			"orderId":         o.OrderID,
			"productId":       o.ProductID,
			"productTitle":    o.ProductTitle,
			"kind":            o.Kind,
			"quantity":        o.Quantity,
			"totalCents":      o.TotalCents,
			"currency":        o.Currency,
			"status":          o.Status,
			"trackingCarrier": o.TrackingCarrier,
			"trackingNumber":  o.TrackingNumber,
			"createdAt":       o.CreatedAt,
		}
	}

	buyerOrders := make([]map[string]any, 0, len(b.BuyerOrders))
	for _, o := range b.BuyerOrders {
		buyerOrders = append(buyerOrders, formatOrder(o))
	}
	creatorOrders := make([]map[string]any, 0, len(b.CreatorOrders))
	for _, o := range b.CreatorOrders {
		creatorOrders = append(creatorOrders, formatOrder(o))
	}

	payload := map[string]any{
		"vipSubscription":  vipSub,
		"coupons":          coupons,
		"paidOfferings":    offerings,
		"paidPurchases":    purchases,
		"courseProgress":   progress,
		"mallOrders":       mallOrders,
		"showcaseProducts": products,
		"buyerOrders":      buyerOrders,
		"creatorOrders":    creatorOrders,
	}
	return json.MarshalIndent(payload, "", "  ")
}
