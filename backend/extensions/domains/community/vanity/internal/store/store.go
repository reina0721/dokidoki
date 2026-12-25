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
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity/internal/jumppolicy"
)

const voucherStatusRedeeming = "redeeming"

// VanityStore implements api.Store on engine-agnostic datastore collections owned by domains.vanity.
type VanityStore struct {
	Store  datastore.Store
	Clock  clock.Source
	Random io.Reader
}

func (s *VanityStore) col(name string) datastore.Collection {
	return s.Store.Collection(name)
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
	err := s.col(colHandles).FindOne(ctx, datastore.Eq("normalizedHandle", normalized), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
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
	err := s.col(colHandles).FindOne(ctx, datastore.Eq("accountId", accountID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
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
	err := s.col(colHandles).FindOne(ctx, datastore.Eq("accountId", accountID), datastore.FindOneOptions{}, &existing)
	hasExisting := err == nil
	if err != nil && !errors.Is(err, datastore.ErrNotFound) {
		return api.HandleRecord{}, "", err
	}
	if hasExisting && existing.NormalizedHandle != normalized && cooldownMillis > 0 && now-existing.UpdatedAt < cooldownMillis {
		return api.HandleRecord{}, "", api.ErrHandleCooldown
	}

	if hasExisting {
		_, err = s.col(colHandles).UpdateOne(ctx,
			datastore.Eq("accountId", accountID),
			datastore.NewMutation().
				Set("uid", uid).
				Set("handle", handle).
				Set("normalizedHandle", normalized).
				Set("updatedAt", now),
			false,
		)
		if err != nil {
			if errors.Is(err, datastore.ErrDuplicateKey) {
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
	if err := s.col(colHandles).InsertOne(ctx, doc); err != nil {
		if errors.Is(err, datastore.ErrDuplicateKey) {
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
	err := s.col(colHandles).FindOneAndDelete(ctx, datastore.Eq("accountId", accountID), datastore.FindOneOptions{}, &prev)
	if errors.Is(err, datastore.ErrNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return prev.NormalizedHandle, true, nil
}

func (s *VanityStore) AdminReleaseHandle(ctx context.Context, normalized string) (api.HandleRecord, bool, error) {
	norm := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(normalized), "@"))
	if norm == "" {
		return api.HandleRecord{}, false, nil
	}
	var prev handleDoc
	err := s.col(colHandles).FindOneAndDelete(ctx, datastore.Eq("normalizedHandle", norm), datastore.FindOneOptions{}, &prev)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.HandleRecord{}, false, nil
	}
	if err != nil {
		return api.HandleRecord{}, false, err
	}
	return prev.toAPI(), true, nil
}

func (s *VanityStore) UpdateHandleUID(ctx context.Context, accountID string, newUID int64, now int64) (string, error) {
	if accountID == "" || newUID <= 0 {
		return "", nil
	}
	var updated handleDoc
	err := s.col(colHandles).FindOneAndUpdate(ctx,
		datastore.Eq("accountId", accountID),
		datastore.NewMutation().Set("uid", newUID).Set("updatedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return updated.NormalizedHandle, nil
}

func (s *VanityStore) nowMillis(explicit int64) int64 {
	if explicit > 0 {
		return explicit
	}
	return clock.Now(s.Clock).UnixMilli()
}

// reclaimExpiredReservations releases expired TTL holds on vouchers ("redeeming"/"reserved")
// and vault entries ("reserved" or unfinalized "claimed" with reservedUntil <= now) so stuck
// crash-window or temporary reservations can be retried and reclaimed cleanly.
func (s *VanityStore) reclaimExpiredReservations(ctx context.Context, now int64) error {
	now = s.nowMillis(now)

	// 1. Reclaim expired voucher reservations.
	if _, err := s.col(colVouchers).UpdateMany(
		ctx,
		datastore.And(
			datastore.In("status", []string{voucherStatusRedeeming, api.VoucherStatusReserved}),
			datastore.Gt("reservedUntil", int64(0)),
			datastore.Lte("reservedUntil", now),
		),
		datastore.NewMutation().
			Set("status", api.VoucherStatusActive).
			Unset("redeemedByAccountId", "reservedUntil"),
	); err != nil {
		return err
	}

	// 2. Reclaim expired vault reservations: restore prevStatus="reserved" where recorded, otherwise "available".
	if _, err := s.col(colVault).UpdateMany(
		ctx,
		datastore.And(
			datastore.In("status", []string{api.VaultStatusReserved, api.VaultStatusClaimed}),
			datastore.Gt("reservedUntil", int64(0)),
			datastore.Lte("reservedUntil", now),
			datastore.Eq("prevStatus", api.VaultStatusReserved),
		),
		datastore.NewMutation().
			Set("status", api.VaultStatusReserved).
			Set("updatedAt", now).
			Unset("assignedAccountId", "claimedAt", "reservedUntil", "prevStatus"),
	); err != nil {
		return err
	}
	_, err := s.col(colVault).UpdateMany(
		ctx,
		datastore.And(
			datastore.In("status", []string{api.VaultStatusReserved, api.VaultStatusClaimed}),
			datastore.Gt("reservedUntil", int64(0)),
			datastore.Lte("reservedUntil", now),
		),
		datastore.NewMutation().
			Set("status", api.VaultStatusAvailable).
			Set("updatedAt", now).
			Unset("assignedAccountId", "claimedAt", "reservedUntil", "prevStatus"),
	)
	return err
}

func (s *VanityStore) ListVault(ctx context.Context, filter api.VaultFilter) ([]api.VaultEntry, int64, error) {
	_ = s.reclaimExpiredReservations(ctx, 0)
	page := filter.Page
	if page < 1 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	var conds []datastore.Filter
	if filter.Kind != "" {
		conds = append(conds, datastore.Eq("kind", filter.Kind))
	}
	if filter.Status != "" {
		conds = append(conds, datastore.Eq("status", filter.Status))
	}
	if filter.Tier != "" {
		conds = append(conds, datastore.Eq("tier", filter.Tier))
	}
	q := datastore.And(conds...)
	total, err := s.col(colVault).Count(ctx, q)
	if err != nil {
		return nil, 0, err
	}
	var rows []vaultDoc
	if err := s.col(colVault).Find(ctx, q, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Asc("number")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &rows); err != nil {
		return nil, 0, err
	}
	items := make([]api.VaultEntry, 0, len(rows))
	for _, row := range rows {
		items = append(items, row.toAPI())
	}
	return items, total, nil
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
		EntryID:       entryID,
		Kind:          in.Kind,
		Number:        in.Number,
		Status:        status,
		Tier:          tier,
		Note:          strings.TrimSpace(in.Note),
		CreatedBy:     in.CreatedBy,
		CreatedAt:     in.Now,
		UpdatedAt:     in.Now,
		ReservedUntil: in.ReservedUntil,
	}
	if err := s.col(colVault).InsertOne(ctx, doc); err != nil {
		if errors.Is(err, datastore.ErrDuplicateKey) {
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
	err := s.col(colVault).FindOne(ctx, datastore.Eq("entryId", entryID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.VaultEntry{}, api.ErrNotFound
	}
	if err != nil {
		return api.VaultEntry{}, err
	}
	if doc.Status == api.VaultStatusClaimed {
		return api.VaultEntry{}, api.ErrConflict
	}
	deleted, err := s.col(colVault).DeleteOne(ctx, datastore.And(
		datastore.Eq("entryId", entryID),
		datastore.Ne("status", api.VaultStatusClaimed),
	))
	if err != nil {
		return api.VaultEntry{}, err
	}
	if deleted == 0 {
		return api.VaultEntry{}, api.ErrConflict
	}
	return doc.toAPI(), nil
}

func (s *VanityStore) ListSkipRules(ctx context.Context, kind string) ([]api.SkipRule, error) {
	q := datastore.All()
	if kind != "" {
		q = datastore.Eq("kind", kind)
	}
	var rows []skipRuleDoc
	if err := s.col(colSkipRules).Find(ctx, q, datastore.FindOptions{
		Sort: []datastore.SortField{datastore.Asc("ruleId")},
	}, &rows); err != nil {
		return nil, err
	}
	out := make([]api.SkipRule, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toAPI())
	}
	return out, nil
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

	if err := s.Store.WithinTx(ctx, func(txCtx context.Context) error {
		if _, err := s.col(colSkipRules).DeleteMany(txCtx, datastore.Eq("kind", kind)); err != nil {
			return err
		}
		if len(docs) > 0 {
			if err := s.col(colSkipRules).InsertMany(txCtx, docs, true); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return saved, nil
}

func (s *VanityStore) ListUserVouchers(ctx context.Context, accountID string) ([]api.Voucher, error) {
	if accountID == "" {
		return []api.Voucher{}, nil
	}
	_ = s.reclaimExpiredReservations(ctx, 0)
	var rows []voucherDoc
	if err := s.col(colVouchers).Find(ctx,
		datastore.Or(
			datastore.Eq("ownerAccountId", accountID),
			datastore.Eq("redeemedByAccountId", accountID),
		),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt")},
			Limit: 200,
		},
		&rows,
	); err != nil {
		return nil, err
	}
	out := make([]api.Voucher, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toAPI())
	}
	return out, nil
}

func (s *VanityStore) ListAdminVouchers(ctx context.Context, filter api.VoucherFilter) ([]api.Voucher, int64, error) {
	_ = s.reclaimExpiredReservations(ctx, 0)
	page := filter.Page
	if page < 1 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	var conds []datastore.Filter
	if filter.Status != "" && filter.Status != "all" {
		conds = append(conds, datastore.Eq("status", filter.Status))
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		conds = append(conds, datastore.Or(
			datastore.Contains("voucherCode", q, true),
			datastore.Contains("note", q, true),
			datastore.Contains("ownerAccountId", q, true),
		))
	}
	qFilter := datastore.All()
	if len(conds) > 0 {
		qFilter = datastore.And(conds...)
	}
	total, err := s.col(colVouchers).Count(ctx, qFilter)
	if err != nil {
		return nil, 0, err
	}
	var rows []voucherDoc
	if err := s.col(colVouchers).Find(ctx, qFilter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("voucherId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &rows); err != nil {
		return nil, 0, err
	}
	out := make([]api.Voucher, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toAPI())
	}
	return out, total, nil
}

func (s *VanityStore) RevokeVoucher(ctx context.Context, codeOrID string, now int64) (api.Voucher, error) {
	raw := strings.TrimSpace(codeOrID)
	if raw == "" {
		return api.Voucher{}, api.ErrInvalidInput
	}
	now = s.nowMillis(now)
	_ = s.reclaimExpiredReservations(ctx, now)
	upper := strings.ToUpper(raw)
	var cur voucherDoc
	err := s.col(colVouchers).FindOne(ctx, datastore.Or(
		datastore.Eq("voucherCode", upper),
		datastore.Eq("voucherId", raw),
	), datastore.FindOneOptions{}, &cur)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Voucher{}, api.ErrVoucherNotFound
	}
	if err != nil {
		return api.Voucher{}, err
	}
	switch cur.Status {
	case api.VoucherStatusRedeemed, voucherStatusRedeeming, api.VoucherStatusReserved:
		return api.Voucher{}, api.ErrVoucherAlreadyRedeemed
	case api.VoucherStatusRevoked:
		return api.Voucher{}, api.ErrVoucherRevoked
	}
	var updated voucherDoc
	err = s.col(colVouchers).FindOneAndUpdate(ctx,
		datastore.And(
			datastore.Eq("voucherId", cur.VoucherID),
			datastore.Eq("status", api.VoucherStatusActive),
		),
		datastore.NewMutation().Set("status", api.VoucherStatusRevoked).Unset("reservedUntil"),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Voucher{}, api.ErrConflict
	}
	if err != nil {
		return api.Voucher{}, err
	}
	return updated.toAPI(), nil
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
	if err := s.col(colVouchers).InsertOne(ctx, doc); err != nil {
		if errors.Is(err, datastore.ErrDuplicateKey) {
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
	now = s.nowMillis(now)
	if err := s.reclaimExpiredReservations(ctx, now); err != nil {
		return api.RedeemReservation{}, err
	}

	var cur voucherDoc
	err := s.col(colVouchers).FindOne(ctx, datastore.Eq("voucherCode", code), datastore.FindOneOptions{}, &cur)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.RedeemReservation{}, api.ErrVoucherNotFound
	}
	if err != nil {
		return api.RedeemReservation{}, err
	}
	switch cur.Status {
	case api.VoucherStatusRedeemed, voucherStatusRedeeming, api.VoucherStatusReserved:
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

	leaseUntil := now + api.DefaultReservationTTLMillis

	// Atomically CAS voucher status active -> redeeming with a bounded TTL lease.
	casConds := []datastore.Filter{
		datastore.Eq("voucherId", cur.VoucherID),
		datastore.Eq("status", api.VoucherStatusActive),
		datastore.Or(
			datastore.Eq("expiresAt", nil),
			datastore.Exists("expiresAt", false),
			datastore.Gt("expiresAt", now),
		),
	}
	if cur.OwnerAccountID != "" {
		casConds = append(casConds, datastore.Eq("ownerAccountId", accountID))
	}
	res, err := s.col(colVouchers).UpdateOne(ctx,
		datastore.And(casConds...),
		datastore.NewMutation().
			Set("status", voucherStatusRedeeming).
			Set("redeemedByAccountId", accountID).
			Set("reservedUntil", leaseUntil),
		false,
	)
	if err != nil {
		return api.RedeemReservation{}, err
	}
	if res.Matched != 1 {
		return api.RedeemReservation{}, api.ErrVoucherAlreadyRedeemed
	}

	cur.ReservedUntil = &leaseUntil
	reservation := api.RedeemReservation{
		Voucher:   cur.toAPI(),
		TargetUID: targetUID,
	}

	// Atomically claim the matching vault entry with a bounded TTL lease until FinalizeVoucherRedeem commits.
	vaultConds := []datastore.Filter{
		datastore.Eq("kind", api.KindUID),
		datastore.Eq("number", targetUID),
	}
	if isTargeted {
		vaultConds = append(vaultConds, datastore.In("status", []string{api.VaultStatusReserved, api.VaultStatusAvailable}))
	} else {
		vaultConds = append(vaultConds, datastore.Eq("status", api.VaultStatusAvailable))
		if len(cur.AllowedTiers) > 0 {
			vaultConds = append(vaultConds, datastore.In("tier", cur.AllowedTiers))
		}
	}
	var prevVault vaultDoc
	vaultErr := s.col(colVault).FindOneAndUpdate(ctx,
		datastore.And(vaultConds...),
		datastore.NewMutation().
			Set("status", api.VaultStatusClaimed).
			Set("assignedAccountId", accountID).
			Set("claimedAt", now).
			Set("reservedUntil", leaseUntil).
			Set("updatedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: false},
		&prevVault,
	)
	if vaultErr == nil {
		if prevVault.Status == api.VaultStatusReserved && prevVault.ReservedUntil == nil {
			_, _ = s.col(colVault).UpdateOne(
				ctx,
				datastore.Eq("entryId", prevVault.EntryID),
				datastore.NewMutation().Set("prevStatus", api.VaultStatusReserved),
				false,
			)
		}
		reservation.HadVaultEntry = true
		reservation.VaultEntryID = prevVault.EntryID
		reservation.PrevVaultStatus = prevVault.Status
		return reservation, nil
	}
	if errors.Is(vaultErr, datastore.ErrNotFound) {
		if !isTargeted {
			_ = s.RollbackVoucherRedeem(ctx, reservation, now)
			return api.RedeemReservation{}, api.ErrVaultUnavailable
		}
		// Targeted vouchers may reference a vault entry that was already claimed; verify not claimed by someone else.
		var check vaultDoc
		chkErr := s.col(colVault).FindOne(ctx, datastore.And(datastore.Eq("kind", api.KindUID), datastore.Eq("number", targetUID)), datastore.FindOneOptions{}, &check)
		if chkErr == nil && check.Status == api.VaultStatusClaimed && check.AssignedAccountID != accountID {
			_ = s.RollbackVoucherRedeem(ctx, reservation, now)
			return api.RedeemReservation{}, api.ErrVaultUnavailable
		}
		return reservation, nil
	}
	_ = s.RollbackVoucherRedeem(ctx, reservation, now)
	return api.RedeemReservation{}, vaultErr
}

func (s *VanityStore) FinalizeVoucherRedeem(ctx context.Context, res api.RedeemReservation, accountID string, oldUID, newUID, now int64) (api.Voucher, error) {
	var updated voucherDoc
	err := s.col(colVouchers).FindOneAndUpdate(ctx,
		datastore.And(
			datastore.Eq("voucherId", res.Voucher.VoucherID),
			datastore.Eq("status", voucherStatusRedeeming),
		),
		datastore.NewMutation().
			Set("status", api.VoucherStatusRedeemed).
			Set("redeemedByAccountId", accountID).
			Set("redeemedUid", newUID).
			Set("previousUid", oldUID).
			Set("redeemedAt", now).
			Unset("reservedUntil"),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if err != nil {
		return api.Voucher{}, err
	}
	if res.HadVaultEntry && res.VaultEntryID != "" {
		_, _ = s.col(colVault).UpdateOne(
			ctx,
			datastore.Eq("entryId", res.VaultEntryID),
			datastore.NewMutation().
				Set("status", api.VaultStatusClaimed).
				Set("assignedAccountId", accountID).
				Set("claimedAt", now).
				Set("updatedAt", now).
				Unset("reservedUntil", "prevStatus"),
			false,
		)
	} else if !res.HadVaultEntry {
		// Record claimed vanity number in vault so future allocator snapshots skip it cleanly.
		entryID, idErr := s.newID()
		if idErr == nil {
			_, _ = s.col(colVault).UpdateOne(ctx,
				datastore.And(datastore.Eq("kind", api.KindUID), datastore.Eq("number", newUID)),
				datastore.NewMutation().
					SetOnInsert("entryId", entryID).
					SetOnInsert("kind", api.KindUID).
					SetOnInsert("number", newUID).
					SetOnInsert("tier", api.TierRare).
					SetOnInsert("createdAt", now).
					Set("status", api.VaultStatusClaimed).
					Set("assignedAccountId", accountID).
					Set("claimedAt", now).
					Set("updatedAt", now).
					Unset("reservedUntil", "prevStatus"),
				true,
			)
		}
	}
	return updated.toAPI(), nil
}

func (s *VanityStore) RollbackVoucherRedeem(ctx context.Context, res api.RedeemReservation, now int64) error {
	_, vErr := s.col(colVouchers).UpdateOne(ctx,
		datastore.And(
			datastore.Eq("voucherId", res.Voucher.VoucherID),
			datastore.In("status", []string{voucherStatusRedeeming, api.VoucherStatusReserved}),
		),
		datastore.NewMutation().
			Set("status", api.VoucherStatusActive).
			Unset("redeemedByAccountId", "reservedUntil"),
		false,
	)
	var vaultErr error
	if res.HadVaultEntry && res.VaultEntryID != "" {
		prevStatus := res.PrevVaultStatus
		if prevStatus == "" {
			prevStatus = api.VaultStatusAvailable
		}
		_, vaultErr = s.col(colVault).UpdateOne(ctx,
			datastore.Eq("entryId", res.VaultEntryID),
			datastore.NewMutation().
				Set("status", prevStatus).
				Set("updatedAt", now).
				Unset("assignedAccountId", "claimedAt", "reservedUntil", "prevStatus"),
			false,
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

	var rows []vaultDoc
	if err := s.col(colVault).Find(ctx, datastore.Eq("assignedAccountId", accountID), datastore.FindOptions{}, &rows); err != nil {
		return bundle, err
	}
	for _, row := range rows {
		bundle.Claimed = append(bundle.Claimed, row.toAPI())
	}
	return bundle, nil
}

func (s *VanityStore) CleanupAccountData(ctx context.Context, accountID string) error {
	if accountID == "" {
		return nil
	}
	if _, err := s.col(colHandles).DeleteMany(ctx, datastore.Eq("accountId", accountID)); err != nil {
		return err
	}
	if _, err := s.col(colVouchers).UpdateMany(ctx,
		datastore.And(
			datastore.Eq("ownerAccountId", accountID),
			datastore.Eq("status", api.VoucherStatusActive),
		),
		datastore.NewMutation().Set("status", api.VoucherStatusRevoked),
	); err != nil {
		return err
	}
	return nil
}
