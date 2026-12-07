package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity/internal/jumppolicy"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

const voucherStatusRedeeming = "redeeming"

// VanityStore implements api.Store on MongoDB collections owned by domains.vanity.
type VanityStore struct {
	DB     docconn.Connection
	Tx     transaction.Transactor
	Clock  clock.Source
	Random io.Reader
}

func (s *VanityStore) col(name string) *mongo.Collection {
	return docconn.Database(s.DB).Collection(name, options.Collection().SetReadPreference(readpref.Primary()))
}

func (s *VanityStore) newID() (string, error) {
	return entropy.UUIDv7(s.Random)
}

func (s *VanityStore) newVoucherCode() (string, error) {
	src := s.Random
	if src == nil {
		src = rand.Reader
	}
	var buf [8]byte
	if _, err := io.ReadFull(src, buf[:]); err != nil {
		return "", err
	}
	raw := strings.ToUpper(hex.EncodeToString(buf[:]))
	return "VN-" + raw[0:4] + "-" + raw[4:8] + "-" + raw[8:12], nil
}

func (s *VanityStore) GetHandleByNormalized(ctx context.Context, normalized string) (api.HandleRecord, bool, error) {
	if normalized == "" {
		return api.HandleRecord{}, false, nil
	}
	var doc handleDoc
	err := s.col(colHandles).FindOne(ctx, bson.M{"normalizedHandle": normalized}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.HandleRecord{}, false, nil
	}
	if err != nil {
		return api.HandleRecord{}, false, err
	}
	return doc.toAPI(), true, nil
}

func (s *VanityStore) GetHandleByAccountID(ctx context.Context, accountID string) (api.HandleRecord, bool, error) {
	if accountID == "" {
		return api.HandleRecord{}, false, nil
	}
	var doc handleDoc
	err := s.col(colHandles).FindOne(ctx, bson.M{"accountId": accountID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.HandleRecord{}, false, nil
	}
	if err != nil {
		return api.HandleRecord{}, false, err
	}
	return doc.toAPI(), true, nil
}

func (s *VanityStore) UpsertHandle(ctx context.Context, accountID string, uid int64, handle, normalized string, cooldownMillis, now int64) (api.HandleRecord, string, error) {
	if accountID == "" || uid <= 0 || handle == "" || normalized == "" {
		return api.HandleRecord{}, "", api.ErrInvalidInput
	}
	var existing handleDoc
	err := s.col(colHandles).FindOne(ctx, bson.M{"accountId": accountID}).Decode(&existing)
	hasExisting := err == nil
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return api.HandleRecord{}, "", err
	}
	if hasExisting && existing.NormalizedHandle != normalized && cooldownMillis > 0 && now-existing.UpdatedAt < cooldownMillis {
		return api.HandleRecord{}, "", api.ErrHandleCooldown
	}

	if hasExisting {
		_, err = s.col(colHandles).UpdateOne(ctx,
			bson.M{"accountId": accountID},
			bson.M{"$set": bson.M{
				"uid":              uid,
				"handle":           handle,
				"normalizedHandle": normalized,
				"updatedAt":        now,
			}},
		)
		if err != nil {
			if mongo.IsDuplicateKeyError(err) {
				return api.HandleRecord{}, "", api.ErrHandleTaken
			}
			return api.HandleRecord{}, "", err
		}
		return api.HandleRecord{
			AccountID:        accountID,
			UID:              uid,
			Handle:           handle,
			NormalizedHandle: normalized,
			CreatedAt:        existing.CreatedAt,
			UpdatedAt:        now,
		}, existing.NormalizedHandle, nil
	}

	doc := handleDoc{
		AccountID:        accountID,
		UID:              uid,
		Handle:           handle,
		NormalizedHandle: normalized,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if _, err := s.col(colHandles).InsertOne(ctx, doc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return api.HandleRecord{}, "", api.ErrHandleTaken
		}
		return api.HandleRecord{}, "", err
	}
	return doc.toAPI(), "", nil
}

func (s *VanityStore) DeleteHandle(ctx context.Context, accountID string) (string, bool, error) {
	if accountID == "" {
		return "", false, nil
	}
	var prev handleDoc
	err := s.col(colHandles).FindOneAndDelete(ctx, bson.M{"accountId": accountID}).Decode(&prev)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return prev.NormalizedHandle, true, nil
}

func (s *VanityStore) UpdateHandleUID(ctx context.Context, accountID string, newUID int64, now int64) (string, error) {
	if accountID == "" || newUID <= 0 {
		return "", nil
	}
	var updated handleDoc
	err := s.col(colHandles).FindOneAndUpdate(ctx,
		bson.M{"accountId": accountID},
		bson.M{"$set": bson.M{"uid": newUID, "updatedAt": now}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return updated.NormalizedHandle, nil
}

func (s *VanityStore) ListVault(ctx context.Context, filter api.VaultFilter) ([]api.VaultEntry, int64, error) {
	page := filter.Page
	if page < 1 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	q := bson.M{}
	if filter.Kind != "" {
		q["kind"] = filter.Kind
	}
	if filter.Status != "" {
		q["status"] = filter.Status
	}
	if filter.Tier != "" {
		q["tier"] = filter.Tier
	}
	total, err := s.col(colVault).CountDocuments(ctx, q)
	if err != nil {
		return nil, 0, err
	}
	cur, err := s.col(colVault).Find(ctx, q,
		options.Find().
			SetSort(bson.D{{Key: "number", Value: 1}}).
			SetSkip(int64((page-1)*pageSize)).
			SetLimit(int64(pageSize)),
	)
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	items := make([]api.VaultEntry, 0, pageSize)
	for cur.Next(ctx) {
		var row vaultDoc
		if err := cur.Decode(&row); err != nil {
			return nil, 0, err
		}
		items = append(items, row.toAPI())
	}
	return items, total, cur.Err()
}

func (s *VanityStore) CreateVaultEntry(ctx context.Context, in api.CreateVaultEntryInput) (api.VaultEntry, error) {
	if !api.ValidKind(in.Kind) || in.Number < 1 {
		return api.VaultEntry{}, api.ErrInvalidInput
	}
	status := in.Status
	if status == "" {
		status = api.VaultStatusReserved
	}
	if !api.ValidVaultStatus(status) || status == api.VaultStatusClaimed {
		return api.VaultEntry{}, api.ErrInvalidInput
	}
	tier := in.Tier
	if tier == "" {
		tier = api.TierRare
	}
	if !api.ValidTier(tier) {
		return api.VaultEntry{}, api.ErrInvalidInput
	}
	entryID, err := s.newID()
	if err != nil {
		return api.VaultEntry{}, err
	}
	doc := vaultDoc{
		EntryID:   entryID,
		Kind:      in.Kind,
		Number:    in.Number,
		Status:    status,
		Tier:      tier,
		Note:      strings.TrimSpace(in.Note),
		CreatedBy: in.CreatedBy,
		CreatedAt: in.Now,
		UpdatedAt: in.Now,
	}
	if _, err := s.col(colVault).InsertOne(ctx, doc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return api.VaultEntry{}, api.ErrConflict
		}
		return api.VaultEntry{}, err
	}
	return doc.toAPI(), nil
}

func (s *VanityStore) DeleteVaultEntry(ctx context.Context, entryID string) (api.VaultEntry, error) {
	if strings.TrimSpace(entryID) == "" {
		return api.VaultEntry{}, api.ErrInvalidInput
	}
	var doc vaultDoc
	err := s.col(colVault).FindOne(ctx, bson.M{"entryId": entryID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.VaultEntry{}, api.ErrNotFound
	}
	if err != nil {
		return api.VaultEntry{}, err
	}
	if doc.Status == api.VaultStatusClaimed {
		return api.VaultEntry{}, api.ErrConflict
	}
	res, err := s.col(colVault).DeleteOne(ctx, bson.M{"entryId": entryID, "status": bson.M{"$ne": api.VaultStatusClaimed}})
	if err != nil {
		return api.VaultEntry{}, err
	}
	if res.DeletedCount == 0 {
		return api.VaultEntry{}, api.ErrConflict
	}
	return doc.toAPI(), nil
}

func (s *VanityStore) ListSkipRules(ctx context.Context, kind string) ([]api.SkipRule, error) {
	q := bson.M{}
	if kind != "" {
		q["kind"] = kind
	}
	cur, err := s.col(colSkipRules).Find(ctx, q, options.Find().SetSort(bson.D{{Key: "ruleId", Value: 1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	out := []api.SkipRule{}
	for cur.Next(ctx) {
		var row skipRuleDoc
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		out = append(out, row.toAPI())
	}
	return out, cur.Err()
}

func (s *VanityStore) ReplaceSkipRules(ctx context.Context, kind string, rules []api.SkipRule, actorID string, now int64) ([]api.SkipRule, error) {
	if !api.ValidKind(kind) {
		return nil, api.ErrInvalidInput
	}
	if err := jumppolicy.ValidateRules(rules); err != nil {
		return nil, err
	}
	docs := make([]any, 0, len(rules))
	saved := make([]api.SkipRule, 0, len(rules))
	seenIDs := make(map[string]bool, len(rules))
	for _, r := range rules {
		ruleID := strings.TrimSpace(r.RuleID)
		if ruleID == "" {
			var err error
			ruleID, err = s.newID()
			if err != nil {
				return nil, err
			}
		}
		if seenIDs[ruleID] {
			return nil, api.ErrConflict
		}
		seenIDs[ruleID] = true
		doc := skipRuleDoc{
			RuleID:      ruleID,
			Kind:        kind,
			PatternType: r.PatternType,
			Start:       r.Start,
			End:         r.End,
			Suffix:      strings.TrimSpace(r.Suffix),
			MinDigits:   r.MinDigits,
			Numbers:     slices.Clone(r.Numbers),
			Enabled:     r.Enabled,
			Note:        strings.TrimSpace(r.Note),
			UpdatedBy:   actorID,
			UpdatedAt:   now,
		}
		docs = append(docs, doc)
		saved = append(saved, doc.toAPI())
	}

	run := func(opCtx context.Context) error {
		if _, err := s.col(colSkipRules).DeleteMany(opCtx, bson.M{"kind": kind}); err != nil {
			return err
		}
		if len(docs) > 0 {
			if _, err := s.col(colSkipRules).InsertMany(opCtx, docs); err != nil {
				return err
			}
		}
		return nil
	}
	if s.Tx != nil {
		if err := s.Tx.Within(ctx, run); err != nil {
			return nil, err
		}
	} else if err := run(ctx); err != nil {
		return nil, err
	}
	return saved, nil
}

func (s *VanityStore) ListUserVouchers(ctx context.Context, accountID string) ([]api.Voucher, error) {
	if accountID == "" {
		return []api.Voucher{}, nil
	}
	cur, err := s.col(colVouchers).Find(ctx,
		bson.M{"$or": bson.A{
			bson.M{"ownerAccountId": accountID},
			bson.M{"redeemedByAccountId": accountID},
		}},
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}).SetLimit(200),
	)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	out := []api.Voucher{}
	for cur.Next(ctx) {
		var row voucherDoc
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		out = append(out, row.toAPI())
	}
	return out, cur.Err()
}

func (s *VanityStore) IssueVoucher(ctx context.Context, in api.IssueVoucherInput) (api.Voucher, error) {
	if in.TargetUID != nil && *in.TargetUID < 1 {
		return api.Voucher{}, api.ErrInvalidInput
	}
	for _, t := range in.AllowedTiers {
		if !api.ValidTier(t) {
			return api.Voucher{}, api.ErrInvalidInput
		}
	}
	voucherID, err := s.newID()
	if err != nil {
		return api.Voucher{}, err
	}
	code := strings.ToUpper(strings.TrimSpace(in.VoucherCode))
	if code == "" {
		code, err = s.newVoucherCode()
		if err != nil {
			return api.Voucher{}, err
		}
	}
	doc := voucherDoc{
		VoucherID:      voucherID,
		VoucherCode:    code,
		TargetUID:      in.TargetUID,
		AllowedTiers:   slices.Clone(in.AllowedTiers),
		OwnerAccountID: strings.TrimSpace(in.OwnerAccountID),
		Status:         api.VoucherStatusActive,
		Note:           strings.TrimSpace(in.Note),
		IssuedBy:       in.IssuedBy,
		ExpiresAt:      in.ExpiresAt,
		CreatedAt:      in.Now,
	}
	if _, err := s.col(colVouchers).InsertOne(ctx, doc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return api.Voucher{}, api.ErrConflict
		}
		return api.Voucher{}, err
	}
	return doc.toAPI(), nil
}

func (s *VanityStore) ReserveVoucherForRedeem(ctx context.Context, voucherCode, accountID string, requestedUID *int64, now int64) (api.RedeemReservation, error) {
	code := strings.ToUpper(strings.TrimSpace(voucherCode))
	if code == "" || accountID == "" {
		return api.RedeemReservation{}, api.ErrInvalidInput
	}

	var cur voucherDoc
	err := s.col(colVouchers).FindOne(ctx, bson.M{"voucherCode": code}).Decode(&cur)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.RedeemReservation{}, api.ErrVoucherNotFound
	}
	if err != nil {
		return api.RedeemReservation{}, err
	}
	switch cur.Status {
	case api.VoucherStatusRedeemed, voucherStatusRedeeming:
		return api.RedeemReservation{}, api.ErrVoucherAlreadyRedeemed
	case api.VoucherStatusRevoked:
		return api.RedeemReservation{}, api.ErrVoucherRevoked
	}
	if cur.ExpiresAt != nil && *cur.ExpiresAt <= now {
		return api.RedeemReservation{}, api.ErrVoucherExpired
	}
	if cur.OwnerAccountID != "" && cur.OwnerAccountID != accountID {
		return api.RedeemReservation{}, api.ErrForbidden
	}

	var targetUID int64
	isTargeted := cur.TargetUID != nil && *cur.TargetUID > 0
	if isTargeted {
		targetUID = *cur.TargetUID
		if requestedUID != nil && *requestedUID > 0 && *requestedUID != targetUID {
			return api.RedeemReservation{}, api.ErrInvalidInput
		}
	} else {
		if requestedUID == nil || *requestedUID < 1 {
			return api.RedeemReservation{}, api.ErrInvalidInput
		}
		targetUID = *requestedUID
	}

	// Atomically CAS voucher status active -> redeeming.
	casFilter := bson.M{
		"voucherId": cur.VoucherID,
		"status":    api.VoucherStatusActive,
		"$or": bson.A{
			bson.M{"expiresAt": nil},
			bson.M{"expiresAt": bson.M{"$gt": now}},
		},
	}
	if cur.OwnerAccountID != "" {
		casFilter["ownerAccountId"] = accountID
	}
	res, err := s.col(colVouchers).UpdateOne(ctx, casFilter, bson.M{
		"$set": bson.M{
			"status":              voucherStatusRedeeming,
			"redeemedByAccountId": accountID,
		},
	})
	if err != nil {
		return api.RedeemReservation{}, err
	}
	if res.MatchedCount != 1 {
		return api.RedeemReservation{}, api.ErrVoucherAlreadyRedeemed
	}

	reservation := api.RedeemReservation{
		Voucher:   cur.toAPI(),
		TargetUID: targetUID,
	}

	// Atomically claim the matching vault entry if present (required for open vouchers).
	vaultFilter := bson.M{
		"kind":   api.KindUID,
		"number": targetUID,
	}
	if isTargeted {
		vaultFilter["status"] = bson.M{"$in": bson.A{api.VaultStatusReserved, api.VaultStatusAvailable}}
	} else {
		vaultFilter["status"] = api.VaultStatusAvailable
		if len(cur.AllowedTiers) > 0 {
			vaultFilter["tier"] = bson.M{"$in": cur.AllowedTiers}
		}
	}
	var prevVault vaultDoc
	vaultErr := s.col(colVault).FindOneAndUpdate(ctx, vaultFilter,
		bson.M{"$set": bson.M{
			"status":            api.VaultStatusClaimed,
			"assignedAccountId": accountID,
			"claimedAt":         now,
			"updatedAt":         now,
		}},
		options.FindOneAndUpdate().SetReturnDocument(options.Before),
	).Decode(&prevVault)
	if vaultErr == nil {
		reservation.HadVaultEntry = true
		reservation.VaultEntryID = prevVault.EntryID
		reservation.PrevVaultStatus = prevVault.Status
		return reservation, nil
	}
	if errors.Is(vaultErr, mongo.ErrNoDocuments) {
		if !isTargeted {
			_ = s.RollbackVoucherRedeem(ctx, reservation, now) // Revert voucher CAS because open voucher requires an available vault entry.
			return api.RedeemReservation{}, api.ErrVaultUnavailable
		}
		// Targeted vouchers may reference a vault entry that was already claimed; verify not claimed by someone else.
		var check vaultDoc
		chkErr := s.col(colVault).FindOne(ctx, bson.M{"kind": api.KindUID, "number": targetUID}).Decode(&check)
		if chkErr == nil && check.Status == api.VaultStatusClaimed && check.AssignedAccountID != accountID {
			_ = s.RollbackVoucherRedeem(ctx, reservation, now) // Revert voucher CAS because target vault entry is already claimed.
			return api.RedeemReservation{}, api.ErrVaultUnavailable
		}
		return reservation, nil
	}
	_ = s.RollbackVoucherRedeem(ctx, reservation, now) // Revert voucher CAS after unexpected vault update error.
	return api.RedeemReservation{}, vaultErr
}

func (s *VanityStore) FinalizeVoucherRedeem(ctx context.Context, res api.RedeemReservation, accountID string, oldUID, newUID, now int64) (api.Voucher, error) {
	var updated voucherDoc
	err := s.col(colVouchers).FindOneAndUpdate(ctx,
		bson.M{"voucherId": res.Voucher.VoucherID, "status": voucherStatusRedeeming},
		bson.M{"$set": bson.M{
			"status":              api.VoucherStatusRedeemed,
			"redeemedByAccountId": accountID,
			"redeemedUid":         newUID,
			"previousUid":         oldUID,
			"redeemedAt":          now,
		}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if err != nil {
		return api.Voucher{}, err
	}
	if !res.HadVaultEntry {
		// Record claimed vanity number in vault so future allocator snapshots skip it cleanly.
		entryID, idErr := s.newID()
		if idErr == nil {
			_, _ = s.col(colVault).UpdateOne(ctx,
				bson.M{"kind": api.KindUID, "number": newUID},
				bson.M{
					"$setOnInsert": bson.M{
						"entryId":   entryID,
						"kind":      api.KindUID,
						"number":    newUID,
						"tier":      api.TierRare,
						"createdAt": now,
					},
					"$set": bson.M{
						"status":            api.VaultStatusClaimed,
						"assignedAccountId": accountID,
						"claimedAt":         now,
						"updatedAt":         now,
					},
				},
				options.UpdateOne().SetUpsert(true),
			) // Best-effort vault audit mirror; UID swap and voucher finalization already succeeded.
		}
	}
	return updated.toAPI(), nil
}

func (s *VanityStore) RollbackVoucherRedeem(ctx context.Context, res api.RedeemReservation, now int64) error {
	_, vErr := s.col(colVouchers).UpdateOne(ctx,
		bson.M{"voucherId": res.Voucher.VoucherID, "status": voucherStatusRedeeming},
		bson.M{
			"$set":   bson.M{"status": api.VoucherStatusActive},
			"$unset": bson.M{"redeemedByAccountId": ""},
		},
	)
	var vaultErr error
	if res.HadVaultEntry && res.VaultEntryID != "" {
		prevStatus := res.PrevVaultStatus
		if prevStatus == "" {
			prevStatus = api.VaultStatusAvailable
		}
		_, vaultErr = s.col(colVault).UpdateOne(ctx,
			bson.M{"entryId": res.VaultEntryID},
			bson.M{
				"$set":   bson.M{"status": prevStatus, "updatedAt": now},
				"$unset": bson.M{"assignedAccountId": "", "claimedAt": ""},
			},
		)
	}
	if vErr != nil {
		return vErr
	}
	return vaultErr
}

func (s *VanityStore) ExportAccountData(ctx context.Context, accountID string) (api.ExportBundle, error) {
	bundle := api.ExportBundle{
		Vouchers: []api.Voucher{},
		Claimed:  []api.VaultEntry{},
	}
	if accountID == "" {
		return bundle, nil
	}
	if h, found, err := s.GetHandleByAccountID(ctx, accountID); err != nil {
		return bundle, err
	} else if found {
		bundle.Handle = &h
	}
	vouchers, err := s.ListUserVouchers(ctx, accountID)
	if err != nil {
		return bundle, err
	}
	bundle.Vouchers = vouchers

	cur, err := s.col(colVault).Find(ctx, bson.M{"assignedAccountId": accountID})
	if err != nil {
		return bundle, err
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		var row vaultDoc
		if err := cur.Decode(&row); err != nil {
			return bundle, err
		}
		bundle.Claimed = append(bundle.Claimed, row.toAPI())
	}
	return bundle, cur.Err()
}

func (s *VanityStore) CleanupAccountData(ctx context.Context, accountID string) error {
	if accountID == "" {
		return nil
	}
	if _, err := s.col(colHandles).DeleteMany(ctx, bson.M{"accountId": accountID}); err != nil {
		return err
	}
	if _, err := s.col(colVouchers).UpdateMany(ctx,
		bson.M{"ownerAccountId": accountID, "status": api.VoucherStatusActive},
		bson.M{"$set": bson.M{"status": api.VoucherStatusRevoked}},
	); err != nil {
		return err
	}
	return nil
}
