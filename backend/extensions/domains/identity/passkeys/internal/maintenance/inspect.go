// Package maintenance contains domains.passkeys read-only datastore index inspections.
package maintenance

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/passkeys/internal/store"
)

type indexPlan struct {
	ID         string
	Collection string
	Keys       []string
	Unique     bool
	Retention  bool
}

var passkeyPlans = []indexPlan{
	{ID: "passkeys.credentials.id", Collection: store.ColCredentials, Keys: []string{"credentialId"}, Unique: true},
	{ID: "passkeys.credentials.account-created", Collection: store.ColCredentials, Keys: []string{"accountId", "createdAt"}},
	{ID: "passkeys.challenges.id", Collection: store.ColChallenges, Keys: []string{"challengeId"}, Unique: true},
	{ID: "passkeys.challenges.expires-ttl", Collection: store.ColChallenges, Keys: []string{"expiresAt"}, Retention: true},
	{ID: "passkeys.challenges.account-kind", Collection: store.ColChallenges, Keys: []string{"accountId", "kind"}},
}

// Inspection builds the maintenance.inspect@1 contribution for ID "passkeys".
func Inspection(ds datastore.Store) port.Inspection {
	return port.Inspection{
		ID:      "passkeys",
		Version: 1,
		Inspect: func(ctx context.Context) ([]port.Finding, error) {
			if ds == nil {
				return nil, errors.New("passkeys datastore unavailable")
			}
			return inspectPlans(ctx, ds, passkeyPlans)
		},
	}
}

func normalizeKeyName(raw string) string {
	if field, _, ok := strings.Cut(raw, ":"); ok {
		return field
	}
	return raw
}

func indexMatches(info datastore.IndexInfo, want []string) bool {
	if len(info.Keys) != len(want) {
		return false
	}
	for i := range want {
		if normalizeKeyName(info.Keys[i]) != want[i] {
			return false
		}
	}
	return true
}

func inspectPlans(ctx context.Context, ds datastore.Store, plans []indexPlan) ([]port.Finding, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	existingCols, err := ds.ListCollections(ctx)
	if err != nil {
		return nil, err
	}
	colPresent := make(map[string]bool, len(existingCols))
	for _, c := range existingCols {
		colPresent[c] = true
	}

	statsCache := map[string]datastore.CollectionStats{}

	var out []port.Finding
	for _, p := range plans {
		stats, cached := statsCache[p.Collection]
		if !cached {
			if colPresent[p.Collection] {
				st, err := ds.Inspect(ctx, p.Collection)
				if err != nil {
					return nil, err
				}
				stats = st
			}
			statsCache[p.Collection] = stats
		}

		exists := colPresent[p.Collection]
		if !exists {
			out = append(out, port.Finding{ID: p.ID, Class: "collection.missing", Count: 1})
		}

		found := false
		for _, idx := range stats.Indexes {
			if indexMatches(idx, p.Keys) && (!p.Unique || idx.Unique) {
				found = true
				break
			}
		}

		if !found {
			out = append(out, port.Finding{ID: p.ID, Class: "index.missing-definition", Count: 1})
		}
		if p.Unique {
			if found {
				out = append(out, port.Finding{ID: p.ID, Class: "constraint.full-unique", Count: 1})
			} else {
				out = append(out, port.Finding{ID: p.ID, Class: "constraint.no-full-unique", Count: 1})
			}
		}
		if found {
			out = append(out, port.Finding{ID: p.ID, Class: "query.candidate", Count: 1})
		} else {
			out = append(out, port.Finding{ID: p.ID, Class: "query.no-full-candidate", Count: 1})
		}
		out = append(out, port.Finding{ID: p.ID, Class: "data.documents", Count: stats.Count})
	}

	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.ID != b.ID {
			return a.ID < b.ID
		}
		if a.Class != b.Class {
			return a.Class < b.Class
		}
		if a.Dimension != b.Dimension {
			return a.Dimension < b.Dimension
		}
		return a.Representation < b.Representation
	})
	return slices.Clip(out), nil
}
