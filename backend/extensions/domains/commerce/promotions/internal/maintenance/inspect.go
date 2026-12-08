// Package maintenance contains read-only index diagnostics for domains.promotions.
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

var promotionPlans = []indexPlan{
	{ID: "promotions.brief-id", Collection: "promotions-brand-briefs", Keys: []string{"briefId"}, Unique: true},
	{ID: "promotions.brief-status-created", Collection: "promotions-brand-briefs", Keys: []string{"status", "createdAt"}},
	{ID: "promotions.deal-id", Collection: "promotions-brand-deals", Keys: []string{"dealId"}, Unique: true},
	{ID: "promotions.deal-auto-accept", Collection: "promotions-brand-deals", Keys: []string{"status", "autoAcceptAt"}},
	{ID: "promotions.disclosure-work-key", Collection: "promotions-work-disclosures", Keys: []string{"workKey"}, Unique: true},
	{ID: "promotions.campaign-id", Collection: "promotions-campaigns", Keys: []string{"campaignId"}, Unique: true},
	{ID: "promotions.campaign-schedule", Collection: "promotions-campaigns", Keys: []string{"status", "startAt", "endAt"}},
	{ID: "promotions.viewer-freq", Collection: "promotions-viewer-freq", Keys: []string{"viewerAccountId", "dayKey", "campaignId"}, Unique: true},
	{ID: "promotions.feedback-id", Collection: "promotions-negative-feedback", Keys: []string{"feedbackId"}, Unique: true},
	{ID: "promotions.feedback-rule", Collection: "promotions-negative-feedback", Keys: []string{"viewerAccountId", "scope", "targetValue"}, Unique: true},
	{ID: "promotions.event-id", Collection: "promotions-events", Keys: []string{"eventId"}, Unique: true},
}

// Inspection builds the maintenance.inspect@1 probe verifying critical indexes across promotions collections.
func Inspection(store datastore.Store) port.Inspection {
	return inspection(store)
}

func inspection(reader statsInspector) port.Inspection {
	return port.Inspection{
		ID:      "promotions",
		Version: 1,
		Inspect: func(ctx context.Context) ([]port.Finding, error) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if reader == nil {
				return nil, datastore.ErrUnavailable
			}
			cache := make(map[string]datastore.CollectionStats, len(promotionPlans))
			out := make([]port.Finding, 0, len(promotionPlans)*3)
			for _, p := range promotionPlans {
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
