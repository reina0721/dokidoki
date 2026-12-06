package store

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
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

type fakeBlocking struct{ blocked map[string]bool }

func (f fakeBlocking) BlockRelations(_ context.Context, _, target string, _ int64) (bool, bool, bool, error) {
	return f.blocked[target], false, false, nil
}

func TestRelationshipsMutualFollowedSinceBatchFollowAndExport(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	conn := mongoadapters.ForDatabase(db).Connection()
	if err := EnsureIndex(dbconn.Adapters{})(ctx, db); err != nil {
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
		FollowingAccountID string `json:"followingAccountId"`
		FollowedAt         int64  `json:"followedAt"`
	}
	if err := json.Unmarshal(raw, &exported); err != nil || len(exported) != 2 {
		t.Fatalf("unexpected exported following JSON: %s err=%v", raw, err)
	}
}
