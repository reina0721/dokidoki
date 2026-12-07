package store

import (
	"context"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/compliance/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	policyCacheNamespace = "compliance-policy"
	policyCacheTTL       = 15 * time.Second
	policyCacheEntries   = 16384
)

type realnameDoc struct {
	AccountID      string `bson:"accountId"`
	DocumentHash   string `bson:"documentHash"`
	MaskedName     string `bson:"maskedName"`
	MaskedDocument string `bson:"maskedDocument"`
	DocumentType   string `bson:"documentType"`
	BirthYearMonth string `bson:"birthYearMonth,omitempty"`
	IsAdult        bool   `bson:"isAdult"`
	ProviderRef    string `bson:"providerRef,omitempty"`
	VerifiedAt     int64  `bson:"verifiedAt"`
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
	AccountID         string `bson:"accountId"`
	Enabled           bool   `bson:"enabled"`
	PinHash           string `bson:"pinHash"`
	CurfewStartHour   int    `bson:"curfewStartHour"`
	CurfewEndHour     int    `bson:"curfewEndHour"`
	DailyLimitMinutes int    `bson:"dailyLimitMinutes"`
	UsedSecondsToday  int    `bson:"usedSecondsToday"`
	UsageDay          string `bson:"usageDay"`
	ExtendedUntil     *int64 `bson:"extendedUntil,omitempty"`
	Timezone          string `bson:"timezone"`
	UpdatedAt         int64  `bson:"updatedAt"`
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

// Store implements api.Store over MongoDB collections with optional short-TTL hotcache.
type Store struct {
	database docconn.Connection
	cache    hotcache.Namespace
}

// New opens a compliance store with an optional bounded 15s L1 cache namespace.
func New(conn docconn.Connection, cacheFactory hotcache.Factory) (*Store, error) {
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
	return &Store{database: conn, cache: ns}, nil
}

func (s *Store) db() (*mongo.Database, error) {
	db := docconn.Database(s.database)
	if db == nil {
		return nil, api.ErrStoreUnavailable
	}
	return db, nil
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
	db, err := s.db()
	if err != nil {
		return api.RealnameVerification{}, false, err
	}
	var doc realnameDoc
	err = db.Collection(realnameCollection).FindOne(ctx, bson.M{"accountId": accountID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.RealnameVerification{}, false, nil
	}
	if err != nil {
		return api.RealnameVerification{}, false, err
	}
	return doc.toAPI(), true, nil
}

func (s *Store) ExistsDocumentHash(ctx context.Context, documentHash string) (bool, error) {
	db, err := s.db()
	if err != nil {
		return false, err
	}
	var doc struct {
		AccountID string `bson:"accountId"`
	}
	err = db.Collection(realnameCollection).FindOne(
		ctx,
		bson.M{"documentHash": documentHash},
		options.FindOne().SetProjection(bson.M{"accountId": 1}),
	).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *Store) SaveRealnameVerification(ctx context.Context, rec api.RealnameVerification) error {
	db, err := s.db()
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
	if _, err := db.Collection(realnameCollection).InsertOne(ctx, doc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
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
	db, err := s.db()
	if err != nil {
		return api.YouthModeRecord{}, false, err
	}
	var doc youthModeDoc
	err = db.Collection(youthModeCollection).FindOne(ctx, bson.M{"accountId": accountID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.YouthModeRecord{}, false, nil
	}
	if err != nil {
		return api.YouthModeRecord{}, false, err
	}
	return doc.toAPI(), true, nil
}

func (s *Store) UpsertYouthMode(ctx context.Context, rec api.YouthModeRecord) error {
	db, err := s.db()
	if err != nil {
		return err
	}
	setFields := bson.M{
		"accountId":         rec.AccountID,
		"enabled":           rec.Enabled,
		"pinHash":           rec.PinHash,
		"curfewStartHour":   rec.CurfewStartHour,
		"curfewEndHour":     rec.CurfewEndHour,
		"dailyLimitMinutes": rec.DailyLimitMinutes,
		"usedSecondsToday":  rec.UsedSecondsToday,
		"usageDay":          rec.UsageDay,
		"timezone":          rec.Timezone,
		"updatedAt":         rec.UpdatedAt,
	}
	update := bson.M{"$set": setFields}
	if rec.ExtendedUntil != nil {
		setFields["extendedUntil"] = *rec.ExtendedUntil
	} else {
		update["$unset"] = bson.M{"extendedUntil": ""}
	}
	_, err = db.Collection(youthModeCollection).UpdateOne(
		ctx,
		bson.M{"accountId": rec.AccountID},
		update,
		options.UpdateOne().SetUpsert(true),
	)
	if err != nil {
		return err
	}
	s.invalidate(rec.AccountID)
	return nil
}

func (s *Store) RecordYouthUsage(ctx context.Context, accountID, usageDay string, deltaSeconds int, updatedAt int64) (api.YouthModeRecord, bool, error) {
	db, err := s.db()
	if err != nil {
		return api.YouthModeRecord{}, false, err
	}
	pipeline := bson.A{
		bson.D{{Key: "$set", Value: bson.D{
			{Key: "usedSecondsToday", Value: bson.D{{Key: "$cond", Value: bson.A{
				bson.D{{Key: "$eq", Value: bson.A{"$usageDay", usageDay}}},
				bson.D{{Key: "$add", Value: bson.A{bson.D{{Key: "$ifNull", Value: bson.A{"$usedSecondsToday", 0}}}, deltaSeconds}}},
				deltaSeconds,
			}}}},
			{Key: "usageDay", Value: usageDay},
			{Key: "updatedAt", Value: updatedAt},
		}}},
	}
	var doc youthModeDoc
	err = db.Collection(youthModeCollection).FindOneAndUpdate(
		ctx,
		bson.M{"accountId": accountID, "enabled": true},
		pipeline,
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.YouthModeRecord{}, false, nil
	}
	if err != nil {
		return api.YouthModeRecord{}, false, err
	}
	s.invalidate(accountID)
	return doc.toAPI(), true, nil
}

func (s *Store) SetYouthExtension(ctx context.Context, accountID string, extendedUntil, updatedAt int64) (api.YouthModeRecord, bool, error) {
	db, err := s.db()
	if err != nil {
		return api.YouthModeRecord{}, false, err
	}
	var doc youthModeDoc
	err = db.Collection(youthModeCollection).FindOneAndUpdate(
		ctx,
		bson.M{"accountId": accountID, "enabled": true},
		bson.M{"$set": bson.M{"extendedUntil": extendedUntil, "updatedAt": updatedAt}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.YouthModeRecord{}, false, nil
	}
	if err != nil {
		return api.YouthModeRecord{}, false, err
	}
	s.invalidate(accountID)
	return doc.toAPI(), true, nil
}

func (s *Store) DeleteAccountCompliance(ctx context.Context, accountID string) error {
	db, err := s.db()
	if err != nil {
		return err
	}
	if _, err := db.Collection(realnameCollection).DeleteMany(ctx, bson.M{"accountId": accountID}); err != nil {
		return err
	}
	if _, err := db.Collection(youthModeCollection).DeleteMany(ctx, bson.M{"accountId": accountID}); err != nil {
		return err
	}
	s.invalidate(accountID)
	return nil
}
