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

var accountPlans = []indexPlan{
	{ID: "accounts.uuid", Collection: "user-auths", Keys: []string{"UUID"}, Unique: true},
	{ID: "accounts.uid", Collection: "user-auths", Keys: []string{"uid"}, Unique: true},
	{ID: "accounts.email", Collection: "user-auths", Keys: []string{"email"}, Unique: true},
	{ID: "accounts.email-lower", Collection: "user-auths", Keys: []string{"emailLowerCase"}, Unique: true},
	{ID: "accounts.restriction-state", Collection: "user-auths", Keys: []string{"restrictionState", "restrictedAt", "uid"}},
	{ID: "accounts.lifecycle-scheduled-deletion", Collection: "user-auths", Keys: []string{"lifecycleState", "scheduledDeletionAt"}},
	{ID: "accounts.sessions.id", Collection: "user_sessions", Keys: []string{"sessionId"}, Unique: true},
	{ID: "accounts.sessions.token-hash", Collection: "user_sessions", Keys: []string{"tokenHash"}, Unique: true},
	{ID: "accounts.sessions.account-active", Collection: "user_sessions", Keys: []string{"accountId", "revokedAt"}},
	{ID: "accounts.sessions.expires-ttl", Collection: "user_sessions", Keys: []string{"expiresAtDate"}, Retention: true},
	{ID: "accounts.refresh-tokens.token-hash", Collection: "user_refresh_tokens", Keys: []string{"tokenHash"}, Unique: true},
	{ID: "accounts.refresh-tokens.family-id", Collection: "user_refresh_tokens", Keys: []string{"familyId"}},
	{ID: "accounts.refresh-tokens.session-id", Collection: "user_refresh_tokens", Keys: []string{"sessionId"}},
	{ID: "accounts.refresh-tokens.account-active", Collection: "user_refresh_tokens", Keys: []string{"accountId", "revokedAt"}},
	{ID: "accounts.refresh-tokens.expires-ttl", Collection: "user_refresh_tokens", Keys: []string{"expiresAtDate"}, Retention: true},
	{ID: "accounts.quiz-bank.question-id", Collection: "entrance-quiz-bank", Keys: []string{"questionId"}, Unique: true},
	{ID: "accounts.quiz-bank.active-order", Collection: "entrance-quiz-bank", Keys: []string{"active", "order"}},
	{ID: "accounts.quiz-passes.token-hash", Collection: "entrance-quiz-passes", Keys: []string{"tokenHash"}, Unique: true},
	{ID: "accounts.quiz-passes.expires-ttl", Collection: "entrance-quiz-passes", Keys: []string{"expiresAtDate"}, Retention: true},
}

func Inspection(ds datastore.Store) port.Inspection {
	return port.Inspection{ID: "accounts", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		if ds == nil {
			return nil, errors.New("accounts datastore unavailable")
		}
		return inspectPlans(ctx, ds, accountPlans)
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
