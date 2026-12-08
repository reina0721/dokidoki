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

var monetizationPlans = []indexPlan{
	{ID: "monetization.wallets-account-currency", Collection: "commerce-wallets", Keys: []string{"accountId", "currency"}, Unique: true},
	{ID: "monetization.orders-id", Collection: "commerce-payment-orders", Keys: []string{"orderId"}, Unique: true},
	{ID: "monetization.escrows-id", Collection: "commerce-escrows", Keys: []string{"escrowId"}, Unique: true},
	{ID: "monetization.ledger-entry-id", Collection: "commerce-ledger-entries", Keys: []string{"entryId"}, Unique: true},
	{ID: "monetization.charges-order-id", Collection: "monetization-charges", Keys: []string{"orderId"}, Unique: true},
	{ID: "monetization.thankyou-rank", Collection: "monetization-thankyou-agg", Keys: []string{"scope", "targetKey", "periodKey", "totalCents", "lastChargedAt"}},
	{ID: "monetization.tiers-creator-rank", Collection: "monetization-sponsorship-tiers", Keys: []string{"creatorAccountId", "rank"}, Unique: true},
	{ID: "monetization.sponsorships-subscriber-creator", Collection: "monetization-sponsorships", Keys: []string{"subscriberAccountId", "creatorAccountId"}, Unique: true},
	{ID: "monetization.telemetry-period-work", Collection: "monetization-work-telemetry", Keys: []string{"periodKey", "workKind", "workId"}, Unique: true},
	{ID: "monetization.incentive-runs-period", Collection: "monetization-incentive-runs", Keys: []string{"periodKey"}, Unique: true},
	{ID: "monetization.incentive-statements-period-creator", Collection: "monetization-incentive-statements", Keys: []string{"periodKey", "creatorAccountId"}, Unique: true},
	{ID: "monetization.split-agreements-id", Collection: "monetization-split-agreements", Keys: []string{"agreementId"}, Unique: true},
	{ID: "monetization.split-ledger-id", Collection: "monetization-split-ledger", Keys: []string{"splitEntryId"}, Unique: true},
}

// Inspection returns the maintenance.inspect@1 probe verifying monetization index health.
func Inspection(store datastore.Store) port.Inspection {
	return inspection(store)
}

func inspection(reader statsInspector) port.Inspection {
	return port.Inspection{
		ID:      "monetization",
		Version: 1,
		Inspect: func(ctx context.Context) ([]port.Finding, error) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if reader == nil {
				return nil, datastore.ErrUnavailable
			}
			cache := make(map[string]datastore.CollectionStats, len(monetizationPlans))
			out := make([]port.Finding, 0, len(monetizationPlans)*3)
			for _, p := range monetizationPlans {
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
