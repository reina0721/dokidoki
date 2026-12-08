// Package maintenance contains domains.storefront's native read-only index inspection plans.
package maintenance

import (
	"context"
	"slices"
	"sort"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
)

type indexPlan struct {
	ID         string
	Collection string
	Keys       []string
	Unique     bool
}

type statsInspector interface {
	Inspect(ctx context.Context, collection string) (datastore.CollectionStats, error)
}

var storefrontPlans = []indexPlan{
	{ID: "storefront.vip.plan.id", Collection: "storefront-vip-plans", Keys: []string{"planId"}, Unique: true},
	{ID: "storefront.vip.sub.account", Collection: "storefront-vip-subscriptions", Keys: []string{"accountId"}, Unique: true},
	{ID: "storefront.vip.sub.period", Collection: "storefront-vip-subscriptions", Keys: []string{"status", "currentPeriodEnd"}},
	{ID: "storefront.vip.sub.grace", Collection: "storefront-vip-subscriptions", Keys: []string{"status", "graceEndsAt"}},
	{ID: "storefront.coupon.id", Collection: "storefront-coupons", Keys: []string{"couponId"}, Unique: true},
	{ID: "storefront.coupon.monthly", Collection: "storefront-coupons", Keys: []string{"accountId", "monthKey", "source"}, Unique: true},
	{ID: "storefront.paid.offering.id", Collection: "storefront-paid-offerings", Keys: []string{"offeringId"}, Unique: true},
	{ID: "storefront.paid.offering.work", Collection: "storefront-paid-offerings", Keys: []string{"chapters.targetKind", "chapters.targetId"}},
	{ID: "storefront.paid.purchase.unique", Collection: "storefront-paid-purchases", Keys: []string{"buyerAccountId", "offeringId"}, Unique: true},
	{ID: "storefront.course.progress.unique", Collection: "storefront-course-progress", Keys: []string{"accountId", "offeringId"}, Unique: true},
	{ID: "storefront.mall.sku.id", Collection: "storefront-mall-skus", Keys: []string{"skuId"}, Unique: true},
	{ID: "storefront.mall.order.id", Collection: "storefront-mall-orders", Keys: []string{"orderId"}, Unique: true},
	{ID: "storefront.showcase.product.id", Collection: "storefront-showcase-products", Keys: []string{"productId"}, Unique: true},
	{ID: "storefront.showcase.order.id", Collection: "storefront-showcase-orders", Keys: []string{"orderId"}, Unique: true},
	{ID: "storefront.showcase.order.expiry", Collection: "storefront-showcase-orders", Keys: []string{"status", "reservationExpiresAt"}},
}

// Inspection constructs the maintenance.inspect@1 provider for domains.storefront.
func Inspection(store datastore.Store) port.Inspection {
	return inspection(store)
}

func inspection(reader statsInspector) port.Inspection {
	return port.Inspection{
		ID:      "storefront",
		Version: 1,
		Inspect: func(ctx context.Context) ([]port.Finding, error) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if reader == nil {
				return nil, datastore.ErrUnavailable
			}
			cache := make(map[string]datastore.CollectionStats, len(storefrontPlans))
			out := make([]port.Finding, 0, len(storefrontPlans)*3)
			for _, p := range storefrontPlans {
				stats, ok := cache[p.Collection]
				if !ok {
					var err error
					stats, err = reader.Inspect(ctx, p.Collection)
					if err != nil {
						return nil, err
					}
					cache[p.Collection] = stats
				}
				if hasMatchingIndex(stats.Indexes, p.Keys, p.Unique) {
					out = append(out, port.Finding{ID: p.ID, Class: "index.present", Count: 1})
					if p.Unique {
						out = append(out, port.Finding{ID: p.ID, Class: "data.unique-enforced", Count: 1})
					}
				} else {
					out = append(out, port.Finding{ID: p.ID, Class: "index.missing", Count: 1})
				}
				out = append(out, port.Finding{ID: p.ID, Class: "data.documents", Count: stats.Count})
			}
			sort.Slice(out, func(i, j int) bool {
				if out[i].ID != out[j].ID {
					return out[i].ID < out[j].ID
				}
				return out[i].Class < out[j].Class
			})
			return out, nil
		},
	}
}

func hasMatchingIndex(indexes []datastore.IndexInfo, wantKeys []string, wantUnique bool) bool {
	for _, idx := range indexes {
		if wantUnique && !idx.Unique {
			continue
		}
		if len(idx.Keys) != len(wantKeys) {
			continue
		}
		norm := make([]string, len(idx.Keys))
		for i, k := range idx.Keys {
			field, _, _ := strings.Cut(k, ":")
			norm[i] = field
		}
		if slices.Equal(norm, wantKeys) {
			return true
		}
	}
	return false
}
