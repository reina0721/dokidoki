package store

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/badges/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	badgeCacheNamespace  = "badges-summary"
	badgeCacheMaxEntries = 8192
	badgeCacheDefaultTTL = 60 * time.Second
)

var errDatabaseUnavailable = errors.New("badges database unavailable")

type verificationDoc struct {
	AccountID string `bson:"accountId"`
	UID       int64  `bson:"uid"`
	Tier      string `bson:"tier"`
	Title     string `bson:"title"`
	Category  string `bson:"category"`
	GrantedBy string `bson:"grantedBy"`
	GrantedAt int64  `bson:"grantedAt"`
	ExpiresAt int64  `bson:"expiresAt,omitempty"`
}

type applicationDoc struct {
	ApplicationID     string   `bson:"applicationId"`
	AccountID         string   `bson:"accountId"`
	UID               int64    `bson:"uid"`
	Tier              string   `bson:"tier"`
	Title             string   `bson:"title"`
	Category          string   `bson:"category"`
	EvidenceNote      string   `bson:"evidenceNote"`
	EvidenceAssetKeys []string `bson:"evidenceAssetKeys"`
	Status            string   `bson:"status"`
	ReviewNote        string   `bson:"reviewNote,omitempty"`
	ReviewerAccountID string   `bson:"reviewerAccountId,omitempty"`
	CreatedAt         int64    `bson:"createdAt"`
	ReviewedAt        int64    `bson:"reviewedAt,omitempty"`
}

type cachedBadge struct {
	Found     bool
	Badge     api.OfficialBadge
	ExpiresAt int64
}

// Store implements api.Store and api.BadgeReader with optional L1 caching.
type Store struct {
	db    docconn.Connection
	tx    transaction.Transactor
	cache hotcache.Namespace
	clock clock.Source
}

// New builds a badges store backed by MongoDB and an optional hotcache namespace.
func New(db docconn.Connection, tx transaction.Transactor, cache hotcache.Factory, clk clock.Source) (*Store, error) {
	s := &Store{
		db:    db,
		tx:    tx,
		clock: clk,
	}
	if cache != nil {
		ns, err := cache.Namespace(hotcache.Spec{
			Name:       badgeCacheNamespace,
			MaxEntries: badgeCacheMaxEntries,
			DefaultTTL: badgeCacheDefaultTTL,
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

func (s *Store) withinTx(ctx context.Context, fn func(context.Context) error) error {
	if s.tx != nil {
		return s.tx.Within(ctx, fn)
	}
	return fn(ctx)
}

func isExpired(expiresAt, nowMillis int64) bool {
	return expiresAt > 0 && expiresAt <= nowMillis
}

func cappedTTL(expiresAt, nowMillis int64, base time.Duration) time.Duration {
	if expiresAt <= 0 {
		return base
	}
	rem := time.Duration(expiresAt-nowMillis) * time.Millisecond
	if rem <= 0 {
		return -1
	}
	if rem < base {
		return rem
	}
	return base
}

func toAPIVerification(d verificationDoc) api.Verification {
	return api.Verification{
		AccountID: d.AccountID,
		UID:       d.UID,
		Tier:      d.Tier,
		Title:     d.Title,
		Category:  d.Category,
		GrantedBy: d.GrantedBy,
		GrantedAt: d.GrantedAt,
		ExpiresAt: d.ExpiresAt,
	}
}

func toAPIApplication(d applicationDoc) api.Application {
	keys := slices.Clone(d.EvidenceAssetKeys)
	if keys == nil {
		keys = []string{}
	}
	return api.Application{
		ApplicationID:     d.ApplicationID,
		AccountID:         d.AccountID,
		UID:               d.UID,
		Tier:              d.Tier,
		Title:             d.Title,
		Category:          d.Category,
		EvidenceNote:      d.EvidenceNote,
		EvidenceAssetKeys: keys,
		Status:            d.Status,
		ReviewNote:        d.ReviewNote,
		ReviewerAccountID: d.ReviewerAccountID,
		CreatedAt:         d.CreatedAt,
		ReviewedAt:        d.ReviewedAt,
	}
}

// BatchByAccountIDs resolves active official verification badges for accountIDs,
// honoring L1 cache entries and filtering expired verifications on every read.
func (s *Store) BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]api.OfficialBadge, error) {
	out := make(map[string]api.OfficialBadge, len(accountIDs))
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
				if entry, ok := raw.(cachedBadge); ok {
					if entry.Found {
						if isExpired(entry.ExpiresAt, nowMillis) {
							s.cache.Delete(id)
						} else {
							out[id] = entry.Badge
						}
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
	cur, err := db.Collection("official-verifications").Find(ctx, bson.M{"accountId": bson.M{"$in": misses}})
	if err != nil {
		return nil, err
	}
	var docs []verificationDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}

	foundActive := make(map[string]bool, len(docs))
	for _, d := range docs {
		if isExpired(d.ExpiresAt, nowMillis) {
			if s.cache != nil {
				s.cache.Set(ctx, d.AccountID, hotcache.Entry{
					Value: cachedBadge{Found: false},
					TTL:   badgeCacheDefaultTTL,
				})
			}
			continue
		}
		badge := api.OfficialBadge{
			Tier:     d.Tier,
			Title:    d.Title,
			Category: d.Category,
		}
		out[d.AccountID] = badge
		foundActive[d.AccountID] = true
		if s.cache != nil {
			if ttl := cappedTTL(d.ExpiresAt, nowMillis, badgeCacheDefaultTTL); ttl > 0 {
				s.cache.Set(ctx, d.AccountID, hotcache.Entry{
					Value: cachedBadge{Found: true, Badge: badge, ExpiresAt: d.ExpiresAt},
					TTL:   ttl,
				})
			}
		}
	}
	if s.cache != nil {
		for _, id := range misses {
			if !foundActive[id] {
				s.cache.Set(ctx, id, hotcache.Entry{
					Value: cachedBadge{Found: false},
					TTL:   badgeCacheDefaultTTL,
				})
			}
		}
	}
	return out, nil
}

// SubmitApplication records a new pending verification application and rejects duplicate pending tickets.
func (s *Store) SubmitApplication(ctx context.Context, in api.SubmitApplicationInput) (api.Application, error) {
	if in.AccountID == "" || !api.ValidTier(in.Tier) {
		return api.Application{}, api.ErrInvalidTier
	}
	title := strings.TrimSpace(in.Title)
	category := strings.TrimSpace(in.Category)
	evidence := strings.TrimSpace(in.EvidenceNote)
	if title == "" || utf8.RuneCountInString(title) > 100 || utf8.RuneCountInString(category) > 64 || evidence == "" || utf8.RuneCountInString(evidence) > 2000 {
		return api.Application{}, api.ErrInvalidInput
	}

	db, err := s.database()
	if err != nil {
		return api.Application{}, err
	}
	col := db.Collection("official-verification-applications")

	// Pre-check pending ticket in addition to the partial unique index so tests without
	// index preparation still enforce the single-pending-application invariant.
	existingErr := col.FindOne(
		ctx,
		bson.M{"accountId": in.AccountID, "status": api.StatusPending},
		options.FindOne().SetProjection(bson.M{"_id": 1}),
	).Err()
	if existingErr == nil {
		return api.Application{}, api.ErrPendingApplicationExists
	}
	if !errors.Is(existingErr, mongo.ErrNoDocuments) {
		return api.Application{}, existingErr
	}

	now := s.now()
	appID, err := entropy.UUIDv7At(nil, now)
	if err != nil {
		return api.Application{}, err
	}
	keys := make([]string, 0, len(in.EvidenceAssetKeys))
	for _, k := range in.EvidenceAssetKeys {
		trimmed := strings.TrimSpace(k)
		if trimmed != "" {
			keys = append(keys, trimmed)
		}
	}
	doc := applicationDoc{
		ApplicationID:     appID,
		AccountID:         in.AccountID,
		UID:               in.UID,
		Tier:              in.Tier,
		Title:             title,
		Category:          category,
		EvidenceNote:      evidence,
		EvidenceAssetKeys: keys,
		Status:            api.StatusPending,
		CreatedAt:         now.UnixMilli(),
	}
	if _, err := col.InsertOne(ctx, doc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return api.Application{}, api.ErrPendingApplicationExists
		}
		return api.Application{}, err
	}
	return toAPIApplication(doc), nil
}

// GetMe loads the caller's active (unexpired) official verification badge and application history.
func (s *Store) GetMe(ctx context.Context, accountID string) (*api.Verification, []api.Application, error) {
	db, err := s.database()
	if err != nil {
		return nil, nil, err
	}
	nowMillis := s.now().UnixMilli()

	var active *api.Verification
	var vdoc verificationDoc
	err = db.Collection("official-verifications").FindOne(ctx, bson.M{"accountId": accountID}).Decode(&vdoc)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil, err
	}
	if err == nil && !isExpired(vdoc.ExpiresAt, nowMillis) {
		v := toAPIVerification(vdoc)
		active = &v
	}

	cur, err := db.Collection("official-verification-applications").Find(
		ctx,
		bson.M{"accountId": accountID},
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}),
	)
	if err != nil {
		return nil, nil, err
	}
	var docs []applicationDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, nil, err
	}
	apps := make([]api.Application, 0, len(docs))
	for _, d := range docs {
		apps = append(apps, toAPIApplication(d))
	}
	return active, apps, nil
}

// ListApplications paginates verification applications for admin moderation.
func (s *Store) ListApplications(ctx context.Context, q api.ListApplicationsQuery) ([]api.Application, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	filter := bson.M{}
	if q.Status != "" {
		filter["status"] = q.Status
	}
	col := db.Collection("official-verification-applications")
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	page := q.Page
	if page < 1 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize < 1 {
		pageSize = 20
	}
	skip := int64(page-1) * int64(pageSize)
	cur, err := col.Find(
		ctx,
		filter,
		options.Find().
			SetSort(bson.D{{Key: "createdAt", Value: 1}, {Key: "applicationId", Value: 1}}).
			SetSkip(skip).
			SetLimit(int64(pageSize)),
	)
	if err != nil {
		return nil, 0, err
	}
	var docs []applicationDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Application, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIApplication(d))
	}
	return out, total, nil
}

// ApproveApplication atomically marks a pending application approved, grants/updates
// the user's official verification badge inside a transaction, and invalidates L1 cache.
func (s *Store) ApproveApplication(ctx context.Context, applicationID string, in api.ReviewDecisionInput) (api.Application, api.Verification, error) {
	db, err := s.database()
	if err != nil {
		return api.Application{}, api.Verification{}, err
	}
	nowMillis := s.now().UnixMilli()
	var (
		savedApp   applicationDoc
		savedVerif verificationDoc
	)

	err = s.withinTx(ctx, func(txCtx context.Context) error {
		appCol := db.Collection("official-verification-applications")
		updateErr := appCol.FindOneAndUpdate(
			txCtx,
			bson.M{"applicationId": applicationID, "status": api.StatusPending},
			bson.M{"$set": bson.M{
				"status":            api.StatusApproved,
				"reviewNote":        strings.TrimSpace(in.ReviewNote),
				"reviewerAccountId": in.ReviewerAccountID,
				"reviewedAt":        nowMillis,
			}},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&savedApp)
		if errors.Is(updateErr, mongo.ErrNoDocuments) {
			existsErr := appCol.FindOne(
				txCtx,
				bson.M{"applicationId": applicationID},
				options.FindOne().SetProjection(bson.M{"_id": 1}),
			).Err()
			if errors.Is(existsErr, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			if existsErr != nil {
				return existsErr
			}
			return api.ErrApplicationNotPending
		}
		if updateErr != nil {
			return updateErr
		}

		setDoc := bson.M{
			"accountId": savedApp.AccountID,
			"uid":       savedApp.UID,
			"tier":      savedApp.Tier,
			"title":     savedApp.Title,
			"category":  savedApp.Category,
			"grantedBy": in.ReviewerAccountID,
			"grantedAt": nowMillis,
		}
		update := bson.M{"$set": setDoc}
		if in.ExpiresAt > 0 {
			setDoc["expiresAt"] = in.ExpiresAt
		} else {
			update["$unset"] = bson.M{"expiresAt": ""}
		}
		return db.Collection("official-verifications").FindOneAndUpdate(
			txCtx,
			bson.M{"accountId": savedApp.AccountID},
			update,
			options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
		).Decode(&savedVerif)
	})
	if err != nil {
		return api.Application{}, api.Verification{}, err
	}
	s.invalidate(savedApp.AccountID)
	return toAPIApplication(savedApp), toAPIVerification(savedVerif), nil
}

// RejectApplication atomically marks a pending verification application as rejected.
func (s *Store) RejectApplication(ctx context.Context, applicationID string, in api.ReviewDecisionInput) (api.Application, error) {
	db, err := s.database()
	if err != nil {
		return api.Application{}, err
	}
	nowMillis := s.now().UnixMilli()
	appCol := db.Collection("official-verification-applications")
	var savedApp applicationDoc
	err = appCol.FindOneAndUpdate(
		ctx,
		bson.M{"applicationId": applicationID, "status": api.StatusPending},
		bson.M{"$set": bson.M{
			"status":            api.StatusRejected,
			"reviewNote":        strings.TrimSpace(in.ReviewNote),
			"reviewerAccountId": in.ReviewerAccountID,
			"reviewedAt":        nowMillis,
		}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&savedApp)
	if errors.Is(err, mongo.ErrNoDocuments) {
		existsErr := appCol.FindOne(
			ctx,
			bson.M{"applicationId": applicationID},
			options.FindOne().SetProjection(bson.M{"_id": 1}),
		).Err()
		if errors.Is(existsErr, mongo.ErrNoDocuments) {
			return api.Application{}, api.ErrNotFound
		}
		if existsErr != nil {
			return api.Application{}, existsErr
		}
		return api.Application{}, api.ErrApplicationNotPending
	}
	if err != nil {
		return api.Application{}, err
	}
	return toAPIApplication(savedApp), nil
}

// Grant directly creates or replaces a user's official verification badge and invalidates L1 cache.
func (s *Store) Grant(ctx context.Context, in api.GrantInput) (api.Verification, error) {
	if in.AccountID == "" || !api.ValidTier(in.Tier) {
		return api.Verification{}, api.ErrInvalidTier
	}
	title := strings.TrimSpace(in.Title)
	category := strings.TrimSpace(in.Category)
	if title == "" || utf8.RuneCountInString(title) > 100 || utf8.RuneCountInString(category) > 64 {
		return api.Verification{}, api.ErrInvalidInput
	}
	db, err := s.database()
	if err != nil {
		return api.Verification{}, err
	}
	nowMillis := s.now().UnixMilli()
	setDoc := bson.M{
		"accountId": in.AccountID,
		"uid":       in.UID,
		"tier":      in.Tier,
		"title":     title,
		"category":  category,
		"grantedBy": in.GrantedBy,
		"grantedAt": nowMillis,
	}
	update := bson.M{"$set": setDoc}
	if in.ExpiresAt > 0 {
		setDoc["expiresAt"] = in.ExpiresAt
	} else {
		update["$unset"] = bson.M{"expiresAt": ""}
	}
	var saved verificationDoc
	err = db.Collection("official-verifications").FindOneAndUpdate(
		ctx,
		bson.M{"accountId": in.AccountID},
		update,
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&saved)
	if err != nil {
		return api.Verification{}, err
	}
	s.invalidate(in.AccountID)
	return toAPIVerification(saved), nil
}

// Revoke removes a user's active official verification badge and invalidates L1 cache.
func (s *Store) Revoke(ctx context.Context, accountID string) (bool, error) {
	db, err := s.database()
	if err != nil {
		return false, err
	}
	res, err := db.Collection("official-verifications").DeleteOne(ctx, bson.M{"accountId": accountID})
	if err != nil {
		return false, err
	}
	s.invalidate(accountID)
	return res.DeletedCount > 0, nil
}

// AnonymizeAccount removes any active badge, cancels pending applications,
// scrubs application evidence, and invalidates L1 cache on account anonymization.
func (s *Store) AnonymizeAccount(ctx context.Context, accountID string) error {
	if accountID == "" {
		return nil
	}
	db, err := s.database()
	if err != nil {
		return err
	}
	if _, err := db.Collection("official-verifications").DeleteOne(ctx, bson.M{"accountId": accountID}); err != nil {
		return err
	}
	nowMillis := s.now().UnixMilli()
	if _, err := db.Collection("official-verification-applications").UpdateMany(
		ctx,
		bson.M{"accountId": accountID, "status": api.StatusPending},
		bson.M{"$set": bson.M{"status": api.StatusRejected, "reviewedAt": nowMillis}},
	); err != nil {
		return err
	}
	if _, err := db.Collection("official-verification-applications").UpdateMany(
		ctx,
		bson.M{"accountId": accountID},
		bson.M{"$set": bson.M{"evidenceNote": "", "evidenceAssetKeys": []string{}}},
	); err != nil {
		return err
	}
	s.invalidate(accountID)
	return nil
}

type exportPayload struct {
	ActiveVerification *exportVerification `json:"activeVerification,omitempty"`
	Applications       []exportApplication `json:"applications"`
}

type exportVerification struct {
	Tier      string `json:"tier"`
	Title     string `json:"title"`
	Category  string `json:"category,omitempty"`
	GrantedAt string `json:"grantedAt"`
	ExpiresAt string `json:"expiresAt,omitempty"`
}

type exportApplication struct {
	ApplicationID     string   `json:"applicationId"`
	Tier              string   `json:"tier"`
	Title             string   `json:"title"`
	Category          string   `json:"category,omitempty"`
	EvidenceNote      string   `json:"evidenceNote"`
	EvidenceAssetKeys []string `json:"evidenceAssetKeys,omitempty"`
	Status            string   `json:"status"`
	ReviewNote        string   `json:"reviewNote,omitempty"`
	CreatedAt         string   `json:"createdAt"`
	ReviewedAt        string   `json:"reviewedAt,omitempty"`
}

func formatExportMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

// ExportAccountData serializes the user's official verification status and application history.
func (s *Store) ExportAccountData(ctx context.Context, accountID string) ([]byte, error) {
	active, apps, err := s.GetMe(ctx, accountID)
	if err != nil {
		return nil, err
	}
	payload := exportPayload{
		Applications: make([]exportApplication, 0, len(apps)),
	}
	if active != nil {
		payload.ActiveVerification = &exportVerification{
			Tier:      active.Tier,
			Title:     active.Title,
			Category:  active.Category,
			GrantedAt: formatExportMillis(active.GrantedAt),
			ExpiresAt: formatExportMillis(active.ExpiresAt),
		}
	}
	for _, a := range apps {
		payload.Applications = append(payload.Applications, exportApplication{
			ApplicationID:     a.ApplicationID,
			Tier:              a.Tier,
			Title:             a.Title,
			Category:          a.Category,
			EvidenceNote:      a.EvidenceNote,
			EvidenceAssetKeys: a.EvidenceAssetKeys,
			Status:            a.Status,
			ReviewNote:        a.ReviewNote,
			CreatedAt:         formatExportMillis(a.CreatedAt),
			ReviewedAt:        formatExportMillis(a.ReviewedAt),
		})
	}
	return json.MarshalIndent(payload, "", "  ")
}
