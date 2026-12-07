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

func TestDecorationsStoreBackpackEquipExpiryStickersAndRevoke(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	conn := docconn.New(func() *mongo.Database { return db })
	if err := Preparation().Ensure(ctx, conn); err != nil {
		t.Fatalf("prepare decorations indexes: %v", err)
	}

	clk := &fakeClock{now: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)}
	ns := newFakeNamespace()
	factory := &fakeCacheFactory{ns: ns}
	s, err := New(conn, mongoTransactor{client: db.Client()}, factory, clk)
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
