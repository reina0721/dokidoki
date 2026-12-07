package store

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/badges/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type fakeNamespace struct {
	mu      sync.Mutex
	entries map[string]hotcache.Entry
	deletes int
	sets    int
}

func newFakeNamespace() *fakeNamespace {
	return &fakeNamespace{entries: map[string]hotcache.Entry{}}
}

func (n *fakeNamespace) Get(_ context.Context, key string) (any, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	e, ok := n.entries[key]
	return e.Value, ok
}

func (n *fakeNamespace) Set(_ context.Context, key string, entry hotcache.Entry) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.sets++
	n.entries[key] = entry
}

func (n *fakeNamespace) Delete(key string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.deletes++
	delete(n.entries, key)
}

func (n *fakeNamespace) Purge() {
	n.mu.Lock()
	defer n.mu.Unlock()
	clear(n.entries)
}

func (n *fakeNamespace) GetOrLoad(ctx context.Context, key string, load func(context.Context) (hotcache.Entry, error)) (any, error) {
	if v, ok := n.Get(ctx, key); ok {
		return v, nil
	}
	e, err := load(ctx)
	if err != nil {
		return nil, err
	}
	if e.TTL >= 0 {
		n.Set(ctx, key, e)
	}
	return e.Value, nil
}

type fakeCacheFactory struct {
	ns   *fakeNamespace
	spec hotcache.Spec
}

func (f *fakeCacheFactory) Namespace(spec hotcache.Spec) (hotcache.Namespace, error) {
	f.spec = spec
	return f.ns, nil
}

type mongoTransactor struct {
	client *mongo.Client
}

func (t mongoTransactor) Within(ctx context.Context, fn func(context.Context) error) error {
	session, err := t.client.StartSession()
	if err != nil {
		return err
	}
	defer session.EndSession(ctx)
	_, err = session.WithTransaction(ctx, func(txCtx context.Context) (any, error) {
		return nil, fn(txCtx)
	})
	return err
}

func TestBadgesStoreLifecycleCacheExpiryAndCleanup(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	conn := docconn.New(func() *mongo.Database { return db })
	if err := Preparation().Ensure(ctx, conn); err != nil {
		t.Fatalf("prepare badges indexes: %v", err)
	}

	clk := &fakeClock{now: time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)}
	ns := newFakeNamespace()
	factory := &fakeCacheFactory{ns: ns}
	s, err := New(conn, mongoTransactor{client: db.Client()}, factory, clk)
	if err != nil {
		t.Fatalf("New store: %v", err)
	}
	if factory.spec.Name != "badges-summary" || factory.spec.MaxEntries != 8192 || factory.spec.DefaultTTL != 60*time.Second {
		t.Fatalf("unexpected hotcache spec: %+v", factory.spec)
	}

	// 1. Submit application & reject duplicate pending application.
	app1, err := s.SubmitApplication(ctx, api.SubmitApplicationInput{
		AccountID:         "acct-1",
		UID:               1001,
		Tier:              api.TierCreatorYellow,
		Title:             "Verified Animator",
		Category:          "animation",
		EvidenceNote:      "Official portfolio and channel link",
		EvidenceAssetKeys: []string{"evidence/a.png"},
	})
	if err != nil {
		t.Fatalf("SubmitApplication: %v", err)
	}
	if app1.Status != api.StatusPending || app1.ApplicationID == "" {
		t.Fatalf("unexpected application: %+v", app1)
	}
	if _, err := s.SubmitApplication(ctx, api.SubmitApplicationInput{
		AccountID:    "acct-1",
		UID:          1001,
		Tier:         api.TierDomainExpert,
		Title:        "Duplicate",
		EvidenceNote: "Should fail",
	}); !errors.Is(err, api.ErrPendingApplicationExists) {
		t.Fatalf("expected ErrPendingApplicationExists, got %v", err)
	}

	// 2. Seed negative L1 cache before approval, then verify transactional approval invalidates it.
	beforeMap, err := s.BatchByAccountIDs(ctx, []string{"acct-1"})
	if err != nil || len(beforeMap) != 0 {
		t.Fatalf("expected empty badges before approval, got %v err=%v", beforeMap, err)
	}
	exp := clk.Now().Add(20 * time.Second).UnixMilli()
	approvedApp, verif, err := s.ApproveApplication(ctx, app1.ApplicationID, api.ReviewDecisionInput{
		ReviewerAccountID: "admin-1",
		ReviewNote:        "Portfolio verified",
		ExpiresAt:         exp,
	})
	if err != nil {
		t.Fatalf("ApproveApplication: %v", err)
	}
	if approvedApp.Status != api.StatusApproved || verif.Tier != api.TierCreatorYellow || verif.ExpiresAt != exp {
		t.Fatalf("unexpected approval result: app=%+v verif=%+v", approvedApp, verif)
	}
	// Duplicate approve must fail with ErrApplicationNotPending.
	if _, _, err := s.ApproveApplication(ctx, app1.ApplicationID, api.ReviewDecisionInput{ReviewerAccountID: "admin-1"}); !errors.Is(err, api.ErrApplicationNotPending) {
		t.Fatalf("expected ErrApplicationNotPending on re-approve, got %v", err)
	}

	// 3. BatchByAccountIDs sees approved badge immediately and caps TTL to expiresAt.
	afterMap, err := s.BatchByAccountIDs(ctx, []string{"acct-1"})
	if err != nil || len(afterMap) != 1 || afterMap["acct-1"].Title != "Verified Animator" {
		t.Fatalf("expected active badge after approval, got %+v err=%v", afterMap, err)
	}
	if gotEntry, ok := ns.entries["acct-1"]; !ok || gotEntry.TTL > 20*time.Second || gotEntry.TTL <= 0 {
		t.Fatalf("expected capped TTL <= 20s, got %+v", gotEntry)
	}

	// 4. Advance clock past expiry: BatchByAccountIDs and GetMe must filter out expired badge even if cached.
	clk.Advance(25 * time.Second)
	expiredMap, err := s.BatchByAccountIDs(ctx, []string{"acct-1"})
	if err != nil || len(expiredMap) != 0 {
		t.Fatalf("expected expired badge filtered out, got %+v err=%v", expiredMap, err)
	}
	activeMe, myApps, err := s.GetMe(ctx, "acct-1")
	if err != nil || activeMe != nil || len(myApps) != 1 {
		t.Fatalf("expected nil active badge and 1 app after expiry, got active=%+v apps=%d err=%v", activeMe, len(myApps), err)
	}

	// 5. Reject workflow & pagination by status.
	app2, err := s.SubmitApplication(ctx, api.SubmitApplicationInput{
		AccountID:    "acct-2",
		UID:          1002,
		Tier:         api.TierOrganizationBlue,
		Title:        "Studio Official",
		Category:     "studio",
		EvidenceNote: "Business license",
	})
	if err != nil {
		t.Fatalf("SubmitApplication acct-2: %v", err)
	}
	pendingList, pendingTotal, err := s.ListApplications(ctx, api.ListApplicationsQuery{Status: api.StatusPending, Page: 1, PageSize: 10})
	if err != nil || pendingTotal != 1 || len(pendingList) != 1 || pendingList[0].ApplicationID != app2.ApplicationID {
		t.Fatalf("unexpected pending list: total=%d rows=%+v err=%v", pendingTotal, pendingList, err)
	}
	rejected, err := s.RejectApplication(ctx, app2.ApplicationID, api.ReviewDecisionInput{
		ReviewerAccountID: "admin-1",
		ReviewNote:        "Incomplete document",
	})
	if err != nil || rejected.Status != api.StatusRejected {
		t.Fatalf("RejectApplication: %+v err=%v", rejected, err)
	}

	// 6. Direct Grant, Export, AnonymizeAccount, and Revoke with cache invalidation.
	granted, err := s.Grant(ctx, api.GrantInput{
		AccountID: "acct-2",
		UID:       1002,
		Tier:      api.TierDomainExpert,
		Title:     "Audio Engineer",
		Category:  "music",
		GrantedBy: "admin-1",
	})
	if err != nil || granted.Tier != api.TierDomainExpert {
		t.Fatalf("Grant: %+v err=%v", granted, err)
	}
	got2, err := s.BatchByAccountIDs(ctx, []string{"acct-2"})
	if err != nil || got2["acct-2"].Title != "Audio Engineer" {
		t.Fatalf("BatchByAccountIDs after Grant: %+v err=%v", got2, err)
	}
	exported, err := s.ExportAccountData(ctx, "acct-2")
	if err != nil {
		t.Fatalf("ExportAccountData: %v", err)
	}
	var exportedObj map[string]any
	if err := json.Unmarshal(exported, &exportedObj); err != nil || exportedObj["activeVerification"] == nil {
		t.Fatalf("unexpected export payload: %s err=%v", string(exported), err)
	}

	if err := s.AnonymizeAccount(ctx, "acct-2"); err != nil {
		t.Fatalf("AnonymizeAccount: %v", err)
	}
	got2AfterAnon, err := s.BatchByAccountIDs(ctx, []string{"acct-2"})
	if err != nil || len(got2AfterAnon) != 0 {
		t.Fatalf("expected badge removed after anonymize, got %+v err=%v", got2AfterAnon, err)
	}

	// Grant again and test Revoke.
	if _, err := s.Grant(ctx, api.GrantInput{
		AccountID: "acct-2",
		UID:       1002,
		Tier:      api.TierOrganizationBlue,
		Title:     "Temp Org",
		GrantedBy: "admin-1",
	}); err != nil {
		t.Fatalf("re-Grant: %v", err)
	}
	if _, err := s.BatchByAccountIDs(ctx, []string{"acct-2"}); err != nil {
		t.Fatalf("warm cache: %v", err)
	}
	revoked, err := s.Revoke(ctx, "acct-2")
	if err != nil || !revoked {
		t.Fatalf("expected Revoke=true, got %v err=%v", revoked, err)
	}
	revokedAgain, err := s.Revoke(ctx, "acct-2")
	if err != nil || revokedAgain {
		t.Fatalf("expected second Revoke=false, got %v err=%v", revokedAgain, err)
	}
	got2AfterRevoke, err := s.BatchByAccountIDs(ctx, []string{"acct-2"})
	if err != nil || len(got2AfterRevoke) != 0 {
		t.Fatalf("expected empty after Revoke, got %+v err=%v", got2AfterRevoke, err)
	}
}
