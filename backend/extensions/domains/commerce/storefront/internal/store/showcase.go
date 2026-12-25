package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/billing"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/api"
)

var errStockRace = errors.New("showcase stock race")

const maxStockCASRetries = 16

type merchOrderedEvent struct {
	OrderID          string `json:"orderId"`
	ProductID        string `json:"productId"`
	ProductTitle     string `json:"productTitle"`
	CreatorAccountID string `json:"creatorAccountId"`
	BuyerAccountID   string `json:"buyerAccountId"`
	Kind             string `json:"kind"`
	Quantity         int64  `json:"quantity"`
	TotalCents       int64  `json:"totalCents"`
	Currency         string `json:"currency"`
	Status           string `json:"status"`
	SettlementTxID   string `json:"settlementTxId,omitempty"`
	PaidAt           int64  `json:"paidAt"`
}

type showcaseProductDoc struct {
	ProductID        string   `store:"productId"`
	CreatorAccountID string   `store:"creatorAccountId"`
	CreatorUID       int64    `store:"creatorUid"`
	Kind             string   `store:"kind"`
	Title            string   `store:"title"`
	Description      string   `store:"description"`
	ImageKeys        []string `store:"imageKeys"`
	DigitalAssetKey  string   `store:"digitalAssetKey"`
	PriceCents       int64    `store:"priceCents"`
	Currency         string   `store:"currency"`
	TotalStock       int64    `store:"totalStock"`
	ReservedStock    int64    `store:"reservedStock"`
	SoldStock        int64    `store:"soldStock"`
	Active           bool     `store:"active"`
	CreatedAt        int64    `store:"createdAt"`
	UpdatedAt        int64    `store:"updatedAt"`
}

func (d showcaseProductDoc) toAPI() api.ShowcaseProduct {
	return api.ShowcaseProduct{
		ProductID:        d.ProductID,
		CreatorAccountID: d.CreatorAccountID,
		CreatorUID:       d.CreatorUID,
		Kind:             d.Kind,
		Title:            d.Title,
		Description:      d.Description,
		ImageKeys:        append([]string(nil), d.ImageKeys...),
		DigitalAssetKey:  d.DigitalAssetKey,
		PriceCents:       d.PriceCents,
		Currency:         d.Currency,
		TotalStock:       d.TotalStock,
		ReservedStock:    d.ReservedStock,
		SoldStock:        d.SoldStock,
		Active:           d.Active,
		CreatedAt:        d.CreatedAt,
		UpdatedAt:        d.UpdatedAt,
	}
}

type showcaseOrderDoc struct {
	OrderID              string `store:"orderId"`
	ProductID            string `store:"productId"`
	ProductTitle         string `store:"productTitle"`
	CreatorAccountID     string `store:"creatorAccountId"`
	BuyerAccountID       string `store:"buyerAccountId"`
	Kind                 string `store:"kind"`
	Quantity             int64  `store:"quantity"`
	UnitPriceCents       int64  `store:"unitPriceCents"`
	TotalCents           int64  `store:"totalCents"`
	Currency             string `store:"currency"`
	Status               string `store:"status"`
	ShippingAddress      string `store:"shippingAddress"`
	TrackingCarrier      string `store:"trackingCarrier"`
	TrackingNumber       string `store:"trackingNumber"`
	SettlementTxID       string `store:"settlementTxId"`
	PaymentInFlight      bool   `store:"paymentInFlight,omitempty"`
	ReservationExpiresAt int64  `store:"reservationExpiresAt"`
	PaidAt               int64  `store:"paidAt"`
	ShippedAt            int64  `store:"shippedAt"`
	DeliveredAt          int64  `store:"deliveredAt"`
	CompletedAt          int64  `store:"completedAt"`
	CreatedAt            int64  `store:"createdAt"`
	UpdatedAt            int64  `store:"updatedAt"`
}

func (d showcaseOrderDoc) toAPI() api.ShowcaseOrder {
	return api.ShowcaseOrder{
		OrderID:              d.OrderID,
		ProductID:            d.ProductID,
		ProductTitle:         d.ProductTitle,
		CreatorAccountID:     d.CreatorAccountID,
		BuyerAccountID:       d.BuyerAccountID,
		Kind:                 d.Kind,
		Quantity:             d.Quantity,
		UnitPriceCents:       d.UnitPriceCents,
		TotalCents:           d.TotalCents,
		Currency:             d.Currency,
		Status:               d.Status,
		ShippingAddress:      d.ShippingAddress,
		TrackingCarrier:      d.TrackingCarrier,
		TrackingNumber:       d.TrackingNumber,
		SettlementTxID:       d.SettlementTxID,
		ReservationExpiresAt: d.ReservationExpiresAt,
		PaidAt:               d.PaidAt,
		ShippedAt:            d.ShippedAt,
		DeliveredAt:          d.DeliveredAt,
		CompletedAt:          d.CompletedAt,
		CreatedAt:            d.CreatedAt,
		UpdatedAt:            d.UpdatedAt,
	}
}

func validateImageKeys(keys []string) ([]string, error) {
	clean := sanitizeStringIDs(keys)
	if len(clean) > api.MaxImagesPerProduct {
		return nil, api.ErrInvalidInput
	}
	for _, k := range clean {
		if !objectstore.ValidObjectKey(k) {
			return nil, api.ErrInvalidInput
		}
	}
	return clean, nil
}

func (s *StorefrontStore) syncShowcaseAssets(ctx context.Context, owner, productID string, oldImages, newImages []string, oldDigital, newDigital string) error {
	if s.Deps.References == nil {
		return nil
	}
	entity := "showcase-product/" + productID
	maxLen := len(oldImages)
	if len(newImages) > maxLen {
		maxLen = len(newImages)
	}
	for i := range maxLen {
		slot := "image-" + strconv.Itoa(i)
		var oldK, newK string
		if i < len(oldImages) {
			oldK = oldImages[i]
		}
		if i < len(newImages) {
			newK = newImages[i]
		}
		if newK == oldK {
			continue
		}
		if newK != "" {
			if err := s.attachAsset(ctx, owner, api.PurposeMerchImage, entity, slot, newK); err != nil {
				return err
			}
		} else if oldK != "" {
			if err := s.detachAsset(ctx, owner, api.PurposeMerchImage, entity, slot); err != nil {
				return err
			}
		}
	}
	if newDigital != oldDigital {
		if newDigital != "" {
			if err := s.attachAsset(ctx, owner, api.PurposeCommerceAsset, entity, "digital-asset", newDigital); err != nil {
				return err
			}
		} else if oldDigital != "" {
			if err := s.detachAsset(ctx, owner, api.PurposeCommerceAsset, entity, "digital-asset"); err != nil {
				return err
			}
		}
	}
	return nil
}

// CreateShowcaseProduct creates a new physical merch or digital good listing for a creator.
func (s *StorefrontStore) CreateShowcaseProduct(ctx context.Context, in api.CreateShowcaseProductInput) (api.ShowcaseProduct, error) {
	cfg, err := s.requireEnabled(ctx)
	if err != nil {
		return api.ShowcaseProduct{}, err
	}
	col, err := s.col(colShowcaseProducts)
	if err != nil {
		return api.ShowcaseProduct{}, err
	}
	creatorID := strings.TrimSpace(in.CreatorAccountID)
	title := strings.TrimSpace(in.Title)
	desc := strings.TrimSpace(in.Description)
	digitalKey := strings.TrimSpace(in.DigitalAssetKey)
	if creatorID == "" || !api.ValidShowcaseKind(in.Kind) || title == "" || utf8.RuneCountInString(title) > api.MaxTitleRunes || utf8.RuneCountInString(desc) > api.MaxSummaryRunes {
		return api.ShowcaseProduct{}, api.ErrInvalidInput
	}
	if in.PriceCents <= 0 || in.TotalStock < 1 {
		return api.ShowcaseProduct{}, api.ErrInvalidInput
	}
	cur, err := billing.NormalizeCurrency(in.Currency)
	if err != nil {
		return api.ShowcaseProduct{}, api.ErrInvalidInput
	}
	images, err := validateImageKeys(in.ImageKeys)
	if err != nil {
		return api.ShowcaseProduct{}, err
	}
	if in.Kind == api.ShowcaseKindDigitalGood {
		if digitalKey == "" || !objectstore.ValidObjectKey(digitalKey) {
			return api.ShowcaseProduct{}, api.ErrInvalidInput
		}
	} else if digitalKey != "" && !objectstore.ValidObjectKey(digitalKey) {
		return api.ShowcaseProduct{}, api.ErrInvalidInput
	}

	existingCount, err := col.Count(ctx, datastore.Eq("creatorAccountId", creatorID))
	if err != nil {
		return api.ShowcaseProduct{}, err
	}
	if existingCount >= int64(cfg.MaxShowcaseProductsPerCreator) {
		return api.ShowcaseProduct{}, api.ErrProductLimitReached
	}

	now := s.nowMillis(in.Now)
	productID, err := s.newUUID(now)
	if err != nil {
		return api.ShowcaseProduct{}, err
	}
	if err := s.syncShowcaseAssets(ctx, creatorID, productID, nil, images, "", digitalKey); err != nil {
		return api.ShowcaseProduct{}, err
	}

	doc := showcaseProductDoc{
		ProductID:        productID,
		CreatorAccountID: creatorID,
		CreatorUID:       in.CreatorUID,
		Kind:             in.Kind,
		Title:            title,
		Description:      desc,
		ImageKeys:        images,
		DigitalAssetKey:  digitalKey,
		PriceCents:       in.PriceCents,
		Currency:         cur,
		TotalStock:       in.TotalStock,
		ReservedStock:    0,
		SoldStock:        0,
		Active:           in.Active,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if err := col.InsertOne(ctx, doc); err != nil {
		return api.ShowcaseProduct{}, err
	}
	return doc.toAPI(), nil
}

// UpdateShowcaseProduct patches a creator's own showcase product while preserving stock floor invariants.
func (s *StorefrontStore) UpdateShowcaseProduct(ctx context.Context, in api.UpdateShowcaseProductInput) (api.ShowcaseProduct, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.ShowcaseProduct{}, err
	}
	productID := strings.TrimSpace(in.ProductID)
	creatorID := strings.TrimSpace(in.CreatorAccountID)
	if productID == "" || creatorID == "" {
		return api.ShowcaseProduct{}, api.ErrInvalidInput
	}
	var existing showcaseProductDoc
	err = ds.Collection(colShowcaseProducts).FindOne(ctx, datastore.Eq("productId", productID), datastore.FindOneOptions{}, &existing)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.ShowcaseProduct{}, api.ErrProductNotFound
	}
	if err != nil {
		return api.ShowcaseProduct{}, err
	}
	if existing.CreatorAccountID != creatorID {
		return api.ShowcaseProduct{}, api.ErrForbidden
	}

	mut := datastore.NewMutation().Set("updatedAt", s.nowMillis(in.Now))
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if t == "" || utf8.RuneCountInString(t) > api.MaxTitleRunes {
			return api.ShowcaseProduct{}, api.ErrInvalidInput
		}
		mut = mut.Set("title", t)
	}
	if in.Description != nil {
		d := strings.TrimSpace(*in.Description)
		if utf8.RuneCountInString(d) > api.MaxSummaryRunes {
			return api.ShowcaseProduct{}, api.ErrInvalidInput
		}
		mut = mut.Set("description", d)
	}
	if in.PriceCents != nil {
		if *in.PriceCents <= 0 {
			return api.ShowcaseProduct{}, api.ErrInvalidInput
		}
		mut = mut.Set("priceCents", *in.PriceCents)
	}
	if in.Currency != nil {
		cur, err := billing.NormalizeCurrency(*in.Currency)
		if err != nil {
			return api.ShowcaseProduct{}, api.ErrInvalidInput
		}
		mut = mut.Set("currency", cur)
	}
	if in.TotalStock != nil {
		if *in.TotalStock < existing.ReservedStock+existing.SoldStock {
			return api.ShowcaseProduct{}, api.ErrInvalidInput
		}
		mut = mut.Set("totalStock", *in.TotalStock)
	}
	if in.Active != nil {
		mut = mut.Set("active", *in.Active)
	}

	newImages := existing.ImageKeys
	if in.ImageKeysSet {
		imgs, err := validateImageKeys(in.ImageKeys)
		if err != nil {
			return api.ShowcaseProduct{}, err
		}
		newImages = imgs
		mut = mut.Set("imageKeys", imgs)
	}
	newDigital := existing.DigitalAssetKey
	if in.DigitalAssetKey != nil {
		dk := strings.TrimSpace(*in.DigitalAssetKey)
		if existing.Kind == api.ShowcaseKindDigitalGood && dk == "" {
			return api.ShowcaseProduct{}, api.ErrInvalidInput
		}
		if dk != "" && !objectstore.ValidObjectKey(dk) {
			return api.ShowcaseProduct{}, api.ErrInvalidInput
		}
		newDigital = dk
		mut = mut.Set("digitalAssetKey", dk)
	}
	if err := s.syncShowcaseAssets(ctx, creatorID, productID, existing.ImageKeys, newImages, existing.DigitalAssetKey, newDigital); err != nil {
		return api.ShowcaseProduct{}, err
	}

	if in.TotalStock == nil {
		var updated showcaseProductDoc
		err = ds.Collection(colShowcaseProducts).FindOneAndUpdate(
			ctx,
			datastore.And(datastore.Eq("productId", productID), datastore.Eq("creatorAccountId", creatorID)),
			mut,
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ShowcaseProduct{}, api.ErrProductNotFound
		}
		if err != nil {
			return api.ShowcaseProduct{}, err
		}
		return updated.toAPI(), nil
	}

	var updated showcaseProductDoc
	for range maxStockCASRetries {
		err = s.withTx(ctx, func(txCtx context.Context) error {
			var cur showcaseProductDoc
			if fErr := ds.Collection(colShowcaseProducts).FindOne(
				txCtx,
				datastore.And(datastore.Eq("productId", productID), datastore.Eq("creatorAccountId", creatorID)),
				datastore.FindOneOptions{},
				&cur,
			); fErr != nil {
				if errors.Is(fErr, datastore.ErrNotFound) {
					return api.ErrProductNotFound
				}
				return fErr
			}
			if *in.TotalStock < cur.ReservedStock+cur.SoldStock {
				return api.ErrInvalidInput
			}
			uErr := ds.Collection(colShowcaseProducts).FindOneAndUpdate(
				txCtx,
				datastore.And(
					datastore.Eq("productId", productID),
					datastore.Eq("creatorAccountId", creatorID),
					datastore.Eq("reservedStock", cur.ReservedStock),
					datastore.Eq("soldStock", cur.SoldStock),
				),
				mut,
				datastore.FindOneAndUpdateOptions{ReturnAfter: true},
				&updated,
			)
			if errors.Is(uErr, datastore.ErrNotFound) {
				return errStockRace
			}
			return uErr
		})
		if errors.Is(err, errStockRace) {
			continue
		}
		break
	}
	if errors.Is(err, errStockRace) {
		return api.ShowcaseProduct{}, api.ErrInvalidInput
	}
	if err != nil {
		return api.ShowcaseProduct{}, err
	}
	return updated.toAPI(), nil
}

// DeleteShowcaseProduct deletes an unsold showcase product (or archives it if historical sales exist),
// rejecting deletion while unpaid reserved orders are active.
func (s *StorefrontStore) DeleteShowcaseProduct(ctx context.Context, creatorAccountID, productID string, now int64) (bool, bool, error) {
	col, err := s.col(colShowcaseProducts)
	if err != nil {
		return false, false, err
	}
	productID = strings.TrimSpace(productID)
	creatorAccountID = strings.TrimSpace(creatorAccountID)
	if productID == "" || creatorAccountID == "" {
		return false, false, api.ErrInvalidInput
	}
	var existing showcaseProductDoc
	err = col.FindOne(ctx, datastore.Eq("productId", productID), datastore.FindOneOptions{}, &existing)
	if errors.Is(err, datastore.ErrNotFound) {
		return false, false, api.ErrProductNotFound
	}
	if err != nil {
		return false, false, err
	}
	if existing.CreatorAccountID != creatorAccountID {
		return false, false, api.ErrForbidden
	}
	if existing.ReservedStock > 0 {
		return false, false, api.ErrProductHasActiveOrders
	}
	if existing.SoldStock > 0 {
		_, err := col.UpdateOne(
			ctx,
			datastore.And(datastore.Eq("productId", productID), datastore.Eq("creatorAccountId", creatorAccountID)),
			datastore.NewMutation().Set("active", false).Set("updatedAt", s.nowMillis(now)),
			false,
		)
		return false, err == nil, err
	}
	_ = s.syncShowcaseAssets(ctx, creatorAccountID, productID, existing.ImageKeys, nil, existing.DigitalAssetKey, "")
	deleted, err := col.DeleteOne(
		ctx,
		datastore.And(datastore.Eq("productId", productID), datastore.Eq("creatorAccountId", creatorAccountID)),
	)
	if err != nil {
		return false, false, err
	}
	return deleted > 0, false, nil
}

// GetShowcaseProduct fetches one showcase product by productID.
func (s *StorefrontStore) GetShowcaseProduct(ctx context.Context, productID string) (api.ShowcaseProduct, bool, error) {
	col, err := s.col(colShowcaseProducts)
	if err != nil {
		return api.ShowcaseProduct{}, false, err
	}
	productID = strings.TrimSpace(productID)
	if productID == "" {
		return api.ShowcaseProduct{}, false, nil
	}
	var doc showcaseProductDoc
	err = col.FindOne(ctx, datastore.Eq("productId", productID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.ShowcaseProduct{}, false, nil
	}
	if err != nil {
		return api.ShowcaseProduct{}, false, err
	}
	return doc.toAPI(), true, nil
}

// ListShowcaseProducts lists showcase products filtered by creator, kind, and active status.
func (s *StorefrontStore) ListShowcaseProducts(ctx context.Context, q api.ListShowcaseProductsQuery) ([]api.ShowcaseProduct, int64, error) {
	col, err := s.col(colShowcaseProducts)
	if err != nil {
		return nil, 0, err
	}
	_, pageSize, skip := normalizePage(q.Page, q.PageSize)
	var conds []datastore.Filter
	if id := strings.TrimSpace(q.CreatorAccountID); id != "" {
		conds = append(conds, datastore.Eq("creatorAccountId", id))
	}
	if q.CreatorUID > 0 {
		conds = append(conds, datastore.Eq("creatorUid", q.CreatorUID))
	}
	if q.Active != nil {
		conds = append(conds, datastore.Eq("active", *q.Active))
	} else if !q.IncludeInactive {
		conds = append(conds, datastore.Eq("active", true))
	}
	if kind := strings.TrimSpace(q.Kind); kind != "" {
		if !api.ValidShowcaseKind(kind) {
			return nil, 0, api.ErrInvalidInput
		}
		conds = append(conds, datastore.Eq("kind", kind))
	}
	filter := datastore.And(conds...)
	keyword := strings.ToLower(strings.TrimSpace(q.Query))
	if keyword != "" {
		var allDocs []showcaseProductDoc
		if err := col.Find(ctx, filter, datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("productId")},
			Limit: 1000,
		}, &allDocs); err != nil {
			return nil, 0, err
		}
		matched := make([]api.ShowcaseProduct, 0, len(allDocs))
		for _, d := range allDocs {
			if strings.Contains(strings.ToLower(d.Title), keyword) ||
				strings.Contains(strings.ToLower(d.Description), keyword) ||
				strings.Contains(strings.ToLower(d.ProductID), keyword) {
				matched = append(matched, d.toAPI())
			}
		}
		total := int64(len(matched))
		start := int(skip)
		if start >= len(matched) {
			return []api.ShowcaseProduct{}, total, nil
		}
		end := min(start+pageSize, len(matched))
		return matched[start:end], total, nil
	}

	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []showcaseProductDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("productId")},
		Skip:  skip,
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.ShowcaseProduct, 0, len(docs))
	for _, d := range docs {
		out = append(out, d.toAPI())
	}
	return out, total, nil
}

// CreateShowcaseOrder atomically reserves stock (totalStock - reservedStock - soldStock >= quantity)
// and creates a pending reserved order with TTL expiry.
func (s *StorefrontStore) CreateShowcaseOrder(ctx context.Context, in api.CreateShowcaseOrderInput) (api.ShowcaseOrder, error) {
	cfg, err := s.requireEnabled(ctx)
	if err != nil {
		return api.ShowcaseOrder{}, err
	}
	ds, err := s.requireStore()
	if err != nil {
		return api.ShowcaseOrder{}, err
	}
	buyerID := strings.TrimSpace(in.BuyerAccountID)
	productID := strings.TrimSpace(in.ProductID)
	addr := strings.TrimSpace(in.ShippingAddress)
	if buyerID == "" || productID == "" || in.Quantity < 1 || in.Quantity > api.MaxOrderQuantity || utf8.RuneCountInString(addr) > api.MaxAddressRunes {
		return api.ShowcaseOrder{}, api.ErrInvalidInput
	}

	var probe showcaseProductDoc
	if err := ds.Collection(colShowcaseProducts).FindOne(ctx, datastore.Eq("productId", productID), datastore.FindOneOptions{}, &probe); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ShowcaseOrder{}, api.ErrProductNotFound
		}
		return api.ShowcaseOrder{}, err
	}
	if probe.CreatorAccountID == buyerID {
		return api.ShowcaseOrder{}, api.ErrCannotBuyOwnProduct
	}
	if !probe.Active {
		return api.ShowcaseOrder{}, api.ErrProductInactive
	}
	if probe.Kind == api.ShowcaseKindPhysicalMerch && addr == "" {
		return api.ShowcaseOrder{}, api.ErrInvalidInput
	}

	now := s.nowMillis(in.Now)
	orderID, err := s.newUUID(now)
	if err != nil {
		return api.ShowcaseOrder{}, err
	}
	expiresAt := now + int64(cfg.MerchReservationTTLMinutes)*int64(time.Minute/time.Millisecond)

	var createdOrder showcaseOrderDoc
	for range maxStockCASRetries {
		err = s.withTx(ctx, func(txCtx context.Context) error {
			var cur showcaseProductDoc
			if pErr := ds.Collection(colShowcaseProducts).FindOne(txCtx, datastore.Eq("productId", productID), datastore.FindOneOptions{}, &cur); pErr != nil {
				if errors.Is(pErr, datastore.ErrNotFound) {
					return api.ErrProductNotFound
				}
				return pErr
			}
			if !cur.Active {
				return api.ErrProductInactive
			}
			if cur.TotalStock-cur.ReservedStock-cur.SoldStock < in.Quantity {
				return api.ErrOutOfStock
			}

			var reservedProd showcaseProductDoc
			updErr := ds.Collection(colShowcaseProducts).FindOneAndUpdate(
				txCtx,
				datastore.And(
					datastore.Eq("productId", productID),
					datastore.Eq("active", true),
					datastore.Eq("totalStock", cur.TotalStock),
					datastore.Eq("reservedStock", cur.ReservedStock),
					datastore.Eq("soldStock", cur.SoldStock),
				),
				datastore.NewMutation().Inc("reservedStock", in.Quantity).Set("updatedAt", now),
				datastore.FindOneAndUpdateOptions{ReturnAfter: true},
				&reservedProd,
			)
			if errors.Is(updErr, datastore.ErrNotFound) {
				return errStockRace
			}
			if updErr != nil {
				return updErr
			}

			createdOrder = showcaseOrderDoc{
				OrderID:              orderID,
				ProductID:            reservedProd.ProductID,
				ProductTitle:         reservedProd.Title,
				CreatorAccountID:     reservedProd.CreatorAccountID,
				BuyerAccountID:       buyerID,
				Kind:                 reservedProd.Kind,
				Quantity:             in.Quantity,
				UnitPriceCents:       reservedProd.PriceCents,
				TotalCents:           reservedProd.PriceCents * in.Quantity,
				Currency:             reservedProd.Currency,
				Status:               api.ShowcaseOrderStatusReserved,
				ShippingAddress:      addr,
				ReservationExpiresAt: expiresAt,
				CreatedAt:            now,
				UpdatedAt:            now,
			}
			return ds.Collection(colShowcaseOrders).InsertOne(txCtx, createdOrder)
		})
		if errors.Is(err, errStockRace) {
			continue
		}
		break
	}
	if errors.Is(err, errStockRace) {
		return api.ShowcaseOrder{}, api.ErrOutOfStock
	}
	if err != nil {
		return api.ShowcaseOrder{}, err
	}
	return createdOrder.toAPI(), nil
}

// PayShowcaseOrder settles a reserved order via commerce.settlement@1, atomically moves
// reservedStock -> soldStock, and auto-transitions digital_good orders directly to "delivered".
func (s *StorefrontStore) PayShowcaseOrder(ctx context.Context, buyerAccountID, orderID string, nowMillis int64) (api.ShowcaseOrder, error) {
	cfg, err := s.requireEnabled(ctx)
	if err != nil {
		return api.ShowcaseOrder{}, err
	}
	ds, err := s.requireStore()
	if err != nil {
		return api.ShowcaseOrder{}, err
	}
	buyerID := strings.TrimSpace(buyerAccountID)
	orderID = strings.TrimSpace(orderID)
	if buyerID == "" || orderID == "" {
		return api.ShowcaseOrder{}, api.ErrInvalidInput
	}
	now := s.nowMillis(nowMillis)

	// Atomically lock paymentInFlight on an unexpired reserved order to prevent pay-vs-expire/cancel races.
	var locked showcaseOrderDoc
	err = ds.Collection(colShowcaseOrders).FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("orderId", orderID),
			datastore.Eq("buyerAccountId", buyerID),
			datastore.Eq("status", api.ShowcaseOrderStatusReserved),
			datastore.Gt("reservationExpiresAt", now),
			datastore.Ne("paymentInFlight", true),
		),
		datastore.NewMutation().Set("paymentInFlight", true).Set("updatedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&locked,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		var existing showcaseOrderDoc
		if fErr := ds.Collection(colShowcaseOrders).FindOne(ctx, datastore.Eq("orderId", orderID), datastore.FindOneOptions{}, &existing); errors.Is(fErr, datastore.ErrNotFound) {
			return api.ShowcaseOrder{}, api.ErrOrderNotFound
		} else if fErr != nil {
			return api.ShowcaseOrder{}, fErr
		}
		if existing.BuyerAccountID != buyerID {
			return api.ShowcaseOrder{}, api.ErrForbidden
		}
		if existing.Status == api.ShowcaseOrderStatusReserved && existing.ReservationExpiresAt <= now {
			// Lazily expire overdue order and release reserved stock.
			_, _ = s.expireSingleShowcaseOrder(ctx, ds, existing.OrderID, now)
			return api.ShowcaseOrder{}, api.ErrOrderExpired
		}
		if existing.Status == api.ShowcaseOrderStatusExpired {
			return api.ShowcaseOrder{}, api.ErrOrderExpired
		}
		return api.ShowcaseOrder{}, api.ErrInvalidOrderTransition
	}
	if err != nil {
		return api.ShowcaseOrder{}, err
	}

	unlockPayment := func() {
		_, _ = ds.Collection(colShowcaseOrders).UpdateOne(
			ctx,
			datastore.And(datastore.Eq("orderId", orderID), datastore.Eq("status", api.ShowcaseOrderStatusReserved)),
			datastore.NewMutation().Set("paymentInFlight", false),
			false,
		)
	}

	if s.Deps.Settlement == nil {
		unlockPayment()
		return api.ShowcaseOrder{}, api.ErrSettlementFailed
	}

	// Execute settlement OUTSIDE any local datastore transaction.
	res, sErr := s.Deps.Settlement.ChargeBuyer(s.detachTx(ctx), api.ChargeBuyerInput{
		OrderID:            locked.OrderID,
		BuyerAccountID:     locked.BuyerAccountID,
		RecipientAccountID: locked.CreatorAccountID,
		WorkKind:           "showcase_product",
		WorkID:             locked.ProductID,
		Category:           api.SettlementCategoryShowcase,
		AmountCents:        locked.TotalCents,
		Currency:           locked.Currency,
		CommissionBps:      cfg.PaidContentCommissionBps,
		IdempotencyKey:     "showcase:pay:" + locked.OrderID,
		Now:                now,
	})
	if sErr != nil {
		unlockPayment()
		return api.ShowcaseOrder{}, mapSettlementErr(sErr)
	}

	nextStatus := api.ShowcaseOrderStatusPaid
	var deliveredAt int64
	if locked.Kind == api.ShowcaseKindDigitalGood {
		nextStatus = api.ShowcaseOrderStatusDelivered
		deliveredAt = now
	}

	var finalized showcaseOrderDoc
	err = s.withTx(ctx, func(txCtx context.Context) error {
		updErr := ds.Collection(colShowcaseOrders).FindOneAndUpdate(
			txCtx,
			datastore.And(datastore.Eq("orderId", orderID), datastore.Eq("status", api.ShowcaseOrderStatusReserved)),
			datastore.NewMutation().
				Set("status", nextStatus).
				Set("settlementTxId", res.TxID).
				Set("paymentInFlight", false).
				Set("paidAt", now).
				Set("deliveredAt", deliveredAt).
				Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&finalized,
		)
		if updErr != nil {
			return updErr
		}
		if _, stockErr := ds.Collection(colShowcaseProducts).UpdateOne(
			txCtx,
			datastore.Eq("productId", locked.ProductID),
			datastore.NewMutation().
				Inc("reservedStock", -locked.Quantity).
				Inc("soldStock", locked.Quantity).
				Set("updatedAt", now),
			false,
		); stockErr != nil {
			return stockErr
		}
		return s.publishEvent(txCtx, topicMerchOrdered, finalized.OrderID, now, merchOrderedEvent{
			OrderID:          finalized.OrderID,
			ProductID:        finalized.ProductID,
			ProductTitle:     finalized.ProductTitle,
			CreatorAccountID: finalized.CreatorAccountID,
			BuyerAccountID:   finalized.BuyerAccountID,
			Kind:             finalized.Kind,
			Quantity:         finalized.Quantity,
			TotalCents:       finalized.TotalCents,
			Currency:         finalized.Currency,
			Status:           finalized.Status,
			SettlementTxID:   finalized.SettlementTxID,
			PaidAt:           now,
		})
	})
	if err != nil {
		return api.ShowcaseOrder{}, err
	}

	s.notifyBestEffort(ctx, api.NoticeEvent{
		RecipientAccountID: locked.CreatorAccountID,
		Category:           "system",
		EventType:          "system_notice",
		ActorAccountID:     buyerID,
		TargetKind:         "showcase_order",
		TargetID:           locked.OrderID,
		Title:              "Showcase Order Paid",
		Summary:            locked.ProductTitle,
		LinkPath:           "/creator/showcase/orders",
		Priority:           "normal",
	})
	return finalized.toAPI(), nil
}

// CancelShowcaseOrder cancels an unpaid reserved order and atomically releases reservedStock.
func (s *StorefrontStore) CancelShowcaseOrder(ctx context.Context, buyerAccountID, orderID string, nowMillis int64) (api.ShowcaseOrder, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.ShowcaseOrder{}, err
	}
	buyerID := strings.TrimSpace(buyerAccountID)
	orderID = strings.TrimSpace(orderID)
	if buyerID == "" || orderID == "" {
		return api.ShowcaseOrder{}, api.ErrInvalidInput
	}
	now := s.nowMillis(nowMillis)

	var canceled showcaseOrderDoc
	err = s.withTx(ctx, func(txCtx context.Context) error {
		updErr := ds.Collection(colShowcaseOrders).FindOneAndUpdate(
			txCtx,
			datastore.And(
				datastore.Eq("orderId", orderID),
				datastore.Eq("buyerAccountId", buyerID),
				datastore.Eq("status", api.ShowcaseOrderStatusReserved),
				datastore.Ne("paymentInFlight", true),
			),
			datastore.NewMutation().Set("status", api.ShowcaseOrderStatusCanceled).Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&canceled,
		)
		if errors.Is(updErr, datastore.ErrNotFound) {
			var probe showcaseOrderDoc
			if pErr := ds.Collection(colShowcaseOrders).FindOne(txCtx, datastore.Eq("orderId", orderID), datastore.FindOneOptions{}, &probe); errors.Is(pErr, datastore.ErrNotFound) {
				return api.ErrOrderNotFound
			} else if pErr != nil {
				return pErr
			}
			if probe.BuyerAccountID != buyerID {
				return api.ErrForbidden
			}
			return api.ErrInvalidOrderTransition
		}
		if updErr != nil {
			return updErr
		}
		_, stockErr := ds.Collection(colShowcaseProducts).UpdateOne(
			txCtx,
			datastore.Eq("productId", canceled.ProductID),
			datastore.NewMutation().Inc("reservedStock", -canceled.Quantity).Set("updatedAt", now),
			false,
		)
		return stockErr
	})
	if err != nil {
		return api.ShowcaseOrder{}, err
	}
	return canceled.toAPI(), nil
}

// ConfirmShowcaseOrderReceipt transitions a shipped or delivered order to completed.
func (s *StorefrontStore) ConfirmShowcaseOrderReceipt(ctx context.Context, buyerAccountID, orderID string, nowMillis int64) (api.ShowcaseOrder, error) {
	col, err := s.col(colShowcaseOrders)
	if err != nil {
		return api.ShowcaseOrder{}, err
	}
	buyerID := strings.TrimSpace(buyerAccountID)
	orderID = strings.TrimSpace(orderID)
	if buyerID == "" || orderID == "" {
		return api.ShowcaseOrder{}, api.ErrInvalidInput
	}
	now := s.nowMillis(nowMillis)

	var updated showcaseOrderDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("orderId", orderID),
			datastore.Eq("buyerAccountId", buyerID),
			datastore.In("status", []string{api.ShowcaseOrderStatusShipped, api.ShowcaseOrderStatusDelivered}),
		),
		datastore.NewMutation().
			Set("status", api.ShowcaseOrderStatusCompleted).
			Set("completedAt", now).
			Set("updatedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		var probe showcaseOrderDoc
		if pErr := col.FindOne(ctx, datastore.Eq("orderId", orderID), datastore.FindOneOptions{}, &probe); errors.Is(pErr, datastore.ErrNotFound) {
			return api.ShowcaseOrder{}, api.ErrOrderNotFound
		} else if pErr != nil {
			return api.ShowcaseOrder{}, pErr
		}
		if probe.BuyerAccountID != buyerID {
			return api.ShowcaseOrder{}, api.ErrForbidden
		}
		return api.ShowcaseOrder{}, api.ErrInvalidOrderTransition
	}
	if err != nil {
		return api.ShowcaseOrder{}, err
	}
	return updated.toAPI(), nil
}

// PresignShowcaseDigitalDownload issues a short-lived presigned GET download URL for a purchased digital_good order.
func (s *StorefrontStore) PresignShowcaseDigitalDownload(ctx context.Context, buyerAccountID, orderID string, nowMillis int64) (api.DigitalDownloadGrant, error) {
	cfg := s.loadConfig(ctx)
	ds, err := s.requireStore()
	if err != nil {
		return api.DigitalDownloadGrant{}, err
	}
	buyerID := strings.TrimSpace(buyerAccountID)
	orderID = strings.TrimSpace(orderID)
	if buyerID == "" || orderID == "" {
		return api.DigitalDownloadGrant{}, api.ErrInvalidInput
	}
	var order showcaseOrderDoc
	if err := ds.Collection(colShowcaseOrders).FindOne(ctx, datastore.Eq("orderId", orderID), datastore.FindOneOptions{}, &order); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.DigitalDownloadGrant{}, api.ErrOrderNotFound
		}
		return api.DigitalDownloadGrant{}, err
	}
	if order.BuyerAccountID != buyerID {
		return api.DigitalDownloadGrant{}, api.ErrForbidden
	}
	if order.Kind != api.ShowcaseKindDigitalGood {
		return api.DigitalDownloadGrant{}, api.ErrDigitalDownloadUnavail
	}
	if order.Status != api.ShowcaseOrderStatusPaid && order.Status != api.ShowcaseOrderStatusDelivered && order.Status != api.ShowcaseOrderStatusCompleted {
		return api.DigitalDownloadGrant{}, api.ErrDigitalDownloadUnavail
	}

	var prod showcaseProductDoc
	if err := ds.Collection(colShowcaseProducts).FindOne(ctx, datastore.Eq("productId", order.ProductID), datastore.FindOneOptions{}, &prod); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.DigitalDownloadGrant{}, api.ErrDigitalDownloadUnavail
		}
		return api.DigitalDownloadGrant{}, err
	}
	if prod.DigitalAssetKey == "" || s.Deps.Objects == nil {
		return api.DigitalDownloadGrant{}, api.ErrDigitalDownloadUnavail
	}

	ttl := time.Duration(cfg.DigitalDownloadTTLSeconds) * time.Second
	grant, err := s.Deps.Objects.PresignGet(s.detachTx(ctx), objectstore.PresignInput{
		Key:                prod.DigitalAssetKey,
		Expires:            ttl,
		ContentDisposition: fmt.Sprintf(`attachment; filename="%s"`, safeDownloadFilename(prod.ProductID)),
	})
	if err != nil {
		return api.DigitalDownloadGrant{}, err
	}
	expiresAt := grant.ExpiresAt.UnixMilli()
	if expiresAt <= 0 {
		expiresAt = s.nowMillis(nowMillis) + int64(ttl/time.Millisecond)
	}
	return api.DigitalDownloadGrant{
		OrderID:   order.OrderID,
		AssetKey:  prod.DigitalAssetKey,
		URL:       grant.URL,
		Method:    grant.Method,
		Headers:   grant.Headers,
		ExpiresAt: expiresAt,
	}, nil
}

func safeDownloadFilename(id string) string {
	var b strings.Builder
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "digital-good"
	}
	return "digital-" + b.String()
}

// ListShowcaseOrders lists buyer or creator showcase orders filtered by optional status.
func (s *StorefrontStore) ListShowcaseOrders(ctx context.Context, q api.ListShowcaseOrdersQuery) ([]api.ShowcaseOrder, int64, error) {
	col, err := s.col(colShowcaseOrders)
	if err != nil {
		return nil, 0, err
	}
	_, pageSize, skip := normalizePage(q.Page, q.PageSize)
	var conds []datastore.Filter
	if b := strings.TrimSpace(q.BuyerAccountID); b != "" {
		conds = append(conds, datastore.Eq("buyerAccountId", b))
	}
	if c := strings.TrimSpace(q.CreatorAccountID); c != "" {
		conds = append(conds, datastore.Eq("creatorAccountId", c))
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		conds = append(conds, datastore.Eq("status", st))
	}
	filter := datastore.And(conds...)

	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []showcaseOrderDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("orderId")},
		Skip:  skip,
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.ShowcaseOrder, 0, len(docs))
	for _, d := range docs {
		out = append(out, d.toAPI())
	}
	return out, total, nil
}

// UpdateShowcaseFulfillment advances a creator's physical merch order through preparing -> shipped -> delivered.
func (s *StorefrontStore) UpdateShowcaseFulfillment(ctx context.Context, in api.UpdateFulfillmentInput) (api.ShowcaseOrder, error) {
	col, err := s.col(colShowcaseOrders)
	if err != nil {
		return api.ShowcaseOrder{}, err
	}
	orderID := strings.TrimSpace(in.OrderID)
	creatorID := strings.TrimSpace(in.CreatorAccountID)
	targetStatus := strings.TrimSpace(in.Status)
	carrier := strings.TrimSpace(in.TrackingCarrier)
	trackingNum := strings.TrimSpace(in.TrackingNumber)
	if orderID == "" || creatorID == "" || utf8.RuneCountInString(carrier) > api.MaxTrackingRunes || utf8.RuneCountInString(trackingNum) > api.MaxTrackingRunes {
		return api.ShowcaseOrder{}, api.ErrInvalidInput
	}

	var allowedFrom []string
	now := s.nowMillis(in.Now)
	mut := datastore.NewMutation().Set("status", targetStatus).Set("updatedAt", now)

	switch targetStatus {
	case api.ShowcaseOrderStatusPreparing:
		allowedFrom = []string{api.ShowcaseOrderStatusPaid}
	case api.ShowcaseOrderStatusShipped:
		if carrier == "" || trackingNum == "" {
			return api.ShowcaseOrder{}, api.ErrInvalidInput
		}
		allowedFrom = []string{api.ShowcaseOrderStatusPaid, api.ShowcaseOrderStatusPreparing}
		mut = mut.Set("trackingCarrier", carrier).Set("trackingNumber", trackingNum).Set("shippedAt", now)
	case api.ShowcaseOrderStatusDelivered:
		allowedFrom = []string{api.ShowcaseOrderStatusShipped}
		mut = mut.Set("deliveredAt", now)
	default:
		return api.ShowcaseOrder{}, api.ErrInvalidInput
	}

	var updated showcaseOrderDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("orderId", orderID),
			datastore.Eq("creatorAccountId", creatorID),
			datastore.In("status", allowedFrom),
		),
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		var probe showcaseOrderDoc
		if pErr := col.FindOne(ctx, datastore.Eq("orderId", orderID), datastore.FindOneOptions{}, &probe); errors.Is(pErr, datastore.ErrNotFound) {
			return api.ShowcaseOrder{}, api.ErrOrderNotFound
		} else if pErr != nil {
			return api.ShowcaseOrder{}, pErr
		}
		if probe.CreatorAccountID != creatorID {
			return api.ShowcaseOrder{}, api.ErrForbidden
		}
		return api.ShowcaseOrder{}, api.ErrInvalidOrderTransition
	}
	if err != nil {
		return api.ShowcaseOrder{}, err
	}

	s.notifyBestEffort(ctx, api.NoticeEvent{
		RecipientAccountID: updated.BuyerAccountID,
		Category:           "system",
		EventType:          "system_notice",
		ActorAccountID:     creatorID,
		TargetKind:         "showcase_order",
		TargetID:           updated.OrderID,
		Title:              "Showcase Order Updated",
		Summary:            updated.Status,
		LinkPath:           "/me/showcase/orders",
		Priority:           "normal",
	})
	return updated.toAPI(), nil
}

// SweepExpiredShowcaseReservations expires overdue unpaid reserved orders and returns reservedStock.
func (s *StorefrontStore) SweepExpiredShowcaseReservations(ctx context.Context, nowMillis int64) (int, error) {
	ds, err := s.requireStore()
	if err != nil {
		return 0, err
	}
	now := s.nowMillis(nowMillis)
	var overdue []struct {
		OrderID string `store:"orderId"`
	}
	if err := ds.Collection(colShowcaseOrders).Find(
		ctx,
		datastore.And(
			datastore.Eq("status", api.ShowcaseOrderStatusReserved),
			datastore.Lte("reservationExpiresAt", now),
			datastore.Ne("paymentInFlight", true),
		),
		datastore.FindOptions{
			Projection: []string{"orderId"},
			Limit:      500,
		},
		&overdue,
	); err != nil {
		return 0, err
	}

	expiredCount := 0
	for _, row := range overdue {
		if ctx.Err() != nil {
			return expiredCount, ctx.Err()
		}
		didExpire, expErr := s.expireSingleShowcaseOrder(ctx, ds, row.OrderID, now)
		if expErr != nil {
			continue
		}
		if didExpire {
			expiredCount++
		}
	}
	return expiredCount, nil
}

func (s *StorefrontStore) expireSingleShowcaseOrder(ctx context.Context, ds datastore.Store, orderID string, now int64) (bool, error) {
	didExpire := false
	err := s.withTx(ctx, func(txCtx context.Context) error {
		var expired showcaseOrderDoc
		updErr := ds.Collection(colShowcaseOrders).FindOneAndUpdate(
			txCtx,
			datastore.And(
				datastore.Eq("orderId", orderID),
				datastore.Eq("status", api.ShowcaseOrderStatusReserved),
				datastore.Lte("reservationExpiresAt", now),
				datastore.Ne("paymentInFlight", true),
			),
			datastore.NewMutation().Set("status", api.ShowcaseOrderStatusExpired).Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&expired,
		)
		if errors.Is(updErr, datastore.ErrNotFound) {
			return nil
		}
		if updErr != nil {
			return updErr
		}
		_, stockErr := ds.Collection(colShowcaseProducts).UpdateOne(
			txCtx,
			datastore.Eq("productId", expired.ProductID),
			datastore.NewMutation().Inc("reservedStock", -expired.Quantity).Set("updatedAt", now),
			false,
		)
		if stockErr != nil {
			return stockErr
		}
		didExpire = true
		return nil
	})
	return didExpire, err
}
