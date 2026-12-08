package store

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/decorations/api"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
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
	purges  int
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
	n.purges++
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

func TestDecorationsStoreBackpackEquipExpiryStickersAndRevoke(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.decorations", Schema())

	clk := &fakeClock{now: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)}
	ns := newFakeNamespace()
	factory := &fakeCacheFactory{ns: ns}
	s, err := New(ds, factory, clk)
	if err != nil {
		t.Fatalf("New store: %v", err)
	}
	if factory.spec.Name != "decorations-equipped" || factory.spec.MaxEntries != 8192 || factory.spec.DefaultTTL != 30*time.Second {
		t.Fatalf("unexpected hotcache spec: %+v", factory.spec)
	}

	// 1. Seed catalog items: paid avatar frame, free nickname color, free sticker, paid sticker.
	if _, err := s.UpsertCatalog(ctx, api.UpsertCatalogInput{
		ItemID:   "frame-gold",
		Slot:     api.SlotAvatarFrame,
		Name:     "Gold Frame",
		AssetKey: "decorations/frame-gold.png",
		Active:   true,
	}); err != nil {
		t.Fatalf("upsert frame-gold: %v", err)
	}
	if _, err := s.UpsertCatalog(ctx, api.UpsertCatalogInput{
		ItemID:     "color-pink",
		Slot:       api.SlotNicknameColor,
		Name:       "Sakura Pink",
		ColorHex:   "#FF66AA",
		FreeForAll: true,
		Active:     true,
	}); err != nil {
		t.Fatalf("upsert color-pink: %v", err)
	}
	if _, err := s.UpsertCatalog(ctx, api.UpsertCatalogInput{
		ItemID:     "stk-free",
		Slot:       api.SlotSticker,
		Name:       "Wave",
		AssetKey:   "stickers/wave.webp",
		FreeForAll: true,
		Active:     true,
	}); err != nil {
		t.Fatalf("upsert stk-free: %v", err)
	}
	if _, err := s.UpsertCatalog(ctx, api.UpsertCatalogInput{
		ItemID:   "stk-vip",
		Slot:     api.SlotSticker,
		Name:     "VIP Crown",
		AssetKey: "stickers/vip.webp",
		Active:   true,
	}); err != nil {
		t.Fatalf("upsert stk-vip: %v", err)
	}

	// 2. Equip validation: unowned item rejected; slot mismatch rejected.
	if _, err := s.Equip(ctx, "acct-1", api.EquipInput{AvatarFrameItemID: "frame-gold"}); !errors.Is(err, api.ErrNotOwned) {
		t.Fatalf("expected ErrNotOwned for unowned frame, got %v", err)
	}
	if _, err := s.Equip(ctx, "acct-1", api.EquipInput{AvatarFrameItemID: "stk-free"}); !errors.Is(err, api.ErrSlotMismatch) {
		t.Fatalf("expected ErrSlotMismatch for sticker in avatar_frame slot, got %v", err)
	}

	// 3. Grant frame-gold with 12s TTL; equip frame-gold + freeForAll color-pink.
	frameExp := clk.Now().Add(12 * time.Second).UnixMilli()
	if _, err := s.Grant(ctx, api.GrantDecorationInput{
		AccountID: "acct-1",
		ItemID:    "frame-gold",
		ExpiresAt: frameExp,
		Source:    "event",
	}); err != nil {
		t.Fatalf("Grant frame-gold: %v", err)
	}
	eqState, err := s.Equip(ctx, "acct-1", api.EquipInput{
		AvatarFrameItemID:   "frame-gold",
		NicknameColorItemID: "color-pink",
	})
	if err != nil || eqState.AvatarFrameItemID != "frame-gold" || eqState.NicknameColorItemID != "color-pink" {
		t.Fatalf("Equip failed: state=%+v err=%v", eqState, err)
	}

	// 4. BatchEquippedByAccountIDs populates cache with TTL capped to <= 12s (earliest expiresAt).
	batch1, err := s.BatchEquippedByAccountIDs(ctx, []string{"acct-1"})
	if err != nil {
		t.Fatalf("BatchEquippedByAccountIDs: %v", err)
	}
	got := batch1["acct-1"]
	if got.AvatarFrame != "decorations/frame-gold.png" || got.NicknameColor != "#FF66AA" {
		t.Fatalf("unexpected equipped projection: %+v", got)
	}
	if entry, ok := ns.entries["acct-1"]; !ok || entry.TTL <= 0 || entry.TTL > 12*time.Second {
		t.Fatalf("expected cache TTL capped to <= 12s, got %+v", entry)
	}

	// 5. StickerAllowed checks freeForAll + owned unexpired + expiry enforcement.
	okFree, err := s.StickerAllowed(ctx, "", "stk-free")
	if err != nil || !okFree {
		t.Fatalf("expected free sticker allowed, got %v err=%v", okFree, err)
	}
	okVIPBefore, err := s.StickerAllowed(ctx, "acct-1", "stk-vip")
	if err != nil || okVIPBefore {
		t.Fatalf("expected unowned VIP sticker denied, got %v err=%v", okVIPBefore, err)
	}
	stkExp := clk.Now().Add(10 * time.Second).UnixMilli()
	if _, err := s.Grant(ctx, api.GrantDecorationInput{AccountID: "acct-1", ItemID: "stk-vip", ExpiresAt: stkExp}); err != nil {
		t.Fatalf("Grant stk-vip: %v", err)
	}
	okVIPActive, err := s.StickerAllowed(ctx, "acct-1", "stk-vip")
	if err != nil || !okVIPActive {
		t.Fatalf("expected granted VIP sticker allowed, got %v err=%v", okVIPActive, err)
	}

	// 6. Advance clock 15s: frame-gold & stk-vip expire; color-pink (freeForAll) remains equipped!
	clk.Advance(15 * time.Second)
	okVIPExpired, err := s.StickerAllowed(ctx, "acct-1", "stk-vip")
	if err != nil || okVIPExpired {
		t.Fatalf("expected expired VIP sticker denied, got %v err=%v", okVIPExpired, err)
	}
	batch2, err := s.BatchEquippedByAccountIDs(ctx, []string{"acct-1"})
	if err != nil {
		t.Fatalf("BatchEquippedByAccountIDs after expiry: %v", err)
	}
	if batch2["acct-1"].AvatarFrame != "" || batch2["acct-1"].NicknameColor != "#FF66AA" {
		t.Fatalf("expected expired frame dropped and free color kept, got %+v", batch2["acct-1"])
	}
	if _, err := s.Equip(ctx, "acct-1", api.EquipInput{AvatarFrameItemID: "frame-gold"}); !errors.Is(err, api.ErrItemExpired) {
		t.Fatalf("expected ErrItemExpired when equipping expired frame, got %v", err)
	}

	// 7. Re-grant frame-gold permanently, equip it, then Revoke and verify atomic unequip + cache invalidation.
	if _, err := s.Grant(ctx, api.GrantDecorationInput{AccountID: "acct-1", ItemID: "frame-gold", ExpiresAt: 0}); err != nil {
		t.Fatalf("re-grant permanent frame-gold: %v", err)
	}
	if _, err := s.Equip(ctx, "acct-1", api.EquipInput{AvatarFrameItemID: "frame-gold"}); err != nil {
		t.Fatalf("equip permanent frame-gold: %v", err)
	}
	if _, err := s.BatchEquippedByAccountIDs(ctx, []string{"acct-1"}); err != nil {
		t.Fatalf("warm cache: %v", err)
	}
	revoked, err := s.Revoke(ctx, "acct-1", "frame-gold")
	if err != nil || !revoked {
		t.Fatalf("Revoke frame-gold: revoked=%v err=%v", revoked, err)
	}
	_, eqAfterRevoke, err := s.GetMyDecorations(ctx, "acct-1")
	if err != nil || eqAfterRevoke.AvatarFrameItemID != "" {
		t.Fatalf("expected Revoke to unequip frame-gold, got %+v err=%v", eqAfterRevoke, err)
	}
	batch3, err := s.BatchEquippedByAccountIDs(ctx, []string{"acct-1"})
	if err != nil || len(batch3) != 0 {
		t.Fatalf("expected empty equipped map after revoke, got %+v err=%v", batch3, err)
	}

	// 8. ExportAccountData & AnonymizeAccount.
	exported, err := s.ExportAccountData(ctx, "acct-1")
	if err != nil {
		t.Fatalf("ExportAccountData: %v", err)
	}
	var exportedMap map[string]any
	if err := json.Unmarshal(exported, &exportedMap); err != nil || exportedMap["backpack"] == nil {
		t.Fatalf("unexpected export JSON: %s err=%v", string(exported), err)
	}
	if err := s.AnonymizeAccount(ctx, "acct-1"); err != nil {
		t.Fatalf("AnonymizeAccount: %v", err)
	}
	backpackAfterAnon, _, err := s.GetMyDecorations(ctx, "acct-1")
	if err != nil || len(backpackAfterAnon) != 0 {
		t.Fatalf("expected empty backpack after anonymize, got %d err=%v", len(backpackAfterAnon), err)
	}
}

func TestMonotonicExpiryHelpers(t *testing.T) {
	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC).UnixMilli()
	d10 := 10 * dayMillis
	d30 := 30 * dayMillis
	d60 := 60 * dayMillis

	if got := mergeAbsoluteExpiry(false, 0, now+d30); got != now+d30 {
		t.Fatalf("new finite: got %d want %d", got, now+d30)
	}
	if got := mergeAbsoluteExpiry(false, 0, 0); got != 0 {
		t.Fatalf("new permanent: got %d want 0", got)
	}
	if got := mergeAbsoluteExpiry(true, 0, now+d30); got != 0 {
		t.Fatalf("permanent + finite must preserve permanent: got %d want 0", got)
	}
	if got := mergeAbsoluteExpiry(true, now+d30, 0); got != 0 {
		t.Fatalf("finite + permanent must upgrade to permanent: got %d want 0", got)
	}
	if got := mergeAbsoluteExpiry(true, now+d30, now+d10); got != now+d30 {
		t.Fatalf("finite + shorter finite must never shorten: got %d want %d", got, now+d30)
	}
	if got := mergeAbsoluteExpiry(true, now+d10, now+d30); got != now+d30 {
		t.Fatalf("finite + longer finite must extend: got %d want %d", got, now+d30)
	}

	if got := computeDurationExpiry(false, 0, now, 30); got != now+d30 {
		t.Fatalf("new + 30d: got %d want %d", got, now+d30)
	}
	if got := computeDurationExpiry(true, now+d30, now, 30); got != now+d60 {
		t.Fatalf("30d + 30d must yield 60d: got %d want %d", got, now+d60)
	}
	if got := computeDurationExpiry(true, now-d10, now, 30); got != now+d30 {
		t.Fatalf("expired + 30d must yield now+30d: got %d want %d", got, now+d30)
	}
	if got := computeDurationExpiry(true, 0, now, 30); got != 0 {
		t.Fatalf("permanent + 30d must stay permanent: got %d want 0", got)
	}
	if got := computeDurationExpiry(true, now+d30, now, 0); got != 0 {
		t.Fatalf("finite + 0d (permanent) must upgrade to permanent: got %d want 0", got)
	}
}

func TestGrantServiceInputValidationWithoutDB(t *testing.T) {
	s, err := New(nil, nil, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx := context.Background()

	cats, err := s.BatchCatalogItems(ctx, []string{"", "   "})
	if err != nil || len(cats) != 0 {
		t.Fatalf("empty BatchCatalogItems: cats=%+v err=%v", cats, err)
	}
	res, err := s.GrantItems(ctx, api.GrantItemsInput{AccountID: "acct-1", ItemIDs: nil})
	if err != nil || len(res) != 0 {
		t.Fatalf("empty GrantItems: res=%+v err=%v", res, err)
	}
	if _, err := s.GrantItems(ctx, api.GrantItemsInput{AccountID: " ", ItemIDs: []string{"x"}}); !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for blank accountID, got %v", err)
	}
	if _, err := s.GrantItems(ctx, api.GrantItemsInput{AccountID: "acct-1", ItemIDs: []string{"x"}, DurationDays: -1}); !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for negative DurationDays, got %v", err)
	}
	if _, err := s.GrantItems(ctx, api.GrantItemsInput{AccountID: "acct-1", ItemIDs: []string{"x", "  "}}); !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for blank itemID in batch, got %v", err)
	}
	revoked, err := s.RevokeItems(ctx, "acct-1", []string{"", "  "})
	if err != nil || revoked != 0 {
		t.Fatalf("empty RevokeItems: revoked=%d err=%v", revoked, err)
	}
}

func TestDecorationsStoreMonotonicGrantAndGrantService(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.decorations", Schema())

	t0 := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	clk := &fakeClock{now: t0}
	ns := newFakeNamespace()
	factory := &fakeCacheFactory{ns: ns}
	s, err := New(ds, factory, clk)
	if err != nil {
		t.Fatalf("New store: %v", err)
	}

	// Seed active, inactive, and free catalog items.
	for _, item := range []api.UpsertCatalogInput{
		{ItemID: "frame-gold", Slot: api.SlotAvatarFrame, Name: "Gold Frame", AssetKey: "decorations/frame-gold.png", Active: true},
		{ItemID: "bg-star", Slot: api.SlotSpaceBg, Name: "Starry Sky", AssetKey: "decorations/bg-star.png", Active: true},
		{ItemID: "bubble-sakura", Slot: api.SlotCommentBubble, Name: "Sakura Bubble", AssetKey: "decorations/bubble.png", Active: true},
		{ItemID: "color-pink", Slot: api.SlotNicknameColor, Name: "Sakura Pink", ColorHex: "#FF66AA", FreeForAll: true, Active: true},
		{ItemID: "frame-retired", Slot: api.SlotAvatarFrame, Name: "Retired Frame", AssetKey: "decorations/retired.png", Active: false},
	} {
		if _, err := s.UpsertCatalog(ctx, item); err != nil {
			t.Fatalf("upsert %s: %v", item.ItemID, err)
		}
	}

	// 1. BatchCatalogItems returns both active and inactive items, omits unknown IDs.
	summaries, err := s.BatchCatalogItems(ctx, []string{" frame-gold ", "frame-retired", "color-pink", "frame-gold", "missing-id", ""})
	if err != nil {
		t.Fatalf("BatchCatalogItems: %v", err)
	}
	if len(summaries) != 3 {
		t.Fatalf("expected 3 summaries, got %d: %+v", len(summaries), summaries)
	}
	if got := summaries["frame-gold"]; got.Slot != api.SlotAvatarFrame || got.Name != "Gold Frame" || got.AssetKey != "decorations/frame-gold.png" || !got.Active || got.FreeForAll {
		t.Fatalf("unexpected frame-gold summary: %+v", got)
	}
	if got := summaries["frame-retired"]; got.ItemID != "frame-retired" || got.Active {
		t.Fatalf("expected inactive frame-retired summary, got %+v", got)
	}
	if got := summaries["color-pink"]; got.ColorHex != "#FF66AA" || !got.FreeForAll || !got.Active {
		t.Fatalf("unexpected color-pink summary: %+v", got)
	}

	// 2. Store.Grant enforces monotonic expiry extension and invalidates L1 cache.
	t0Millis := t0.UnixMilli()
	exp30 := t0Millis + 30*dayMillis
	exp10 := t0Millis + 10*dayMillis
	exp45 := t0Millis + 45*dayMillis

	g1, err := s.Grant(ctx, api.GrantDecorationInput{AccountID: "acct-1", ItemID: "frame-gold", ExpiresAt: exp30, Source: "promo"})
	if err != nil || g1.ExpiresAt != exp30 {
		t.Fatalf("initial Grant: got=%+v err=%v", g1, err)
	}
	if _, err := s.Equip(ctx, "acct-1", api.EquipInput{AvatarFrameItemID: "frame-gold"}); err != nil {
		t.Fatalf("equip frame-gold: %v", err)
	}
	if _, err := s.BatchEquippedByAccountIDs(ctx, []string{"acct-1"}); err != nil {
		t.Fatalf("warm cache: %v", err)
	}
	if _, cached := ns.entries["acct-1"]; !cached {
		t.Fatalf("expected acct-1 cached before monotonic grant")
	}

	// Shorter expiry must NOT shorten existing grant; L1 cache must still invalidate.
	gShort, err := s.Grant(ctx, api.GrantDecorationInput{AccountID: "acct-1", ItemID: "frame-gold", ExpiresAt: exp10, Source: "promo-short"})
	if err != nil || gShort.ExpiresAt != exp30 {
		t.Fatalf("shorter Grant must preserve %d, got=%+v err=%v", exp30, gShort, err)
	}
	if _, cached := ns.entries["acct-1"]; cached {
		t.Fatalf("expected Grant to invalidate decorations-equipped L1 cache")
	}

	// Longer expiry extends.
	gLong, err := s.Grant(ctx, api.GrantDecorationInput{AccountID: "acct-1", ItemID: "frame-gold", ExpiresAt: exp45, Source: "promo-long"})
	if err != nil || gLong.ExpiresAt != exp45 {
		t.Fatalf("longer Grant must extend to %d, got=%+v err=%v", exp45, gLong, err)
	}

	// Permanent grant (0) upgrades finite grant to permanent.
	gPerm, err := s.Grant(ctx, api.GrantDecorationInput{AccountID: "acct-1", ItemID: "frame-gold", ExpiresAt: 0, Source: "vip"})
	if err != nil || gPerm.ExpiresAt != 0 {
		t.Fatalf("permanent Grant must upgrade to 0, got=%+v err=%v", gPerm, err)
	}

	// Finite grant on permanent item MUST preserve permanent (0).
	gAfterPerm, err := s.Grant(ctx, api.GrantDecorationInput{AccountID: "acct-1", ItemID: "frame-gold", ExpiresAt: t0Millis + 90*dayMillis, Source: "promo-after-perm"})
	if err != nil || gAfterPerm.ExpiresAt != 0 {
		t.Fatalf("finite Grant after permanent must stay 0, got=%+v err=%v", gAfterPerm, err)
	}

	// 3. GrantItems validates every itemID exists & is active BEFORE writing any item.
	if _, err := s.GrantItems(ctx, api.GrantItemsInput{
		AccountID:    "acct-1",
		ItemIDs:      []string{"bg-star", "missing-item"},
		DurationDays: 30,
		Source:       "shop",
		Now:          t0Millis,
	}); !errors.Is(err, api.ErrItemNotFound) {
		t.Fatalf("expected ErrItemNotFound for missing item in batch, got %v", err)
	}
	if _, err := s.GrantItems(ctx, api.GrantItemsInput{
		AccountID:    "acct-1",
		ItemIDs:      []string{"bg-star", "frame-retired"},
		DurationDays: 30,
		Source:       "shop",
		Now:          t0Millis,
	}); !errors.Is(err, api.ErrItemNotFound) {
		t.Fatalf("expected ErrItemNotFound for inactive item in batch, got %v", err)
	}
	// Verify bg-star was NOT granted when batch validation failed.
	backpackCheck, _, err := s.GetMyDecorations(ctx, "acct-1")
	if err != nil {
		t.Fatalf("GetMyDecorations: %v", err)
	}
	for _, b := range backpackCheck {
		if b.ItemID == "bg-star" {
			t.Fatalf("bg-star must not have been granted when batch validation failed")
		}
	}

	// 4. GrantItems monotonic duration semantics: 30d + 30d -> 60d.
	r1, err := s.GrantItems(ctx, api.GrantItemsInput{
		AccountID:    "acct-1",
		ItemIDs:      []string{"bg-star", "bubble-sakura"},
		DurationDays: 30,
		Source:       "shop",
		Now:          t0Millis,
	})
	if err != nil || len(r1) != 2 {
		t.Fatalf("GrantItems first 30d: res=%+v err=%v", r1, err)
	}
	if r1[0].ItemID != "bg-star" || r1[0].Slot != api.SlotSpaceBg || r1[0].ExpiresAt != t0Millis+30*dayMillis || r1[0].GrantedAt != t0Millis {
		t.Fatalf("unexpected r1[0]: %+v", r1[0])
	}
	if r1[1].ItemID != "bubble-sakura" || r1[1].Slot != api.SlotCommentBubble || r1[1].ExpiresAt != t0Millis+30*dayMillis {
		t.Fatalf("unexpected r1[1]: %+v", r1[1])
	}

	// Warm cache before second GrantItems call to verify invalidation.
	if _, err := s.BatchEquippedByAccountIDs(ctx, []string{"acct-1"}); err != nil {
		t.Fatalf("warm cache: %v", err)
	}
	r2, err := s.GrantItems(ctx, api.GrantItemsInput{
		AccountID:    "acct-1",
		ItemIDs:      []string{"bg-star", "bubble-sakura"},
		DurationDays: 30,
		Source:       "shop",
		Now:          t0Millis,
	})
	if err != nil || len(r2) != 2 {
		t.Fatalf("GrantItems second 30d: res=%+v err=%v", r2, err)
	}
	if r2[0].ExpiresAt != t0Millis+60*dayMillis || r2[1].ExpiresAt != t0Millis+60*dayMillis {
		t.Fatalf("expected 30d + 30d -> 60d (%d), got %+v", t0Millis+60*dayMillis, r2)
	}
	if _, cached := ns.entries["acct-1"]; cached {
		t.Fatalf("expected GrantItems to invalidate decorations-equipped L1 cache")
	}

	// 5. Expired + 30d -> now + 30d (not old expired timestamp + 30d).
	tExpiredNow := t0Millis + 90*dayMillis
	clk.Advance(90 * 24 * time.Hour)
	rExpired, err := s.GrantItems(ctx, api.GrantItemsInput{
		AccountID:    "acct-1",
		ItemIDs:      []string{"bg-star"},
		DurationDays: 30,
		Source:       "shop-renew",
		Now:          tExpiredNow,
	})
	if err != nil || len(rExpired) != 1 || rExpired[0].ExpiresAt != tExpiredNow+30*dayMillis {
		t.Fatalf("expected expired + 30d -> now+30d (%d), got %+v err=%v", tExpiredNow+30*dayMillis, rExpired, err)
	}

	// 6. Permanent + 30d -> stays permanent (and finite -> permanent upgrades cleanly).
	rUpgradePerm, err := s.GrantItems(ctx, api.GrantItemsInput{
		AccountID:    "acct-1",
		ItemIDs:      []string{"bubble-sakura"},
		DurationDays: 0,
		Source:       "membership-lifetime",
		Now:          tExpiredNow,
	})
	if err != nil || len(rUpgradePerm) != 1 || rUpgradePerm[0].ExpiresAt != 0 {
		t.Fatalf("expected DurationDays=0 to upgrade to permanent, got %+v err=%v", rUpgradePerm, err)
	}
	rStayPerm, err := s.GrantItems(ctx, api.GrantItemsInput{
		AccountID:    "acct-1",
		ItemIDs:      []string{"bubble-sakura"},
		DurationDays: 30,
		Source:       "shop-30d",
		Now:          tExpiredNow,
	})
	if err != nil || len(rStayPerm) != 1 || rStayPerm[0].ExpiresAt != 0 {
		t.Fatalf("expected permanent + 30d to stay permanent (0), got %+v err=%v", rStayPerm, err)
	}

	// 7. Concurrent GrantItems (+30d and +30d) accumulate monotonically to +60d without lost updates.
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, callErr := s.GrantItems(ctx, api.GrantItemsInput{
				AccountID:    "acct-conc",
				ItemIDs:      []string{"frame-gold"},
				DurationDays: 30,
				Source:       "concurrent-shop",
				Now:          tExpiredNow,
			})
			errs <- callErr
		}()
	}
	wg.Wait()
	close(errs)
	for callErr := range errs {
		if callErr != nil {
			t.Fatalf("concurrent GrantItems error: %v", callErr)
		}
	}
	concBackpack, _, err := s.GetMyDecorations(ctx, "acct-conc")
	if err != nil || len(concBackpack) != 1 || concBackpack[0].ExpiresAt != tExpiredNow+60*dayMillis {
		t.Fatalf("expected concurrent 30d+30d -> 60d (%d), got %+v err=%v", tExpiredNow+60*dayMillis, concBackpack, err)
	}

	// 8. RevokeItems removes owned grants, unequips matching slots, preserves others, and invalidates L1 cache.
	if _, err := s.Equip(ctx, "acct-1", api.EquipInput{
		AvatarFrameItemID:   "frame-gold",
		SpaceBgItemID:       "bg-star",
		CommentBubbleItemID: "bubble-sakura",
		NicknameColorItemID: "color-pink",
	}); err != nil {
		t.Fatalf("equip before RevokeItems: %v", err)
	}
	if _, err := s.BatchEquippedByAccountIDs(ctx, []string{"acct-1"}); err != nil {
		t.Fatalf("warm cache before RevokeItems: %v", err)
	}
	if _, cached := ns.entries["acct-1"]; !cached {
		t.Fatalf("expected acct-1 cached before RevokeItems")
	}

	revokedCount, err := s.RevokeItems(ctx, "acct-1", []string{"bg-star", "bubble-sakura", "not-owned-item"})
	if err != nil || revokedCount != 2 {
		t.Fatalf("expected RevokeItems to delete 2 grants, got %d err=%v", revokedCount, err)
	}
	if _, cached := ns.entries["acct-1"]; cached {
		t.Fatalf("expected RevokeItems to invalidate decorations-equipped L1 cache")
	}
	backpackAfter, eqAfter, err := s.GetMyDecorations(ctx, "acct-1")
	if err != nil {
		t.Fatalf("GetMyDecorations after RevokeItems: %v", err)
	}
	if len(backpackAfter) != 1 || backpackAfter[0].ItemID != "frame-gold" {
		t.Fatalf("expected only frame-gold left in backpack, got %+v", backpackAfter)
	}
	if eqAfter.AvatarFrameItemID != "frame-gold" || eqAfter.NicknameColorItemID != "color-pink" || eqAfter.SpaceBgItemID != "" || eqAfter.CommentBubbleItemID != "" {
		t.Fatalf("unexpected equipped state after RevokeItems: %+v", eqAfter)
	}
	batchAfter, err := s.BatchEquippedByAccountIDs(ctx, []string{"acct-1"})
	if err != nil {
		t.Fatalf("BatchEquippedByAccountIDs after RevokeItems: %v", err)
	}
	if got := batchAfter["acct-1"]; got.AvatarFrame != "decorations/frame-gold.png" || got.NicknameColor != "#FF66AA" || got.SpaceBg != "" || got.CommentBubble != "" {
		t.Fatalf("unexpected equipped projection after RevokeItems: %+v", got)
	}
}
