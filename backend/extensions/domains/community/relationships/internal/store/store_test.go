package store

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
)

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

type fakeAccounts map[string]AccountSummary

func (f fakeAccounts) ByAccountID(_ context.Context, id string) (AccountSummary, bool, error) {
	v, ok := f[id]
	return v, ok, nil
}
func (f fakeAccounts) ByUID(_ context.Context, uid int64) (AccountSummary, bool, error) {
	for _, v := range f {
		if v.UID == uid {
			return v, true, nil
		}
	}
	return AccountSummary{}, false, nil
}
func (f fakeAccounts) BatchByAccountIDs(_ context.Context, ids []string) (map[string]AccountSummary, error) {
	out := make(map[string]AccountSummary, len(ids))
	for _, id := range ids {
		if v, ok := f[id]; ok {
			out[id] = v
		}
	}
	return out, nil
}
func (f fakeAccounts) BatchByUIDs(_ context.Context, uids []int64) (map[int64]AccountSummary, error) {
	out := make(map[int64]AccountSummary, len(uids))
	for _, uid := range uids {
		for _, v := range f {
			if v.UID == uid {
				out[uid] = v
			}
		}
	}
	return out, nil
}

type fakeProfiles map[string]ProfileCard

func (f fakeProfiles) BatchByAccountIDs(_ context.Context, ids []string) (map[string]ProfileCard, error) {
	out := make(map[string]ProfileCard, len(ids))
	for _, id := range ids {
		if v, ok := f[id]; ok {
			out[id] = v
		}
	}
	return out, nil
}
func (f fakeProfiles) BatchByUIDs(_ context.Context, uids []int64) (map[int64]ProfileCard, error) {
	out := make(map[int64]ProfileCard, len(uids))
	for _, uid := range uids {
		for _, v := range f {
			if v.UID == uid {
				out[uid] = v
			}
		}
	}
	return out, nil
}

type fakeBlocking struct{ blocked map[string]bool }

func (f fakeBlocking) BlockRelations(_ context.Context, _, target string, _ int64) (bool, bool, bool, error) {
	return f.blocked[target], false, false, nil
}

type fakeHotCacheNamespace struct {
	mu      sync.Mutex
	entries map[string]hotcache.Entry
	loads   int
	deletes int
}

func (n *fakeHotCacheNamespace) GetOrLoad(ctx context.Context, key string, load func(context.Context) (hotcache.Entry, error)) (any, error) {
	n.mu.Lock()
	if e, ok := n.entries[key]; ok {
		n.mu.Unlock()
		return e.Value, nil
	}
	n.mu.Unlock()
	e, err := load(ctx)
	if err != nil {
		return nil, err
	}
	n.mu.Lock()
	n.loads++
	if e.TTL >= 0 {
		if n.entries == nil {
			n.entries = map[string]hotcache.Entry{}
		}
		n.entries[key] = e
	}
	n.mu.Unlock()
	return e.Value, nil
}
func (n *fakeHotCacheNamespace) Get(_ context.Context, key string) (any, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	e, ok := n.entries[key]
	return e.Value, ok
}
func (n *fakeHotCacheNamespace) Set(_ context.Context, key string, entry hotcache.Entry) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.entries == nil {
		n.entries = map[string]hotcache.Entry{}
	}
	n.entries[key] = entry
}
func (n *fakeHotCacheNamespace) Delete(key string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.deletes++
	delete(n.entries, key)
}
func (n *fakeHotCacheNamespace) Purge() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.entries = map[string]hotcache.Entry{}
}

func TestRelationshipsMutualFollowedSinceBatchFollowAndExport(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	conn := mongoadapters.ForDatabase(db).Connection()
	if err := EnsureIndex(docconn.Adapters{})(ctx, db); err != nil {
		t.Fatalf("EnsureIndex: %v", err)
	}

	now := time.UnixMilli(1700000000000).UTC()
	st := &Store{
		DB: conn,
		Accounts: fakeAccounts{
			"acct-a": {AccountID: "acct-a", UID: 1},
			"acct-b": {AccountID: "acct-b", UID: 2},
			"acct-c": {AccountID: "acct-c", UID: 3},
			"acct-d": {AccountID: "acct-d", UID: 4},
		},
		Blocking:     fakeBlocking{blocked: map[string]bool{"acct-d": true}},
		Clock:        fixedClock{t: now},
		MaxFollowing: 10,
	}

	// BatchFollow skips self, blocked (acct-d), and missing accounts; follows acct-b and acct-c.
	added, err := st.BatchFollow(ctx, "acct-a", 1, []string{"acct-a", "acct-b", "acct-c", "acct-d", "acct-missing", "acct-b"})
	if err != nil || added != 2 {
		t.Fatalf("BatchFollow: added=%d err=%v, want 2", added, err)
	}
	// Repeating BatchFollow is idempotent.
	added2, err := st.BatchFollow(ctx, "acct-a", 1, []string{"acct-b", "acct-c"})
	if err != nil || added2 != 0 {
		t.Fatalf("idempotent BatchFollow: added=%d err=%v, want 0", added2, err)
	}

	since, found, err := st.FollowedSince(ctx, "acct-a", "acct-b")
	if err != nil || !found || since != now.UnixMilli() {
		t.Fatalf("FollowedSince(a->b): since=%d found=%v err=%v", since, found, err)
	}
	_, found, err = st.FollowedSince(ctx, "acct-b", "acct-a")
	if err != nil || found {
		t.Fatalf("FollowedSince(b->a): expected false, got found=%v err=%v", found, err)
	}

	mutual, err := st.IsMutual(ctx, "acct-a", "acct-b")
	if err != nil || mutual {
		t.Fatalf("IsMutual before reverse follow: mutual=%v err=%v", mutual, err)
	}

	// Follow back from acct-b -> acct-a.
	if err := st.Follow(ctx, "acct-b", 1, now.UnixMilli()+5000); err != nil {
		t.Fatalf("reverse follow: %v", err)
	}
	mutual, err = st.IsMutual(ctx, "acct-a", "acct-b")
	if err != nil || !mutual {
		t.Fatalf("IsMutual after reverse follow: mutual=%v err=%v", mutual, err)
	}

	// Verify counters were updated by BatchFollow.
	statsA, err := st.Stats(ctx, 1, "")
	if err != nil || statsA.FollowingCount != 2 || statsA.FollowersCount != 1 {
		t.Fatalf("unexpected statsA: %+v err=%v", statsA, err)
	}

	// ExportFollowing serializes valid JSON array of acct-a's following edges.
	raw, err := st.ExportFollowing(ctx, "acct-a")
	if err != nil {
		t.Fatalf("ExportFollowing: %v", err)
	}
	var exported []struct {
		FollowingAccountID string
		FollowedAt         int64
	}
	if err := json.Unmarshal(raw, &exported); err != nil || len(exported) != 2 {
		t.Fatalf("unexpected exported following JSON: %s err=%v", raw, err)
	}
}

func TestRelationshipsWhisperSpecialAliasesRemoveFollowerAndGraph(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 45*time.Second)
	conn := mongoadapters.ForDatabase(db).Connection()
	if err := EnsureIndex(docconn.Adapters{})(ctx, db); err != nil {
		t.Fatalf("EnsureIndex: %v", err)
	}

	now := time.UnixMilli(1700000100000).UTC()
	cacheNS := &fakeHotCacheNamespace{}
	st := &Store{
		DB: conn,
		Accounts: fakeAccounts{
			"acct-a": {AccountID: "acct-a", UID: 1},
			"acct-b": {AccountID: "acct-b", UID: 2},
			"acct-c": {AccountID: "acct-c", UID: 3},
			"acct-d": {AccountID: "acct-d", UID: 4},
			"acct-e": {AccountID: "acct-e", UID: 5},
			"acct-f": {AccountID: "acct-f", UID: 6},
		},
		Profiles: fakeProfiles{
			"acct-a": {AccountID: "acct-a", UID: 1, Username: "alice", Nickname: "Alice"},
			"acct-b": {AccountID: "acct-b", UID: 2, Username: "bob", Nickname: "Bob"},
			"acct-c": {AccountID: "acct-c", UID: 3, Username: "carol", Nickname: "Carol"},
			"acct-d": {AccountID: "acct-d", UID: 4, Username: "dave", Nickname: "Dave"},
			"acct-e": {AccountID: "acct-e", UID: 5, Username: "erin", Nickname: "Erin"},
			"acct-f": {AccountID: "acct-f", UID: 6, Username: "frank", Nickname: "Frank"},
		},
		Blocking:     fakeBlocking{blocked: map[string]bool{"acct-f": true}},
		PeerRecCache: cacheNS,
		Clock:        fixedClock{t: now},
		MaxFollowing: 100,
	}

	// 1. Whisper follow invariants: A whisper-follows C.
	wRes, err := st.FollowRelation(ctx, "acct-a", 3, api.RelationWhisper, now.UnixMilli())
	if err != nil || !wRes.Created || wRes.RelationType != api.RelationWhisper || wRes.NotifyTarget {
		t.Fatalf("unexpected whisper follow result: %+v err=%v", wRes, err)
	}
	// Public counters for both A and C MUST remain 0.
	stA, err := st.Stats(ctx, 1, "acct-c")
	if err != nil || stA.FollowingCount != 0 || stA.IsFollowedBy {
		t.Fatalf("whisper edge leaked into follower stats or IsFollowedBy: %+v err=%v", stA, err)
	}
	stC, err := st.Stats(ctx, 3, "acct-c")
	if err != nil || stC.FollowersCount != 0 {
		t.Fatalf("whisper edge leaked into target FollowersCount: %+v err=%v", stC, err)
	}
	// Target C's followers list hides A completely.
	cFollowers, cTotal, err := st.ListFollowers(ctx, api.PageQuery{TargetUID: 3, ViewerAccountID: "acct-c", Page: 1, PageSize: 20})
	if err != nil || cTotal != 0 || len(cFollowers) != 0 {
		t.Fatalf("whisper edge leaked into ListFollowers: total=%d rows=%+v err=%v", cTotal, cFollowers, err)
	}
	// Public ListFollowing of A hides C (even if non-self passes IncludeWhisper=true or RelationType=whisper!).
	pubRows, pubTotal, err := st.ListFollowing(ctx, api.PageQuery{TargetUID: 1, ViewerAccountID: "acct-b", Page: 1, PageSize: 20, IncludeWhisper: true})
	if err != nil || pubTotal != 0 || len(pubRows) != 0 {
		t.Fatalf("whisper edge leaked to non-self with IncludeWhisper: total=%d rows=%+v err=%v", pubTotal, pubRows, err)
	}
	// Self ListFollowing with IncludeWhisper=true or RelationType=whisper DOES see C.
	selfWhisper, selfWTotal, err := st.ListFollowing(ctx, api.PageQuery{TargetUID: 1, ViewerAccountID: "acct-a", Page: 1, PageSize: 20, RelationType: api.RelationWhisper})
	if err != nil || selfWTotal != 1 || len(selfWhisper) != 1 || selfWhisper[0].UID != 3 || selfWhisper[0].RelationType != api.RelationWhisper {
		t.Fatalf("self whisper query failed: total=%d rows=%+v err=%v", selfWTotal, selfWhisper, err)
	}
	// C follows A publicly -> STILL NOT mutual because A->C is whisper!
	if _, err := st.FollowRelation(ctx, "acct-c", 1, api.RelationNormal, now.UnixMilli()+10); err != nil {
		t.Fatalf("C->A follow: %v", err)
	}
	if mut, err := st.IsMutual(ctx, "acct-a", "acct-c"); err != nil || mut {
		t.Fatalf("whisper edge must never count as mutual: mut=%v err=%v", mut, err)
	}
	// Target C calling RemoveFollower(A) leaves whisper edge untouched and returns nil!
	if err := st.RemoveFollower(ctx, "acct-c", 1); err != nil {
		t.Fatalf("RemoveFollower on whisper edge: %v", err)
	}
	if ok, err := st.IsFollowing(ctx, "acct-a", "acct-c"); err != nil || !ok {
		t.Fatalf("RemoveFollower must not remove whisper edge: ok=%v err=%v", ok, err)
	}

	// 2. Special follow + atomic switching + special-followers port!
	sRes, err := st.FollowRelation(ctx, "acct-a", 2, api.RelationSpecial, now.UnixMilli()+20)
	if err != nil || !sRes.Created || sRes.RelationType != api.RelationSpecial || !sRes.NotifyTarget {
		t.Fatalf("unexpected special follow: %+v err=%v", sRes, err)
	}
	if _, err := st.FollowRelation(ctx, "acct-b", 1, api.RelationNormal, now.UnixMilli()+30); err != nil {
		t.Fatalf("B->A follow: %v", err)
	}
	specialIDs, err := st.ListSpecialFollowerIDs(ctx, "acct-b", "", 10)
	if err != nil || !slices.Equal(specialIDs, []string{"acct-a"}) {
		t.Fatalf("ListSpecialFollowerIDs: got %v err=%v", specialIDs, err)
	}
	// Switch A->C from whisper -> special: increments public counters and enables mutual!
	swRes, err := st.SwitchRelationType(ctx, "acct-a", 3, api.RelationSpecial, now.UnixMilli()+40)
	if err != nil || swRes.RelationType != api.RelationSpecial {
		t.Fatalf("SwitchRelationType whisper->special: %+v err=%v", swRes, err)
	}
	stC2, err := st.Stats(ctx, 3, "acct-a")
	if err != nil || stC2.FollowersCount != 1 || !stC2.IsMutual {
		t.Fatalf("expected C followersCount=1 and IsMutual=true after whisper->special: %+v err=%v", stC2, err)
	}

	// 3. Aliases CRUD + BatchAliases hydration + Mutual Friends list!
	aliasEntry, err := st.SetAlias(ctx, "acct-a", 2, "好友小王", now.UnixMilli()+50)
	if err != nil || aliasEntry.Alias != "好友小王" {
		t.Fatalf("SetAlias: %+v err=%v", aliasEntry, err)
	}
	// Viewer isolation: acct-b sees empty map; acct-a sees "好友小王".
	batchA, err := st.BatchAliases(ctx, "acct-a", []string{"acct-b", "acct-c"})
	if err != nil || batchA["acct-b"] != "好友小王" || len(batchA) != 1 {
		t.Fatalf("BatchAliases(acct-a): %+v err=%v", batchA, err)
	}
	batchB, err := st.BatchAliases(ctx, "acct-b", []string{"acct-b", "acct-c"})
	if err != nil || len(batchB) != 0 {
		t.Fatalf("BatchAliases(acct-b) must be isolated: %+v err=%v", batchB, err)
	}
	friends, fTotal, err := st.ListFriends(ctx, api.FriendsQuery{ViewerAccountID: "acct-a", Page: 1, PageSize: 10})
	if err != nil || fTotal != 2 || len(friends) != 2 {
		t.Fatalf("ListFriends: total=%d rows=%+v err=%v", fTotal, friends, err)
	}
	foundBobAlias := false
	for _, fr := range friends {
		if fr.AccountID == "acct-b" && fr.Alias == "好友小王" && fr.IsMutual {
			foundBobAlias = true
		}
	}
	if !foundBobAlias {
		t.Fatalf("expected Bob hydrated with alias in ListFriends: %+v", friends)
	}

	// 4. Mutual follows intersection + 2-hop peer recommendations + hotcache!
	// B and C both follow D (public); B also follows E (public) and F (blocked by A);
	// B whisper-follows acct-a (Wait: B already follows A publicly; let's have C whisper-follow E so C's whisper edge MUST NOT boost E!).
	_, _ = st.FollowRelation(ctx, "acct-b", 4, api.RelationNormal, now.UnixMilli()+60)
	_, _ = st.FollowRelation(ctx, "acct-c", 4, api.RelationNormal, now.UnixMilli()+61)
	_, _ = st.FollowRelation(ctx, "acct-b", 5, api.RelationNormal, now.UnixMilli()+62)
	_, _ = st.FollowRelation(ctx, "acct-c", 5, api.RelationWhisper, now.UnixMilli()+63) // whisper hop-2 MUST be excluded!
	_, _ = st.FollowRelation(ctx, "acct-b", 6, api.RelationNormal, now.UnixMilli()+64) // blocked by A!

	inter, err := st.ListMutualFollows(ctx, api.MutualFollowsQuery{TargetUID: 4, ViewerAccountID: "acct-a", Page: 1, PageSize: 10})
	if err != nil || inter.TotalCount != 2 || len(inter.Users) != 2 {
		t.Fatalf("ListMutualFollows(target=4): %+v err=%v", inter, err)
	}

	recs, err := st.RecommendPeople(ctx, "acct-a", 10)
	if err != nil || len(recs) != 2 {
		t.Fatalf("RecommendPeople: got %+v err=%v", recs, err)
	}
	// D has coFollow=2 (B, C); E has coFollow=1 (only B, because C->E is whisper!); F excluded (blocked)!
	if recs[0].AccountID != "acct-d" || recs[0].CoFollowCount != 2 || recs[1].AccountID != "acct-e" || recs[1].CoFollowCount != 1 {
		t.Fatalf("unexpected 2-hop recommendation ranking: %+v", recs)
	}
	if cacheNS.loads != 1 {
		t.Fatalf("expected 1 hotcache load, got %d", cacheNS.loads)
	}
	// Second call hits cache without recomputing!
	recs2, err := st.RecommendPeople(ctx, "acct-a", 10)
	if err != nil || len(recs2) != 2 || cacheNS.loads != 1 {
		t.Fatalf("expected hotcache hit (loads=1), got loads=%d len=%d err=%v", cacheNS.loads, len(recs2), err)
	}

	// 5. Remove public follower C from A: deletes C->A and decrements counters cleanly!
	if err := st.RemoveFollower(ctx, "acct-a", 3); err != nil {
		t.Fatalf("RemoveFollower(C from A): %v", err)
	}
	if mut, err := st.IsMutual(ctx, "acct-a", "acct-c"); err != nil || mut {
		t.Fatalf("expected A and C no longer mutual after RemoveFollower: mut=%v err=%v", mut, err)
	}
	if _, err := st.SetAlias(ctx, "acct-a", 4, "not followed", now.UnixMilli()+70); !errors.Is(err, api.ErrNotFollowing) {
		t.Fatalf("expected ErrNotFollowing setting alias for unfollowed user, got %v", err)
	}
}
