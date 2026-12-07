package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/reactions/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type mongoTx struct{ client *mongo.Client }

func (t mongoTx) Within(ctx context.Context, fn func(context.Context) error) error {
	sess, err := t.client.StartSession()
	if err != nil {
		return err
	}
	defer sess.EndSession(ctx)
	_, err = sess.WithTransaction(ctx, func(txCtx context.Context) (any, error) {
		return nil, fn(txCtx)
	})
	return err
}

type stubVideos map[string]ResolvedVideo

func (s stubVideos) Resolve(_ context.Context, ref string) (ResolvedVideo, bool, error) {
	v, ok := s[ref]
	return v, ok, nil
}

type stubWorks map[string]content.WorkSummary

func (s stubWorks) ResolveWork(_ context.Context, _ string, kind, id string) (content.WorkSummary, bool, error) {
	w, ok := s[kind+":"+id]
	return w, ok, nil
}

type stubAccounts struct {
	byID  map[string]AccountSummary
	byUID map[int64]AccountSummary
}

func (s stubAccounts) ByAccountID(_ context.Context, id string) (AccountSummary, bool, error) {
	v, ok := s.byID[id]
	return v, ok, nil
}
func (s stubAccounts) ByUID(_ context.Context, uid int64) (AccountSummary, bool, error) {
	v, ok := s.byUID[uid]
	return v, ok, nil
}
func (s stubAccounts) BatchByAccountIDs(_ context.Context, ids []string) (map[string]AccountSummary, error) {
	out := map[string]AccountSummary{}
	for _, id := range ids {
		if v, ok := s.byID[id]; ok {
			out[id] = v
		}
	}
	return out, nil
}
func (s stubAccounts) BatchByUIDs(_ context.Context, uids []int64) (map[int64]AccountSummary, error) {
	out := map[int64]AccountSummary{}
	for _, u := range uids {
		if v, ok := s.byUID[u]; ok {
			out[u] = v
		}
	}
	return out, nil
}

type absentPrivacyErr struct{}

func (absentPrivacyErr) Error() string              { return "privacy settings absent" }
func (absentPrivacyErr) PrivacySettingsAbsent() bool { return true }

type stubPrivacy struct {
	mu      sync.RWMutex
	entries map[string][]struct{ Key, Visibility string }
}

func (s *stubPrivacy) set(accountID string, entries ...struct{ Key, Visibility string }) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.entries == nil {
		s.entries = map[string][]struct{ Key, Visibility string }{}
	}
	s.entries[accountID] = entries
}

func (s *stubPrivacy) RelationshipPrivacy(_ context.Context, accountID string) ([]struct{ Key, Visibility string }, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.entries[accountID]
	if !ok {
		return nil, absentPrivacyErr{}
	}
	return v, nil
}

type stubFollowing map[[2]string]bool

func (s stubFollowing) IsFollowing(_ context.Context, viewer, target string) (bool, error) {
	return s[[2]string{viewer, target}], nil
}

type stubBlocking map[[2]string][2]bool

func (s stubBlocking) BlockRelations(_ context.Context, viewer, target string, _ int64) (bool, bool, bool, error) {
	pair := s[[2]string{viewer, target}]
	return pair[0], pair[1], false, nil
}

type stubFavoriter struct {
	mu         sync.Mutex
	favoriteID int64
	items      map[string]bool
	calls      int
}

func (s *stubFavoriter) AddVideoToDefault(_ context.Context, ownerAccountID string, _ int64, videoRef string, _ int64) (int64, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	if s.items == nil {
		s.items = map[string]bool{}
	}
	key := ownerAccountID + "|" + videoRef
	if s.items[key] {
		return s.favoriteID, false, nil
	}
	s.items[key] = true
	return s.favoriteID, true, nil
}

type memCacheNS struct {
	mu      sync.Mutex
	entries map[string]any
	deletes int
}

func (m *memCacheNS) GetOrLoad(ctx context.Context, key string, load func(context.Context) (hotcache.Entry, error)) (any, error) {
	m.mu.Lock()
	if v, ok := m.entries[key]; ok {
		m.mu.Unlock()
		return v, nil
	}
	m.mu.Unlock()
	ent, err := load(ctx)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	m.entries[key] = ent.Value
	m.mu.Unlock()
	return ent.Value, nil
}
func (m *memCacheNS) Get(_ context.Context, key string) (any, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.entries[key]
	return v, ok
}
func (m *memCacheNS) Set(_ context.Context, key string, entry hotcache.Entry) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries[key] = entry.Value
}
func (m *memCacheNS) Delete(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.entries, key)
	m.deletes++
}
func (m *memCacheNS) Purge() {
	m.mu.Lock()
	defer m.mu.Unlock()
	clear(m.entries)
}

type memCacheFactory struct{ ns *memCacheNS }

func (f *memCacheFactory) Namespace(hotcache.Spec) (hotcache.Namespace, error) {
	f.ns = &memCacheNS{entries: map[string]any{}}
	return f.ns, nil
}

func newTestStore(t *testing.T, deps Dependencies) (context.Context, *mongo.Database, *ReactionStore) {
	t.Helper()
	ctx, db := mongotest.MongoDatabase(t, 45*time.Second)
	if err := EnsureIndexes(ctx, db); err != nil {
		t.Fatalf("EnsureIndexes failed: %v", err)
	}
	conn := docconn.New(func() *mongo.Database { return db })
	st, err := New(conn, mongoTx{client: db.Client()}, deps)
	if err != nil {
		t.Fatalf("New store failed: %v", err)
	}
	return ctx, db, st
}

func TestReactionsEmojiAndPolymorphicTargets(t *testing.T) {
	cacheFactory := &memCacheFactory{}
	vid := ResolvedVideo{
		VideoUUID:       "vid-uuid-42",
		VideoID:         42,
		ShortCode:       "DK42",
		AuthorAccountID: "creator-1",
		AuthorUID:       1001,
		Published:       true,
	}
	draftVid := ResolvedVideo{
		VideoUUID:       "vid-draft-1",
		VideoID:         43,
		AuthorAccountID: "creator-1",
		AuthorUID:       1001,
		Published:       false,
	}
	ctx, _, st := newTestStore(t, Dependencies{
		Videos: stubVideos{
			"DK42":        vid,
			"vid-uuid-42": vid,
			"vid-draft-1": draftVid,
		},
		Blocking: stubBlocking{
			{"blocked-user", "creator-1"}: {false, true},
		},
		HotCache: cacheFactory,
	})

	// Unpublished video is rejected cleanly.
	if _, err := st.GetSummary(ctx, api.TargetTypeVideo, "vid-draft-1", "viewer-1"); !errors.Is(err, api.ErrTargetNotFound) {
		t.Fatalf("expected ErrTargetNotFound for unpublished video, got %v", err)
	}

	// Blocked user cannot react to creator's video.
	if _, err := st.AddReaction(ctx, api.ReactionMutationInput{
		TargetType:     api.TargetTypeVideo,
		TargetRef:      "DK42",
		ReactionKey:    api.ReactionLike,
		ActorAccountID: "blocked-user",
		ActorUID:       2999,
		Now:            1700000000000,
	}); !errors.Is(err, api.ErrBlocked) {
		t.Fatalf("expected ErrBlocked, got %v", err)
	}

	// Add multi-key reactions via alias DK42 and verify canonicalization to vid-uuid-42.
	r1, err := st.AddReaction(ctx, api.ReactionMutationInput{
		TargetType:     api.TargetTypeVideo,
		TargetRef:      "DK42",
		ReactionKey:    api.ReactionLike,
		ActorAccountID: "user-a",
		ActorUID:       2001,
		Now:            1700000001000,
	})
	if err != nil || !r1.Changed || r1.Summary.TargetID != "vid-uuid-42" || r1.Summary.LikeCount != 1 || !r1.Summary.ViewerLiked {
		t.Fatalf("unexpected r1: %+v err=%v", r1, err)
	}
	// Idempotent duplicate add does not double-count.
	r1Dup, err := st.AddReaction(ctx, api.ReactionMutationInput{
		TargetType:     api.TargetTypeVideo,
		TargetRef:      "vid-uuid-42",
		ReactionKey:    api.ReactionLike,
		ActorAccountID: "user-a",
		ActorUID:       2001,
		Now:            1700000001500,
	})
	if err != nil || r1Dup.Changed || r1Dup.Summary.LikeCount != 1 || r1Dup.Summary.TotalReactions != 1 {
		t.Fatalf("expected idempotent duplicate add, got %+v err=%v", r1Dup, err)
	}

	// Add fire & sparkles by user-a, plus fire by user-b.
	for _, tc := range []struct {
		acct string
		uid  int64
		key  string
	}{
		{"user-a", 2001, api.ReactionFire},
		{"user-a", 2001, api.ReactionSparkles},
		{"user-b", 2002, api.ReactionFire},
	} {
		if _, err := st.AddReaction(ctx, api.ReactionMutationInput{
			TargetType:     api.TargetTypeVideo,
			TargetRef:      "DK42",
			ReactionKey:    tc.key,
			ActorAccountID: tc.acct,
			ActorUID:       tc.uid,
			Now:            1700000002000,
		}); err != nil {
			t.Fatalf("AddReaction %s failed: %v", tc.key, err)
		}
	}

	// GetSummary populates hotcache and returns viewer-specific sorted keys.
	sumA, err := st.GetSummary(ctx, api.TargetTypeVideo, "DK42", "user-a")
	if err != nil {
		t.Fatalf("GetSummary failed: %v", err)
	}
	if sumA.LikeCount != 1 || sumA.TotalReactions != 4 || sumA.Counts["fire"] != 2 || sumA.Counts["sparkles"] != 1 || sumA.Counts["like"] != 1 {
		t.Fatalf("unexpected summary counts: %+v", sumA)
	}
	if !slices.Equal(sumA.ViewerReactions, []string{"fire", "like", "sparkles"}) {
		t.Fatalf("unexpected viewer reactions for user-a: %v", sumA.ViewerReactions)
	}

	sumAnon, err := st.GetSummary(ctx, api.TargetTypeVideo, "vid-uuid-42", "")
	if err != nil || len(sumAnon.ViewerReactions) != 0 || sumAnon.ViewerLiked || sumAnon.TotalReactions != 4 {
		t.Fatalf("unexpected anon summary: %+v err=%v", sumAnon, err)
	}

	// Remove sparkles -> count drops to 0 and key disappears from positive map; cache invalidated.
	delRes, err := st.RemoveReaction(ctx, api.ReactionMutationInput{
		TargetType:     api.TargetTypeVideo,
		TargetRef:      "vid-uuid-42",
		ReactionKey:    api.ReactionSparkles,
		ActorAccountID: "user-a",
		ActorUID:       2001,
		Now:            1700000003000,
	})
	if err != nil || !delRes.Changed || delRes.Summary.TotalReactions != 3 {
		t.Fatalf("unexpected remove result: %+v err=%v", delRes, err)
	}
	if _, exists := delRes.Summary.Counts["sparkles"]; exists {
		t.Fatalf("expected zeroed sparkles key omitted from Counts: %+v", delRes.Summary.Counts)
	}
	if cacheFactory.ns.deletes == 0 {
		t.Fatalf("expected hotcache invalidation on mutation")
	}

	// Repeat remove is idempotent and never produces negative counts.
	delDup, err := st.RemoveReaction(ctx, api.ReactionMutationInput{
		TargetType:     api.TargetTypeVideo,
		TargetRef:      "vid-uuid-42",
		ReactionKey:    api.ReactionSparkles,
		ActorAccountID: "user-a",
		ActorUID:       2001,
		Now:            1700000003500,
	})
	if err != nil || delDup.Changed || delDup.Summary.TotalReactions != 3 {
		t.Fatalf("expected idempotent duplicate remove, got %+v err=%v", delDup, err)
	}

	// Non-video polymorphic target (comment) works cleanly without any resolver.
	cRes, err := st.AddReaction(ctx, api.ReactionMutationInput{
		TargetType:     api.TargetTypeComment,
		TargetRef:      "cmt-999",
		ReactionKey:    api.Reaction100,
		ActorAccountID: "user-a",
		ActorUID:       2001,
		Now:            1700000004000,
	})
	if err != nil || !cRes.Changed || cRes.Summary.Counts["100"] != 1 || cRes.Summary.LikeCount != 0 {
		t.Fatalf("unexpected comment reaction: %+v err=%v", cRes, err)
	}
}

func TestCoinTippingTransactionsDailyGrantAndConcurrentRaces(t *testing.T) {
	vid := ResolvedVideo{
		VideoUUID:       "vid-coin-1",
		VideoID:         101,
		ShortCode:       "DK101",
		AuthorAccountID: "creator-1",
		AuthorUID:       1001,
		Published:       true,
	}
	accounts := stubAccounts{
		byID: map[string]AccountSummary{
			"creator-1": {AccountID: "creator-1", UID: 1001},
			"giver-1":   {AccountID: "giver-1", UID: 2001},
			"racer-1":   {AccountID: "racer-1", UID: 2002},
			"racer-2":   {AccountID: "racer-2", UID: 2003},
		},
		byUID: map[int64]AccountSummary{
			1001: {AccountID: "creator-1", UID: 1001},
			2001: {AccountID: "giver-1", UID: 2001},
			2002: {AccountID: "racer-1", UID: 2002},
			2003: {AccountID: "racer-2", UID: 2003},
		},
	}
	ctx, db, st := newTestStore(t, Dependencies{
		Videos:   stubVideos{"vid-coin-1": vid, "DK101": vid},
		Accounts: accounts,
	})

	// 1. Concurrent daily grant race on the same UTC date -> strictly 1 grant succeeds.
	day1 := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC).UnixMilli()
	var dailyGranted atomic.Int64
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := st.ClaimDailyGrant(ctx, "giver-1", 2001, day1)
			if err != nil {
				t.Errorf("ClaimDailyGrant error: %v", err)
				return
			}
			if res.Granted {
				dailyGranted.Add(1)
			}
		}()
	}
	wg.Wait()
	if dailyGranted.Load() != 1 {
		t.Fatalf("expected exactly 1 daily grant on same UTC day, got %d", dailyGranted.Load())
	}

	// Next UTC calendar day grants +1 again -> balance becomes 2.
	day2 := time.Date(2026, 12, 7, 0, 5, 0, 0, time.UTC).UnixMilli()
	g2, err := st.ClaimDailyGrant(ctx, "giver-1", 2001, day2)
	if err != nil || !g2.Granted || g2.Balance != 2 || g2.GrantDate != "2026-12-07" {
		t.Fatalf("unexpected day2 daily grant: %+v err=%v", g2, err)
	}

	// 2. Admin grant to creator-1 & verify self-coin rejection.
	admCreator, err := st.AdminGrantCoins(ctx, api.AdminGrantInput{
		TargetUID:      1001,
		Amount:         5,
		Reason:         "welcome bonus",
		AdminAccountID: "admin-1",
		Now:            day2 + 1000,
	})
	if err != nil || admCreator.Balance != 5 || admCreator.LedgerEntryID == "" {
		t.Fatalf("unexpected admin grant: %+v err=%v", admCreator, err)
	}
	if _, err := st.TipCoins(ctx, api.TipCoinsInput{
		TargetType:     api.TargetTypeVideo,
		TargetRef:      "DK101",
		Amount:         1,
		ActorAccountID: "creator-1",
		ActorUID:       1001,
		Now:            day2 + 2000,
	}); !errors.Is(err, api.ErrCannotCoinOwnWork) {
		t.Fatalf("expected ErrCannotCoinOwnWork, got %v", err)
	}

	// 3. giver-1 tips 1 coin twice -> reaches max 2 cap, creator earns +20 EXP and +2 revenue weight.
	t1, err := st.TipCoins(ctx, api.TipCoinsInput{
		TargetType:     api.TargetTypeVideo,
		TargetRef:      "DK101",
		Amount:         1,
		ActorAccountID: "giver-1",
		ActorUID:       2001,
		Now:            day2 + 3000,
	})
	if err != nil || t1.Balance != 1 || t1.TotalCoinsGiven != 1 || t1.CreatorExpAdded != 10 || t1.RevenueWeightAdded != 1 || t1.Summary.CoinCount != 1 {
		t.Fatalf("unexpected t1: %+v err=%v", t1, err)
	}
	t2, err := st.TipCoins(ctx, api.TipCoinsInput{
		TargetType:     api.TargetTypeVideo,
		TargetRef:      "vid-coin-1",
		Amount:         1,
		ActorAccountID: "giver-1",
		ActorUID:       2001,
		Now:            day2 + 4000,
	})
	if err != nil || t2.Balance != 0 || t2.TotalCoinsGiven != 2 || t2.Summary.CoinCount != 2 || t2.Summary.ViewerCoins != 2 {
		t.Fatalf("unexpected t2: %+v err=%v", t2, err)
	}
	// Third tip hits ErrCoinLimitReached (even with 0 balance).
	if _, err := st.TipCoins(ctx, api.TipCoinsInput{
		TargetType:     api.TargetTypeVideo,
		TargetRef:      "vid-coin-1",
		Amount:         1,
		ActorAccountID: "giver-1",
		ActorUID:       2001,
		Now:            day2 + 5000,
	}); !errors.Is(err, api.ErrCoinLimitReached) {
		t.Fatalf("expected ErrCoinLimitReached, got %v", err)
	}

	creatorWallet, err := st.GetWallet(ctx, "creator-1", 1001, day2+6000)
	if err != nil || creatorWallet.CreatorExp != 20 || creatorWallet.CreatorRevenueWeight != 2 || creatorWallet.Balance != 5 {
		t.Fatalf("unexpected creator wallet after tips: %+v err=%v", creatorWallet, err)
	}

	// 4. Overdraft race: racer-1 starts with balance=2 and fires 8 concurrent 1-coin tips across 8 targets.
	if _, err := st.AdminGrantCoins(ctx, api.AdminGrantInput{
		TargetUID:      2002,
		Amount:         2,
		Reason:         "overdraft race seed",
		AdminAccountID: "admin-1",
		Now:            day2 + 7000,
	}); err != nil {
		t.Fatal(err)
	}
	var overdraftOK, overdraftInsufficient atomic.Int64
	for i := range 8 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, err := st.TipCoins(ctx, api.TipCoinsInput{
				TargetType:     api.TargetTypePost,
				TargetRef:      fmt.Sprintf("post-overdraft-%d", idx),
				Amount:         1,
				ActorAccountID: "racer-1",
				ActorUID:       2002,
				Now:            day2 + 8000 + int64(idx),
			})
			switch {
			case err == nil:
				overdraftOK.Add(1)
			case errors.Is(err, api.ErrInsufficientCoins):
				overdraftInsufficient.Add(1)
			default:
				t.Errorf("unexpected overdraft race error: %v", err)
			}
		}(i)
	}
	wg.Wait()
	if overdraftOK.Load() != 2 || overdraftInsufficient.Load() != 6 {
		t.Fatalf("overdraft race violated invariant: ok=%d insufficient=%d", overdraftOK.Load(), overdraftInsufficient.Load())
	}
	wRacer1, err := st.GetWallet(ctx, "racer-1", 2002, day2+9000)
	if err != nil || wRacer1.Balance != 0 || wRacer1.TotalSpent != 2 {
		t.Fatalf("racer-1 wallet invariant broken: %+v err=%v", wRacer1, err)
	}

	// 5. Per-work cap bypass race: racer-2 starts with balance=10 and fires 8 concurrent 1-coin tips on the SAME work.
	if _, err := st.AdminGrantCoins(ctx, api.AdminGrantInput{
		TargetUID:      2003,
		Amount:         10,
		Reason:         "cap race seed",
		AdminAccountID: "admin-1",
		Now:            day2 + 10000,
	}); err != nil {
		t.Fatal(err)
	}
	var capOK, capRejected atomic.Int64
	for i := range 8 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, err := st.TipCoins(ctx, api.TipCoinsInput{
				TargetType:     api.TargetTypeVideo,
				TargetRef:      "vid-coin-1",
				Amount:         1,
				ActorAccountID: "racer-2",
				ActorUID:       2003,
				Now:            day2 + 11000 + int64(idx),
			})
			switch {
			case err == nil:
				capOK.Add(1)
			case errors.Is(err, api.ErrCoinLimitReached):
				capRejected.Add(1)
			default:
				t.Errorf("unexpected cap race error: %v", err)
			}
		}(i)
	}
	wg.Wait()
	if capOK.Load() != 2 || capRejected.Load() != 6 {
		t.Fatalf("cap race violated invariant: ok=%d capRejected=%d", capOK.Load(), capRejected.Load())
	}
	wRacer2, err := st.GetWallet(ctx, "racer-2", 2003, day2+12000)
	if err != nil || wRacer2.Balance != 8 || wRacer2.TotalSpent != 2 {
		t.Fatalf("racer-2 wallet invariant broken: %+v err=%v", wRacer2, err)
	}
	ledgerTipCount, err := db.Collection(colCoinLedger).CountDocuments(ctx, bson.M{"accountId": "racer-2", "kind": api.LedgerKindTipDebit})
	if err != nil || ledgerTipCount != 2 {
		t.Fatalf("expected exactly 2 tip_debit ledger entries for racer-2, got %d err=%v", ledgerTipCount, err)
	}
	creatorWallet, err = st.GetWallet(ctx, "creator-1", 1001, day2+13000)
	if err != nil || creatorWallet.CreatorExp != 40 || creatorWallet.CreatorRevenueWeight != 4 {
		t.Fatalf("expected creatorExp=40 revenueWeight=4, got %+v err=%v", creatorWallet, err)
	}
}

func TestIdempotentTripleComboAndAtomicity(t *testing.T) {
	vid := ResolvedVideo{
		VideoUUID:       "vid-triple-1",
		VideoID:         301,
		ShortCode:       "DK301",
		AuthorAccountID: "creator-1",
		AuthorUID:       1001,
		Published:       true,
	}
	fav := &stubFavoriter{favoriteID: 77}
	accounts := stubAccounts{
		byUID: map[int64]AccountSummary{
			2001: {AccountID: "fan-1", UID: 2001},
		},
	}
	ctx, _, st := newTestStore(t, Dependencies{
		Videos:    stubVideos{"DK301": vid, "vid-triple-1": vid},
		Accounts:  accounts,
		Favorites: fav,
	})

	// Insufficient coins -> triple fails cleanly AND rolls back like (zero partial state!).
	if _, err := st.Triple(ctx, api.TripleInput{
		TargetType:     api.TargetTypeVideo,
		TargetRef:      "DK301",
		Coins:          2,
		ActorAccountID: "fan-1",
		ActorUID:       2001,
		Now:            1700001000000,
	}); !errors.Is(err, api.ErrInsufficientCoins) {
		t.Fatalf("expected ErrInsufficientCoins when balance=0, got %v", err)
	}
	sumAfterAbort, err := st.GetSummary(ctx, api.TargetTypeVideo, "DK301", "fan-1")
	if err != nil || sumAfterAbort.LikeCount != 0 || sumAfterAbort.CoinCount != 0 || fav.calls != 0 {
		t.Fatalf("expected clean rollback on insufficient coins, got sum=%+v favCalls=%d err=%v", sumAfterAbort, fav.calls, err)
	}

	// Grant 5 coins to fan-1, then execute Triple with coins=2 TWICE.
	if _, err := st.AdminGrantCoins(ctx, api.AdminGrantInput{
		TargetUID:      2001,
		Amount:         5,
		Reason:         "triple seed",
		AdminAccountID: "admin-1",
		Now:            1700001001000,
	}); err != nil {
		t.Fatal(err)
	}

	first, err := st.Triple(ctx, api.TripleInput{
		TargetType:     api.TargetTypeVideo,
		TargetRef:      "DK301",
		Coins:          2,
		ActorAccountID: "fan-1",
		ActorUID:       2001,
		Now:            1700001002000,
	})
	if err != nil {
		t.Fatalf("first Triple failed: %v", err)
	}
	if !first.Liked || !first.LikeAdded || !first.Coined || first.CoinsAdded != 2 || first.TotalCoinsGiven != 2 || first.Balance != 3 || !first.Favorited || first.FavoriteID != 77 || !first.FavoriteAdded {
		t.Fatalf("unexpected first Triple result: %+v", first)
	}
	if first.Summary.LikeCount != 1 || first.Summary.CoinCount != 2 || first.Summary.ViewerCoins != 2 || !first.Summary.ViewerLiked {
		t.Fatalf("unexpected first Triple summary: %+v", first.Summary)
	}

	// Second identical Triple call: idempotent with ZERO double-debit and ZERO double-like!
	second, err := st.Triple(ctx, api.TripleInput{
		TargetType:     api.TargetTypeVideo,
		TargetRef:      "vid-triple-1",
		Coins:          2,
		ActorAccountID: "fan-1",
		ActorUID:       2001,
		Now:            1700001003000,
	})
	if err != nil {
		t.Fatalf("second Triple failed: %v", err)
	}
	if !second.Liked || second.LikeAdded || !second.Coined || second.CoinsAdded != 0 || second.TotalCoinsGiven != 2 || second.Balance != 3 || !second.Favorited || second.FavoriteID != 77 || second.FavoriteAdded {
		t.Fatalf("unexpected second idempotent Triple result: %+v", second)
	}
	if second.Summary.LikeCount != 1 || second.Summary.CoinCount != 2 {
		t.Fatalf("double mutation detected on repeated Triple: %+v", second.Summary)
	}

	// Author calling Triple on own work likes & favorites without coining or failing.
	ownTriple, err := st.Triple(ctx, api.TripleInput{
		TargetType:     api.TargetTypeVideo,
		TargetRef:      "DK301",
		Coins:          1,
		ActorAccountID: "creator-1",
		ActorUID:       1001,
		Now:            1700001004000,
	})
	if err != nil {
		t.Fatalf("author Triple failed: %v", err)
	}
	if !ownTriple.Liked || !ownTriple.LikeAdded || ownTriple.Coined || ownTriple.CoinsAdded != 0 || !ownTriple.Favorited || !ownTriple.FavoriteAdded {
		t.Fatalf("unexpected author Triple result: %+v", ownTriple)
	}
}

func TestPrivacyGuardedHistoryHydrationExportAndCleanup(t *testing.T) {
	privacy := &stubPrivacy{}
	accounts := stubAccounts{
		byID: map[string]AccountSummary{
			"owner-1":    {AccountID: "owner-1", UID: 5001},
			"creator-1":  {AccountID: "creator-1", UID: 1001},
			"follower-1": {AccountID: "follower-1", UID: 5002},
			"stranger-1": {AccountID: "stranger-1", UID: 5003},
			"blocked-1":  {AccountID: "blocked-1", UID: 5004},
		},
		byUID: map[int64]AccountSummary{
			5001: {AccountID: "owner-1", UID: 5001},
			1001: {AccountID: "creator-1", UID: 1001},
			5002: {AccountID: "follower-1", UID: 5002},
			5003: {AccountID: "stranger-1", UID: 5003},
			5004: {AccountID: "blocked-1", UID: 5004},
		},
	}
	works := stubWorks{
		"video:v-1":   {Kind: "video", ID: "v-1", Title: "Video One", AuthorAccountID: "creator-1", AuthorUID: 1001},
		"article:a-1": {Kind: "article", ID: "a-1", Title: "Deep Article", AuthorAccountID: "creator-1", AuthorUID: 1001},
		"moment:m-1":  {Kind: "moment", ID: "m-1", Title: "Daily Moment", AuthorAccountID: "creator-1", AuthorUID: 1001},
	}
	ctx, db, st := newTestStore(t, Dependencies{
		Works:     works,
		Accounts:  accounts,
		Privacy:   privacy,
		Following: stubFollowing{{"follower-1", "owner-1"}: true},
		Blocking:  stubBlocking{{"blocked-1", "owner-1"}: {false, true}},
	})

	// Seed owner-1 with 10 coins, 3 likes (video/article/moment), 1 non-like emoji, and 2 coin tips.
	if _, err := st.AdminGrantCoins(ctx, api.AdminGrantInput{
		TargetUID:      5001,
		Amount:         10,
		Reason:         "history test",
		AdminAccountID: "admin-1",
		Now:            1700002000000,
	}); err != nil {
		t.Fatal(err)
	}
	for i, target := range [][2]string{{"video", "v-1"}, {"article", "a-1"}, {"moment", "m-1"}} {
		if _, err := st.AddReaction(ctx, api.ReactionMutationInput{
			TargetType:     target[0],
			TargetRef:      target[1],
			ReactionKey:    api.ReactionLike,
			ActorAccountID: "owner-1",
			ActorUID:       5001,
			Now:            1700002001000 + int64(i)*1000,
		}); err != nil {
			t.Fatal(err)
		}
	}
	// Non-like emoji must NOT appear in Liked Works list.
	if _, err := st.AddReaction(ctx, api.ReactionMutationInput{
		TargetType:     api.TargetTypeVideo,
		TargetRef:      "v-1",
		ReactionKey:    api.ReactionFire,
		ActorAccountID: "owner-1",
		ActorUID:       5001,
		Now:            1700002005000,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.TipCoins(ctx, api.TipCoinsInput{
		TargetType:     api.TargetTypeVideo,
		TargetRef:      "v-1",
		Amount:         2,
		ActorAccountID: "owner-1",
		ActorUID:       5001,
		Now:            1700002006000,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.TipCoins(ctx, api.TipCoinsInput{
		TargetType:     api.TargetTypeArticle,
		TargetRef:      "a-1",
		Amount:         1,
		ActorAccountID: "owner-1",
		ActorUID:       5001,
		Now:            1700002007000,
	}); err != nil {
		t.Fatal(err)
	}

	// Paginated MyLikes & hydration + targetType filter.
	page1, total, err := st.ListMyLikes(ctx, api.SelfHistoryQuery{AccountID: "owner-1", Page: 1, PageSize: 2})
	if err != nil || total != 3 || len(page1) != 2 || page1[0].TargetID != "m-1" || page1[0].Work == nil || page1[0].Work.Title != "Daily Moment" {
		t.Fatalf("unexpected MyLikes page1: rows=%+v total=%d err=%v", page1, total, err)
	}
	filtered, fTotal, err := st.ListMyLikes(ctx, api.SelfHistoryQuery{AccountID: "owner-1", TargetType: "article", Page: 1, PageSize: 10})
	if err != nil || fTotal != 1 || len(filtered) != 1 || filtered[0].Work == nil || filtered[0].Work.Title != "Deep Article" {
		t.Fatalf("unexpected filtered MyLikes: rows=%+v total=%d err=%v", filtered, fTotal, err)
	}

	// MyCoinHistory sorted by lastCoinedAt desc with hydrated work summaries.
	coinHist, cTotal, err := st.ListMyCoinHistory(ctx, api.SelfHistoryQuery{AccountID: "owner-1", Page: 1, PageSize: 10})
	if err != nil || cTotal != 2 || len(coinHist) != 2 || coinHist[0].TargetID != "a-1" || coinHist[0].Amount != 1 || coinHist[1].TargetID != "v-1" || coinHist[1].Amount != 2 || coinHist[1].Work == nil || coinHist[1].Work.Title != "Video One" {
		t.Fatalf("unexpected MyCoinHistory: rows=%+v total=%d err=%v", coinHist, cTotal, err)
	}

	// Privacy default (absent settings -> public): stranger allowed, blocked user denied.
	if rows, tot, err := st.ListUserLikes(ctx, api.PublicHistoryQuery{TargetUID: 5001, ViewerAccountID: "stranger-1", Page: 1, PageSize: 10}); err != nil || tot != 3 || len(rows) != 3 {
		t.Fatalf("expected public default likes visible to stranger, got len=%d tot=%d err=%v", len(rows), tot, err)
	}
	if _, _, err := st.ListUserLikes(ctx, api.PublicHistoryQuery{TargetUID: 5001, ViewerAccountID: "blocked-1", Page: 1, PageSize: 10}); !errors.Is(err, api.ErrPrivacyRestricted) {
		t.Fatalf("expected blocked viewer denied on public likes, got %v", err)
	}

	// Privacy: likes=followers, coins=private.
	privacy.set("owner-1",
		struct{ Key, Visibility string }{Key: "likes", Visibility: "followers"},
		struct{ Key, Visibility string }{Key: "coins", Visibility: "private"},
	)
	if _, _, err := st.ListUserLikes(ctx, api.PublicHistoryQuery{TargetUID: 5001, ViewerAccountID: "stranger-1", Page: 1, PageSize: 10}); !errors.Is(err, api.ErrPrivacyRestricted) {
		t.Fatalf("expected stranger denied when likes=followers, got %v", err)
	}
	if rows, tot, err := st.ListUserLikes(ctx, api.PublicHistoryQuery{TargetUID: 5001, ViewerAccountID: "follower-1", Page: 1, PageSize: 10}); err != nil || tot != 3 || len(rows) != 3 {
		t.Fatalf("expected follower allowed when likes=followers, got len=%d tot=%d err=%v", len(rows), tot, err)
	}
	if _, _, err := st.ListUserCoinHistory(ctx, api.PublicHistoryQuery{TargetUID: 5001, ViewerAccountID: "follower-1", Page: 1, PageSize: 10}); !errors.Is(err, api.ErrPrivacyRestricted) {
		t.Fatalf("expected follower denied when coins=private, got %v", err)
	}
	if rows, tot, err := st.ListUserCoinHistory(ctx, api.PublicHistoryQuery{TargetUID: 5001, ViewerAccountID: "owner-1", Page: 1, PageSize: 10}); err != nil || tot != 2 || len(rows) != 2 {
		t.Fatalf("expected owner self always allowed when coins=private, got len=%d tot=%d err=%v", len(rows), tot, err)
	}

	// Data Export captures wallet, 4 reactions, 2 coin gifts, and 3 ledger rows (1 admin grant + 2 tips).
	rawExport, err := st.ExportAccountData(ctx, "owner-1")
	if err != nil {
		t.Fatalf("ExportAccountData failed: %v", err)
	}
	var exported exportedAccountPayload
	if err := json.Unmarshal(rawExport, &exported); err != nil {
		t.Fatalf("unmarshal export failed: %v", err)
	}
	if exported.Wallet == nil || exported.Wallet.Balance != 7 || len(exported.Reactions) != 4 || len(exported.CoinGifts) != 2 || len(exported.CoinLedger) != 3 {
		t.Fatalf("unexpected exported payload: %+v", exported)
	}

	// Account Anonymization removes owner-1's reactions (decrementing counts), wallet, gifts, and ledger,
	// while preserving v-1's coinCount and creator-1's earned creatorExp!
	if err := st.AnonymizeAccount(ctx, "owner-1"); err != nil {
		t.Fatalf("AnonymizeAccount failed: %v", err)
	}
	sumV1, err := st.GetSummary(ctx, api.TargetTypeVideo, "v-1", "")
	if err != nil || sumV1.LikeCount != 0 || sumV1.TotalReactions != 0 || sumV1.CoinCount != 2 {
		t.Fatalf("expected v-1 reactions decremented to 0 and coinCount=2 preserved, got %+v err=%v", sumV1, err)
	}
	creatorWallet, err := st.GetWallet(ctx, "creator-1", 1001, 1700002010000)
	if err != nil || creatorWallet.CreatorExp != 30 || creatorWallet.CreatorRevenueWeight != 3 {
		t.Fatalf("expected creator-1 earned metrics preserved after giver anonymization, got %+v err=%v", creatorWallet, err)
	}
	for _, colName := range []string{colReactions, colCoinGifts, colCoinLedger} {
		cnt, err := db.Collection(colName).CountDocuments(ctx, bson.M{"accountId": "owner-1"})
		if err != nil || cnt != 0 {
			t.Fatalf("expected 0 docs in %s for anonymized owner-1, got %d err=%v", colName, cnt, err)
		}
	}
	wCount, err := db.Collection(colCoinWallets).CountDocuments(ctx, bson.M{"_id": "owner-1"})
	if err != nil || wCount != 0 {
		t.Fatalf("expected wallet deleted for anonymized owner-1, got %d err=%v", wCount, err)
	}
}
