package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/billing"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/api"
)

type mallSKUDoc struct {
	SKUID                   string   `store:"skuId"`
	Title                   string   `store:"title"`
	Description             string   `store:"description"`
	CoverKey                string   `store:"coverKey"`
	BundleType              string   `store:"bundleType"`
	DecorationItemIDs       []string `store:"decorationItemIds"`
	GrantDurationDays       int      `store:"grantDurationDays"`
	PriceCents              int64    `store:"priceCents"`
	VIPPriceCents           int64    `store:"vipPriceCents"`
	Currency                string   `store:"currency"`
	StockLimit              int64    `store:"stockLimit"`
	StockSold               int64    `store:"stockSold"`
	CoBrandCreatorAccountID string   `store:"coBrandCreatorAccountId"`
	CoBrandSplitBps         int      `store:"coBrandSplitBps"`
	Active                  bool     `store:"active"`
	CreatedAt               int64    `store:"createdAt"`
	UpdatedAt               int64    `store:"updatedAt"`
}

func (d mallSKUDoc) toAPI() api.MallSKU {
	return api.MallSKU{
		SKUID:                   d.SKUID,
		Title:                   d.Title,
		Description:             d.Description,
		CoverKey:                d.CoverKey,
		BundleType:              d.BundleType,
		DecorationItemIDs:       append([]string(nil), d.DecorationItemIDs...),
		GrantDurationDays:       d.GrantDurationDays,
		PriceCents:              d.PriceCents,
		VIPPriceCents:           d.VIPPriceCents,
		Currency:                d.Currency,
		StockLimit:              d.StockLimit,
		StockSold:               d.StockSold,
		CoBrandCreatorAccountID: d.CoBrandCreatorAccountID,
		CoBrandSplitBps:         d.CoBrandSplitBps,
		Active:                  d.Active,
		CreatedAt:               d.CreatedAt,
		UpdatedAt:               d.UpdatedAt,
	}
}

type grantResultDoc struct {
	ItemID    string `store:"itemId"`
	Slot      string `store:"slot"`
	GrantedAt int64  `store:"grantedAt"`
	ExpiresAt int64  `store:"expiresAt"`
}

type mallOrderDoc struct {
	OrderID                 string           `store:"orderId"`
	BuyerAccountID          string           `store:"buyerAccountId"`
	SKUID                   string           `store:"skuId"`
	SKUTitle                string           `store:"skuTitle"`
	DecorationItemIDs       []string         `store:"decorationItemIds"`
	GrantDurationDays       int              `store:"grantDurationDays"`
	AmountCents             int64            `store:"amountCents"`
	Currency                string           `store:"currency"`
	VIPDiscountApplied      bool             `store:"vipDiscountApplied"`
	CoBrandCreatorAccountID string           `store:"coBrandCreatorAccountId"`
	CoBrandShareCents       int64            `store:"coBrandShareCents"`
	SettlementTxID          string           `store:"settlementTxId"`
	Status                  string           `store:"status"`
	GrantResults            []grantResultDoc `store:"grantResults"`
	IdempotencyKey          string           `store:"idempotencyKey,omitempty"`
	CreatedAt               int64            `store:"createdAt"`
	UpdatedAt               int64            `store:"updatedAt"`
}

func (d mallOrderDoc) toAPI() api.MallOrder {
	grants := make([]api.DecorationGrantResult, len(d.GrantResults))
	for i, g := range d.GrantResults {
		grants[i] = api.DecorationGrantResult{
			ItemID:    g.ItemID,
			Slot:      g.Slot,
			GrantedAt: g.GrantedAt,
			ExpiresAt: g.ExpiresAt,
		}
	}
	return api.MallOrder{
		OrderID:                 d.OrderID,
		BuyerAccountID:          d.BuyerAccountID,
		SKUID:                   d.SKUID,
		SKUTitle:                d.SKUTitle,
		DecorationItemIDs:       append([]string(nil), d.DecorationItemIDs...),
		GrantDurationDays:       d.GrantDurationDays,
		AmountCents:             d.AmountCents,
		Currency:                d.Currency,
		VIPDiscountApplied:      d.VIPDiscountApplied,
		CoBrandCreatorAccountID: d.CoBrandCreatorAccountID,
		CoBrandShareCents:       d.CoBrandShareCents,
		SettlementTxID:          d.SettlementTxID,
		Status:                  d.Status,
		GrantResults:            grants,
		IdempotencyKey:          d.IdempotencyKey,
		CreatedAt:               d.CreatedAt,
		UpdatedAt:               d.UpdatedAt,
	}
}

func sanitizeStringIDs(raw []string) []string {
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, s := range raw {
		v := strings.TrimSpace(s)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

// EffectiveMallSKUPrice computes the effective checkout price for a decoration mall SKU.
func EffectiveMallSKUPrice(sku api.MallSKU, isVIP bool) (priceCents int64, vipApplied bool) {
	if isVIP && sku.VIPPriceCents >= 0 && sku.VIPPriceCents < sku.PriceCents {
		return sku.VIPPriceCents, true
	}
	return sku.PriceCents, false
}

// ListMallSKUs lists decoration mall SKUs filtered by bundleType and active flag.
func (s *StorefrontStore) ListMallSKUs(ctx context.Context, q api.ListMallSKUsQuery) ([]api.MallSKU, int64, error) {
	col, err := s.col(colMallSKUs)
	if err != nil {
		return nil, 0, err
	}
	_, pageSize, skip := normalizePage(q.Page, q.PageSize)
	var conds []datastore.Filter
	if !q.IncludeInactive {
		conds = append(conds, datastore.Eq("active", true))
	}
	if bt := strings.TrimSpace(q.BundleType); bt != "" {
		if !api.ValidBundleType(bt) {
			return nil, 0, api.ErrInvalidInput
		}
		conds = append(conds, datastore.Eq("bundleType", bt))
	}
	filter := datastore.And(conds...)

	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []mallSKUDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("skuId")},
		Skip:  skip,
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.MallSKU, 0, len(docs))
	for _, d := range docs {
		out = append(out, d.toAPI())
	}
	return out, total, nil
}

// GetMallSKU fetches one mall SKU by skuID.
func (s *StorefrontStore) GetMallSKU(ctx context.Context, skuID string) (api.MallSKU, bool, error) {
	col, err := s.col(colMallSKUs)
	if err != nil {
		return api.MallSKU{}, false, err
	}
	skuID = strings.TrimSpace(skuID)
	if skuID == "" {
		return api.MallSKU{}, false, nil
	}
	var doc mallSKUDoc
	err = col.FindOne(ctx, datastore.Eq("skuId", skuID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.MallSKU{}, false, nil
	}
	if err != nil {
		return api.MallSKU{}, false, err
	}
	return doc.toAPI(), true, nil
}

// CreateMallSKU creates a new digital decoration mall SKU.
func (s *StorefrontStore) CreateMallSKU(ctx context.Context, in api.CreateMallSKUInput) (api.MallSKU, error) {
	col, err := s.col(colMallSKUs)
	if err != nil {
		return api.MallSKU{}, err
	}
	title := strings.TrimSpace(in.Title)
	desc := strings.TrimSpace(in.Description)
	coverKey := strings.TrimSpace(in.CoverKey)
	items := sanitizeStringIDs(in.DecorationItemIDs)
	if title == "" || utf8.RuneCountInString(title) > api.MaxTitleRunes || utf8.RuneCountInString(desc) > api.MaxSummaryRunes {
		return api.MallSKU{}, api.ErrInvalidInput
	}
	if !api.ValidBundleType(in.BundleType) || len(items) == 0 || in.GrantDurationDays < 0 || in.StockLimit < 0 {
		return api.MallSKU{}, api.ErrInvalidInput
	}
	if in.PriceCents <= 0 || in.VIPPriceCents < 0 || in.VIPPriceCents > in.PriceCents {
		return api.MallSKU{}, api.ErrInvalidInput
	}
	if in.CoBrandSplitBps < 0 || in.CoBrandSplitBps > billing.BasisPointsFull {
		return api.MallSKU{}, api.ErrInvalidInput
	}
	if coverKey != "" && !objectstore.ValidObjectKey(coverKey) {
		return api.MallSKU{}, api.ErrInvalidInput
	}
	cur, err := billing.NormalizeCurrency(in.Currency)
	if err != nil {
		return api.MallSKU{}, api.ErrInvalidInput
	}

	now := s.nowMillis(in.Now)
	skuID := strings.TrimSpace(in.SKUID)
	if skuID == "" {
		skuID, err = s.newUUID(now)
		if err != nil {
			return api.MallSKU{}, err
		}
	}

	doc := mallSKUDoc{
		SKUID:                   skuID,
		Title:                   title,
		Description:             desc,
		CoverKey:                coverKey,
		BundleType:              in.BundleType,
		DecorationItemIDs:       items,
		GrantDurationDays:       in.GrantDurationDays,
		PriceCents:              in.PriceCents,
		VIPPriceCents:           in.VIPPriceCents,
		Currency:                cur,
		StockLimit:              in.StockLimit,
		StockSold:               0,
		CoBrandCreatorAccountID: strings.TrimSpace(in.CoBrandCreatorAccountID),
		CoBrandSplitBps:         in.CoBrandSplitBps,
		Active:                  in.Active,
		CreatedAt:               now,
		UpdatedAt:               now,
	}
	if err := col.InsertOne(ctx, doc); err != nil {
		if isDuplicateKeyErr(err) {
			return api.MallSKU{}, api.ErrInvalidInput
		}
		return api.MallSKU{}, err
	}
	return doc.toAPI(), nil
}

// UpdateMallSKU patches an existing digital decoration mall SKU.
func (s *StorefrontStore) UpdateMallSKU(ctx context.Context, in api.UpdateMallSKUInput) (api.MallSKU, error) {
	col, err := s.col(colMallSKUs)
	if err != nil {
		return api.MallSKU{}, err
	}
	skuID := strings.TrimSpace(in.SKUID)
	if skuID == "" {
		return api.MallSKU{}, api.ErrInvalidInput
	}
	var existing mallSKUDoc
	err = col.FindOne(ctx, datastore.Eq("skuId", skuID), datastore.FindOneOptions{}, &existing)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.MallSKU{}, api.ErrSKUNotFound
	}
	if err != nil {
		return api.MallSKU{}, err
	}

	mut := datastore.NewMutation().Set("updatedAt", s.nowMillis(in.Now))
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if t == "" || utf8.RuneCountInString(t) > api.MaxTitleRunes {
			return api.MallSKU{}, api.ErrInvalidInput
		}
		mut = mut.Set("title", t)
	}
	if in.Description != nil {
		d := strings.TrimSpace(*in.Description)
		if utf8.RuneCountInString(d) > api.MaxSummaryRunes {
			return api.MallSKU{}, api.ErrInvalidInput
		}
		mut = mut.Set("description", d)
	}
	if in.CoverKey != nil {
		ck := strings.TrimSpace(*in.CoverKey)
		if ck != "" && !objectstore.ValidObjectKey(ck) {
			return api.MallSKU{}, api.ErrInvalidInput
		}
		mut = mut.Set("coverKey", ck)
	}
	if in.BundleType != nil {
		if !api.ValidBundleType(*in.BundleType) {
			return api.MallSKU{}, api.ErrInvalidInput
		}
		mut = mut.Set("bundleType", *in.BundleType)
	}
	if in.DecorationItemIDsSet {
		items := sanitizeStringIDs(in.DecorationItemIDs)
		if len(items) == 0 {
			return api.MallSKU{}, api.ErrInvalidInput
		}
		mut = mut.Set("decorationItemIds", items)
	}
	if in.GrantDurationDays != nil {
		if *in.GrantDurationDays < 0 {
			return api.MallSKU{}, api.ErrInvalidInput
		}
		mut = mut.Set("grantDurationDays", *in.GrantDurationDays)
	}
	newPrice := existing.PriceCents
	if in.PriceCents != nil {
		if *in.PriceCents <= 0 {
			return api.MallSKU{}, api.ErrInvalidInput
		}
		newPrice = *in.PriceCents
		mut = mut.Set("priceCents", newPrice)
	}
	newVIPPrice := existing.VIPPriceCents
	if in.VIPPriceCents != nil {
		if *in.VIPPriceCents < 0 {
			return api.MallSKU{}, api.ErrInvalidInput
		}
		newVIPPrice = *in.VIPPriceCents
		mut = mut.Set("vipPriceCents", newVIPPrice)
	}
	if newVIPPrice > newPrice {
		return api.MallSKU{}, api.ErrInvalidInput
	}
	if in.Currency != nil {
		cur, err := billing.NormalizeCurrency(*in.Currency)
		if err != nil {
			return api.MallSKU{}, api.ErrInvalidInput
		}
		mut = mut.Set("currency", cur)
	}
	if in.StockLimit != nil {
		if *in.StockLimit < 0 || (*in.StockLimit > 0 && *in.StockLimit < existing.StockSold) {
			return api.MallSKU{}, api.ErrInvalidInput
		}
		mut = mut.Set("stockLimit", *in.StockLimit)
	}
	if in.CoBrandCreatorAccountID != nil {
		mut = mut.Set("coBrandCreatorAccountId", strings.TrimSpace(*in.CoBrandCreatorAccountID))
	}
	if in.CoBrandSplitBps != nil {
		if *in.CoBrandSplitBps < 0 || *in.CoBrandSplitBps > billing.BasisPointsFull {
			return api.MallSKU{}, api.ErrInvalidInput
		}
		mut = mut.Set("coBrandSplitBps", *in.CoBrandSplitBps)
	}
	if in.Active != nil {
		mut = mut.Set("active", *in.Active)
	}

	var updated mallSKUDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.Eq("skuId", skuID),
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if err != nil {
		return api.MallSKU{}, err
	}
	return updated.toAPI(), nil
}

// DeleteMallSKU removes a mall decoration SKU by skuID.
func (s *StorefrontStore) DeleteMallSKU(ctx context.Context, skuID string) (bool, error) {
	col, err := s.col(colMallSKUs)
	if err != nil {
		return false, err
	}
	skuID = strings.TrimSpace(skuID)
	if skuID == "" {
		return false, api.ErrInvalidInput
	}
	deleted, err := col.DeleteOne(ctx, datastore.Eq("skuId", skuID))
	if err != nil {
		return false, err
	}
	return deleted > 0, nil
}

// PurchaseMallSKU validates decoration items, atomically reserves limited stock, settles payment
// (with co-branded creator ExtraSplit if configured), and grants items idempotently outside DB tx
// (enqueuing heavy retry job "storefront.retry-decoration-grant" on transient grant failures).
func (s *StorefrontStore) PurchaseMallSKU(ctx context.Context, in api.PurchaseMallSKUInput) (api.PurchaseMallSKUOutcome, error) {
	cfg, err := s.requireEnabled(ctx)
	if err != nil {
		return api.PurchaseMallSKUOutcome{}, err
	}
	ds, err := s.requireStore()
	if err != nil {
		return api.PurchaseMallSKUOutcome{}, err
	}
	buyerID := strings.TrimSpace(in.BuyerAccountID)
	skuID := strings.TrimSpace(in.SKUID)
	if buyerID == "" || skuID == "" {
		return api.PurchaseMallSKUOutcome{}, api.ErrInvalidInput
	}
	now := s.nowMillis(in.Now)
	idemKey := strings.TrimSpace(in.IdempotencyKey)

	// 0. Check idempotent replay first (resuming any pre-settlement pending order left by an interrupted attempt).
	if idemKey != "" {
		var replay mallOrderDoc
		if err := ds.Collection(colMallOrders).FindOne(
			ctx,
			datastore.And(datastore.Eq("buyerAccountId", buyerID), datastore.Eq("idempotencyKey", idemKey)),
			datastore.FindOneOptions{},
			&replay,
		); err == nil {
			if replay.Status == api.MallOrderStatusPending {
				if replay.SKUID != skuID {
					return api.PurchaseMallSKUOutcome{}, api.ErrInvalidInput
				}
				return s.settlePendingMallOrder(ctx, ds, replay, now, true)
			}
			return api.PurchaseMallSKUOutcome{Order: replay.toAPI(), Idempotent: true}, nil
		}
	}

	// 1. Fetch SKU & validate decorationItemIds via decorations.grants@1.BatchCatalogItems.
	var skuProbe mallSKUDoc
	if err := ds.Collection(colMallSKUs).FindOne(ctx, datastore.Eq("skuId", skuID), datastore.FindOneOptions{}, &skuProbe); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.PurchaseMallSKUOutcome{}, api.ErrSKUNotFound
		}
		return api.PurchaseMallSKUOutcome{}, err
	}
	if !skuProbe.Active {
		return api.PurchaseMallSKUOutcome{}, api.ErrSKUInactive
	}
	if s.Deps.Decorations != nil {
		catalogMap, cErr := s.Deps.Decorations.BatchCatalogItems(s.detachTx(ctx), skuProbe.DecorationItemIDs)
		if cErr != nil {
			return api.PurchaseMallSKUOutcome{}, cErr
		}
		for _, itemID := range skuProbe.DecorationItemIDs {
			meta, ok := catalogMap[itemID]
			if !ok || !meta.Active {
				return api.PurchaseMallSKUOutcome{}, api.ErrInvalidDecorationItems
			}
		}
	}

	// 2. Atomically reserve limited stock (stockLimit == 0 means unlimited).
	var reservedSKU mallSKUDoc
	err = ds.Collection(colMallSKUs).FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("skuId", skuID),
			datastore.Eq("active", true),
			datastore.Or(
				datastore.Eq("stockLimit", int64(0)),
				datastore.FieldCmp("stockSold", datastore.OpLt, "stockLimit"),
			),
		),
		datastore.NewMutation().Inc("stockSold", int64(1)).Set("updatedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&reservedSKU,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		var check mallSKUDoc
		if pErr := ds.Collection(colMallSKUs).FindOne(ctx, datastore.Eq("skuId", skuID), datastore.FindOneOptions{}, &check); errors.Is(pErr, datastore.ErrNotFound) {
			return api.PurchaseMallSKUOutcome{}, api.ErrSKUNotFound
		} else if pErr == nil && !check.Active {
			return api.PurchaseMallSKUOutcome{}, api.ErrSKUInactive
		}
		return api.PurchaseMallSKUOutcome{}, api.ErrOutOfStock
	}
	if err != nil {
		return api.PurchaseMallSKUOutcome{}, err
	}

	rollbackStock := func() {
		_, _ = ds.Collection(colMallSKUs).UpdateOne(
			ctx,
			datastore.And(datastore.Eq("skuId", skuID), datastore.Gt("stockSold", int64(0))),
			datastore.NewMutation().Inc("stockSold", int64(-1)),
			false,
		)
	}

	// 3. Persist durable pending mall_orders record BEFORE calling Settlement.ChargeBuyer so a mid-settlement crash never loses money.
	isVIP, err := s.IsAccountEffectiveVIP(ctx, buyerID, now)
	if err != nil {
		rollbackStock()
		return api.PurchaseMallSKUOutcome{}, err
	}
	effectivePrice, vipApplied := EffectiveMallSKUPrice(reservedSKU.toAPI(), isVIP)
	if effectivePrice > 0 && s.Deps.Settlement == nil {
		rollbackStock()
		return api.PurchaseMallSKUOutcome{}, api.ErrSettlementFailed
	}

	var coBrandShareCents int64
	if reservedSKU.CoBrandCreatorAccountID != "" {
		splitBps := reservedSKU.CoBrandSplitBps
		if splitBps <= 0 {
			splitBps = cfg.MallDefaultCoBrandSplitBps
		}
		if splitBps > 0 && effectivePrice > 0 {
			coBrandShareCents = (effectivePrice * int64(splitBps)) / billing.BasisPointsFull
		}
	}

	orderID, err := s.newUUID(now)
	if err != nil {
		rollbackStock()
		return api.PurchaseMallSKUOutcome{}, err
	}

	orderDoc := mallOrderDoc{
		OrderID:                 orderID,
		BuyerAccountID:          buyerID,
		SKUID:                   reservedSKU.SKUID,
		SKUTitle:                reservedSKU.Title,
		DecorationItemIDs:       append([]string(nil), reservedSKU.DecorationItemIDs...),
		GrantDurationDays:       reservedSKU.GrantDurationDays,
		AmountCents:             effectivePrice,
		Currency:                reservedSKU.Currency,
		VIPDiscountApplied:      vipApplied,
		CoBrandCreatorAccountID: reservedSKU.CoBrandCreatorAccountID,
		CoBrandShareCents:       coBrandShareCents,
		Status:                  api.MallOrderStatusPending,
		GrantResults:            []grantResultDoc{},
		IdempotencyKey:          idemKey,
		CreatedAt:               now,
		UpdatedAt:               now,
	}

	if err := ds.Collection(colMallOrders).InsertOne(ctx, orderDoc); err != nil {
		rollbackStock()
		if isDuplicateKeyErr(err) && idemKey != "" {
			var replay mallOrderDoc
			if rErr := ds.Collection(colMallOrders).FindOne(
				ctx,
				datastore.And(datastore.Eq("buyerAccountId", buyerID), datastore.Eq("idempotencyKey", idemKey)),
				datastore.FindOneOptions{},
				&replay,
			); rErr == nil {
				if replay.Status == api.MallOrderStatusPending {
					if replay.SKUID != skuID {
						return api.PurchaseMallSKUOutcome{}, api.ErrInvalidInput
					}
					return s.settlePendingMallOrder(ctx, ds, replay, now, true)
				}
				return api.PurchaseMallSKUOutcome{Order: replay.toAPI(), Idempotent: true}, nil
			}
		}
		return api.PurchaseMallSKUOutcome{}, err
	}

	// 4. Settle payment via commerce.settlement@1.ChargeBuyer, finalize order status, and grant decorations.
	return s.settlePendingMallOrder(ctx, ds, orderDoc, now, false)
}

func (s *StorefrontStore) settlePendingMallOrder(
	ctx context.Context,
	ds datastore.Store,
	orderDoc mallOrderDoc,
	now int64,
	idempotent bool,
) (api.PurchaseMallSKUOutcome, error) {
	var extraSplit []api.SettlementLeg
	if orderDoc.CoBrandCreatorAccountID != "" && orderDoc.CoBrandShareCents > 0 {
		extraSplit = append(extraSplit, api.SettlementLeg{
			RecipientAccountID: orderDoc.CoBrandCreatorAccountID,
			Role:               "co_brand_creator",
			AmountCents:        orderDoc.CoBrandShareCents,
		})
		if platformShare := orderDoc.AmountCents - orderDoc.CoBrandShareCents; platformShare > 0 {
			extraSplit = append(extraSplit, api.SettlementLeg{
				RecipientAccountID: api.SettlementRecipientPlatform,
				Role:               "platform",
				AmountCents:        platformShare,
			})
		}
	}

	var txID string
	if orderDoc.AmountCents > 0 {
		if s.Deps.Settlement == nil {
			s.failPendingMallOrder(ctx, ds, orderDoc, now)
			return api.PurchaseMallSKUOutcome{}, api.ErrSettlementFailed
		}
		chargeKey := "mall:buy:" + orderDoc.OrderID
		if orderDoc.IdempotencyKey != "" {
			chargeKey = "mall:buy:" + orderDoc.BuyerAccountID + ":" + orderDoc.IdempotencyKey
		}
		res, sErr := s.Deps.Settlement.ChargeBuyer(s.detachTx(ctx), api.ChargeBuyerInput{
			OrderID:            orderDoc.OrderID,
			BuyerAccountID:     orderDoc.BuyerAccountID,
			RecipientAccountID: api.SettlementRecipientPlatform,
			WorkKind:           "mall_sku",
			WorkID:             orderDoc.SKUID,
			Category:           api.SettlementCategoryMall,
			AmountCents:        orderDoc.AmountCents,
			Currency:           orderDoc.Currency,
			CommissionBps:      0,
			ExtraSplit:         extraSplit,
			IdempotencyKey:     chargeKey,
			Now:                now,
		})
		if sErr != nil {
			s.failPendingMallOrder(ctx, ds, orderDoc, now)
			return api.PurchaseMallSKUOutcome{}, mapSettlementErr(sErr)
		}
		txID = res.TxID
	}

	orderDoc.SettlementTxID = txID
	orderDoc.Status = api.MallOrderStatusPaid
	orderDoc.UpdatedAt = now

	var updated mallOrderDoc
	err := ds.Collection(colMallOrders).FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("orderId", orderDoc.OrderID),
			datastore.Eq("status", api.MallOrderStatusPending),
		),
		datastore.NewMutation().
			Set("status", api.MallOrderStatusPaid).
			Set("settlementTxId", txID).
			Set("updatedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		var current mallOrderDoc
		if fErr := ds.Collection(colMallOrders).FindOne(ctx, datastore.Eq("orderId", orderDoc.OrderID), datastore.FindOneOptions{}, &current); fErr == nil &&
			current.Status != api.MallOrderStatusPending && current.Status != api.MallOrderStatusFailed {
			return api.PurchaseMallSKUOutcome{Order: current.toAPI(), Idempotent: true}, nil
		}
	} else if err != nil {
		return api.PurchaseMallSKUOutcome{}, err
	} else {
		orderDoc = updated
	}

	// Grant decoration items OUTSIDE any DB transaction; on transient failure mark grant_pending & enqueue retry job.
	orderDoc = s.grantMallOrderDecorations(ctx, ds, orderDoc, now)

	return api.PurchaseMallSKUOutcome{
		Order:      orderDoc.toAPI(),
		Idempotent: idempotent,
	}, nil
}

func (s *StorefrontStore) failPendingMallOrder(ctx context.Context, ds datastore.Store, orderDoc mallOrderDoc, now int64) {
	var transitioned mallOrderDoc
	err := ds.Collection(colMallOrders).FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("orderId", orderDoc.OrderID),
			datastore.Eq("status", api.MallOrderStatusPending),
		),
		datastore.NewMutation().
			Set("status", api.MallOrderStatusFailed).
			Unset("idempotencyKey").
			Set("updatedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&transitioned,
	)
	if err == nil {
		_, _ = ds.Collection(colMallSKUs).UpdateOne(
			ctx,
			datastore.And(datastore.Eq("skuId", orderDoc.SKUID), datastore.Gt("stockSold", int64(0))),
			datastore.NewMutation().Inc("stockSold", int64(-1)),
			false,
		)
	}
}

type retryDecorationGrantPayload struct {
	OrderID string `json:"orderId"`
}

func (s *StorefrontStore) grantMallOrderDecorations(ctx context.Context, ds datastore.Store, order mallOrderDoc, now int64) mallOrderDoc {
	var grantErr error
	var results []api.DecorationGrantResult
	if s.Deps.Decorations == nil {
		grantErr = errors.New("decorations grant port unavailable")
	} else {
		results, grantErr = s.Deps.Decorations.GrantItems(s.detachTx(ctx), api.GrantItemsInput{
			AccountID:    order.BuyerAccountID,
			ItemIDs:      order.DecorationItemIDs,
			DurationDays: order.GrantDurationDays,
			Source:       "storefront_mall:" + order.OrderID,
			Now:          now,
		})
	}

	if grantErr == nil {
		grantDocs := make([]grantResultDoc, len(results))
		for i, r := range results {
			grantDocs[i] = grantResultDoc{
				ItemID:    r.ItemID,
				Slot:      r.Slot,
				GrantedAt: r.GrantedAt,
				ExpiresAt: r.ExpiresAt,
			}
		}
		order.Status = api.MallOrderStatusGranted
		order.GrantResults = grantDocs
		order.UpdatedAt = now
		_, _ = ds.Collection(colMallOrders).UpdateOne(
			ctx,
			datastore.Eq("orderId", order.OrderID),
			datastore.NewMutation().
				Set("status", order.Status).
				Set("grantResults", order.GrantResults).
				Set("updatedAt", now),
			false,
		)
		return order
	}

	// Transient grant failure -> mark grant_pending and enqueue durable heavy retry job.
	order.Status = api.MallOrderStatusGrantPending
	order.UpdatedAt = now
	_, _ = ds.Collection(colMallOrders).UpdateOne(
		ctx,
		datastore.Eq("orderId", order.OrderID),
		datastore.NewMutation().Set("status", order.Status).Set("updatedAt", now),
		false,
	)
	if s.Deps.Jobs != nil {
		payload, _ := json.Marshal(retryDecorationGrantPayload{OrderID: order.OrderID})
		_, _ = s.Deps.Jobs.Enqueue(s.detachTx(ctx), jobs.Request{
			Queue:       jobs.QueueHeavy,
			Kind:        api.JobKindRetryDecorationGrant,
			DedupeKey:   "storefront:retry-grant:" + order.OrderID,
			Payload:     payload,
			RunAt:       time.UnixMilli(now),
			MaxAttempts: 5,
		})
	}
	return order
}

// RetryMallOrderGrant retries decoration granting for a grant_pending or paid mall order.
func (s *StorefrontStore) RetryMallOrderGrant(ctx context.Context, orderID string, nowMillis int64) (api.MallOrder, error) {
	col, err := s.col(colMallOrders)
	if err != nil {
		return api.MallOrder{}, err
	}
	orderID = strings.TrimSpace(orderID)
	if orderID == "" {
		return api.MallOrder{}, api.ErrInvalidInput
	}
	var order mallOrderDoc
	if err := col.FindOne(ctx, datastore.Eq("orderId", orderID), datastore.FindOneOptions{}, &order); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.MallOrder{}, api.ErrOrderNotFound
		}
		return api.MallOrder{}, err
	}
	if order.Status == api.MallOrderStatusGranted {
		return order.toAPI(), nil
	}
	if order.Status != api.MallOrderStatusGrantPending && order.Status != api.MallOrderStatusPaid {
		return order.toAPI(), nil
	}
	if s.Deps.Decorations == nil {
		return order.toAPI(), api.ErrStorageUnavailable
	}
	now := s.nowMillis(nowMillis)
	results, err := s.Deps.Decorations.GrantItems(s.detachTx(ctx), api.GrantItemsInput{
		AccountID:    order.BuyerAccountID,
		ItemIDs:      order.DecorationItemIDs,
		DurationDays: order.GrantDurationDays,
		Source:       "storefront_mall:" + order.OrderID,
		Now:          now,
	})
	if err != nil {
		return order.toAPI(), err
	}
	grantDocs := make([]grantResultDoc, len(results))
	for i, r := range results {
		grantDocs[i] = grantResultDoc{
			ItemID:    r.ItemID,
			Slot:      r.Slot,
			GrantedAt: r.GrantedAt,
			ExpiresAt: r.ExpiresAt,
		}
	}
	order.Status = api.MallOrderStatusGranted
	order.GrantResults = grantDocs
	order.UpdatedAt = now
	_, err = col.UpdateOne(
		ctx,
		datastore.Eq("orderId", order.OrderID),
		datastore.NewMutation().
			Set("status", order.Status).
			Set("grantResults", order.GrantResults).
			Set("updatedAt", now),
		false,
	)
	if err != nil {
		return api.MallOrder{}, err
	}
	return order.toAPI(), nil
}

// ListMallOrders lists decoration mall orders for buyerAccountID.
func (s *StorefrontStore) ListMallOrders(ctx context.Context, buyerAccountID string, page, pageSize int) ([]api.MallOrder, int64, error) {
	col, err := s.col(colMallOrders)
	if err != nil {
		return nil, 0, err
	}
	buyerAccountID = strings.TrimSpace(buyerAccountID)
	if buyerAccountID == "" {
		return nil, 0, api.ErrInvalidInput
	}
	_, limit, skip := normalizePage(page, pageSize)
	filter := datastore.And(
		datastore.Eq("buyerAccountId", buyerAccountID),
		datastore.Nin("status", []string{api.MallOrderStatusPending, api.MallOrderStatusFailed}),
	)

	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []mallOrderDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("orderId")},
		Skip:  skip,
		Limit: int64(limit),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.MallOrder, 0, len(docs))
	for _, d := range docs {
		out = append(out, d.toAPI())
	}
	return out, total, nil
}
