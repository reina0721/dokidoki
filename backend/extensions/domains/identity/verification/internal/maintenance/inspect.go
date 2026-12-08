// Package maintenance contains this owner's datastore-backed read-only maintenance plans.
package maintenance

import (
	"context"
	"errors"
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
	Retention  bool
}

var verificationPlans = []indexPlan{
	{ID: "verification.email", Collection: "general-email-verification-codes", Keys: []string{"email"}, Unique: true},
	{ID: "verification.email-lower", Collection: "general-email-verification-codes", Keys: []string{"emailLowerCase"}, Unique: true},
	{ID: "verification.factor-uuid", Collection: "general-2fa-email-verification-codes", Keys: []string{"uuid"}, Unique: true},
	{ID: "verification.authenticator-uri", Collection: "user-totp-authenticators", Keys: []string{"otpAuth"}, Unique: true},
	{ID: "verification.authenticator-owner", Collection: "user-totp-authenticators", Keys: []string{"UUID", "secret"}, Unique: true},
	{ID: "verification.magic-link.token-hash", Collection: "magic-login-tokens", Keys: []string{"tokenHash"}, Unique: true},
	{ID: "verification.magic-link.expires-ttl", Collection: "magic-login-tokens", Keys: []string{"expiresAt"}, Retention: true},
	{ID: "verification.magic-link.email-created", Collection: "magic-login-tokens", Keys: []string{"emailLowerCase", "createdAt"}},
}

func Inspection(ds datastore.Store) port.Inspection {
	return port.Inspection{ID: "verification", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		if ds == nil {
			return nil, errors.New("verification datastore unavailable")
		}
		return inspectPlans(ctx, ds, verificationPlans)
	}}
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

		if !colPresent[p.Collection] {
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
