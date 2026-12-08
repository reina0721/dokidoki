package store

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type stubTagCards map[int64]TagCard

func (s stubTagCards) BatchByIDs(_ context.Context, tagIDs []int64) (map[int64]TagCard, error) {
	out := make(map[int64]TagCard, len(tagIDs))
	for _, id := range tagIDs {
		if card, ok := s[id]; ok {
			out[id] = card
		}
	}
	return out, nil
}

type stubTagResolver struct {
	canonicalByID map[int64]int64
	synonymsByCan map[int64][]int64
	err           error

	lastExpandIncludeChildren bool
	expandCalls               int
	canonicalizeCalls         int
}

func (s *stubTagResolver) CanonicalizeIDs(_ context.Context, ids []int64) ([]int64, error) {
	s.canonicalizeCalls++
	if s.err != nil {
		return nil, s.err
	}
	out := make([]int64, 0, len(ids))
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		target := s.canonicalByID[id]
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

func (s *stubTagResolver) ExpandQueryIDs(ctx context.Context, ids []int64, includeChildren bool) ([]int64, error) {
	s.expandCalls++
	s.lastExpandIncludeChildren = includeChildren
	if s.err != nil {
		return nil, s.err
	}
	canon, err := s.CanonicalizeIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	set := make(map[int64]struct{}, len(canon))
	for _, cid := range canon {
		set[cid] = struct{}{}
		for _, syn := range s.synonymsByCan[cid] {
			set[syn] = struct{}{}
		}
	}
	out := make([]int64, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	slices.Sort(out)
	return out, nil
}

func (s *stubTagResolver) BatchCardsLocalized(_ context.Context, ids []int64, _ []string) (map[int64]ResolvedTagCard, error) {
	if s.err != nil {
		return nil, s.err
	}
	out := make(map[int64]ResolvedTagCard, len(ids))
	for _, id := range ids {
		cid := s.canonicalByID[id]
		if cid <= 0 {
			cid = id
		}
		out[id] = ResolvedTagCard{
			TagID:          id,
			CanonicalTagID: cid,
			DefaultLocale:  "en",
			DisplayName:    "tag",
		}
	}
	return out, nil
}

func TestTagResolverStructuralCompatibility(t *testing.T) {
	type foreignResolvedTagCard = struct {
		TagID           int64
		CanonicalTagID  int64
		DefaultLocale   string
		DisplayName     string
		MergedIntoTagID int64
		Locked          bool
	}
	type foreignTagResolver interface {
		CanonicalizeIDs(ctx context.Context, ids []int64) ([]int64, error)
		ExpandQueryIDs(ctx context.Context, ids []int64, includeChildren bool) ([]int64, error)
		BatchCardsLocalized(ctx context.Context, ids []int64, locales []string) (map[int64]foreignResolvedTagCard, error)
	}
	var resolver TagResolver = &stubTagResolver{}
	var _ foreignTagResolver = resolver
}

func TestExpandRuleSetTags(t *testing.T) {
	resolver := &stubTagResolver{
		canonicalByID: map[int64]int64{200: 100, 201: 100, 300: 301},
		synonymsByCan: map[int64][]int64{100: {200, 201}, 301: {300, 302}},
	}

	got := expandRuleSetTags(t.Context(), resolver, []float64{100})
	if !slices.Equal(got, []float64{100, 200, 201}) {
		t.Fatalf("expand canonical 100 = %v, want [100 200 201]", got)
	}
	if resolver.lastExpandIncludeChildren {
		t.Fatal("expected includeChildren=false when expanding blocked tags")
	}

	// Legacy synonym ID expands to canonical and sibling synonyms.
	gotSyn := expandRuleSetTags(t.Context(), resolver, []float64{300})
	if !slices.Equal(gotSyn, []float64{300, 301, 302}) {
		t.Fatalf("expand legacy synonym 300 = %v, want [300 301 302]", gotSyn)
	}

	// Legacy NaN/non-positive entries are preserved without breaking expansion.
	gotMixed := expandRuleSetTags(t.Context(), resolver, []float64{100, math.NaN(), -1})
	if len(gotMixed) != 5 || !slices.Equal(gotMixed[:3], []float64{100, 200, 201}) || !math.IsNaN(gotMixed[3]) || gotMixed[4] != -1 {
		t.Fatalf("expand mixed tags = %v", gotMixed)
	}

	// Error degrades gracefully to original tags.
	errResolver := &stubTagResolver{err: errors.New("tags store unavailable")}
	gotErr := expandRuleSetTags(t.Context(), errResolver, []float64{100})
	if !slices.Equal(gotErr, []float64{100}) {
		t.Fatalf("error fallback = %v, want [100]", gotErr)
	}

	// Nil resolver returns tags unchanged.
	gotNil := expandRuleSetTags(t.Context(), nil, []float64{100})
	if !slices.Equal(gotNil, []float64{100}) {
		t.Fatalf("nil resolver = %v, want [100]", gotNil)
	}
}

func TestBlockTagSynonymCanonicalizationAndForAccountExpansion(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.blocking", Schema())

	resolver := &stubTagResolver{
		canonicalByID: map[int64]int64{
			200: 100,
			201: 100,
			300: 301,
		},
		synonymsByCan: map[int64][]int64{
			100: {200, 201},
			301: {300, 302},
		},
	}
	cards := stubTagCards{
		100: {TagID: 100, DefaultLocale: "en", DisplayName: "Canonical Tag"},
	}
	ns := &fakeNamespace{entries: map[string]hotcache.Entry{}}
	cache, err := NewPolicyCache(fakeFactory{ns: ns})
	if err != nil {
		t.Fatalf("NewPolicyCache: %v", err)
	}

	st := &BlockStore{
		Store:       ds,
		Tags:        cards,
		TagResolver: resolver,
		Cache:       cache,
	}
	vis := Visibility{
		Store:       ds,
		Cache:       cache,
		TagResolver: resolver,
	}

	// 1. Blocking a merged synonym (200 -> 100) canonicalizes on write and stores canonical ID 100.
	created, err := st.Create(ctx, api.CreateRuleInput{
		ActorAccountID: "acct-syn",
		ActorUID:       42,
		Kind:           api.KindTag,
		TagID:          200,
		Now:            1700000000000,
	})
	if err != nil {
		t.Fatalf("Create(synonym tag 200): %v", err)
	}
	if created.TagID != 100 || created.Value != "100" {
		t.Fatalf("created rule = %+v, want TagID=100 Value=\"100\"", created)
	}

	var stored blockDoc
	if err := ds.Collection("blocklists").FindOne(ctx, datastore.Eq("ruleId", created.RuleID), datastore.FindOneOptions{}, &stored); err != nil {
		t.Fatalf("find stored block rule: %v", err)
	}
	if stored.Value != "100" {
		t.Fatalf("stored blocklists.value = %q, want \"100\"", stored.Value)
	}

	// Blocking another synonym of the same canonical tag (201 -> 100) or 100 itself hits ErrAlreadyExists.
	if _, err := st.Create(ctx, api.CreateRuleInput{
		ActorAccountID: "acct-syn",
		ActorUID:       42,
		Kind:           api.KindTag,
		TagID:          201,
		Now:            1700000001000,
	}); !errors.Is(err, api.ErrAlreadyExists) {
		t.Fatalf("Create(duplicate synonym 201) err = %v, want ErrAlreadyExists", err)
	}

	// 2. ForAccount expands canonical tag 100 into [100, 200, 201] via ExpandQueryIDs(..., false).
	ruleSet, err := vis.ForAccount(ctx, "acct-syn")
	if err != nil {
		t.Fatalf("ForAccount(acct-syn): %v", err)
	}
	if !slices.Equal(ruleSet.Tags, []float64{100, 200, 201}) {
		t.Fatalf("ForAccount(acct-syn).Tags = %v, want [100 200 201]", ruleSet.Tags)
	}
	if resolver.lastExpandIncludeChildren {
		t.Fatal("expected ExpandQueryIDs includeChildren=false")
	}

	// Cache hit avoids redundant resolver call.
	callsBefore := resolver.expandCalls
	cachedSet, err := vis.ForAccount(ctx, "acct-syn")
	if err != nil || !slices.Equal(cachedSet.Tags, []float64{100, 200, 201}) || resolver.expandCalls != callsBefore {
		t.Fatalf("expected cached expanded tags without extra ExpandQueryIDs call: tags=%v calls=%d/%d err=%v", cachedSet.Tags, resolver.expandCalls, callsBefore, err)
	}

	// 3. Legacy pre-existing block rule storing raw synonym 300 expands bidirectionally to canonical 301 and sibling synonym 302.
	if err := ds.Collection("blocklists").InsertOne(ctx, blockDoc{
		RuleID:       "legacy-syn-rule",
		Type:         "tag",
		Value:        "300",
		OperatorUUID: "acct-legacy",
		OperatorUID:  99,
		CreatedAt:    1700000000000,
		UpdatedAt:    1700000000000,
	}); err != nil {
		t.Fatalf("insert legacy synonym block: %v", err)
	}
	legacySet, err := vis.ForAccount(ctx, "acct-legacy")
	if err != nil {
		t.Fatalf("ForAccount(acct-legacy): %v", err)
	}
	if !slices.Equal(legacySet.Tags, []float64{300, 301, 302}) {
		t.Fatalf("ForAccount(acct-legacy).Tags = %v, want [300 301 302]", legacySet.Tags)
	}

	// 4. Deleting the canonical tag block invalidates cache cleanly.
	if err := st.Delete(ctx, "acct-syn", created.RuleID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	afterDelete, err := vis.ForAccount(ctx, "acct-syn")
	if err != nil || len(afterDelete.Tags) != 0 {
		t.Fatalf("ForAccount after delete = %v err=%v, want empty", afterDelete.Tags, err)
	}
}
