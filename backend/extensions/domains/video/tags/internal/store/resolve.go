package store

import (
	"context"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
)

const (
	maxMergeHops            = 8
	maxHierarchyExpandDepth = 8
	maxExpandedTagIDs       = 512
)

func (s *Tags) fetchDocsByIDs(ctx context.Context, st datastore.Store, ids []int64, projection []string) (map[int64]tagDoc, error) {
	if len(ids) == 0 {
		return map[int64]tagDoc{}, nil
	}
	var docs []tagDoc
	if err := st.Collection(collectionTags).Find(
		ctx,
		datastore.In("tagId", ids),
		datastore.FindOptions{Projection: projection},
		&docs,
	); err != nil {
		return nil, err
	}
	out := make(map[int64]tagDoc, len(docs))
	for _, d := range docs {
		out[d.TagID] = d
	}
	return out, nil
}

// resolveMergeChains follows mergedIntoTagId pointers up to maxMergeHops with cycle protection.
// Returns a map from each requested positive ID to its canonical ID and all loaded docs.
func (s *Tags) resolveMergeChains(ctx context.Context, st datastore.Store, ids []int64, fullDocs bool) (map[int64]int64, map[int64]tagDoc, error) {
	var proj []string
	if !fullDocs {
		proj = []string{"tagId", "mergedIntoTagId"}
	}
	loaded := make(map[int64]tagDoc, len(ids))
	frontierSet := make(map[int64]struct{}, len(ids))
	frontier := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, dup := frontierSet[id]; !dup {
			frontierSet[id] = struct{}{}
			frontier = append(frontier, id)
		}
	}
	for hop := 0; hop <= maxMergeHops && len(frontier) > 0; hop++ {
		batch, err := s.fetchDocsByIDs(ctx, st, frontier, proj)
		if err != nil {
			return nil, nil, err
		}
		nextFrontier := make([]int64, 0)
		nextSeen := make(map[int64]struct{})
		for _, id := range frontier {
			doc, ok := batch[id]
			if !ok {
				continue
			}
			loaded[id] = doc
			if doc.MergedIntoTagID > 0 {
				if _, already := loaded[doc.MergedIntoTagID]; !already {
					if _, queued := nextSeen[doc.MergedIntoTagID]; !queued {
						nextSeen[doc.MergedIntoTagID] = struct{}{}
						nextFrontier = append(nextFrontier, doc.MergedIntoTagID)
					}
				}
			}
		}
		frontier = nextFrontier
	}

	canonical := make(map[int64]int64, len(ids))
	for _, start := range ids {
		if start <= 0 {
			continue
		}
		if _, done := canonical[start]; done {
			continue
		}
		cur := start
		visited := map[int64]bool{start: true}
		for hop := 0; hop < maxMergeHops; hop++ {
			doc, ok := loaded[cur]
			if !ok || doc.MergedIntoTagID <= 0 {
				break
			}
			next := doc.MergedIntoTagID
			if visited[next] {
				break
			}
			if _, exists := loaded[next]; !exists {
				break
			}
			visited[next] = true
			cur = next
		}
		canonical[start] = cur
	}
	return canonical, loaded, nil
}

// CanonicalizeIDs follows mergedIntoTagId redirect chains (bounded hop limit 8, cycle-safe)
// and returns deduplicated canonical tag IDs preserving first-seen order.
func (s *Tags) CanonicalizeIDs(ctx context.Context, ids []int64) ([]int64, error) {
	if len(ids) == 0 {
		return []int64{}, nil
	}
	st, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	canonMap, _, err := s.resolveMergeChains(ctx, st, ids, false)
	if err != nil {
		return nil, err
	}
	seen := make(map[int64]struct{}, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		target := canonMap[id]
		if target <= 0 {
			target = id
		}
		if _, dup := seen[target]; !dup {
			seen[target] = struct{}{}
			out = append(out, target)
		}
	}
	return out, nil
}

// ExpandQueryIDs expands each canonical tag ID to include all synonym tags merged
// into it, plus descendant child tags (and their synonyms) when includeChildren is true.
func (s *Tags) ExpandQueryIDs(ctx context.Context, ids []int64, includeChildren bool) ([]int64, error) {
	if len(ids) == 0 {
		return []int64{}, nil
	}
	st, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	canonicalSeed, err := s.CanonicalizeIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	if len(canonicalSeed) == 0 {
		return []int64{}, nil
	}

	canonicalSet := make(map[int64]struct{}, len(canonicalSeed))
	frontier := make([]int64, 0, len(canonicalSeed))
	for _, cid := range canonicalSeed {
		canonicalSet[cid] = struct{}{}
		frontier = append(frontier, cid)
	}

	col := st.Collection(collectionTags)
	if includeChildren {
		for depth := 0; depth < maxHierarchyExpandDepth && len(frontier) > 0 && len(canonicalSet) < maxExpandedTagIDs; depth++ {
			var children []struct {
				TagID int64 `store:"tagId"`
			}
			if err := col.Find(
				ctx,
				datastore.And(
					datastore.In("parentTagIds", frontier),
					datastore.Or(
						datastore.Exists("mergedIntoTagId", false),
						datastore.Eq("mergedIntoTagId", int64(0)),
					),
				),
				datastore.FindOptions{Projection: []string{"tagId"}},
				&children,
			); err != nil {
				return nil, err
			}
			nextFrontier := make([]int64, 0, len(children))
			for _, ch := range children {
				if ch.TagID <= 0 {
					continue
				}
				if _, exists := canonicalSet[ch.TagID]; !exists {
					if len(canonicalSet) >= maxExpandedTagIDs {
						break
					}
					canonicalSet[ch.TagID] = struct{}{}
					nextFrontier = append(nextFrontier, ch.TagID)
				}
			}
			frontier = nextFrontier
		}
	}

	expandedSet := make(map[int64]struct{}, len(canonicalSet))
	synFrontier := make([]int64, 0, len(canonicalSet))
	for cid := range canonicalSet {
		expandedSet[cid] = struct{}{}
		synFrontier = append(synFrontier, cid)
	}
	// Expand synonyms (bounded hops in case any unflattened merge chain exists).
	for hop := 0; hop < maxMergeHops && len(synFrontier) > 0 && len(expandedSet) < maxExpandedTagIDs; hop++ {
		var aliases []struct {
			TagID int64 `store:"tagId"`
		}
		if err := col.Find(
			ctx,
			datastore.In("mergedIntoTagId", synFrontier),
			datastore.FindOptions{Projection: []string{"tagId"}},
			&aliases,
		); err != nil {
			return nil, err
		}
		nextSyn := make([]int64, 0, len(aliases))
		for _, al := range aliases {
			if al.TagID <= 0 {
				continue
			}
			if _, exists := expandedSet[al.TagID]; !exists {
				if len(expandedSet) >= maxExpandedTagIDs {
					break
				}
				expandedSet[al.TagID] = struct{}{}
				nextSyn = append(nextSyn, al.TagID)
			}
		}
		synFrontier = nextSyn
	}

	out := make([]int64, 0, len(expandedSet))
	for id := range expandedSet {
		out = append(out, id)
	}
	slices.Sort(out)
	return out, nil
}

// BatchCardsLocalized hydrates resolved tag cards with canonical merge targets,
// locale-negotiated display names, and lock state.
func (s *Tags) BatchCardsLocalized(ctx context.Context, ids []int64, locales []string) (map[int64]api.ResolvedTagCard, error) {
	if len(ids) == 0 {
		return map[int64]api.ResolvedTagCard{}, nil
	}
	st, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	canonMap, docs, err := s.resolveMergeChains(ctx, st, ids, true)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]api.ResolvedTagCard, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		orig, ok := docs[id]
		if !ok {
			continue
		}
		canonID := canonMap[id]
		if canonID <= 0 {
			canonID = orig.TagID
		}
		targetDoc := orig
		if cDoc, ok := docs[canonID]; ok {
			targetDoc = cDoc
		}
		t := toAPITag(targetDoc, locales)
		out[id] = api.ResolvedTagCard{
			TagID:           orig.TagID,
			CanonicalTagID:  canonID,
			DefaultLocale:   t.DefaultLocale,
			DisplayName:     t.DisplayName,
			MergedIntoTagID: orig.MergedIntoTagID,
			Locked:          targetDoc.Locked,
		}
	}
	return out, nil
}

func (s *Tags) BatchByIDs(ctx context.Context, tagIDs []int64) (map[int64]api.TagCard, error) {
	if len(tagIDs) == 0 {
		return map[int64]api.TagCard{}, nil
	}
	st, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	docs, err := s.fetchDocsByIDs(ctx, st, tagIDs, nil)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]api.TagCard, len(docs))
	for _, d := range docs {
		t := toAPITag(d, nil)
		out[d.TagID] = api.TagCard{
			TagID:         t.TagID,
			DefaultLocale: t.DefaultLocale,
			DisplayName:   t.DisplayName,
		}
	}
	return out, nil
}

func appendUniqueTerms(dst []string, seen map[string]struct{}, d tagDoc) []string {
	for _, n := range d.Names {
		if p := strings.TrimSpace(n.PrimaryName); p != "" {
			if _, dup := seen[p]; !dup {
				seen[p] = struct{}{}
				dst = append(dst, p)
			}
		}
		for _, a := range n.Aliases {
			if al := strings.TrimSpace(a); al != "" {
				if _, dup := seen[al]; !dup {
					seen[al] = struct{}{}
					dst = append(dst, al)
				}
			}
		}
	}
	return dst
}

func collectTagTerms(d tagDoc) []string {
	seen := make(map[string]struct{})
	terms := make([]string, 0, len(d.Names)*2)
	return appendUniqueTerms(terms, seen, d)
}

// BatchTermsByIDs returns deduplicated multilingual primary names and aliases for each tag ID,
// cleanly merging localized terms from canonical and merged synonym tags.
func (s *Tags) BatchTermsByIDs(ctx context.Context, tagIDs []int64) (map[int64][]string, error) {
	if len(tagIDs) == 0 {
		return map[int64][]string{}, nil
	}
	st, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	canonMap, docs, err := s.resolveMergeChains(ctx, st, tagIDs, true)
	if err != nil {
		return nil, err
	}

	canonicalIDs := make([]int64, 0, len(canonMap))
	canonSeen := make(map[int64]struct{}, len(canonMap))
	for _, id := range tagIDs {
		if _, ok := docs[id]; !ok {
			continue
		}
		cid := canonMap[id]
		if cid <= 0 {
			cid = id
		}
		if _, dup := canonSeen[cid]; !dup {
			canonSeen[cid] = struct{}{}
			canonicalIDs = append(canonicalIDs, cid)
		}
	}

	synonymsByCanonical := make(map[int64][]tagDoc, len(canonicalIDs))
	if len(canonicalIDs) > 0 {
		var synDocs []tagDoc
		if err := st.Collection(collectionTags).Find(
			ctx,
			datastore.In("mergedIntoTagId", canonicalIDs),
			datastore.FindOptions{
				Projection: []string{"tagId", "mergedIntoTagId", "names"},
				Sort:       []datastore.SortField{datastore.Asc("tagId")},
			},
			&synDocs,
		); err != nil {
			return nil, err
		}
		for _, sd := range synDocs {
			synonymsByCanonical[sd.MergedIntoTagID] = append(synonymsByCanonical[sd.MergedIntoTagID], sd)
		}
	}

	out := make(map[int64][]string, len(docs))
	for _, id := range tagIDs {
		d, ok := docs[id]
		if !ok {
			continue
		}
		seen := make(map[string]struct{})
		terms := make([]string, 0, len(d.Names)*2)
		terms = appendUniqueTerms(terms, seen, d)
		cid := canonMap[id]
		if cid > 0 && cid != id {
			if cDoc, ok := docs[cid]; ok {
				terms = appendUniqueTerms(terms, seen, cDoc)
			}
		}
		if cid <= 0 {
			cid = id
		}
		for _, sd := range synonymsByCanonical[cid] {
			if sd.TagID == id {
				continue
			}
			terms = appendUniqueTerms(terms, seen, sd)
		}
		out[id] = terms
	}
	return out, nil
}
