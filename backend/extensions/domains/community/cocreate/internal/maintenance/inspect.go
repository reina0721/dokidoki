// Package maintenance contains cocreate's native read-only datastore index maintenance plan.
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
}

var cocreatePlans = []indexPlan{
	{ID: "cocreate.polls-id", Collection: "cocreate-polls", Keys: []string{"pollId"}, Unique: true},
	{ID: "cocreate.polls-status", Collection: "cocreate-polls", Keys: []string{"status", "createdAt"}},
	{ID: "cocreate.poll-votes-unique", Collection: "cocreate-poll-votes", Keys: []string{"pollId", "accountId"}, Unique: true},
	{ID: "cocreate.debates-id", Collection: "cocreate-debates", Keys: []string{"debateId"}, Unique: true},
	{ID: "cocreate.debate-stances-unique", Collection: "cocreate-debate-stances", Keys: []string{"debateId", "accountId"}, Unique: true},
	{ID: "cocreate.debate-comments-stance", Collection: "cocreate-debate-comments", Keys: []string{"debateId", "stance", "createdAt"}},
	{ID: "cocreate.debate-danmaku-stance", Collection: "cocreate-debate-danmaku", Keys: []string{"debateId", "stance", "createdAt"}},
	{ID: "cocreate.forms-id", Collection: "cocreate-forms", Keys: []string{"formId"}, Unique: true},
	{ID: "cocreate.form-submissions-id", Collection: "cocreate-form-submissions", Keys: []string{"submissionId"}, Unique: true},
	{ID: "cocreate.form-exports-id", Collection: "cocreate-form-exports", Keys: []string{"exportId"}, Unique: true},
	{ID: "cocreate.remix-nodes-work", Collection: "cocreate-remix-nodes", Keys: []string{"workKind", "workId"}, Unique: true},
	{ID: "cocreate.remix-nodes-parent", Collection: "cocreate-remix-nodes", Keys: []string{"parentKind", "parentId", "createdAt"}},
}

// Inspection constructs the maintenance.inspect@1 read-only index audit for domains.cocreate.
func Inspection(ds datastore.Store) port.Inspection {
	return port.Inspection{
		ID:      "cocreate",
		Version: 1,
		Inspect: func(ctx context.Context) ([]port.Finding, error) {
			if ds == nil {
				return nil, errors.New("cocreate datastore unavailable")
			}
			return inspectPlans(ctx, ds, cocreatePlans)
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
