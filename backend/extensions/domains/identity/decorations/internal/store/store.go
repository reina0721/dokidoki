package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/decorations/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	equippedCacheNamespace  = "decorations-equipped"
	equippedCacheMaxEntries = 8192
	equippedCacheDefaultTTL = 30 * time.Second
)

var errDatabaseUnavailable = errors.New("decorations database unavailable")

type catalogDoc struct {
	ItemID      string `bson:"itemId"`
	Slot        string `bson:"slot"`
	Name        string `bson:"name"`
	Description string `bson:"description"`
	AssetKey    string `bson:"assetKey"`
	ColorHex    string `bson:"colorHex"`
	FreeForAll  bool   `bson:"freeForAll"`
	Active      bool   `bson:"active"`
	CreatedAt   int64  `bson:"createdAt"`
	UpdatedAt   int64  `bson:"updatedAt"`
}

type userDecorationDoc struct {
	AccountID string `bson:"accountId"`
	ItemID    string `bson:"itemId"`
	Slot      string `bson:"slot"`
	GrantedAt int64  `bson:"grantedAt"`
	ExpiresAt int64  `bson:"expiresAt,omitempty"`
	Source    string `bson:"source"`
}

type equippedDoc struct {
	AccountID           string `bson:"accountId"`
	AvatarFrameItemID   string `bson:"avatarFrameItemId"`
	SpaceBgItemID       string `bson:"spaceBgItemId"`
	CommentBubbleItemID string `bson:"commentBubbleItemId"`
	NicknameColorItemID string `bson:"nicknameColorItemId"`
	FanBadgeItemID      string `bson:"fanBadgeItemId"`
	UpdatedAt           int64  `bson:"updatedAt"`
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

// Store implements api.Store, api.DecorationReader, and api.StickerValidator.
type Store struct {
	db    docconn.Connection
	tx    transaction.Transactor
	cache hotcache.Namespace
	clock clock.Source
}

// New builds a decorations store backed by MongoDB and an optional hotcache namespace.
func New(db docconn.Connection, tx transaction.Transactor, cache hotcache.Factory, clk clock.Source) (*Store, error) {
	s := &Store{
		db:    db,
		tx:    tx,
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

func (s *Store) database() (*mongo.Database, error) {
	db := docconn.Database(s.db)
	if db == nil {
		return nil, errDatabaseUnavailable
	}
	return db, nil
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
	if s.tx != nil {
		return s.tx.Within(ctx, fn)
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

	db, err := s.database()
	if err != nil {
		return nil, err
	}

	eqCur, err := db.Collection("user-equipped-decorations").Find(ctx, bson.M{"accountId": bson.M{"$in": misses}})
	if err != nil {
		return nil, err
	}
	var eqDocs []equippedDoc
	if err := eqCur.All(ctx, &eqDocs); err != nil {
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
		catCur, err := db.Collection("decoration-catalog").Find(ctx, bson.M{
			"itemId": bson.M{"$in": itemIDs},
			"active": true,
		})
		if err != nil {
			return nil, err
		}
		var catDocs []catalogDoc
		if err := catCur.All(ctx, &catDocs); err != nil {
			return nil, err
		}
		for _, c := range catDocs {
			catalogByID[c.ItemID] = c
		}

		grantCur, err := db.Collection("user-decorations").Find(ctx, bson.M{
			"accountId": bson.M{"$in": misses},
			"itemId":    bson.M{"$in": itemIDs},
		})
		if err != nil {
			return nil, err
		}
		var grantDocs []userDecorationDoc
		if err := grantCur.All(ctx, &grantDocs); err != nil {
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
	db, err := s.database()
	if err != nil {
		return false, err
	}
	var cat catalogDoc
	err = db.Collection("decoration-catalog").FindOne(ctx, bson.M{
		"itemId": stickerID,
		"slot":   api.SlotSticker,
		"active": true,
	}).Decode(&cat)
	if errors.Is(err, mongo.ErrNoDocuments) {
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
	err = db.Collection("user-decorations").FindOne(ctx, bson.M{
		"accountId": accountID,
		"itemId":    stickerID,
	}).Decode(&grant)
	if errors.Is(err, mongo.ErrNoDocuments) {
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
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	filter := bson.M{"active": true}
	if slot != "" {
		filter["slot"] = slot
	}
	cur, err := db.Collection("decoration-catalog").Find(
		ctx,
		filter,
		options.Find().SetSort(bson.D{{Key: "slot", Value: 1}, {Key: "createdAt", Value: -1}, {Key: "itemId", Value: 1}}),
	)
	if err != nil {
		return nil, err
	}
	var docs []catalogDoc
	if err := cur.All(ctx, &docs); err != nil {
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
	db, err := s.database()
	if err != nil {
		return api.CatalogItem{}, err
	}
	var saved catalogDoc
	err = db.Collection("decoration-catalog").FindOneAndUpdate(
		ctx,
		bson.M{"itemId": itemID},
		bson.M{
			"$set": bson.M{
				"slot":        in.Slot,
				"name":        name,
				"description": desc,
				"assetKey":    strings.TrimSpace(in.AssetKey),
				"colorHex":    strings.TrimSpace(in.ColorHex),
				"freeForAll":  in.FreeForAll,
				"active":      in.Active,
				"updatedAt":   nowMillis,
			},
			"$setOnInsert": bson.M{
				"itemId":    itemID,
				"createdAt": nowMillis,
			},
		},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&saved)
	if err != nil {
		return api.CatalogItem{}, err
	}
	s.purgeCache()
	return toAPICatalogItem(saved), nil
}

// DeleteCatalog deletes a catalog item and purges equipped cache.
func (s *Store) DeleteCatalog(ctx context.Context, itemID string) (bool, error) {
	db, err := s.database()
	if err != nil {
		return false, err
	}
	res, err := db.Collection("decoration-catalog").DeleteOne(ctx, bson.M{"itemId": itemID})
	if err != nil {
		return false, err
	}
	if res.DeletedCount > 0 {
		s.purgeCache()
	}
	return res.DeletedCount > 0, nil
}

// GetMyDecorations returns the user's backpack items (with expired flags) and current valid equipped map.
func (s *Store) GetMyDecorations(ctx context.Context, accountID string) ([]api.UserDecoration, api.EquippedState, error) {
	db, err := s.database()
	if err != nil {
		return nil, api.EquippedState{}, err
	}
	nowMillis := s.now().UnixMilli()

	grantCur, err := db.Collection("user-decorations").Find(
		ctx,
		bson.M{"accountId": accountID},
		options.Find().SetSort(bson.D{{Key: "slot", Value: 1}, {Key: "grantedAt", Value: -1}}),
	)
	if err != nil {
		return nil, api.EquippedState{}, err
	}
	var grants []userDecorationDoc
	if err := grantCur.All(ctx, &grants); err != nil {
		return nil, api.EquippedState{}, err
	}

	var eqDoc equippedDoc
	eqErr := db.Collection("user-equipped-decorations").FindOne(ctx, bson.M{"accountId": accountID}).Decode(&eqDoc)
	if eqErr != nil && !errors.Is(eqErr, mongo.ErrNoDocuments) {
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
		catCur, err := db.Collection("decoration-catalog").Find(ctx, bson.M{"itemId": bson.M{"$in": ids}})
		if err != nil {
			return nil, api.EquippedState{}, err
		}
		var cats []catalogDoc
		if err := catCur.All(ctx, &cats); err != nil {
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
	db, err := s.database()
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
		catCur, err := db.Collection("decoration-catalog").Find(ctx, bson.M{
			"itemId": bson.M{"$in": nonEmptyIDs},
			"active": true,
		})
		if err != nil {
			return api.EquippedState{}, err
		}
		var cats []catalogDoc
		if err := catCur.All(ctx, &cats); err != nil {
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
			grantCur, err := db.Collection("user-decorations").Find(ctx, bson.M{
				"accountId": accountID,
				"itemId":    bson.M{"$in": needGrantIDs},
			})
			if err != nil {
				return api.EquippedState{}, err
			}
			var grants []userDecorationDoc
			if err := grantCur.All(ctx, &grants); err != nil {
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
	err = db.Collection("user-equipped-decorations").FindOneAndUpdate(
		ctx,
		bson.M{"accountId": accountID},
		bson.M{"$set": bson.M{
			"accountId":           doc.AccountID,
			"avatarFrameItemId":   doc.AvatarFrameItemID,
			"spaceBgItemId":       doc.SpaceBgItemID,
			"commentBubbleItemId": doc.CommentBubbleItemID,
			"nicknameColorItemId": doc.NicknameColorItemID,
			"fanBadgeItemId":      doc.FanBadgeItemID,
			"updatedAt":           doc.UpdatedAt,
		}},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&saved)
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

// Grant grants or refreshes a decoration item for a user and invalidates L1 cache.
func (s *Store) Grant(ctx context.Context, in api.GrantDecorationInput) (api.UserDecoration, error) {
	db, err := s.database()
	if err != nil {
		return api.UserDecoration{}, err
	}
	var cat catalogDoc
	err = db.Collection("decoration-catalog").FindOne(ctx, bson.M{
		"itemId": in.ItemID,
		"active": true,
	}).Decode(&cat)
	if errors.Is(err, mongo.ErrNoDocuments) {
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
	setDoc := bson.M{
		"accountId": in.AccountID,
		"itemId":    cat.ItemID,
		"slot":      cat.Slot,
		"grantedAt": nowMillis,
		"source":    source,
	}
	update := bson.M{"$set": setDoc}
	if in.ExpiresAt > 0 {
		setDoc["expiresAt"] = in.ExpiresAt
	} else {
		update["$unset"] = bson.M{"expiresAt": ""}
	}
	var saved userDecorationDoc
	err = db.Collection("user-decorations").FindOneAndUpdate(
		ctx,
		bson.M{"accountId": in.AccountID, "itemId": cat.ItemID},
		update,
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&saved)
	if err != nil {
		return api.UserDecoration{}, err
	}
	s.invalidate(in.AccountID)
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

// Revoke removes a user's decoration grant, atomically unequips it if currently equipped,
// and invalidates L1 cache.
func (s *Store) Revoke(ctx context.Context, accountID, itemID string) (bool, error) {
	db, err := s.database()
	if err != nil {
		return false, err
	}
	nowMillis := s.now().UnixMilli()
	var deleted bool

	err = s.withinTx(ctx, func(txCtx context.Context) error {
		res, delErr := db.Collection("user-decorations").DeleteOne(txCtx, bson.M{
			"accountId": accountID,
			"itemId":    itemID,
		})
		if delErr != nil {
			return delErr
		}
		deleted = res.DeletedCount > 0

		var eq equippedDoc
		eqErr := db.Collection("user-equipped-decorations").FindOne(txCtx, bson.M{"accountId": accountID}).Decode(&eq)
		if errors.Is(eqErr, mongo.ErrNoDocuments) {
			return nil
		}
		if eqErr != nil {
			return eqErr
		}
		clearSet := bson.M{}
		if eq.AvatarFrameItemID == itemID {
			clearSet["avatarFrameItemId"] = ""
		}
		if eq.SpaceBgItemID == itemID {
			clearSet["spaceBgItemId"] = ""
		}
		if eq.CommentBubbleItemID == itemID {
			clearSet["commentBubbleItemId"] = ""
		}
		if eq.NicknameColorItemID == itemID {
			clearSet["nicknameColorItemId"] = ""
		}
		if eq.FanBadgeItemID == itemID {
			clearSet["fanBadgeItemId"] = ""
		}
		if len(clearSet) > 0 {
			clearSet["updatedAt"] = nowMillis
			_, updErr := db.Collection("user-equipped-decorations").UpdateOne(
				txCtx,
				bson.M{"accountId": accountID},
				bson.M{"$set": clearSet},
			)
			return updErr
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	s.invalidate(accountID)
	return deleted, nil
}

// AnonymizeAccount clears equipped decorations and user decoration grants on account anonymization.
func (s *Store) AnonymizeAccount(ctx context.Context, accountID string) error {
	if accountID == "" {
		return nil
	}
	db, err := s.database()
	if err != nil {
		return err
	}
	if _, err := db.Collection("user-equipped-decorations").DeleteOne(ctx, bson.M{"accountId": accountID}); err != nil {
		return err
	}
	if _, err := db.Collection("user-decorations").DeleteMany(ctx, bson.M{"accountId": accountID}); err != nil {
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
