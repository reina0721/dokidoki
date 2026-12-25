package store

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/decorations/api"
)

const (
	equippedCacheNamespace  = "decorations-equipped"
	equippedCacheMaxEntries = 8192
	equippedCacheDefaultTTL = 30 * time.Second
	dayMillis               = int64(24 * time.Hour / time.Millisecond)
)

var errDatabaseUnavailable = errors.New("decorations database unavailable")

type catalogDoc struct {
	ItemID      string `store:"itemId"`
	Slot        string `store:"slot"`
	Name        string `store:"name"`
	Description string `store:"description"`
	AssetKey    string `store:"assetKey"`
	ColorHex    string `store:"colorHex"`
	FreeForAll  bool   `store:"freeForAll"`
	Active      bool   `store:"active"`
	CreatedAt   int64  `store:"createdAt"`
	UpdatedAt   int64  `store:"updatedAt"`
}

type userDecorationDoc struct {
	AccountID string `store:"accountId"`
	ItemID    string `store:"itemId"`
	Slot      string `store:"slot"`
	GrantedAt int64  `store:"grantedAt"`
	ExpiresAt int64  `store:"expiresAt,omitempty"`
	Source    string `store:"source"`
}

type equippedDoc struct {
	AccountID           string `store:"accountId"`
	AvatarFrameItemID   string `store:"avatarFrameItemId"`
	SpaceBgItemID       string `store:"spaceBgItemId"`
	CommentBubbleItemID string `store:"commentBubbleItemId"`
	NicknameColorItemID string `store:"nicknameColorItemId"`
	FanBadgeItemID      string `store:"fanBadgeItemId"`
	UpdatedAt           int64  `store:"updatedAt"`
}

type cachedSlotValue struct {
	Value     string
	ExpiresAt int64 // 0 means permanent
}

type cachedEquipped struct {
	AvatarFrame   cachedSlotValue
	SpaceBg       cachedSlotValue
	CommentBubble cachedSlotValue
	NicknameColor cachedSlotValue
	FanBadge      cachedSlotValue
}

func (c cachedEquipped) materialize(nowMillis int64) (api.EquippedDecorations, bool) {
	var out api.EquippedDecorations
	var anyExpired bool
	if c.AvatarFrame.Value != "" {
		if isExpired(c.AvatarFrame.ExpiresAt, nowMillis) {
			anyExpired = true
		} else {
			out.AvatarFrame = c.AvatarFrame.Value
		}
	}
	if c.SpaceBg.Value != "" {
		if isExpired(c.SpaceBg.ExpiresAt, nowMillis) {
			anyExpired = true
		} else {
			out.SpaceBg = c.SpaceBg.Value
		}
	}
	if c.CommentBubble.Value != "" {
		if isExpired(c.CommentBubble.ExpiresAt, nowMillis) {
			anyExpired = true
		} else {
			out.CommentBubble = c.CommentBubble.Value
		}
	}
	if c.NicknameColor.Value != "" {
		if isExpired(c.NicknameColor.ExpiresAt, nowMillis) {
			anyExpired = true
		} else {
			out.NicknameColor = c.NicknameColor.Value
		}
	}
	if c.FanBadge.Value != "" {
		if isExpired(c.FanBadge.ExpiresAt, nowMillis) {
			anyExpired = true
		} else {
			out.FanBadge = c.FanBadge.Value
		}
	}
	return out, anyExpired
}

func (c cachedEquipped) earliestExpiry() int64 {
	var earliest int64
	for _, s := range []cachedSlotValue{c.AvatarFrame, c.SpaceBg, c.CommentBubble, c.NicknameColor, c.FanBadge} {
		if s.Value != "" && s.ExpiresAt > 0 {
			if earliest == 0 || s.ExpiresAt < earliest {
				earliest = s.ExpiresAt
			}
		}
	}
	return earliest
}

func hasAnyEquipped(e api.EquippedDecorations) bool {
	return e.AvatarFrame != "" || e.SpaceBg != "" || e.CommentBubble != "" || e.NicknameColor != "" || e.FanBadge != ""
}

// Store implements api.Store, api.DecorationReader, api.StickerValidator, and api.GrantService.
type Store struct {
	ds    datastore.Store
	cache hotcache.Namespace
	clock clock.Source
}

var (
	_ api.Store            = (*Store)(nil)
	_ api.DecorationReader = (*Store)(nil)
	_ api.StickerValidator = (*Store)(nil)
	_ api.GrantService     = (*Store)(nil)
)

// New builds a decorations store backed by datastore.Store and an optional hotcache namespace.
func New(ds datastore.Store, cache hotcache.Factory, clk clock.Source) (*Store, error) {
	s := &Store{
		ds:    ds,
		clock: clk,
	}
	if cache != nil {
		ns, err := cache.Namespace(hotcache.Spec{
			Name:       equippedCacheNamespace,
			MaxEntries: equippedCacheMaxEntries,
			DefaultTTL: equippedCacheDefaultTTL,
		})
		if err != nil {
			return nil, err
		}
		s.cache = ns
	}
	return s, nil
}

func (s *Store) now() time.Time {
	return clock.Now(s.clock)
}

func (s *Store) store() (datastore.Store, error) {
	if s == nil || s.ds == nil {
		return nil, errDatabaseUnavailable
	}
	return s.ds, nil
}

func (s *Store) invalidate(accountID string) {
	if s == nil || s.cache == nil || accountID == "" {
		return
	}
	s.cache.Delete(accountID)
}

func (s *Store) purgeCache() {
	if s == nil || s.cache == nil {
		return
	}
	s.cache.Purge()
}

func (s *Store) withinTx(ctx context.Context, fn func(context.Context) error) error {
	if s.ds != nil {
		return s.ds.WithinTx(ctx, fn)
	}
	return fn(ctx)
}

func isExpired(expiresAt, nowMillis int64) bool {
	return expiresAt > 0 && expiresAt <= nowMillis
}

func cappedTTL(earliestExpiry, nowMillis int64, base time.Duration) time.Duration {
	if earliestExpiry <= 0 {
		return base
	}
	rem := time.Duration(earliestExpiry-nowMillis) * time.Millisecond
	if rem <= 0 {
		return -1
	}
	if rem < base {
		return rem
	}
	return base
}

func projectedSlotValue(cat catalogDoc) string {
	if cat.Slot == api.SlotNicknameColor {
		if cat.ColorHex != "" {
			return cat.ColorHex
		}
		if cat.AssetKey != "" {
			return cat.AssetKey
		}
		return cat.ItemID
	}
	if cat.AssetKey != "" {
		return cat.AssetKey
	}
	if cat.ColorHex != "" {
		return cat.ColorHex
	}
	return cat.ItemID
}

func toAPICatalogItem(d catalogDoc) api.CatalogItem {
	return api.CatalogItem{
		ItemID:      d.ItemID,
		Slot:        d.Slot,
		Name:        d.Name,
		Description: d.Description,
		AssetKey:    d.AssetKey,
		ColorHex:    d.ColorHex,
		FreeForAll:  d.FreeForAll,
		Active:      d.Active,
		CreatedAt:   d.CreatedAt,
		UpdatedAt:   d.UpdatedAt,
	}
}

type accountItemKey struct {
	accountID string
	itemID    string
}

// BatchEquippedByAccountIDs resolves active, unexpired equipped decorations for accountIDs.
// Expiry is verified on every read and cached entries cap TTL to the earliest equipped expiresAt.
func (s *Store) BatchEquippedByAccountIDs(ctx context.Context, accountIDs []string) (map[string]api.EquippedDecorations, error) {
	out := make(map[string]api.EquippedDecorations, len(accountIDs))
	if len(accountIDs) == 0 {
		return out, nil
	}
	nowMillis := s.now().UnixMilli()
	seen := make(map[string]struct{}, len(accountIDs))
	misses := make([]string, 0, len(accountIDs))

	for _, id := range accountIDs {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}

		if s.cache != nil {
			if raw, ok := s.cache.Get(ctx, id); ok {
				if entry, ok := raw.(cachedEquipped); ok {
					mat, anyExpired := entry.materialize(nowMillis)
					if anyExpired {
						s.cache.Delete(id)
					}
					if hasAnyEquipped(mat) {
						out[id] = mat
					}
					continue
				}
			}
		}
		misses = append(misses, id)
	}
	if len(misses) == 0 {
		return out, nil
	}

	ds, err := s.store()
	if err != nil {
		return nil, err
	}

	var eqDocs []equippedDoc
	if err := ds.Collection("user-equipped-decorations").Find(ctx, datastore.In("accountId", misses), datastore.FindOptions{}, &eqDocs); err != nil {
		return nil, err
	}

	eqByAccount := make(map[string]equippedDoc, len(eqDocs))
	itemSet := make(map[string]struct{})
	for _, d := range eqDocs {
		eqByAccount[d.AccountID] = d
		for _, itemID := range []string{d.AvatarFrameItemID, d.SpaceBgItemID, d.CommentBubbleItemID, d.NicknameColorItemID, d.FanBadgeItemID} {
			if itemID != "" {
				itemSet[itemID] = struct{}{}
			}
		}
	}

	catalogByID := make(map[string]catalogDoc, len(itemSet))
	grantsByKey := make(map[accountItemKey]userDecorationDoc)
	if len(itemSet) > 0 {
		itemIDs := make([]string, 0, len(itemSet))
		for id := range itemSet {
			itemIDs = append(itemIDs, id)
		}
		var catDocs []catalogDoc
		if err := ds.Collection("decoration-catalog").Find(
			ctx,
			datastore.And(datastore.In("itemId", itemIDs), datastore.Eq("active", true)),
			datastore.FindOptions{},
			&catDocs,
		); err != nil {
			return nil, err
		}
		for _, c := range catDocs {
			catalogByID[c.ItemID] = c
		}

		var grantDocs []userDecorationDoc
		if err := ds.Collection("user-decorations").Find(
			ctx,
			datastore.And(datastore.In("accountId", misses), datastore.In("itemId", itemIDs)),
			datastore.FindOptions{},
			&grantDocs,
		); err != nil {
			return nil, err
		}
		for _, g := range grantDocs {
			grantsByKey[accountItemKey{accountID: g.AccountID, itemID: g.ItemID}] = g
		}
	}

	resolveSlot := func(accountID, itemID, expectedSlot string) cachedSlotValue {
		if itemID == "" {
			return cachedSlotValue{}
		}
		cat, ok := catalogByID[itemID]
		if !ok || !cat.Active || cat.Slot != expectedSlot {
			return cachedSlotValue{}
		}
		if cat.FreeForAll {
			return cachedSlotValue{Value: projectedSlotValue(cat), ExpiresAt: 0}
		}
		grant, ok := grantsByKey[accountItemKey{accountID: accountID, itemID: itemID}]
		if !ok || isExpired(grant.ExpiresAt, nowMillis) {
			return cachedSlotValue{}
		}
		return cachedSlotValue{Value: projectedSlotValue(cat), ExpiresAt: grant.ExpiresAt}
	}

	for _, accountID := range misses {
		eq, hasDoc := eqByAccount[accountID]
		var cached cachedEquipped
		if hasDoc {
			cached = cachedEquipped{
				AvatarFrame:   resolveSlot(accountID, eq.AvatarFrameItemID, api.SlotAvatarFrame),
				SpaceBg:       resolveSlot(accountID, eq.SpaceBgItemID, api.SlotSpaceBg),
				CommentBubble: resolveSlot(accountID, eq.CommentBubbleItemID, api.SlotCommentBubble),
				NicknameColor: resolveSlot(accountID, eq.NicknameColorItemID, api.SlotNicknameColor),
				FanBadge:      resolveSlot(accountID, eq.FanBadgeItemID, api.SlotFanBadge),
			}
		}
		mat, _ := cached.materialize(nowMillis)
		if hasAnyEquipped(mat) {
			out[accountID] = mat
		}
		if s.cache != nil {
			ttl := cappedTTL(cached.earliestExpiry(), nowMillis, equippedCacheDefaultTTL)
			if ttl > 0 {
				s.cache.Set(ctx, accountID, hotcache.Entry{
					Value: cached,
					TTL:   ttl,
				})
			}
		}
	}
	return out, nil
}

// StickerAllowed reports whether accountID is permitted to use stickerID.
func (s *Store) StickerAllowed(ctx context.Context, accountID, stickerID string) (bool, error) {
	stickerID = strings.TrimSpace(stickerID)
	if stickerID == "" {
		return false, nil
	}
	ds, err := s.store()
	if err != nil {
		return false, err
	}
	var cat catalogDoc
	err = ds.Collection("decoration-catalog").FindOne(
		ctx,
		datastore.And(datastore.Eq("itemId", stickerID), datastore.Eq("slot", api.SlotSticker), datastore.Eq("active", true)),
		datastore.FindOneOptions{},
		&cat,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if cat.FreeForAll {
		return true, nil
	}
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return false, nil
	}
	var grant userDecorationDoc
	err = ds.Collection("user-decorations").FindOne(
		ctx,
		datastore.And(datastore.Eq("accountId", accountID), datastore.Eq("itemId", stickerID)),
		datastore.FindOneOptions{},
		&grant,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return !isExpired(grant.ExpiresAt, s.now().UnixMilli()), nil
}

// ListCatalog lists active decoration catalog entries, optionally filtered by slot.
func (s *Store) ListCatalog(ctx context.Context, slot string) ([]api.CatalogItem, error) {
	if slot != "" && !api.ValidSlot(slot) {
		return nil, api.ErrInvalidSlot
	}
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	filter := datastore.Eq("active", true)
	if slot != "" {
		filter = datastore.And(filter, datastore.Eq("slot", slot))
	}
	var docs []catalogDoc
	if err := ds.Collection("decoration-catalog").Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort: []datastore.SortField{datastore.Asc("slot"), datastore.Desc("createdAt"), datastore.Asc("itemId")},
		},
		&docs,
	); err != nil {
		return nil, err
	}
	out := make([]api.CatalogItem, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPICatalogItem(d))
	}
	return out, nil
}

// ListAdminCatalog lists decoration catalog items for administrators, including inactive items.
// activeFilter may be "", "all", "true", or "false".
func (s *Store) ListAdminCatalog(ctx context.Context, slot, activeFilter string) ([]api.CatalogItem, error) {
	if slot != "" && !api.ValidSlot(slot) {
		return nil, api.ErrInvalidSlot
	}
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	clauses := make([]datastore.Filter, 0, 2)
	switch activeFilter {
	case "true":
		clauses = append(clauses, datastore.Eq("active", true))
	case "false":
		clauses = append(clauses, datastore.Eq("active", false))
	}
	if slot != "" {
		clauses = append(clauses, datastore.Eq("slot", slot))
	}
	filter := datastore.And(clauses...)
	var docs []catalogDoc
	if err := ds.Collection("decoration-catalog").Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort: []datastore.SortField{datastore.Asc("slot"), datastore.Desc("createdAt"), datastore.Asc("itemId")},
		},
		&docs,
	); err != nil {
		return nil, err
	}
	out := make([]api.CatalogItem, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPICatalogItem(d))
	}
	return out, nil
}

// UpsertCatalog creates or updates a decoration catalog entry and purges equipped cache.
func (s *Store) UpsertCatalog(ctx context.Context, in api.UpsertCatalogInput) (api.CatalogItem, error) {
	if !api.ValidSlot(in.Slot) {
		return api.CatalogItem{}, api.ErrInvalidSlot
	}
	name := strings.TrimSpace(in.Name)
	desc := strings.TrimSpace(in.Description)
	if name == "" || utf8.RuneCountInString(name) > 100 || utf8.RuneCountInString(desc) > 500 {
		return api.CatalogItem{}, api.ErrInvalidInput
	}
	now := s.now()
	nowMillis := now.UnixMilli()
	itemID := strings.TrimSpace(in.ItemID)
	if itemID == "" {
		id, err := entropy.UUIDv7At(nil, now)
		if err != nil {
			return api.CatalogItem{}, err
		}
		itemID = id
	}
	ds, err := s.store()
	if err != nil {
		return api.CatalogItem{}, err
	}
	var saved catalogDoc
	err = ds.Collection("decoration-catalog").FindOneAndUpdate(
		ctx,
		datastore.Eq("itemId", itemID),
		datastore.NewMutation().
			Set("slot", in.Slot).
			Set("name", name).
			Set("description", desc).
			Set("assetKey", strings.TrimSpace(in.AssetKey)).
			Set("colorHex", strings.TrimSpace(in.ColorHex)).
			Set("freeForAll", in.FreeForAll).
			Set("active", in.Active).
			Set("updatedAt", nowMillis).
			SetOnInsert("itemId", itemID).
			SetOnInsert("createdAt", nowMillis),
		datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
		&saved,
	)
	if err != nil {
		return api.CatalogItem{}, err
	}
	s.purgeCache()
	return toAPICatalogItem(saved), nil
}

// DeleteCatalog deletes a catalog item and purges equipped cache.
func (s *Store) DeleteCatalog(ctx context.Context, itemID string) (bool, error) {
	ds, err := s.store()
	if err != nil {
		return false, err
	}
	deleted, err := ds.Collection("decoration-catalog").DeleteOne(ctx, datastore.Eq("itemId", itemID))
	if err != nil {
		return false, err
	}
	if deleted > 0 {
		s.purgeCache()
	}
	return deleted > 0, nil
}

// GetMyDecorations returns the user's backpack items (with expired flags) and current valid equipped map.
func (s *Store) GetMyDecorations(ctx context.Context, accountID string) ([]api.UserDecoration, api.EquippedState, error) {
	ds, err := s.store()
	if err != nil {
		return nil, api.EquippedState{}, err
	}
	nowMillis := s.now().UnixMilli()

	var grants []userDecorationDoc
	if err := ds.Collection("user-decorations").Find(
		ctx,
		datastore.Eq("accountId", accountID),
		datastore.FindOptions{
			Sort: []datastore.SortField{datastore.Asc("slot"), datastore.Desc("grantedAt")},
		},
		&grants,
	); err != nil {
		return nil, api.EquippedState{}, err
	}

	var eqDoc equippedDoc
	eqErr := ds.Collection("user-equipped-decorations").FindOne(ctx, datastore.Eq("accountId", accountID), datastore.FindOneOptions{}, &eqDoc)
	if eqErr != nil && !errors.Is(eqErr, datastore.ErrNotFound) {
		return nil, api.EquippedState{}, eqErr
	}

	itemSet := make(map[string]struct{}, len(grants)+5)
	grantsByItem := make(map[string]userDecorationDoc, len(grants))
	for _, g := range grants {
		grantsByItem[g.ItemID] = g
		itemSet[g.ItemID] = struct{}{}
	}
	for _, itemID := range []string{eqDoc.AvatarFrameItemID, eqDoc.SpaceBgItemID, eqDoc.CommentBubbleItemID, eqDoc.NicknameColorItemID, eqDoc.FanBadgeItemID} {
		if itemID != "" {
			itemSet[itemID] = struct{}{}
		}
	}

	catalogByID := make(map[string]catalogDoc, len(itemSet))
	if len(itemSet) > 0 {
		ids := make([]string, 0, len(itemSet))
		for id := range itemSet {
			ids = append(ids, id)
		}
		var cats []catalogDoc
		if err := ds.Collection("decoration-catalog").Find(ctx, datastore.In("itemId", ids), datastore.FindOptions{}, &cats); err != nil {
			return nil, api.EquippedState{}, err
		}
		for _, c := range cats {
			catalogByID[c.ItemID] = c
		}
	}

	backpack := make([]api.UserDecoration, 0, len(grants))
	for _, g := range grants {
		cat := catalogByID[g.ItemID]
		backpack = append(backpack, api.UserDecoration{
			AccountID:   g.AccountID,
			ItemID:      g.ItemID,
			Slot:        g.Slot,
			Name:        cat.Name,
			Description: cat.Description,
			AssetKey:    cat.AssetKey,
			ColorHex:    cat.ColorHex,
			GrantedAt:   g.GrantedAt,
			ExpiresAt:   g.ExpiresAt,
			Expired:     isExpired(g.ExpiresAt, nowMillis),
			Source:      g.Source,
		})
	}

	activeEquipped := func(itemID, expectedSlot string) string {
		if itemID == "" {
			return ""
		}
		cat, ok := catalogByID[itemID]
		if !ok || !cat.Active || cat.Slot != expectedSlot {
			return ""
		}
		if cat.FreeForAll {
			return itemID
		}
		g, ok := grantsByItem[itemID]
		if !ok || isExpired(g.ExpiresAt, nowMillis) {
			return ""
		}
		return itemID
	}

	equipped := api.EquippedState{
		AvatarFrameItemID:   activeEquipped(eqDoc.AvatarFrameItemID, api.SlotAvatarFrame),
		SpaceBgItemID:       activeEquipped(eqDoc.SpaceBgItemID, api.SlotSpaceBg),
		CommentBubbleItemID: activeEquipped(eqDoc.CommentBubbleItemID, api.SlotCommentBubble),
		NicknameColorItemID: activeEquipped(eqDoc.NicknameColorItemID, api.SlotNicknameColor),
		FanBadgeItemID:      activeEquipped(eqDoc.FanBadgeItemID, api.SlotFanBadge),
		UpdatedAt:           eqDoc.UpdatedAt,
	}
	return backpack, equipped, nil
}

// Equip validates ownership and expiry for every requested slot item, persists the equipped map atomically,
// and immediately invalidates the account's L1 cache entry.
func (s *Store) Equip(ctx context.Context, accountID string, in api.EquipInput) (api.EquippedState, error) {
	ds, err := s.store()
	if err != nil {
		return api.EquippedState{}, err
	}
	nowMillis := s.now().UnixMilli()

	requested := []struct {
		slot   string
		itemID string
	}{
		{api.SlotAvatarFrame, strings.TrimSpace(in.AvatarFrameItemID)},
		{api.SlotSpaceBg, strings.TrimSpace(in.SpaceBgItemID)},
		{api.SlotCommentBubble, strings.TrimSpace(in.CommentBubbleItemID)},
		{api.SlotNicknameColor, strings.TrimSpace(in.NicknameColorItemID)},
		{api.SlotFanBadge, strings.TrimSpace(in.FanBadgeItemID)},
	}

	nonEmptyIDs := make([]string, 0, len(requested))
	seen := make(map[string]struct{}, len(requested))
	for _, r := range requested {
		if r.itemID == "" {
			continue
		}
		if _, dup := seen[r.itemID]; !dup {
			seen[r.itemID] = struct{}{}
			nonEmptyIDs = append(nonEmptyIDs, r.itemID)
		}
	}

	if len(nonEmptyIDs) > 0 {
		var cats []catalogDoc
		if err := ds.Collection("decoration-catalog").Find(
			ctx,
			datastore.And(datastore.In("itemId", nonEmptyIDs), datastore.Eq("active", true)),
			datastore.FindOptions{},
			&cats,
		); err != nil {
			return api.EquippedState{}, err
		}
		catByID := make(map[string]catalogDoc, len(cats))
		for _, c := range cats {
			catByID[c.ItemID] = c
		}

		var needGrantIDs []string
		for _, r := range requested {
			if r.itemID == "" {
				continue
			}
			cat, ok := catByID[r.itemID]
			if !ok || !cat.Active {
				return api.EquippedState{}, api.ErrItemNotFound
			}
			if cat.Slot != r.slot {
				return api.EquippedState{}, api.ErrSlotMismatch
			}
			if !cat.FreeForAll {
				needGrantIDs = append(needGrantIDs, r.itemID)
			}
		}

		if len(needGrantIDs) > 0 {
			var grants []userDecorationDoc
			if err := ds.Collection("user-decorations").Find(
				ctx,
				datastore.And(datastore.Eq("accountId", accountID), datastore.In("itemId", needGrantIDs)),
				datastore.FindOptions{},
				&grants,
			); err != nil {
				return api.EquippedState{}, err
			}
			grantByID := make(map[string]userDecorationDoc, len(grants))
			for _, g := range grants {
				grantByID[g.ItemID] = g
			}
			for _, itemID := range needGrantIDs {
				g, ok := grantByID[itemID]
				if !ok {
					return api.EquippedState{}, api.ErrNotOwned
				}
				if isExpired(g.ExpiresAt, nowMillis) {
					return api.EquippedState{}, api.ErrItemExpired
				}
			}
		}
	}

	doc := equippedDoc{
		AccountID:           accountID,
		AvatarFrameItemID:   requested[0].itemID,
		SpaceBgItemID:       requested[1].itemID,
		CommentBubbleItemID: requested[2].itemID,
		NicknameColorItemID: requested[3].itemID,
		FanBadgeItemID:      requested[4].itemID,
		UpdatedAt:           nowMillis,
	}
	var saved equippedDoc
	err = ds.Collection("user-equipped-decorations").FindOneAndUpdate(
		ctx,
		datastore.Eq("accountId", accountID),
		datastore.NewMutation().
			Set("accountId", doc.AccountID).
			Set("avatarFrameItemId", doc.AvatarFrameItemID).
			Set("spaceBgItemId", doc.SpaceBgItemID).
			Set("commentBubbleItemId", doc.CommentBubbleItemID).
			Set("nicknameColorItemId", doc.NicknameColorItemID).
			Set("fanBadgeItemId", doc.FanBadgeItemID).
			Set("updatedAt", doc.UpdatedAt),
		datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
		&saved,
	)
	if err != nil {
		return api.EquippedState{}, err
	}
	s.invalidate(accountID)
	return api.EquippedState{
		AvatarFrameItemID:   saved.AvatarFrameItemID,
		SpaceBgItemID:       saved.SpaceBgItemID,
		CommentBubbleItemID: saved.CommentBubbleItemID,
		NicknameColorItemID: saved.NicknameColorItemID,
		FanBadgeItemID:      saved.FanBadgeItemID,
		UpdatedAt:           saved.UpdatedAt,
	}, nil
}

func dedupeTrimmedIDs(ids []string) []string {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(ids))
	out := make([]string, 0, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func mergeAbsoluteExpiry(hasExisting bool, existingExpiresAt, requestedExpiresAt int64) int64 {
	if requestedExpiresAt <= 0 {
		return 0
	}
	if hasExisting && existingExpiresAt <= 0 {
		return 0
	}
	if hasExisting && existingExpiresAt > requestedExpiresAt {
		return existingExpiresAt
	}
	return requestedExpiresAt
}

func computeDurationExpiry(hasExisting bool, existingExpiresAt, nowMillis int64, durationDays int) int64 {
	if durationDays <= 0 {
		return 0
	}
	if hasExisting && existingExpiresAt <= 0 {
		return 0
	}
	base := nowMillis
	if hasExisting && existingExpiresAt > base {
		base = existingExpiresAt
	}
	return base + int64(durationDays)*dayMillis
}

type grantExpirySpec struct {
	permanent      bool
	absoluteMillis int64
	durationDays   int
}

func upsertGrantDoc(ctx context.Context, col datastore.Collection, accountID string, cat catalogDoc, nowMillis int64, source string, spec grantExpirySpec) (userDecorationDoc, error) {
	filter := datastore.And(datastore.Eq("accountId", accountID), datastore.Eq("itemId", cat.ItemID))
	if spec.permanent {
		var saved userDecorationDoc
		err := col.FindOneAndUpdate(
			ctx,
			filter,
			datastore.NewMutation().
				Set("accountId", accountID).
				Set("itemId", cat.ItemID).
				Set("slot", cat.Slot).
				Set("grantedAt", nowMillis).
				Set("source", source).
				Unset("expiresAt"),
			datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
			&saved,
		)
		return saved, err
	}

	var existing userDecorationDoc
	findErr := col.FindOne(ctx, filter, datastore.FindOneOptions{}, &existing)
	hasExisting := findErr == nil
	if findErr != nil && !errors.Is(findErr, datastore.ErrNotFound) {
		return userDecorationDoc{}, findErr
	}

	var nextExp int64
	if spec.durationDays > 0 {
		nextExp = computeDurationExpiry(hasExisting, existing.ExpiresAt, nowMillis, spec.durationDays)
	} else {
		nextExp = mergeAbsoluteExpiry(hasExisting, existing.ExpiresAt, spec.absoluteMillis)
	}

	if !hasExisting {
		doc := userDecorationDoc{
			AccountID: accountID,
			ItemID:    cat.ItemID,
			Slot:      cat.Slot,
			GrantedAt: nowMillis,
			ExpiresAt: nextExp,
			Source:    source,
		}
		if err := col.InsertOne(ctx, doc); err != nil {
			return userDecorationDoc{}, err
		}
		return doc, nil
	}

	mut := datastore.NewMutation().
		Set("accountId", accountID).
		Set("itemId", cat.ItemID).
		Set("slot", cat.Slot).
		Set("grantedAt", nowMillis).
		Set("source", source)
	if nextExp > 0 {
		mut = mut.Set("expiresAt", nextExp)
	} else {
		mut = mut.Unset("expiresAt")
	}
	var saved userDecorationDoc
	err := col.FindOneAndUpdate(
		ctx,
		filter,
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&saved,
	)
	return saved, err
}

// BatchCatalogItems returns catalog metadata for the requested itemIDs, including inactive entries.
func (s *Store) BatchCatalogItems(ctx context.Context, itemIDs []string) (map[string]api.DecorationCatalogSummary, error) {
	out := make(map[string]api.DecorationCatalogSummary, len(itemIDs))
	uniqueIDs := dedupeTrimmedIDs(itemIDs)
	if len(uniqueIDs) == 0 {
		return out, nil
	}
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	var docs []catalogDoc
	if err := ds.Collection("decoration-catalog").Find(ctx, datastore.In("itemId", uniqueIDs), datastore.FindOptions{}, &docs); err != nil {
		return nil, err
	}
	for _, c := range docs {
		out[c.ItemID] = api.DecorationCatalogSummary{
			ItemID:     c.ItemID,
			Slot:       c.Slot,
			Name:       c.Name,
			AssetKey:   c.AssetKey,
			ColorHex:   c.ColorHex,
			FreeForAll: c.FreeForAll,
			Active:     c.Active,
		}
	}
	return out, nil
}

// Grant grants or monotonically extends a decoration item for a user and invalidates L1 cache.
// Existing permanent grants remain permanent, requested permanent grants (ExpiresAt <= 0) upgrade
// existing grants to permanent, and finite grants preserve max(existing.ExpiresAt, new.ExpiresAt).
func (s *Store) Grant(ctx context.Context, in api.GrantDecorationInput) (api.UserDecoration, error) {
	accountID := strings.TrimSpace(in.AccountID)
	if accountID == "" {
		return api.UserDecoration{}, api.ErrInvalidInput
	}
	itemID := strings.TrimSpace(in.ItemID)
	if itemID == "" {
		return api.UserDecoration{}, api.ErrItemNotFound
	}
	ds, err := s.store()
	if err != nil {
		return api.UserDecoration{}, err
	}
	var cat catalogDoc
	err = ds.Collection("decoration-catalog").FindOne(
		ctx,
		datastore.And(datastore.Eq("itemId", itemID), datastore.Eq("active", true)),
		datastore.FindOneOptions{},
		&cat,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.UserDecoration{}, api.ErrItemNotFound
	}
	if err != nil {
		return api.UserDecoration{}, err
	}
	nowMillis := s.now().UnixMilli()
	source := strings.TrimSpace(in.Source)
	if source == "" {
		source = "admin_grant"
	}
	spec := grantExpirySpec{permanent: true}
	if in.ExpiresAt > 0 {
		spec = grantExpirySpec{absoluteMillis: in.ExpiresAt}
	}
	col := ds.Collection("user-decorations")
	var saved userDecorationDoc
	for attempt := 0; attempt < 5; attempt++ {
		err = s.withinTx(ctx, func(txCtx context.Context) error {
			var upsertErr error
			saved, upsertErr = upsertGrantDoc(txCtx, col, accountID, cat, nowMillis, source, spec)
			return upsertErr
		})
		if err == nil || !errors.Is(err, datastore.ErrDuplicateKey) {
			break
		}
	}
	if err != nil {
		return api.UserDecoration{}, err
	}
	s.invalidate(accountID)
	return api.UserDecoration{
		AccountID:   saved.AccountID,
		ItemID:      saved.ItemID,
		Slot:        saved.Slot,
		Name:        cat.Name,
		Description: cat.Description,
		AssetKey:    cat.AssetKey,
		ColorHex:    cat.ColorHex,
		GrantedAt:   saved.GrantedAt,
		ExpiresAt:   saved.ExpiresAt,
		Expired:     isExpired(saved.ExpiresAt, nowMillis),
		Source:      saved.Source,
	}, nil
}

// GrantItems validates that every requested itemID exists and is active, then grants or
// monotonically extends each item for accountID and invalidates the account's equipped L1 cache.
func (s *Store) GrantItems(ctx context.Context, in api.GrantItemsInput) ([]api.DecorationGrantResult, error) {
	accountID := strings.TrimSpace(in.AccountID)
	if accountID == "" || in.DurationDays < 0 || int64(in.DurationDays) > math.MaxInt64/dayMillis {
		return nil, api.ErrInvalidInput
	}
	if len(in.ItemIDs) == 0 {
		return []api.DecorationGrantResult{}, nil
	}
	uniqueIDs := make([]string, 0, len(in.ItemIDs))
	seen := make(map[string]struct{}, len(in.ItemIDs))
	for _, raw := range in.ItemIDs {
		id := strings.TrimSpace(raw)
		if id == "" {
			return nil, api.ErrInvalidInput
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		uniqueIDs = append(uniqueIDs, id)
	}
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	var cats []catalogDoc
	if err := ds.Collection("decoration-catalog").Find(
		ctx,
		datastore.And(datastore.In("itemId", uniqueIDs), datastore.Eq("active", true)),
		datastore.FindOptions{},
		&cats,
	); err != nil {
		return nil, err
	}
	catByID := make(map[string]catalogDoc, len(cats))
	for _, c := range cats {
		if c.Active {
			catByID[c.ItemID] = c
		}
	}
	for _, id := range uniqueIDs {
		if _, ok := catByID[id]; !ok {
			return nil, api.ErrItemNotFound
		}
	}

	nowMillis := in.Now
	if nowMillis <= 0 {
		nowMillis = s.now().UnixMilli()
	}
	source := strings.TrimSpace(in.Source)
	if source == "" {
		source = "grant"
	}
	spec := grantExpirySpec{permanent: true}
	if in.DurationDays > 0 {
		spec = grantExpirySpec{durationDays: in.DurationDays}
	}

	col := ds.Collection("user-decorations")
	var results []api.DecorationGrantResult
	run := func(txCtx context.Context) error {
		results = make([]api.DecorationGrantResult, 0, len(uniqueIDs))
		for _, id := range uniqueIDs {
			cat := catByID[id]
			saved, upsertErr := upsertGrantDoc(txCtx, col, accountID, cat, nowMillis, source, spec)
			if upsertErr != nil {
				return upsertErr
			}
			results = append(results, api.DecorationGrantResult{
				ItemID:    saved.ItemID,
				Slot:      saved.Slot,
				GrantedAt: saved.GrantedAt,
				ExpiresAt: saved.ExpiresAt,
			})
		}
		return nil
	}
	for attempt := 0; attempt < 5; attempt++ {
		err = s.withinTx(ctx, run)
		if err == nil || !errors.Is(err, datastore.ErrDuplicateKey) {
			break
		}
	}
	if err != nil {
		return nil, err
	}
	s.invalidate(accountID)
	return results, nil
}

// RevokeItems removes a batch of user decoration grants, atomically unequips any matching
// equipped slots, invalidates the account's equipped L1 cache, and returns the count removed.
func (s *Store) RevokeItems(ctx context.Context, accountID string, itemIDs []string) (int, error) {
	accountID = strings.TrimSpace(accountID)
	uniqueIDs := dedupeTrimmedIDs(itemIDs)
	if accountID == "" || len(uniqueIDs) == 0 {
		return 0, nil
	}
	ds, err := s.store()
	if err != nil {
		return 0, err
	}
	itemSet := make(map[string]struct{}, len(uniqueIDs))
	for _, id := range uniqueIDs {
		itemSet[id] = struct{}{}
	}
	nowMillis := s.now().UnixMilli()
	var deleted int

	err = s.withinTx(ctx, func(txCtx context.Context) error {
		delCount, delErr := ds.Collection("user-decorations").DeleteMany(
			txCtx,
			datastore.And(datastore.Eq("accountId", accountID), datastore.In("itemId", uniqueIDs)),
		)
		if delErr != nil {
			return delErr
		}
		deleted = int(delCount)

		var eq equippedDoc
		eqErr := ds.Collection("user-equipped-decorations").FindOne(txCtx, datastore.Eq("accountId", accountID), datastore.FindOneOptions{}, &eq)
		if errors.Is(eqErr, datastore.ErrNotFound) {
			return nil
		}
		if eqErr != nil {
			return eqErr
		}
		mut := datastore.NewMutation()
		if _, ok := itemSet[eq.AvatarFrameItemID]; ok {
			mut = mut.Set("avatarFrameItemId", "")
		}
		if _, ok := itemSet[eq.SpaceBgItemID]; ok {
			mut = mut.Set("spaceBgItemId", "")
		}
		if _, ok := itemSet[eq.CommentBubbleItemID]; ok {
			mut = mut.Set("commentBubbleItemId", "")
		}
		if _, ok := itemSet[eq.NicknameColorItemID]; ok {
			mut = mut.Set("nicknameColorItemId", "")
		}
		if _, ok := itemSet[eq.FanBadgeItemID]; ok {
			mut = mut.Set("fanBadgeItemId", "")
		}
		if !mut.IsEmpty() {
			mut = mut.Set("updatedAt", nowMillis)
			_, updErr := ds.Collection("user-equipped-decorations").UpdateOne(
				txCtx,
				datastore.Eq("accountId", accountID),
				mut,
				false,
			)
			return updErr
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	s.invalidate(accountID)
	return deleted, nil
}

// Revoke removes a user's decoration grant, atomically unequips it if currently equipped,
// and invalidates L1 cache.
func (s *Store) Revoke(ctx context.Context, accountID, itemID string) (bool, error) {
	accountID = strings.TrimSpace(accountID)
	itemID = strings.TrimSpace(itemID)
	if accountID == "" || itemID == "" {
		if _, err := s.store(); err != nil {
			return false, err
		}
		return false, nil
	}
	deleted, err := s.RevokeItems(ctx, accountID, []string{itemID})
	if err != nil {
		return false, err
	}
	return deleted > 0, nil
}

// AnonymizeAccount clears equipped decorations and user decoration grants on account anonymization.
func (s *Store) AnonymizeAccount(ctx context.Context, accountID string) error {
	if accountID == "" {
		return nil
	}
	ds, err := s.store()
	if err != nil {
		return err
	}
	if _, err := ds.Collection("user-equipped-decorations").DeleteOne(ctx, datastore.Eq("accountId", accountID)); err != nil {
		return err
	}
	if _, err := ds.Collection("user-decorations").DeleteMany(ctx, datastore.Eq("accountId", accountID)); err != nil {
		return err
	}
	s.invalidate(accountID)
	return nil
}

type exportPayload struct {
	Backpack []exportItem   `json:"backpack"`
	Equipped exportEquipped `json:"equipped"`
}

type exportItem struct {
	ItemID    string `json:"itemId"`
	Slot      string `json:"slot"`
	Name      string `json:"name,omitempty"`
	GrantedAt string `json:"grantedAt"`
	ExpiresAt string `json:"expiresAt,omitempty"`
	Expired   bool   `json:"expired"`
	Source    string `json:"source,omitempty"`
}

type exportEquipped struct {
	AvatarFrameItemID   string `json:"avatarFrameItemId,omitempty"`
	SpaceBgItemID       string `json:"spaceBgItemId,omitempty"`
	CommentBubbleItemID string `json:"commentBubbleItemId,omitempty"`
	NicknameColorItemID string `json:"nicknameColorItemId,omitempty"`
	FanBadgeItemID      string `json:"fanBadgeItemId,omitempty"`
	UpdatedAt           string `json:"updatedAt,omitempty"`
}

func formatExportMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

// ExportAccountData serializes the user's decoration backpack and equipped state.
func (s *Store) ExportAccountData(ctx context.Context, accountID string) ([]byte, error) {
	backpack, equipped, err := s.GetMyDecorations(ctx, accountID)
	if err != nil {
		return nil, err
	}
	items := make([]exportItem, 0, len(backpack))
	for _, b := range backpack {
		items = append(items, exportItem{
			ItemID:    b.ItemID,
			Slot:      b.Slot,
			Name:      b.Name,
			GrantedAt: formatExportMillis(b.GrantedAt),
			ExpiresAt: formatExportMillis(b.ExpiresAt),
			Expired:   b.Expired,
			Source:    b.Source,
		})
	}
	payload := exportPayload{
		Backpack: items,
		Equipped: exportEquipped{
			AvatarFrameItemID:   equipped.AvatarFrameItemID,
			SpaceBgItemID:       equipped.SpaceBgItemID,
			CommentBubbleItemID: equipped.CommentBubbleItemID,
			NicknameColorItemID: equipped.NicknameColorItemID,
			FanBadgeItemID:      equipped.FanBadgeItemID,
			UpdatedAt:           formatExportMillis(equipped.UpdatedAt),
		},
	}
	return json.MarshalIndent(payload, "", "  ")
}
