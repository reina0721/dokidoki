package store

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/billing"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/api"
)

type courseChapterDoc struct {
	ChapterID       string `store:"chapterId"`
	Title           string `store:"title"`
	TargetKind      string `store:"targetKind"`
	TargetID        string `store:"targetId"`
	SortOrder       int    `store:"sortOrder"`
	IsTrialPreview  bool   `store:"isTrialPreview"`
	DurationSeconds int    `store:"durationSeconds"`
}

func (d courseChapterDoc) toAPI() api.CourseChapter {
	return api.CourseChapter{
		ChapterID:       d.ChapterID,
		Title:           d.Title,
		TargetKind:      d.TargetKind,
		TargetID:        d.TargetID,
		SortOrder:       d.SortOrder,
		IsTrialPreview:  d.IsTrialPreview,
		DurationSeconds: d.DurationSeconds,
	}
}

type paidOfferingDoc struct {
	OfferingID       string             `store:"offeringId"`
	CreatorAccountID string             `store:"creatorAccountId"`
	CreatorUID       int64              `store:"creatorUid"`
	Kind             string             `store:"kind"`
	Title            string             `store:"title"`
	Summary          string             `store:"summary"`
	CoverKey         string             `store:"coverKey"`
	PriceCents       int64              `store:"priceCents"`
	VIPPriceCents    int64              `store:"vipPriceCents"`
	Currency         string             `store:"currency"`
	Status           string             `store:"status"`
	Chapters         []courseChapterDoc `store:"chapters"`
	PurchaseCount    int64              `store:"purchaseCount"`
	CreatedAt        int64              `store:"createdAt"`
	UpdatedAt        int64              `store:"updatedAt"`
}

func (d paidOfferingDoc) toAPI() api.PaidOffering {
	chapters := make([]api.CourseChapter, len(d.Chapters))
	for i, c := range d.Chapters {
		chapters[i] = c.toAPI()
	}
	return api.PaidOffering{
		OfferingID:       d.OfferingID,
		CreatorAccountID: d.CreatorAccountID,
		CreatorUID:       d.CreatorUID,
		Kind:             d.Kind,
		Title:            d.Title,
		Summary:          d.Summary,
		CoverKey:         d.CoverKey,
		PriceCents:       d.PriceCents,
		VIPPriceCents:    d.VIPPriceCents,
		Currency:         d.Currency,
		Status:           d.Status,
		Chapters:         chapters,
		PurchaseCount:    d.PurchaseCount,
		CreatedAt:        d.CreatedAt,
		UpdatedAt:        d.UpdatedAt,
	}
}

type paidPurchaseDoc struct {
	PurchaseID          string `store:"purchaseId"`
	BuyerAccountID      string `store:"buyerAccountId"`
	OfferingID          string `store:"offeringId"`
	CreatorAccountID    string `store:"creatorAccountId"`
	GrossPriceCents     int64  `store:"grossPriceCents"`
	VIPDiscountApplied  bool   `store:"vipDiscountApplied"`
	CouponID            string `store:"couponId"`
	CouponDiscountCents int64  `store:"couponDiscountCents"`
	PaidCents           int64  `store:"paidCents"`
	Currency            string `store:"currency"`
	SettlementTxID      string `store:"settlementTxId"`
	IdempotencyKey      string `store:"idempotencyKey,omitempty"`
	CreatedAt           int64  `store:"createdAt"`
}

func (d paidPurchaseDoc) toAPI() api.PaidPurchase {
	return api.PaidPurchase{
		PurchaseID:          d.PurchaseID,
		BuyerAccountID:      d.BuyerAccountID,
		OfferingID:          d.OfferingID,
		CreatorAccountID:    d.CreatorAccountID,
		GrossPriceCents:     d.GrossPriceCents,
		VIPDiscountApplied:  d.VIPDiscountApplied,
		CouponID:            d.CouponID,
		CouponDiscountCents: d.CouponDiscountCents,
		PaidCents:           d.PaidCents,
		Currency:            d.Currency,
		SettlementTxID:      d.SettlementTxID,
		IdempotencyKey:      d.IdempotencyKey,
		CreatedAt:           d.CreatedAt,
	}
}

type chapterProgressDoc struct {
	ChapterID       string `store:"chapterId"`
	PositionSeconds int    `store:"positionSeconds"`
	Completed       bool   `store:"completed"`
	UpdatedAt       int64  `store:"updatedAt"`
}

type courseProgressDoc struct {
	AccountID         string                        `store:"accountId"`
	OfferingID        string                        `store:"offeringId"`
	CompletedChapters map[string]chapterProgressDoc `store:"completedChapters"`
	CompletionPercent int                           `store:"completionPercent"`
	LastChapterID     string                        `store:"lastChapterId"`
	UpdatedAt         int64                         `store:"updatedAt"`
}

func (d courseProgressDoc) toAPI() api.CourseProgress {
	cp := make(map[string]api.ChapterProgress, len(d.CompletedChapters))
	for k, v := range d.CompletedChapters {
		cp[k] = api.ChapterProgress{
			ChapterID:       v.ChapterID,
			PositionSeconds: v.PositionSeconds,
			Completed:       v.Completed,
			UpdatedAt:       v.UpdatedAt,
		}
	}
	return api.CourseProgress{
		AccountID:         d.AccountID,
		OfferingID:        d.OfferingID,
		CompletedChapters: cp,
		CompletionPercent: d.CompletionPercent,
		LastChapterID:     d.LastChapterID,
		UpdatedAt:         d.UpdatedAt,
	}
}

func (s *StorefrontStore) normalizeChapters(in []api.CourseChapter, now int64) ([]courseChapterDoc, error) {
	if len(in) > api.MaxChaptersPerCourse {
		return nil, api.ErrInvalidInput
	}
	seen := make(map[string]bool, len(in))
	out := make([]courseChapterDoc, 0, len(in))
	for idx, ch := range in {
		title := strings.TrimSpace(ch.Title)
		if title == "" || utf8.RuneCountInString(title) > api.MaxTitleRunes {
			return nil, api.ErrInvalidInput
		}
		if !api.ValidChapterTargetKind(ch.TargetKind) || strings.TrimSpace(ch.TargetID) == "" || ch.DurationSeconds < 0 {
			return nil, api.ErrInvalidInput
		}
		cid := strings.TrimSpace(ch.ChapterID)
		if cid == "" {
			var err error
			cid, err = s.newUUID(now + int64(idx))
			if err != nil {
				return nil, err
			}
		}
		if seen[cid] {
			return nil, api.ErrInvalidInput
		}
		seen[cid] = true
		sortOrder := ch.SortOrder
		if sortOrder == 0 {
			sortOrder = idx + 1
		}
		out = append(out, courseChapterDoc{
			ChapterID:       cid,
			Title:           title,
			TargetKind:      ch.TargetKind,
			TargetID:        strings.TrimSpace(ch.TargetID),
			SortOrder:       sortOrder,
			IsTrialPreview:  ch.IsTrialPreview,
			DurationSeconds: ch.DurationSeconds,
		})
	}
	slices.SortFunc(out, func(a, b courseChapterDoc) int {
		if a.SortOrder != b.SortOrder {
			if a.SortOrder < b.SortOrder {
				return -1
			}
			return 1
		}
		return strings.Compare(a.ChapterID, b.ChapterID)
	})
	return out, nil
}

// CreatePaidOffering creates a creator's paid column, video course, or PPV offering.
func (s *StorefrontStore) CreatePaidOffering(ctx context.Context, in api.CreatePaidOfferingInput) (api.PaidOffering, error) {
	if _, err := s.requireEnabled(ctx); err != nil {
		return api.PaidOffering{}, err
	}
	col, err := s.col(colPaidOfferings)
	if err != nil {
		return api.PaidOffering{}, err
	}
	creatorID := strings.TrimSpace(in.CreatorAccountID)
	title := strings.TrimSpace(in.Title)
	summary := strings.TrimSpace(in.Summary)
	coverKey := strings.TrimSpace(in.CoverKey)
	if creatorID == "" || !api.ValidOfferingKind(in.Kind) || title == "" || utf8.RuneCountInString(title) > api.MaxTitleRunes || utf8.RuneCountInString(summary) > api.MaxSummaryRunes {
		return api.PaidOffering{}, api.ErrInvalidInput
	}
	if coverKey != "" && !objectstore.ValidObjectKey(coverKey) {
		return api.PaidOffering{}, api.ErrInvalidInput
	}
	if in.PriceCents <= 0 || in.VIPPriceCents < 0 || in.VIPPriceCents > in.PriceCents {
		return api.PaidOffering{}, api.ErrInvalidInput
	}
	cur, err := billing.NormalizeCurrency(in.Currency)
	if err != nil {
		return api.PaidOffering{}, api.ErrInvalidInput
	}
	status := strings.TrimSpace(in.Status)
	if status == "" {
		status = api.OfferingStatusDraft
	}
	if !api.ValidOfferingStatus(status) {
		return api.PaidOffering{}, api.ErrInvalidInput
	}
	now := s.nowMillis(in.Now)
	chapters, err := s.normalizeChapters(in.Chapters, now)
	if err != nil {
		return api.PaidOffering{}, err
	}
	offeringID, err := s.newUUID(now)
	if err != nil {
		return api.PaidOffering{}, err
	}
	if coverKey != "" {
		if err := s.attachAsset(ctx, creatorID, api.PurposeCommerceCover, "paid-offering/"+offeringID, "cover", coverKey); err != nil {
			return api.PaidOffering{}, err
		}
	}

	doc := paidOfferingDoc{
		OfferingID:       offeringID,
		CreatorAccountID: creatorID,
		CreatorUID:       in.CreatorUID,
		Kind:             in.Kind,
		Title:            title,
		Summary:          summary,
		CoverKey:         coverKey,
		PriceCents:       in.PriceCents,
		VIPPriceCents:    in.VIPPriceCents,
		Currency:         cur,
		Status:           status,
		Chapters:         chapters,
		PurchaseCount:    0,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if err := col.InsertOne(ctx, doc); err != nil {
		return api.PaidOffering{}, err
	}
	return doc.toAPI(), nil
}

// UpdatePaidOffering patches a creator's own paid offering.
func (s *StorefrontStore) UpdatePaidOffering(ctx context.Context, in api.UpdatePaidOfferingInput) (api.PaidOffering, error) {
	col, err := s.col(colPaidOfferings)
	if err != nil {
		return api.PaidOffering{}, err
	}
	offeringID := strings.TrimSpace(in.OfferingID)
	creatorID := strings.TrimSpace(in.CreatorAccountID)
	if offeringID == "" || creatorID == "" {
		return api.PaidOffering{}, api.ErrInvalidInput
	}
	var existing paidOfferingDoc
	err = col.FindOne(ctx, datastore.Eq("offeringId", offeringID), datastore.FindOneOptions{}, &existing)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.PaidOffering{}, api.ErrOfferingNotFound
	}
	if err != nil {
		return api.PaidOffering{}, err
	}
	if existing.CreatorAccountID != creatorID {
		return api.PaidOffering{}, api.ErrForbidden
	}

	now := s.nowMillis(in.Now)
	mut := datastore.NewMutation().Set("updatedAt", now)
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if t == "" || utf8.RuneCountInString(t) > api.MaxTitleRunes {
			return api.PaidOffering{}, api.ErrInvalidInput
		}
		mut = mut.Set("title", t)
	}
	if in.Summary != nil {
		sm := strings.TrimSpace(*in.Summary)
		if utf8.RuneCountInString(sm) > api.MaxSummaryRunes {
			return api.PaidOffering{}, api.ErrInvalidInput
		}
		mut = mut.Set("summary", sm)
	}
	newPrice := existing.PriceCents
	if in.PriceCents != nil {
		if *in.PriceCents <= 0 {
			return api.PaidOffering{}, api.ErrInvalidInput
		}
		newPrice = *in.PriceCents
		mut = mut.Set("priceCents", newPrice)
	}
	newVIPPrice := existing.VIPPriceCents
	if in.VIPPriceCents != nil {
		if *in.VIPPriceCents < 0 {
			return api.PaidOffering{}, api.ErrInvalidInput
		}
		newVIPPrice = *in.VIPPriceCents
		mut = mut.Set("vipPriceCents", newVIPPrice)
	}
	if newVIPPrice > newPrice {
		return api.PaidOffering{}, api.ErrInvalidInput
	}
	if in.Currency != nil {
		cur, err := billing.NormalizeCurrency(*in.Currency)
		if err != nil {
			return api.PaidOffering{}, api.ErrInvalidInput
		}
		mut = mut.Set("currency", cur)
	}
	if in.Status != nil {
		st := strings.TrimSpace(*in.Status)
		if !api.ValidOfferingStatus(st) {
			return api.PaidOffering{}, api.ErrInvalidInput
		}
		mut = mut.Set("status", st)
	}
	if in.ChaptersSet {
		chs, err := s.normalizeChapters(in.Chapters, now)
		if err != nil {
			return api.PaidOffering{}, err
		}
		mut = mut.Set("chapters", chs)
	}
	if in.CoverKey != nil {
		ck := strings.TrimSpace(*in.CoverKey)
		if ck != "" && !objectstore.ValidObjectKey(ck) {
			return api.PaidOffering{}, api.ErrInvalidInput
		}
		if ck != existing.CoverKey {
			if ck != "" {
				if err := s.attachAsset(ctx, creatorID, api.PurposeCommerceCover, "paid-offering/"+offeringID, "cover", ck); err != nil {
					return api.PaidOffering{}, err
				}
			} else if existing.CoverKey != "" {
				if err := s.detachAsset(ctx, creatorID, api.PurposeCommerceCover, "paid-offering/"+offeringID, "cover"); err != nil {
					return api.PaidOffering{}, err
				}
			}
			mut = mut.Set("coverKey", ck)
		}
	}

	var updated paidOfferingDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.And(datastore.Eq("offeringId", offeringID), datastore.Eq("creatorAccountId", creatorID)),
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if err != nil {
		return api.PaidOffering{}, err
	}
	return updated.toAPI(), nil
}

// DeletePaidOffering deletes an offering with zero purchases, or archives it if existing buyers own it.
func (s *StorefrontStore) DeletePaidOffering(ctx context.Context, creatorAccountID, offeringID string, now int64) (bool, bool, error) {
	ds, err := s.requireStore()
	if err != nil {
		return false, false, err
	}
	offeringID = strings.TrimSpace(offeringID)
	creatorAccountID = strings.TrimSpace(creatorAccountID)
	if offeringID == "" || creatorAccountID == "" {
		return false, false, api.ErrInvalidInput
	}
	var existing paidOfferingDoc
	err = ds.Collection(colPaidOfferings).FindOne(ctx, datastore.Eq("offeringId", offeringID), datastore.FindOneOptions{}, &existing)
	if errors.Is(err, datastore.ErrNotFound) {
		return false, false, api.ErrOfferingNotFound
	}
	if err != nil {
		return false, false, err
	}
	if existing.CreatorAccountID != creatorAccountID {
		return false, false, api.ErrForbidden
	}
	cnt, err := ds.Collection(colPaidPurchases).Count(ctx, datastore.Eq("offeringId", offeringID))
	if err != nil {
		return false, false, err
	}
	if cnt > 0 {
		_, err = ds.Collection(colPaidOfferings).UpdateOne(
			ctx,
			datastore.And(datastore.Eq("offeringId", offeringID), datastore.Eq("creatorAccountId", creatorAccountID)),
			datastore.NewMutation().Set("status", api.OfferingStatusArchived).Set("updatedAt", s.nowMillis(now)),
			false,
		)
		return false, err == nil, err
	}
	if existing.CoverKey != "" {
		_ = s.detachAsset(ctx, creatorAccountID, api.PurposeCommerceCover, "paid-offering/"+offeringID, "cover")
	}
	deleted, err := ds.Collection(colPaidOfferings).DeleteOne(
		ctx,
		datastore.And(datastore.Eq("offeringId", offeringID), datastore.Eq("creatorAccountId", creatorAccountID)),
	)
	if err != nil {
		return false, false, err
	}
	return deleted > 0, false, nil
}

// GetPaidOffering fetches one paid offering by offeringID.
func (s *StorefrontStore) GetPaidOffering(ctx context.Context, offeringID string) (api.PaidOffering, bool, error) {
	col, err := s.col(colPaidOfferings)
	if err != nil {
		return api.PaidOffering{}, false, err
	}
	offeringID = strings.TrimSpace(offeringID)
	if offeringID == "" {
		return api.PaidOffering{}, false, nil
	}
	var doc paidOfferingDoc
	err = col.FindOne(ctx, datastore.Eq("offeringId", offeringID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.PaidOffering{}, false, nil
	}
	if err != nil {
		return api.PaidOffering{}, false, err
	}
	return doc.toAPI(), true, nil
}

// ListPaidOfferings lists paid offerings filtered by creator, kind, and status.
func (s *StorefrontStore) ListPaidOfferings(ctx context.Context, q api.ListPaidOfferingsQuery) ([]api.PaidOffering, int64, error) {
	col, err := s.col(colPaidOfferings)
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
	if kind := strings.TrimSpace(q.Kind); kind != "" {
		if !api.ValidOfferingKind(kind) {
			return nil, 0, api.ErrInvalidInput
		}
		conds = append(conds, datastore.Eq("kind", kind))
	}
	if status := strings.TrimSpace(q.Status); status != "" {
		if !api.ValidOfferingStatus(status) {
			return nil, 0, api.ErrInvalidInput
		}
		conds = append(conds, datastore.Eq("status", status))
	}
	filter := datastore.And(conds...)
	keyword := strings.ToLower(strings.TrimSpace(q.Query))
	if keyword != "" {
		var allDocs []paidOfferingDoc
		if err := col.Find(ctx, filter, datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("offeringId")},
			Limit: 1000,
		}, &allDocs); err != nil {
			return nil, 0, err
		}
		matched := make([]api.PaidOffering, 0, len(allDocs))
		for _, d := range allDocs {
			if strings.Contains(strings.ToLower(d.Title), keyword) ||
				strings.Contains(strings.ToLower(d.Summary), keyword) ||
				strings.Contains(strings.ToLower(d.OfferingID), keyword) {
				matched = append(matched, d.toAPI())
			}
		}
		total := int64(len(matched))
		start := int(skip)
		if start >= len(matched) {
			return []api.PaidOffering{}, total, nil
		}
		end := min(start+pageSize, len(matched))
		return matched[start:end], total, nil
	}

	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []paidOfferingDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("offeringId")},
		Skip:  skip,
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.PaidOffering, 0, len(docs))
	for _, d := range docs {
		out = append(out, d.toAPI())
	}
	return out, total, nil
}

// HasPaidOfferingAccess reports whether buyerAccountID has purchased offeringID.
func (s *StorefrontStore) HasPaidOfferingAccess(ctx context.Context, buyerAccountID, offeringID string) (bool, error) {
	col, err := s.col(colPaidPurchases)
	if err != nil {
		return false, err
	}
	if strings.TrimSpace(buyerAccountID) == "" || strings.TrimSpace(offeringID) == "" {
		return false, nil
	}
	cnt, err := col.Count(ctx, datastore.And(
		datastore.Eq("buyerAccountId", buyerAccountID),
		datastore.Eq("offeringId", offeringID),
	))
	return cnt > 0, err
}

// FindOfferingByWork finds a paid offering matching either offeringId == workID or a chapter targeting (workKind, workID).
func (s *StorefrontStore) FindOfferingByWork(ctx context.Context, workKind, workID string) (api.PaidOffering, bool, error) {
	col, err := s.col(colPaidOfferings)
	if err != nil {
		return api.PaidOffering{}, false, err
	}
	workID = strings.TrimSpace(workID)
	workKind = strings.TrimSpace(workKind)
	if workID == "" {
		return api.PaidOffering{}, false, nil
	}
	// First check direct offering ID match.
	var doc paidOfferingDoc
	err = col.FindOne(ctx, datastore.Eq("offeringId", workID), datastore.FindOneOptions{}, &doc)
	if err == nil {
		return doc.toAPI(), true, nil
	}
	if !errors.Is(err, datastore.ErrNotFound) {
		return api.PaidOffering{}, false, err
	}
	// Next check chapter target match.
	chapterFilter := datastore.Eq("chapters.targetId", workID)
	if workKind != "" && workKind != "course_chapter" {
		chapterFilter = datastore.ElemMatch("chapters", datastore.And(
			datastore.Eq("targetKind", workKind),
			datastore.Eq("targetId", workID),
		))
	}
	err = col.FindOne(ctx, chapterFilter, datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.PaidOffering{}, false, nil
	}
	if err != nil {
		return api.PaidOffering{}, false, err
	}
	return doc.toAPI(), true, nil
}

// EffectiveOfferingPrice computes the effective price for an offering considering VIP discount.
func EffectiveOfferingPrice(o api.PaidOffering, isVIP bool) (priceCents int64, vipApplied bool) {
	if isVIP && o.VIPPriceCents >= 0 && o.VIPPriceCents < o.PriceCents {
		return o.VIPPriceCents, true
	}
	return o.PriceCents, false
}

// PurchasePaidOffering settles payment (with VIP discount, optional VIP coupon, and primary WorkKind/WorkID
// passthrough for co-creator splits) and records permanent buyer access.
func (s *StorefrontStore) PurchasePaidOffering(ctx context.Context, in api.PurchasePaidOfferingInput) (api.PurchasePaidOfferingOutcome, error) {
	cfg, err := s.requireEnabled(ctx)
	if err != nil {
		return api.PurchasePaidOfferingOutcome{}, err
	}
	ds, err := s.requireStore()
	if err != nil {
		return api.PurchasePaidOfferingOutcome{}, err
	}
	buyerID := strings.TrimSpace(in.BuyerAccountID)
	offeringID := strings.TrimSpace(in.OfferingID)
	if buyerID == "" || offeringID == "" {
		return api.PurchasePaidOfferingOutcome{}, api.ErrInvalidInput
	}
	now := s.nowMillis(in.Now)
	idemKey := strings.TrimSpace(in.IdempotencyKey)

	// Check idempotent replay first.
	if idemKey != "" {
		var replay paidPurchaseDoc
		if err := ds.Collection(colPaidPurchases).FindOne(
			ctx,
			datastore.And(datastore.Eq("buyerAccountId", buyerID), datastore.Eq("idempotencyKey", idemKey)),
			datastore.FindOneOptions{},
			&replay,
		); err == nil {
			off, _, _ := s.GetPaidOffering(ctx, replay.OfferingID)
			return api.PurchasePaidOfferingOutcome{
				Purchase:   replay.toAPI(),
				Offering:   off,
				Idempotent: true,
			}, nil
		}
	}

	var offDoc paidOfferingDoc
	if err := ds.Collection(colPaidOfferings).FindOne(ctx, datastore.Eq("offeringId", offeringID), datastore.FindOneOptions{}, &offDoc); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.PurchasePaidOfferingOutcome{}, api.ErrOfferingNotFound
		}
		return api.PurchasePaidOfferingOutcome{}, err
	}
	if offDoc.CreatorAccountID == buyerID {
		return api.PurchasePaidOfferingOutcome{}, api.ErrCannotBuyOwnOffering
	}
	if offDoc.Status != api.OfferingStatusPublished {
		return api.PurchasePaidOfferingOutcome{}, api.ErrOfferingNotPublished
	}

	// Reject duplicate purchase early.
	if owned, err := s.HasPaidOfferingAccess(ctx, buyerID, offeringID); err != nil {
		return api.PurchasePaidOfferingOutcome{}, err
	} else if owned {
		return api.PurchasePaidOfferingOutcome{}, api.ErrAlreadyPurchased
	}

	isVIP, err := s.IsAccountEffectiveVIP(ctx, buyerID, now)
	if err != nil {
		return api.PurchasePaidOfferingOutcome{}, err
	}
	offering := offDoc.toAPI()
	effectivePrice, vipApplied := EffectiveOfferingPrice(offering, isVIP)

	purchaseID, err := s.newUUID(now)
	if err != nil {
		return api.PurchasePaidOfferingOutcome{}, err
	}

	// Optionally atomically consume a VIP discount coupon before charging settlement.
	couponID := strings.TrimSpace(in.CouponID)
	var couponDiscount int64
	if couponID != "" {
		reserved, cErr := s.reserveCoupon(ctx, ds, buyerID, couponID, offDoc.Currency, purchaseID, now)
		if cErr != nil {
			return api.PurchasePaidOfferingOutcome{}, cErr
		}
		couponDiscount = reserved.AmountCents
	}

	payableCents := effectivePrice - couponDiscount
	if payableCents < 0 {
		payableCents = 0
	}

	// Determine primary WorkKind / WorkID so co-creator split agreements execute automatically in monetization.
	primaryWorkKind := offDoc.Kind
	primaryWorkID := offDoc.OfferingID
	if len(offDoc.Chapters) > 0 && offDoc.Chapters[0].TargetKind != "" && offDoc.Chapters[0].TargetID != "" {
		primaryWorkKind = offDoc.Chapters[0].TargetKind
		primaryWorkID = offDoc.Chapters[0].TargetID
	}

	var txID string
	if payableCents > 0 {
		if s.Deps.Settlement == nil {
			if couponID != "" {
				s.releaseCoupon(ctx, ds, buyerID, couponID, purchaseID)
			}
			return api.PurchasePaidOfferingOutcome{}, api.ErrSettlementFailed
		}
		chargeKey := "paid:buy:" + buyerID + ":" + offeringID
		if idemKey != "" {
			chargeKey = "paid:buy:" + buyerID + ":" + idemKey
		}
		res, sErr := s.Deps.Settlement.ChargeBuyer(s.detachTx(ctx), api.ChargeBuyerInput{
			OrderID:            purchaseID,
			BuyerAccountID:     buyerID,
			RecipientAccountID: offDoc.CreatorAccountID,
			WorkKind:           primaryWorkKind,
			WorkID:             primaryWorkID,
			Category:           api.SettlementCategoryPaid,
			AmountCents:        payableCents,
			Currency:           offDoc.Currency,
			CommissionBps:      cfg.PaidContentCommissionBps,
			IdempotencyKey:     chargeKey,
			Now:                now,
		})
		if sErr != nil {
			if couponID != "" {
				s.releaseCoupon(ctx, ds, buyerID, couponID, purchaseID)
			}
			return api.PurchasePaidOfferingOutcome{}, mapSettlementErr(sErr)
		}
		txID = res.TxID
	}

	purchaseDoc := paidPurchaseDoc{
		PurchaseID:          purchaseID,
		BuyerAccountID:      buyerID,
		OfferingID:          offeringID,
		CreatorAccountID:    offDoc.CreatorAccountID,
		GrossPriceCents:     effectivePrice,
		VIPDiscountApplied:  vipApplied,
		CouponID:            couponID,
		CouponDiscountCents: couponDiscount,
		PaidCents:           payableCents,
		Currency:            offDoc.Currency,
		SettlementTxID:      txID,
		IdempotencyKey:      idemKey,
		CreatedAt:           now,
	}

	err = s.withTx(ctx, func(txCtx context.Context) error {
		if err := ds.Collection(colPaidPurchases).InsertOne(txCtx, purchaseDoc); err != nil {
			return err
		}
		_, err := ds.Collection(colPaidOfferings).UpdateOne(
			txCtx,
			datastore.Eq("offeringId", offeringID),
			datastore.NewMutation().Inc("purchaseCount", int64(1)).Set("updatedAt", now),
			false,
		)
		return err
	})
	if err != nil {
		if isDuplicateKeyErr(err) {
			if couponID != "" {
				s.releaseCoupon(ctx, ds, buyerID, couponID, purchaseID)
			}
			if idemKey != "" {
				var replay paidPurchaseDoc
				if rErr := ds.Collection(colPaidPurchases).FindOne(
					ctx,
					datastore.And(datastore.Eq("buyerAccountId", buyerID), datastore.Eq("idempotencyKey", idemKey)),
					datastore.FindOneOptions{},
					&replay,
				); rErr == nil {
					return api.PurchasePaidOfferingOutcome{Purchase: replay.toAPI(), Offering: offering, Idempotent: true}, nil
				}
			}
			return api.PurchasePaidOfferingOutcome{}, api.ErrAlreadyPurchased
		}
		return api.PurchasePaidOfferingOutcome{}, err
	}

	offering.PurchaseCount++
	s.notifyBestEffort(ctx, api.NoticeEvent{
		RecipientAccountID: offDoc.CreatorAccountID,
		Category:           "system",
		EventType:          "system_notice",
		ActorAccountID:     buyerID,
		TargetKind:         offDoc.Kind,
		TargetID:           offeringID,
		Title:              "Paid Offering Purchased",
		Summary:            offDoc.Title,
		LinkPath:           "/creator/paid-offerings",
		Priority:           "normal",
	})

	return api.PurchasePaidOfferingOutcome{
		Purchase:   purchaseDoc.toAPI(),
		Offering:   offering,
		Idempotent: false,
	}, nil
}

// ListPurchasedOfferings lists all paid offerings purchased by buyerAccountID along with course progress.
func (s *StorefrontStore) ListPurchasedOfferings(ctx context.Context, buyerAccountID string, page, pageSize int) ([]api.PurchasedOfferingView, int64, error) {
	ds, err := s.requireStore()
	if err != nil {
		return nil, 0, err
	}
	buyerAccountID = strings.TrimSpace(buyerAccountID)
	if buyerAccountID == "" {
		return nil, 0, api.ErrInvalidInput
	}
	_, limit, skip := normalizePage(page, pageSize)

	filter := datastore.Eq("buyerAccountId", buyerAccountID)
	total, err := ds.Collection(colPaidPurchases).Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var purchases []paidPurchaseDoc
	if err := ds.Collection(colPaidPurchases).Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("purchaseId")},
		Skip:  skip,
		Limit: int64(limit),
	}, &purchases); err != nil {
		return nil, 0, err
	}

	if len(purchases) == 0 {
		return []api.PurchasedOfferingView{}, total, nil
	}

	offeringIDs := make([]string, len(purchases))
	for i, p := range purchases {
		offeringIDs[i] = p.OfferingID
	}

	offMap := make(map[string]api.PaidOffering, len(offeringIDs))
	var offDocs []paidOfferingDoc
	if err := ds.Collection(colPaidOfferings).Find(ctx, datastore.In("offeringId", offeringIDs), datastore.FindOptions{}, &offDocs); err == nil {
		for _, d := range offDocs {
			offMap[d.OfferingID] = d.toAPI()
		}
	}

	progMap := make(map[string]api.CourseProgress, len(offeringIDs))
	var progDocs []courseProgressDoc
	if err := ds.Collection(colCourseProgress).Find(
		ctx,
		datastore.And(datastore.Eq("accountId", buyerAccountID), datastore.In("offeringId", offeringIDs)),
		datastore.FindOptions{},
		&progDocs,
	); err == nil {
		for _, d := range progDocs {
			progMap[d.OfferingID] = d.toAPI()
		}
	}

	out := make([]api.PurchasedOfferingView, 0, len(purchases))
	for _, p := range purchases {
		v := api.PurchasedOfferingView{
			Purchase: p.toAPI(),
			Offering: offMap[p.OfferingID],
		}
		if prog, ok := progMap[p.OfferingID]; ok {
			pCopy := prog
			v.Progress = &pCopy
		}
		out = append(out, v)
	}
	return out, total, nil
}

// UpdateCourseProgress validates chapter membership and ownership (or trial preview eligibility),
// persists per-chapter position/completion, and recalculates overall course completion percentage.
func (s *StorefrontStore) UpdateCourseProgress(ctx context.Context, in api.UpdateCourseProgressInput) (api.CourseProgress, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.CourseProgress{}, err
	}
	accountID := strings.TrimSpace(in.AccountID)
	offeringID := strings.TrimSpace(in.OfferingID)
	chapterID := strings.TrimSpace(in.ChapterID)
	if accountID == "" || offeringID == "" || chapterID == "" || in.PositionSeconds < 0 {
		return api.CourseProgress{}, api.ErrInvalidInput
	}

	var offDoc paidOfferingDoc
	if err := ds.Collection(colPaidOfferings).FindOne(ctx, datastore.Eq("offeringId", offeringID), datastore.FindOneOptions{}, &offDoc); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.CourseProgress{}, api.ErrOfferingNotFound
		}
		return api.CourseProgress{}, err
	}

	var targetChapter *courseChapterDoc
	validChapters := make(map[string]bool, len(offDoc.Chapters))
	for i := range offDoc.Chapters {
		validChapters[offDoc.Chapters[i].ChapterID] = true
		if offDoc.Chapters[i].ChapterID == chapterID {
			targetChapter = &offDoc.Chapters[i]
		}
	}
	if targetChapter == nil {
		return api.CourseProgress{}, api.ErrChapterNotFound
	}

	// Verify caller is creator, purchaser, or chapter is a free trial preview.
	if offDoc.CreatorAccountID != accountID && !targetChapter.IsTrialPreview {
		owned, err := s.HasPaidOfferingAccess(ctx, accountID, offeringID)
		if err != nil {
			return api.CourseProgress{}, err
		}
		if !owned {
			return api.CourseProgress{}, api.ErrOfferingNotOwned
		}
	}

	now := s.nowMillis(in.Now)
	var existing courseProgressDoc
	err = ds.Collection(colCourseProgress).FindOne(
		ctx,
		datastore.And(datastore.Eq("accountId", accountID), datastore.Eq("offeringId", offeringID)),
		datastore.FindOneOptions{},
		&existing,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		existing = courseProgressDoc{
			AccountID:         accountID,
			OfferingID:        offeringID,
			CompletedChapters: map[string]chapterProgressDoc{},
		}
	} else if err != nil {
		return api.CourseProgress{}, err
	}
	if existing.CompletedChapters == nil {
		existing.CompletedChapters = map[string]chapterProgressDoc{}
	}

	prev := existing.CompletedChapters[chapterID]
	completed := in.Completed || prev.Completed
	existing.CompletedChapters[chapterID] = chapterProgressDoc{
		ChapterID:       chapterID,
		PositionSeconds: in.PositionSeconds,
		Completed:       completed,
		UpdatedAt:       now,
	}

	completedCount := 0
	for cid, cp := range existing.CompletedChapters {
		if validChapters[cid] && cp.Completed {
			completedCount++
		}
	}
	pct := 0
	if len(offDoc.Chapters) > 0 {
		pct = int(math.Round(float64(completedCount) * 100.0 / float64(len(offDoc.Chapters))))
		if pct > 100 {
			pct = 100
		}
	}

	existing.CompletionPercent = pct
	existing.LastChapterID = chapterID
	existing.UpdatedAt = now

	_, err = ds.Collection(colCourseProgress).ReplaceOne(
		ctx,
		datastore.And(datastore.Eq("accountId", accountID), datastore.Eq("offeringId", offeringID)),
		existing,
		true,
	)
	if err != nil {
		return api.CourseProgress{}, err
	}
	return existing.toAPI(), nil
}

// GetCourseProgress retrieves a user's persisted course progress for offeringID.
func (s *StorefrontStore) GetCourseProgress(ctx context.Context, accountID, offeringID string) (api.CourseProgress, bool, error) {
	col, err := s.col(colCourseProgress)
	if err != nil {
		return api.CourseProgress{}, false, err
	}
	accountID = strings.TrimSpace(accountID)
	offeringID = strings.TrimSpace(offeringID)
	if accountID == "" || offeringID == "" {
		return api.CourseProgress{}, false, api.ErrInvalidInput
	}
	var doc courseProgressDoc
	err = col.FindOne(
		ctx,
		datastore.And(datastore.Eq("accountId", accountID), datastore.Eq("offeringId", offeringID)),
		datastore.FindOneOptions{},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.CourseProgress{
			AccountID:         accountID,
			OfferingID:        offeringID,
			CompletedChapters: map[string]api.ChapterProgress{},
		}, false, nil
	}
	if err != nil {
		return api.CourseProgress{}, false, err
	}
	return doc.toAPI(), true, nil
}
