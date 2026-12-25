package store

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/badges/api"
)

const (
	badgeCacheNamespace  = "badges-summary"
	badgeCacheMaxEntries = 8192
	badgeCacheDefaultTTL = 60 * time.Second
)

var errDatabaseUnavailable = errors.New("badges database unavailable")

type verificationDoc struct {
	AccountID string `store:"accountId"`
	UID       int64  `store:"uid"`
	Tier      string `store:"tier"`
	Title     string `store:"title"`
	Category  string `store:"category"`
	GrantedBy string `store:"grantedBy"`
	GrantedAt int64  `store:"grantedAt"`
	ExpiresAt int64  `store:"expiresAt,omitempty"`
}

type applicationDoc struct {
	ApplicationID     string   `store:"applicationId"`
	AccountID         string   `store:"accountId"`
	UID               int64    `store:"uid"`
	Tier              string   `store:"tier"`
	Title             string   `store:"title"`
	Category          string   `store:"category"`
	EvidenceNote      string   `store:"evidenceNote"`
	EvidenceAssetKeys []string `store:"evidenceAssetKeys"`
	Status            string   `store:"status"`
	ReviewNote        string   `store:"reviewNote,omitempty"`
	ReviewerAccountID string   `store:"reviewerAccountId,omitempty"`
	CreatedAt         int64    `store:"createdAt"`
	ReviewedAt        int64    `store:"reviewedAt,omitempty"`
}

type cachedBadge struct {
	Found     bool
	Badge     api.OfficialBadge
	ExpiresAt int64
}

// Store implements api.Store and api.BadgeReader with optional L1 caching.
type Store struct {
	ds    datastore.Store
	cache hotcache.Namespace
	clock clock.Source
}

// New builds a badges store backed by datastore.Store and an optional hotcache namespace.
func New(ds datastore.Store, cache hotcache.Factory, clk clock.Source) (*Store, error) {
	s := &Store{
		ds:    ds,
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

func (s *Store) withinTx(ctx context.Context, fn func(context.Context) error) error {
	if s.ds != nil {
		return s.ds.WithinTx(ctx, fn)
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
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	var docs []verificationDoc
	if err := ds.Collection("official-verifications").Find(ctx, datastore.In("accountId", misses), datastore.FindOptions{}, &docs); err != nil {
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

	ds, err := s.store()
	if err != nil {
		return api.Application{}, err
	}
	col := ds.Collection("official-verification-applications")

	existingErr := col.FindOne(
		ctx,
		datastore.And(datastore.Eq("accountId", in.AccountID), datastore.Eq("status", api.StatusPending)),
		datastore.FindOneOptions{Projection: []string{"_id"}},
		nil,
	)
	if existingErr == nil {
		return api.Application{}, api.ErrPendingApplicationExists
	}
	if !errors.Is(existingErr, datastore.ErrNotFound) {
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
	if err := col.InsertOne(ctx, doc); err != nil {
		if errors.Is(err, datastore.ErrDuplicateKey) {
			return api.Application{}, api.ErrPendingApplicationExists
		}
		return api.Application{}, err
	}
	return toAPIApplication(doc), nil
}

// GetMe loads the caller's active (unexpired) official verification badge and application history.
func (s *Store) GetMe(ctx context.Context, accountID string) (*api.Verification, []api.Application, error) {
	ds, err := s.store()
	if err != nil {
		return nil, nil, err
	}
	nowMillis := s.now().UnixMilli()

	var active *api.Verification
	var vdoc verificationDoc
	err = ds.Collection("official-verifications").FindOne(ctx, datastore.Eq("accountId", accountID), datastore.FindOneOptions{}, &vdoc)
	if err != nil && !errors.Is(err, datastore.ErrNotFound) {
		return nil, nil, err
	}
	if err == nil && !isExpired(vdoc.ExpiresAt, nowMillis) {
		v := toAPIVerification(vdoc)
		active = &v
	}

	var docs []applicationDoc
	if err := ds.Collection("official-verification-applications").Find(
		ctx,
		datastore.Eq("accountId", accountID),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("createdAt")}},
		&docs,
	); err != nil {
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
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	clauses := make([]datastore.Filter, 0, 4)
	if q.Status != "" {
		clauses = append(clauses, datastore.Eq("status", q.Status))
	}
	if q.Tier != "" {
		clauses = append(clauses, datastore.Eq("tier", q.Tier))
	}
	if q.UID > 0 {
		clauses = append(clauses, datastore.Eq("uid", q.UID))
	}
	if kw := strings.TrimSpace(q.Query); kw != "" {
		orClauses := []datastore.Filter{
			datastore.Contains("title", kw, true),
			datastore.Contains("category", kw, true),
			datastore.Contains("evidenceNote", kw, true),
		}
		if uidVal, parseErr := strconv.ParseInt(kw, 10, 64); parseErr == nil && uidVal > 0 {
			orClauses = append(orClauses, datastore.Eq("uid", uidVal))
		}
		clauses = append(clauses, datastore.Or(orClauses...))
	}
	filter := datastore.And(clauses...)
	col := ds.Collection("official-verification-applications")
	total, err := col.Count(ctx, filter)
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
	var docs []applicationDoc
	if err := col.Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Asc("createdAt"), datastore.Asc("applicationId")},
			Skip:  skip,
			Limit: int64(pageSize),
		},
		&docs,
	); err != nil {
		return nil, 0, err
	}
	out := make([]api.Application, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIApplication(d))
	}
	return out, total, nil
}

// ListVerifications paginates currently active (unexpired) official verification badge holders.
func (s *Store) ListVerifications(ctx context.Context, q api.ListVerificationsQuery) ([]api.Verification, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	nowMillis := s.now().UnixMilli()
	clauses := []datastore.Filter{
		datastore.Or(
			datastore.Eq("expiresAt", nil),
			datastore.Eq("expiresAt", int64(0)),
			datastore.Gt("expiresAt", nowMillis),
		),
	}
	if q.Tier != "" {
		clauses = append(clauses, datastore.Eq("tier", q.Tier))
	}
	if q.UID > 0 {
		clauses = append(clauses, datastore.Eq("uid", q.UID))
	}
	if kw := strings.TrimSpace(q.Query); kw != "" {
		orClauses := []datastore.Filter{
			datastore.Contains("title", kw, true),
			datastore.Contains("category", kw, true),
		}
		if uidVal, parseErr := strconv.ParseInt(kw, 10, 64); parseErr == nil && uidVal > 0 {
			orClauses = append(orClauses, datastore.Eq("uid", uidVal))
		}
		clauses = append(clauses, datastore.Or(orClauses...))
	}
	filter := datastore.And(clauses...)
	col := ds.Collection("official-verifications")
	total, err := col.Count(ctx, filter)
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
	var docs []verificationDoc
	if err := col.Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("grantedAt"), datastore.Asc("uid")},
			Skip:  skip,
			Limit: int64(pageSize),
		},
		&docs,
	); err != nil {
		return nil, 0, err
	}
	out := make([]api.Verification, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIVerification(d))
	}
	return out, total, nil
}

// ApproveApplication atomically marks a pending application approved, grants/updates
// the user's official verification badge inside a transaction, and invalidates L1 cache.
func (s *Store) ApproveApplication(ctx context.Context, applicationID string, in api.ReviewDecisionInput) (api.Application, api.Verification, error) {
	ds, err := s.store()
	if err != nil {
		return api.Application{}, api.Verification{}, err
	}
	nowMillis := s.now().UnixMilli()
	var (
		savedApp   applicationDoc
		savedVerif verificationDoc
	)

	err = s.withinTx(ctx, func(txCtx context.Context) error {
		appCol := ds.Collection("official-verification-applications")
		updateErr := appCol.FindOneAndUpdate(
			txCtx,
			datastore.And(datastore.Eq("applicationId", applicationID), datastore.Eq("status", api.StatusPending)),
			datastore.NewMutation().
				Set("status", api.StatusApproved).
				Set("reviewNote", strings.TrimSpace(in.ReviewNote)).
				Set("reviewerAccountId", in.ReviewerAccountID).
				Set("reviewedAt", nowMillis),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&savedApp,
		)
		if errors.Is(updateErr, datastore.ErrNotFound) {
			existsErr := appCol.FindOne(
				txCtx,
				datastore.Eq("applicationId", applicationID),
				datastore.FindOneOptions{Projection: []string{"_id"}},
				nil,
			)
			if errors.Is(existsErr, datastore.ErrNotFound) {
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

		mut := datastore.NewMutation().
			Set("accountId", savedApp.AccountID).
			Set("uid", savedApp.UID).
			Set("tier", savedApp.Tier).
			Set("title", savedApp.Title).
			Set("category", savedApp.Category).
			Set("grantedBy", in.ReviewerAccountID).
			Set("grantedAt", nowMillis)
		if in.ExpiresAt > 0 {
			mut = mut.Set("expiresAt", in.ExpiresAt)
		} else {
			mut = mut.Unset("expiresAt")
		}
		return ds.Collection("official-verifications").FindOneAndUpdate(
			txCtx,
			datastore.Eq("accountId", savedApp.AccountID),
			mut,
			datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
			&savedVerif,
		)
	})
	if err != nil {
		return api.Application{}, api.Verification{}, err
	}
	s.invalidate(savedApp.AccountID)
	return toAPIApplication(savedApp), toAPIVerification(savedVerif), nil
}

// RejectApplication atomically marks a pending verification application as rejected.
func (s *Store) RejectApplication(ctx context.Context, applicationID string, in api.ReviewDecisionInput) (api.Application, error) {
	ds, err := s.store()
	if err != nil {
		return api.Application{}, err
	}
	nowMillis := s.now().UnixMilli()
	appCol := ds.Collection("official-verification-applications")
	var savedApp applicationDoc
	err = appCol.FindOneAndUpdate(
		ctx,
		datastore.And(datastore.Eq("applicationId", applicationID), datastore.Eq("status", api.StatusPending)),
		datastore.NewMutation().
			Set("status", api.StatusRejected).
			Set("reviewNote", strings.TrimSpace(in.ReviewNote)).
			Set("reviewerAccountId", in.ReviewerAccountID).
			Set("reviewedAt", nowMillis),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&savedApp,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		existsErr := appCol.FindOne(
			ctx,
			datastore.Eq("applicationId", applicationID),
			datastore.FindOneOptions{Projection: []string{"_id"}},
			nil,
		)
		if errors.Is(existsErr, datastore.ErrNotFound) {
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
	ds, err := s.store()
	if err != nil {
		return api.Verification{}, err
	}
	nowMillis := s.now().UnixMilli()
	mut := datastore.NewMutation().
		Set("accountId", in.AccountID).
		Set("uid", in.UID).
		Set("tier", in.Tier).
		Set("title", title).
		Set("category", category).
		Set("grantedBy", in.GrantedBy).
		Set("grantedAt", nowMillis)
	if in.ExpiresAt > 0 {
		mut = mut.Set("expiresAt", in.ExpiresAt)
	} else {
		mut = mut.Unset("expiresAt")
	}
	var saved verificationDoc
	err = ds.Collection("official-verifications").FindOneAndUpdate(
		ctx,
		datastore.Eq("accountId", in.AccountID),
		mut,
		datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
		&saved,
	)
	if err != nil {
		return api.Verification{}, err
	}
	s.invalidate(in.AccountID)
	return toAPIVerification(saved), nil
}

// Revoke removes a user's active official verification badge and invalidates L1 cache.
func (s *Store) Revoke(ctx context.Context, accountID string) (bool, error) {
	ds, err := s.store()
	if err != nil {
		return false, err
	}
	deleted, err := ds.Collection("official-verifications").DeleteOne(ctx, datastore.Eq("accountId", accountID))
	if err != nil {
		return false, err
	}
	s.invalidate(accountID)
	return deleted > 0, nil
}

// AnonymizeAccount removes any active badge, cancels pending applications,
// scrubs application evidence, and invalidates L1 cache on account anonymization.
func (s *Store) AnonymizeAccount(ctx context.Context, accountID string) error {
	if accountID == "" {
		return nil
	}
	ds, err := s.store()
	if err != nil {
		return err
	}
	if _, err := ds.Collection("official-verifications").DeleteOne(ctx, datastore.Eq("accountId", accountID)); err != nil {
		return err
	}
	nowMillis := s.now().UnixMilli()
	if _, err := ds.Collection("official-verification-applications").UpdateMany(
		ctx,
		datastore.And(datastore.Eq("accountId", accountID), datastore.Eq("status", api.StatusPending)),
		datastore.NewMutation().Set("status", api.StatusRejected).Set("reviewedAt", nowMillis),
	); err != nil {
		return err
	}
	if _, err := ds.Collection("official-verification-applications").UpdateMany(
		ctx,
		datastore.Eq("accountId", accountID),
		datastore.NewMutation().Set("evidenceNote", "").Set("evidenceAssetKeys", []string{}),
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
