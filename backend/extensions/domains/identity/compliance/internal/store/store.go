package store

import (
	"context"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/compliance/api"
)

const (
	policyCacheNamespace = "compliance-policy"
	policyCacheTTL       = 15 * time.Second
	policyCacheEntries   = 16384
)

type realnameDoc struct {
	AccountID      string `store:"accountId"`
	DocumentHash   string `store:"documentHash"`
	MaskedName     string `store:"maskedName"`
	MaskedDocument string `store:"maskedDocument"`
	DocumentType   string `store:"documentType"`
	BirthYearMonth string `store:"birthYearMonth,omitempty"`
	IsAdult        bool   `store:"isAdult"`
	ProviderRef    string `store:"providerRef,omitempty"`
	VerifiedAt     int64  `store:"verifiedAt"`
}

func (d realnameDoc) toAPI() api.RealnameVerification {
	return api.RealnameVerification{
		AccountID:      d.AccountID,
		DocumentHash:   d.DocumentHash,
		MaskedName:     d.MaskedName,
		MaskedDocument: d.MaskedDocument,
		DocumentType:   d.DocumentType,
		BirthYearMonth: d.BirthYearMonth,
		IsAdult:        d.IsAdult,
		ProviderRef:    d.ProviderRef,
		VerifiedAt:     d.VerifiedAt,
	}
}

type youthModeDoc struct {
	AccountID         string `store:"accountId"`
	Enabled           bool   `store:"enabled"`
	PinHash           string `store:"pinHash"`
	CurfewStartHour   int    `store:"curfewStartHour"`
	CurfewEndHour     int    `store:"curfewEndHour"`
	DailyLimitMinutes int    `store:"dailyLimitMinutes"`
	UsedSecondsToday  int    `store:"usedSecondsToday"`
	UsageDay          string `store:"usageDay"`
	ExtendedUntil     *int64 `store:"extendedUntil,omitempty"`
	Timezone          string `store:"timezone"`
	UpdatedAt         int64  `store:"updatedAt"`
}

func (d youthModeDoc) toAPI() api.YouthModeRecord {
	var ext *int64
	if d.ExtendedUntil != nil {
		v := *d.ExtendedUntil
		ext = &v
	}
	return api.YouthModeRecord{
		AccountID:         d.AccountID,
		Enabled:           d.Enabled,
		PinHash:           d.PinHash,
		CurfewStartHour:   d.CurfewStartHour,
		CurfewEndHour:     d.CurfewEndHour,
		DailyLimitMinutes: d.DailyLimitMinutes,
		UsedSecondsToday:  d.UsedSecondsToday,
		UsageDay:          d.UsageDay,
		ExtendedUntil:     ext,
		Timezone:          d.Timezone,
		UpdatedAt:         d.UpdatedAt,
	}
}

// Store implements api.Store over datastore.Store collections with optional short-TTL hotcache.
type Store struct {
	ds    datastore.Store
	cache hotcache.Namespace
}

// New opens a compliance store with an optional bounded 15s L1 cache namespace.
func New(ds datastore.Store, cacheFactory hotcache.Factory) (*Store, error) {
	var ns hotcache.Namespace
	if cacheFactory != nil {
		var err error
		ns, err = cacheFactory.Namespace(hotcache.Spec{
			Name:       policyCacheNamespace,
			MaxEntries: policyCacheEntries,
			DefaultTTL: policyCacheTTL,
		})
		if err != nil {
			return nil, err
		}
	}
	return &Store{ds: ds, cache: ns}, nil
}

func (s *Store) store() (datastore.Store, error) {
	if s == nil || s.ds == nil {
		return nil, api.ErrStoreUnavailable
	}
	return s.ds, nil
}

func (s *Store) invalidate(accountID string) {
	if s.cache != nil && accountID != "" {
		s.cache.Delete(accountID)
	}
}

func (s *Store) IsYouthModeActive(ctx context.Context, accountID string) (bool, error) {
	if accountID == "" {
		return false, nil
	}
	snap, err := s.GetPolicySnapshot(ctx, accountID)
	if err != nil {
		return false, err
	}
	return snap.YouthMode != nil && snap.YouthMode.Enabled, nil
}

func (s *Store) GetPolicySnapshot(ctx context.Context, accountID string) (api.PolicySnapshot, error) {
	if accountID == "" {
		return api.PolicySnapshot{}, nil
	}
	return hotcache.GetOrLoad(ctx, s.cache, accountID, func(loadCtx context.Context) (api.PolicySnapshot, error) {
		var snap api.PolicySnapshot
		ver, foundVer, err := s.FindRealnameByAccount(loadCtx, accountID)
		if err != nil {
			return api.PolicySnapshot{}, err
		}
		if foundVer {
			v := ver
			snap.Verification = &v
		}
		ym, foundYM, err := s.FindYouthMode(loadCtx, accountID)
		if err != nil {
			return api.PolicySnapshot{}, err
		}
		if foundYM {
			y := ym
			snap.YouthMode = &y
		}
		return snap, nil
	})
}

func (s *Store) FindRealnameByAccount(ctx context.Context, accountID string) (api.RealnameVerification, bool, error) {
	ds, err := s.store()
	if err != nil {
		return api.RealnameVerification{}, false, err
	}
	var doc realnameDoc
	err = ds.Collection(realnameCollection).FindOne(ctx, datastore.Eq("accountId", accountID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.RealnameVerification{}, false, nil
	}
	if err != nil {
		return api.RealnameVerification{}, false, err
	}
	return doc.toAPI(), true, nil
}

func (s *Store) ExistsDocumentHash(ctx context.Context, documentHash string) (bool, error) {
	ds, err := s.store()
	if err != nil {
		return false, err
	}
	var doc struct {
		AccountID string `store:"accountId"`
	}
	err = ds.Collection(realnameCollection).FindOne(
		ctx,
		datastore.Eq("documentHash", documentHash),
		datastore.FindOneOptions{Projection: []string{"accountId"}},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *Store) SaveRealnameVerification(ctx context.Context, rec api.RealnameVerification) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	doc := realnameDoc{
		AccountID:      rec.AccountID,
		DocumentHash:   rec.DocumentHash,
		MaskedName:     rec.MaskedName,
		MaskedDocument: rec.MaskedDocument,
		DocumentType:   rec.DocumentType,
		BirthYearMonth: rec.BirthYearMonth,
		IsAdult:        rec.IsAdult,
		ProviderRef:    rec.ProviderRef,
		VerifiedAt:     rec.VerifiedAt,
	}
	if err := ds.Collection(realnameCollection).InsertOne(ctx, doc); err != nil {
		if errors.Is(err, datastore.ErrDuplicateKey) {
			if _, exists, lookupErr := s.FindRealnameByAccount(ctx, rec.AccountID); lookupErr == nil && exists {
				return api.ErrAlreadyVerified
			}
			return api.ErrDocumentAlreadyUsed
		}
		return err
	}
	s.invalidate(rec.AccountID)
	return nil
}

func (s *Store) FindYouthMode(ctx context.Context, accountID string) (api.YouthModeRecord, bool, error) {
	ds, err := s.store()
	if err != nil {
		return api.YouthModeRecord{}, false, err
	}
	var doc youthModeDoc
	err = ds.Collection(youthModeCollection).FindOne(ctx, datastore.Eq("accountId", accountID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.YouthModeRecord{}, false, nil
	}
	if err != nil {
		return api.YouthModeRecord{}, false, err
	}
	return doc.toAPI(), true, nil
}

func (s *Store) UpsertYouthMode(ctx context.Context, rec api.YouthModeRecord) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	mut := datastore.NewMutation().
		Set("accountId", rec.AccountID).
		Set("enabled", rec.Enabled).
		Set("pinHash", rec.PinHash).
		Set("curfewStartHour", rec.CurfewStartHour).
		Set("curfewEndHour", rec.CurfewEndHour).
		Set("dailyLimitMinutes", rec.DailyLimitMinutes).
		Set("usedSecondsToday", rec.UsedSecondsToday).
		Set("usageDay", rec.UsageDay).
		Set("timezone", rec.Timezone).
		Set("updatedAt", rec.UpdatedAt)
	if rec.ExtendedUntil != nil {
		mut = mut.Set("extendedUntil", *rec.ExtendedUntil)
	} else {
		mut = mut.Unset("extendedUntil")
	}
	if _, err := ds.Collection(youthModeCollection).UpdateOne(ctx, datastore.Eq("accountId", rec.AccountID), mut, true); err != nil {
		return err
	}
	s.invalidate(rec.AccountID)
	return nil
}

func (s *Store) RecordYouthUsage(ctx context.Context, accountID, usageDay string, deltaSeconds int, updatedAt int64) (api.YouthModeRecord, bool, error) {
	ds, err := s.store()
	if err != nil {
		return api.YouthModeRecord{}, false, err
	}
	col := ds.Collection(youthModeCollection)
	filter := datastore.And(datastore.Eq("accountId", accountID), datastore.Eq("enabled", true))
	var doc youthModeDoc
	found := false
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		var current youthModeDoc
		findErr := col.FindOne(txCtx, filter, datastore.FindOneOptions{}, &current)
		if errors.Is(findErr, datastore.ErrNotFound) {
			return nil
		}
		if findErr != nil {
			return findErr
		}
		nextUsed := deltaSeconds
		if current.UsageDay == usageDay {
			nextUsed = current.UsedSecondsToday + deltaSeconds
		}
		updErr := col.FindOneAndUpdate(
			txCtx,
			filter,
			datastore.NewMutation().
				Set("usedSecondsToday", nextUsed).
				Set("usageDay", usageDay).
				Set("updatedAt", updatedAt),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&doc,
		)
		if errors.Is(updErr, datastore.ErrNotFound) {
			return nil
		}
		if updErr != nil {
			return updErr
		}
		found = true
		return nil
	})
	if err != nil {
		return api.YouthModeRecord{}, false, err
	}
	if !found {
		return api.YouthModeRecord{}, false, nil
	}
	s.invalidate(accountID)
	return doc.toAPI(), true, nil
}

func (s *Store) SetYouthExtension(ctx context.Context, accountID string, extendedUntil, updatedAt int64) (api.YouthModeRecord, bool, error) {
	ds, err := s.store()
	if err != nil {
		return api.YouthModeRecord{}, false, err
	}
	var doc youthModeDoc
	err = ds.Collection(youthModeCollection).FindOneAndUpdate(
		ctx,
		datastore.And(datastore.Eq("accountId", accountID), datastore.Eq("enabled", true)),
		datastore.NewMutation().Set("extendedUntil", extendedUntil).Set("updatedAt", updatedAt),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.YouthModeRecord{}, false, nil
	}
	if err != nil {
		return api.YouthModeRecord{}, false, err
	}
	s.invalidate(accountID)
	return doc.toAPI(), true, nil
}

func (s *Store) DeleteRealname(ctx context.Context, accountID string) (bool, error) {
	ds, err := s.store()
	if err != nil {
		return false, err
	}
	deleted, err := ds.Collection(realnameCollection).DeleteOne(ctx, datastore.Eq("accountId", accountID))
	if err != nil {
		return false, err
	}
	s.invalidate(accountID)
	return deleted > 0, nil
}

func (s *Store) ResetYouthModePin(ctx context.Context, accountID string, updatedAt int64) (api.YouthModeRecord, error) {
	if _, err := s.store(); err != nil {
		return api.YouthModeRecord{}, err
	}
	existing, found, err := s.FindYouthMode(ctx, accountID)
	if err != nil {
		return api.YouthModeRecord{}, err
	}
	rec := api.YouthModeRecord{
		AccountID:         accountID,
		Enabled:           false,
		PinHash:           "",
		CurfewStartHour:   api.DefaultCurfewStartHour,
		CurfewEndHour:     api.DefaultCurfewEndHour,
		DailyLimitMinutes: api.DefaultDailyLimitMinutes,
		Timezone:          api.DefaultTimezone,
		UpdatedAt:         updatedAt,
	}
	if found {
		rec = existing
		rec.Enabled = false
		rec.PinHash = ""
		rec.ExtendedUntil = nil
		rec.UpdatedAt = updatedAt
	}
	if err := s.UpsertYouthMode(ctx, rec); err != nil {
		return api.YouthModeRecord{}, err
	}
	return rec, nil
}

func (s *Store) DeleteAccountCompliance(ctx context.Context, accountID string) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	if _, err := ds.Collection(realnameCollection).DeleteMany(ctx, datastore.Eq("accountId", accountID)); err != nil {
		return err
	}
	if _, err := ds.Collection(youthModeCollection).DeleteMany(ctx, datastore.Eq("accountId", accountID)); err != nil {
		return err
	}
	s.invalidate(accountID)
	return nil
}
