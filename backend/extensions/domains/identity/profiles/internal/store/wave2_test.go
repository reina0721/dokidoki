package store

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/extlink"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type fixedClock struct{ t time.Time }

func (c *fixedClock) Now() time.Time { return c.t }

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

type fakeAttachRecord struct{ owner, purpose, entity, slot, name string }
type fakeRefs struct{ calls []fakeAttachRecord }

func (f *fakeRefs) Attach(_ context.Context, owner, purpose, entity, slot, name string) error {
	f.calls = append(f.calls, fakeAttachRecord{owner, purpose, entity, slot, name})
	return nil
}

type passthroughTx struct{}

func (passthroughTx) Within(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

type fakeWorkLookup struct {
	works map[string]content.WorkSummary
	hide  map[string]bool
}

func (f fakeWorkLookup) ResolveWork(_ context.Context, viewer, kind, id string) (content.WorkSummary, bool, error) {
	key := kind + ":" + id
	if f.hide[viewer+":"+key] {
		return content.WorkSummary{}, false, nil
	}
	w, ok := f.works[key]
	return w, ok, nil
}

type fakeBadges map[string]BadgeSummary

func (f fakeBadges) BatchByAccountIDs(_ context.Context, ids []string) (map[string]BadgeSummary, error) {
	out := map[string]BadgeSummary{}
	for _, id := range ids {
		if b, ok := f[id]; ok {
			out[id] = b
		}
	}
	return out, nil
}

type fakeDecorations map[string]EquippedDecorations

func (f fakeDecorations) BatchEquippedByAccountIDs(_ context.Context, ids []string) (map[string]EquippedDecorations, error) {
	out := map[string]EquippedDecorations{}
	for _, id := range ids {
		if d, ok := f[id]; ok {
			out[id] = d
		}
	}
	return out, nil
}

type fakeLifecycle map[string]AccountLifecycle

func (f fakeLifecycle) GetLifecycle(_ context.Context, id string) (AccountLifecycle, bool, error) {
	v, ok := f[id]
	return v, ok, nil
}

type fakeBatchFollow struct{ targets []string }

func (f *fakeBatchFollow) BatchFollow(_ context.Context, _ string, _ int64, targets []string) (int, error) {
	f.targets = append(f.targets, targets...)
	return len(targets), nil
}

type fakeInvalidator struct{ calls []string }

func (f *fakeInvalidator) InvalidateCard(id string, _ int64) { f.calls = append(f.calls, id) }

type fakeBlock map[string]bool

func (f fakeBlock) BlockRelations(_ context.Context, actor, target string, _ int64) (bool, bool, bool, error) {
	return f[actor+"->"+target], f[target+"->"+actor], false, nil
}

type fakeDNS map[string][]string

func (f fakeDNS) LookupTXT(_ context.Context, name string) ([]string, error) {
	if recs, ok := f[name]; ok {
		return recs, nil
	}
	return nil, errors.New("nxdomain")
}

func TestProfilesWave2StoreEndToEnd(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	conn := mongoadapters.ForDatabase(db).Connection()
	if err := Ensure(docconn.Adapters{})(ctx, db); err != nil {
		t.Fatalf("Ensure: %v", err)
	}

	clk := &fixedClock{t: time.UnixMilli(1700000000000).UTC()}
	refs := &fakeRefs{}
	bf := &fakeBatchFollow{}
	inv := &fakeInvalidator{}

	accts := fakeAccounts{
		"acct-1": {AccountID: "acct-1", UID: 101, Email: "alice@example.test", Roles: []string{"user"}},
		"acct-2": {AccountID: "acct-2", UID: 102, Email: "bob@example.test", Roles: []string{"user"}},
		"acct-3": {AccountID: "acct-3", UID: 103, Email: "carol@example.test", Roles: []string{"user"}},
	}
	works := fakeWorkLookup{
		works: map[string]content.WorkSummary{
			"video:v1":   {Kind: "video", ID: "v1", Title: "My Video", AuthorAccountID: "acct-1", AuthorUID: 101},
			"moment:m1":  {Kind: "moment", ID: "m1", Title: "Private Moment", AuthorAccountID: "acct-1", AuthorUID: 101},
			"article:a2": {Kind: "article", ID: "a2", Title: "Bob Article", AuthorAccountID: "acct-2", AuthorUID: 102},
		},
		hide: map[string]bool{
			"acct-2:moment:m1": true,
		},
	}

	p := &Profiles{
		Database:    conn,
		Clock:       clk,
		References:  refs,
		Tx:          passthroughTx{},
		Accounts:    accts,
		Blocking:    fakeBlock{"acct-3->acct-1": true},
		Cards:       inv,
		Works:       works,
		Badges:      fakeBadges{"acct-1": {Tier: "gold", Title: "Verified Creator", Category: "creator"}},
		Decorations: fakeDecorations{"acct-1": {AvatarFrame: "frame-star", SpaceBg: "bg-night"}},
		Lifecycle:   fakeLifecycle{"acct-1": {State: "memorialized", MemorializedAt: 1699999000000, MemorialCommentPolicy: "closed"}},
		BatchFollow: bf,
	}

	// 1. UpdateProfile: case-insensitive usernameLowerCase + bannerCrop + transactional avatar & banner attach
	uAlice := "Alice"
	avatar := "avatar-1"
	banner := "banner-1"
	saved, err := p.UpdateProfile(ctx, "acct-1", 101, api.ProfilePatch{
		Username:    &uAlice,
		Avatar:      &avatar,
		BannerImage: &banner,
		BannerCrop:  &api.BannerCrop{FocusX: 0.5, FocusY: 0.25, Zoom: 1.5},
		EditedAt:    clk.Now().UnixMilli(),
	})
	if err != nil || saved.BannerCrop == nil || saved.BannerCrop.Zoom != 1.5 {
		t.Fatalf("UpdateProfile: %+v err=%v", saved, err)
	}
	if len(refs.calls) != 2 || refs.calls[1].purpose != "profile-banner" || refs.calls[1].slot != "banner" || refs.calls[1].owner != "acct-1" {
		t.Fatalf("expected transactional avatar + profile-banner attach, got %+v", refs.calls)
	}

	// Case-insensitive duplicate rejection via partial unique usernameLowerCase index
	uDup := "aLiCe"
	if _, err := p.UpdateProfile(ctx, "acct-2", 102, api.ProfilePatch{Username: &uDup, EditedAt: clk.Now().UnixMilli()}); !errors.Is(err, api.ErrUsernameTaken) {
		t.Fatalf("expected ErrUsernameTaken on case-variant duplicate, got %v", err)
	}

	// Insert a legacy doc lacking usernameLowerCase to verify fallback resolution.
	if _, err := db.Collection("user-infos").InsertOne(ctx, bson.M{
		"UUID":     "acct-2",
		"uid":      int64(102),
		"username": "LegacyBob",
	}); err != nil {
		t.Fatal(err)
	}
	names := Names{Database: conn}
	if avail, err := names.NameAvailable(ctx, "ALICE", ""); err != nil || avail {
		t.Fatalf("NameAvailable(ALICE): avail=%v err=%v", avail, err)
	}
	if avail, err := names.NameAvailable(ctx, "legacybob", ""); err != nil || avail {
		t.Fatalf("NameAvailable(legacybob): avail=%v err=%v", avail, err)
	}
	match, ok, err := names.ResolveByUsername(ctx, "alice")
	if err != nil || !ok || match.AccountID != "acct-1" || match.UID != 101 {
		t.Fatalf("ResolveByUsername(alice): %+v ok=%v err=%v", match, ok, err)
	}
	batch, err := names.BatchByUsernames(ctx, []string{"ALICE", "LEGACYBOB", "missing"})
	if err != nil || len(batch) != 2 || batch["alice"].AccountID != "acct-1" || batch["legacybob"].AccountID != "acct-2" {
		t.Fatalf("BatchByUsernames: %+v err=%v", batch, err)
	}

	// AssetReader emits BOTH avatar and banner uses.
	var uses []media.Use
	if err := (AssetReader{Database: conn}).AssetUses(ctx, 10, func(page media.Page) error {
		uses = append(uses, page.Uses...)
		return nil
	}); err != nil {
		t.Fatalf("AssetUses: %v", err)
	}
	if len(uses) != 2 || uses[0].Slot != "avatar" || uses[1].Slot != "banner" {
		t.Fatalf("expected avatar + banner asset uses, got %+v", uses)
	}

	// 2. Cold-start onboarding
	onb, err := p.CompleteOnboarding(ctx, "acct-1", 101, []int64{10, 20}, []int64{102}, clk.Now().UnixMilli())
	if err != nil || !onb.OnboardingCompleted || onb.FollowedCount != 1 || len(bf.targets) != 1 || bf.targets[0] != "acct-2" {
		t.Fatalf("CompleteOnboarding: %+v targets=%v err=%v", onb, bf.targets, err)
	}
	recs, err := p.GetOnboardingRecommendations(ctx, "acct-1")
	if err != nil || !recs.OnboardingCompleted || len(recs.Creators) == 0 || recs.Creators[0].AccountID != "acct-2" {
		t.Fatalf("GetOnboardingRecommendations: %+v err=%v", recs, err)
	}

	// 3. Pinned works ownership check & viewer-filtered hydration
	if _, err := p.SetPinnedWorks(ctx, "acct-1", 101, []api.FeaturedWorkRef{{Kind: "article", TargetID: "a2"}}, clk.Now().UnixMilli()); !errors.Is(err, api.ErrWorkNotOwned) {
		t.Fatalf("expected ErrWorkNotOwned for bob's article, got %v", err)
	}
	if _, err := p.SetPinnedWorks(ctx, "acct-1", 101, []api.FeaturedWorkRef{{Kind: "video", TargetID: "missing"}}, clk.Now().UnixMilli()); !errors.Is(err, api.ErrWorkNotFound) {
		t.Fatalf("expected ErrWorkNotFound, got %v", err)
	}
	pinned, err := p.SetPinnedWorks(ctx, "acct-1", 101, []api.FeaturedWorkRef{
		{Kind: "video", TargetID: "v1"},
		{Kind: "moment", TargetID: "m1"},
	}, clk.Now().UnixMilli())
	if err != nil || len(pinned) != 2 {
		t.Fatalf("SetPinnedWorks: %+v err=%v", pinned, err)
	}

	// 4. External links & DNS TXT verification
	links, err := p.PutExternalLinks(ctx, "acct-1", 101, []api.ExternalLinkInput{
		{Label: "Blog", URL: "https://alice.example", VerifyMethod: extlink.MethodDNSTXT},
	}, clk.Now().UnixMilli())
	if err != nil || len(links) != 1 || links[0].VerifyToken == "" || links[0].Status != extlink.StatusUnverified {
		t.Fatalf("PutExternalLinks: %+v err=%v", links, err)
	}
	verified, err := p.VerifyExternalLinkByJob(ctx, extlink.Verifier{
		Resolver: fakeDNS{"_dokidoki-verify.alice.example": {"dokidoki-verify=" + links[0].VerifyToken}},
	}, "acct-1", links[0].LinkID, extlink.MethodDNSTXT)
	if err != nil || verified.Status != extlink.StatusVerified || verified.VerifiedAt == 0 {
		t.Fatalf("VerifyExternalLinkByJob: %+v err=%v", verified, err)
	}

	// 5. IP region throttled projection
	if err := p.TouchActiveRegion(ctx, "acct-1", "JP", "Tokyo", clk.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	// Same region 5 minutes later should be throttled (updatedAt stays original).
	t1 := clk.Now().UnixMilli()
	if err := p.TouchActiveRegion(ctx, "acct-1", "JP", "Tokyo", t1+int64(5*time.Minute/time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	var doc profileDoc
	if err := db.Collection("user-infos").FindOne(ctx, bson.M{"UUID": "acct-1"}).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	if doc.LastActiveIPRegion == nil || doc.LastActiveIPRegion.UpdatedAt != t1 {
		t.Fatalf("expected 15m throttle to skip redundant write: %+v", doc.LastActiveIPRegion)
	}
	// Region change writes immediately.
	t2 := t1 + int64(5*time.Minute/time.Millisecond)
	if err := p.TouchActiveRegion(ctx, "acct-1", "JP", "Osaka", t2); err != nil {
		t.Fatal(err)
	}
	if err := db.Collection("user-infos").FindOne(ctx, bson.M{"UUID": "acct-1"}).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	if doc.LastActiveIPRegion.RegionName != "Osaka" || doc.LastActiveIPRegion.UpdatedAt != t2 {
		t.Fatalf("expected region change to update immediately: %+v", doc.LastActiveIPRegion)
	}

	// 6. Online status, timed mood, cache TTL clamping, and mood expiry sweep
	if _, err := p.SetOnlineStatus(ctx, "acct-1", 101, api.OnlineStatus{Code: "invisible"}, clk.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	moodExpiry := clk.Now().Add(20 * time.Second).UnixMilli()
	if _, err := p.SetMood(ctx, "acct-1", 101, api.Mood{Text: "Drawing", Emoji: "✨", ExpiresAt: moodExpiry}, clk.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	sf := &SenderFacts{Database: conn, Clock: clk}
	if ttl := sf.cardTTL(&moodDoc{Text: "Drawing", ExpiresAt: moodExpiry}); ttl != 20*time.Second {
		t.Fatalf("expected cardTTL clamped to 20s, got %v", ttl)
	}

	// 7. Partial privacy update never clobbers unspecified privacy fields!
	if _, err := p.UpdateSettings(ctx, "acct-1", 101, map[string]any{
		"privacy.following":              "followers",
		"privacy.timelineRange":          "6m",
		"privacy.allowDirectMessage":     "mutual",
		"privacy.disallowSearchIndexing": true,
	}, clk.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	afterPartial, err := p.UpdateSettings(ctx, "acct-1", 101, map[string]any{
		"privacy.disallowAICrawling": true,
	}, clk.Now().UnixMilli()+1000)
	if err != nil {
		t.Fatal(err)
	}
	if afterPartial.Privacy.Following != "followers" || afterPartial.Privacy.TimelineRange != "6m" ||
		afterPartial.Privacy.AllowDirectMessage != "mutual" || !afterPartial.Privacy.DisallowSearchIndexing || !afterPartial.Privacy.DisallowAICrawling {
		t.Fatalf("partial privacy update clobbered fields: %+v", afterPartial.Privacy)
	}
	ip, err := (RelationshipPrivacy{Database: conn}).InteractionPrivacy(ctx, "acct-1")
	if err != nil || ip.TimelineRange != "6m" || ip.AllowDirectMessage != "mutual" || !ip.DisallowSearchIndexing || !ip.DisallowAICrawling {
		t.Fatalf("InteractionPrivacy: %+v err=%v", ip, err)
	}

	// 8. Public profile hydration + privacy filtering + hidden verifyToken + hidden invisible status
	pub, err := p.GetPublicProfile(ctx, 101, "acct-2")
	if err != nil {
		t.Fatalf("GetPublicProfile: %v", err)
	}
	if len(pub.FeaturedWorks) != 1 || pub.FeaturedWorks[0].TargetID != "v1" {
		t.Fatalf("expected blocked moment filtered from pinned works, got %+v", pub.FeaturedWorks)
	}
	if len(pub.ExternalLinks) != 1 || pub.ExternalLinks[0].VerifyToken != "" {
		t.Fatalf("expected public external link without verifyToken, got %+v", pub.ExternalLinks)
	}
	if pub.OnlineStatus != nil {
		t.Fatalf("expected invisible online status hidden from non-self viewer, got %+v", pub.OnlineStatus)
	}
	if pub.Badge == nil || pub.Badge.Tier != "gold" || pub.Decorations == nil || pub.Decorations.AvatarFrame != "frame-star" || pub.Lifecycle == nil || pub.Lifecycle.State != "memorialized" {
		t.Fatalf("expected badge/decorations/lifecycle hydration: badge=%+v dec=%+v lc=%+v", pub.Badge, pub.Decorations, pub.Lifecycle)
	}
	if !pub.DisallowSearchIndexing || !pub.DisallowAICrawling {
		t.Fatalf("expected indexing privacy flags on public profile: %+v", pub)
	}

	// Advance clock past mood expiry -> read-time hides mood & ExpireMoods clears DB.
	clk.t = clk.t.Add(30 * time.Second)
	pubExpired, err := p.GetPublicProfile(ctx, 101, "acct-2")
	if err != nil || pubExpired.Mood != nil {
		t.Fatalf("expected expired mood hidden at read time, got %+v err=%v", pubExpired.Mood, err)
	}
	cleared, err := p.ExpireMoods(ctx, clk.Now().UnixMilli())
	if err != nil || cleared != 1 {
		t.Fatalf("ExpireMoods: cleared=%d err=%v", cleared, err)
	}

	// 9. Space visitors: dedup, self-ignore, blocked reject, invisibleVisit skip & reciprocity
	if err := p.RecordVisit(ctx, 101, "acct-1", 101, clk.Now().UnixMilli()); err != nil {
		t.Fatalf("self visit should succeed no-op: %v", err)
	}
	if err := p.RecordVisit(ctx, 101, "acct-3", 103, clk.Now().UnixMilli()); !errors.Is(err, api.ErrBlocked) {
		t.Fatalf("blocked visitor should return ErrBlocked: %v", err)
	}
	if err := p.RecordVisit(ctx, 101, "acct-2", 102, clk.Now().UnixMilli()); err != nil {
		t.Fatalf("normal visit: %v", err)
	}
	// Duplicate visit updates timestamp without duplicating doc.
	if err := p.RecordVisit(ctx, 101, "acct-2", 102, clk.Now().UnixMilli()+5000); err != nil {
		t.Fatalf("dedup visit: %v", err)
	}
	visitors, total, invisible, err := p.ListMyVisitors(ctx, "acct-1", 1, 20)
	if err != nil || invisible || total != 1 || len(visitors) != 1 || visitors[0].UID != 102 || visitors[0].Username != "LegacyBob" {
		t.Fatalf("ListMyVisitors: %+v total=%d inv=%v err=%v", visitors, total, invisible, err)
	}
	// Enable invisibleVisit on acct-1 -> ListMyVisitors returns empty with invisible=true, and visiting acct-2 does not record!
	if _, err := p.UpdateSettings(ctx, "acct-1", 101, map[string]any{"privacy.invisibleVisit": true}, clk.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	visitors, total, invisible, err = p.ListMyVisitors(ctx, "acct-1", 1, 20)
	if err != nil || !invisible || total != 0 || len(visitors) != 0 {
		t.Fatalf("invisible ListMyVisitors: %+v total=%d inv=%v err=%v", visitors, total, invisible, err)
	}
	if err := p.RecordVisit(ctx, 102, "acct-1", 101, clk.Now().UnixMilli()); err != nil {
		t.Fatalf("invisible visit: %v", err)
	}
	v2, total2, _, err := p.ListMyVisitors(ctx, "acct-2", 1, 20)
	if err != nil || total2 != 0 || len(v2) != 0 {
		t.Fatalf("invisible visit should not record: %+v total=%d err=%v", v2, total2, err)
	}

	// 10. Data export & Account anonymization cleanup
	exported, err := ExportAccountData(ctx, conn, "acct-1")
	if err != nil {
		t.Fatalf("ExportAccountData: %v", err)
	}
	var expMap map[string]any
	if err := json.Unmarshal(exported, &expMap); err != nil || expMap["profile"] == nil || expMap["settings"] == nil {
		t.Fatalf("invalid exported JSON: %s err=%v", exported, err)
	}
	if err := AnonymizeAccount(ctx, conn, inv, clk, "acct-1"); err != nil {
		t.Fatalf("AnonymizeAccount: %v", err)
	}
	var wiped profileDoc
	if err := db.Collection("user-infos").FindOne(ctx, bson.M{"UUID": "acct-1"}).Decode(&wiped); err != nil {
		t.Fatal(err)
	}
	if wiped.Avatar != "" || wiped.BannerImage != "" || len(wiped.ExternalLinks) != 0 || wiped.LastActiveIPRegion != nil || wiped.OnlineStatus != nil || wiped.Mood != nil || wiped.Username == "Alice" {
		t.Fatalf("AnonymizeAccount left residual data: %+v", wiped)
	}
	vCount, err := db.Collection("space-visitors").CountDocuments(ctx, bson.M{"$or": bson.A{bson.M{"spaceAccountId": "acct-1"}, bson.M{"visitorAccountId": "acct-1"}}})
	if err != nil || vCount != 0 {
		t.Fatalf("AnonymizeAccount left %d visitor records: %v", vCount, err)
	}
}
