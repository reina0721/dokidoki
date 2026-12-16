package store

import (
	"context"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/credentials"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/identifier"
)

const (
	sessionCacheTTL        = 15 * time.Second
	lastSeenThrottleMillis = int64(5 * time.Minute / time.Millisecond)
)

type sessionDoc struct {
	SessionID         string    `store:"sessionId"`
	FamilyID          string    `store:"familyId,omitempty"`
	AccountID         string    `store:"accountId"`
	UID               int64     `store:"uid"`
	SessionKind       string    `store:"sessionKind,omitempty"`
	TokenHash         string    `store:"tokenHash"`
	UserAgent         string    `store:"userAgent,omitempty"`
	MaskedIP          string    `store:"maskedIp,omitempty"`
	IPHash            string    `store:"ipHash,omitempty"`
	GeoCountry        string    `store:"geoCountry,omitempty"`
	GeoRegion         string    `store:"geoRegion,omitempty"`
	GeoCity           string    `store:"geoCity,omitempty"`
	DeviceFingerprint string    `store:"deviceFingerprint,omitempty"`
	Trusted           bool      `store:"trusted,omitempty"`
	TrustedAt         *int64    `store:"trustedAt,omitempty"`
	CreatedAt         int64     `store:"createdAt"`
	LastSeenAt        int64     `store:"lastSeenAt"`
	ExpiresAt         int64     `store:"expiresAt"`
	ExpiresAtDate     time.Time `store:"expiresAtDate,omitempty"`
	RevokedAt         *int64    `store:"revokedAt,omitempty"`
}

type cachedSession struct {
	found     bool
	principal access.Principal
	expiresAt int64
}

func (s *Store) sessions() datastore.Collection {
	return s.store.Collection("user_sessions")
}

// CreateSession stores a hashed multi-device session row and returns its UUIDv7 sessionId.
func (s *Store) CreateSession(ctx context.Context, accountID string, uid int64, rawToken, userAgent string, now, expiresAt int64) (string, error) {
	return s.CreateSessionWithMeta(ctx, accountID, uid, rawToken, api.SessionMeta{UserAgent: userAgent}, now, expiresAt)
}

// CreateSessionWithMeta stores a hashed multi-device session row with masked IP, offline GeoIP,
// and device fingerprint metadata, returning its UUIDv7 sessionId.
func (s *Store) CreateSessionWithMeta(ctx context.Context, accountID string, uid int64, rawToken string, meta api.SessionMeta, now, expiresAt int64) (string, error) {
	sessionID, err := identifier.NewAccountID()
	if err != nil {
		return "", err
	}
	doc := sessionDoc{
		SessionID:         sessionID,
		AccountID:         accountID,
		UID:               uid,
		SessionKind:       meta.SessionKind,
		TokenHash:         credentials.HashSessionToken(rawToken),
		UserAgent:         meta.UserAgent,
		MaskedIP:          meta.MaskedIP,
		IPHash:            meta.IPHash,
		GeoCountry:        meta.GeoCountry,
		GeoRegion:         meta.GeoRegion,
		GeoCity:           meta.GeoCity,
		DeviceFingerprint: meta.DeviceFingerprint,
		CreatedAt:         now,
		LastSeenAt:        now,
		ExpiresAt:         expiresAt,
		ExpiresAtDate:     time.UnixMilli(expiresAt).UTC(),
	}
	if err := s.sessions().InsertOne(ctx, doc); err != nil {
		return "", err
	}
	return sessionID, nil
}

// ResolveSession verifies a raw opaque session token using bounded short-TTL L1 caching
// (15s) when hotcache is wired, while still checking expiry and ban/mute state on every hit.
func (s *Store) ResolveSession(ctx context.Context, rawToken string) (access.Principal, bool, error) {
	if rawToken == "" {
		return access.Principal{}, false, nil
	}
	tokenHash := credentials.HashSessionToken(rawToken)
	now := s.nowMillis()
	if s.sessionCache == nil {
		p, _, found, err := s.loadSessionPrimary(ctx, tokenHash, now, false)
		return p, found, err
	}
	snap, err := hotcache.GetOrLoadWithTTL(ctx, s.sessionCache, tokenHash, func(loadCtx context.Context) (cachedSession, time.Duration, error) {
		p, exp, found, err := s.loadSessionPrimary(loadCtx, tokenHash, s.nowMillis(), false)
		if err != nil {
			return cachedSession{}, -1, err
		}
		if !found {
			return cachedSession{found: false}, -1, nil
		}
		ttl := sessionCacheTTL
		if rem := time.Duration(exp-s.nowMillis()) * time.Millisecond; rem < ttl {
			ttl = rem
		}
		if ttl <= 0 {
			return cachedSession{found: false}, -1, nil
		}
		return cachedSession{found: true, principal: p, expiresAt: exp}, ttl, nil
	})
	if err != nil {
		return access.Principal{}, false, err
	}
	if !snap.found || snap.expiresAt <= now {
		return access.Principal{}, false, nil
	}
	return snap.principal, true, nil
}

// ResolveSessionDirect verifies a raw opaque step-up session token directly against primary
// storage, bypassing L1 cache and accepting only elevated step-up sessions (explicitly wired
// to sessionguard RequireBearerOnly).
func (s *Store) ResolveSessionDirect(ctx context.Context, rawToken string) (access.Principal, bool, error) {
	if rawToken == "" {
		return access.Principal{}, false, nil
	}
	tokenHash := credentials.HashSessionToken(rawToken)
	p, _, found, err := s.loadSessionPrimary(ctx, tokenHash, s.nowMillis(), true)
	return p, found, err
}

func (s *Store) loadSessionPrimary(ctx context.Context, tokenHash string, now int64, requireElevated bool) (access.Principal, int64, bool, error) {
	var doc sessionDoc
	err := s.sessions().FindOne(
		ctx,
		datastore.And(
			datastore.Eq("tokenHash", tokenHash),
			datastore.Eq("revokedAt", nil),
			datastore.Gt("expiresAt", now),
		),
		datastore.FindOneOptions{},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return access.Principal{}, 0, false, nil
	}
	if err != nil {
		return access.Principal{}, 0, false, err
	}
	if requireElevated && doc.SessionKind != api.SessionKindElevated {
		return access.Principal{}, 0, false, nil
	}

	acct, found, err := s.LookupAccessState(ctx, doc.AccountID)
	if err != nil || !found {
		return access.Principal{}, 0, false, err
	}
	if acct.UID <= 0 {
		acct.UID = doc.UID
	}

	// Throttled best-effort lastSeenAt touch (at most once per 5 minutes per session).
	if now-doc.LastSeenAt >= lastSeenThrottleMillis {
		_, _ = s.sessions().UpdateOne(
			ctx,
			datastore.And(datastore.Eq("sessionId", doc.SessionID), datastore.Eq("revokedAt", nil)),
			datastore.NewMutation().Set("lastSeenAt", now),
			false,
		) // best-effort activity timestamp does not affect authentication validity
	}

	return access.Principal{
		AccountID:      doc.AccountID,
		UID:            acct.UID,
		SessionID:      doc.SessionID,
		MutedUntil:     acct.MutedUntil,
		BannedUntil:    acct.BannedUntil,
		LifecycleState: acct.LifecycleState,
	}, doc.ExpiresAt, true, nil
}

// LookupAccessState reads the complete restriction and lifecycle projection in one primary read.
func (s *Store) LookupAccessState(ctx context.Context, accountID string) (api.AccountAccessState, bool, error) {
	if accountID == "" {
		return api.AccountAccessState{}, false, nil
	}
	var acct struct {
		UID              *int64 `store:"uid"`
		RestrictionState string `store:"restrictionState"`
		MutedUntil       *int64 `store:"mutedUntil"`
		BannedUntil      *int64 `store:"bannedUntil"`
		LifecycleState   string `store:"lifecycleState"`
	}
	acctErr := s.accounts().FindOne(
		ctx,
		datastore.Eq("UUID", accountID),
		datastore.FindOneOptions{Projection: []string{"uid", "restrictionState", "mutedUntil", "bannedUntil", "lifecycleState"}},
		&acct,
	)
	if errors.Is(acctErr, datastore.ErrNotFound) {
		return api.AccountAccessState{}, false, nil
	}
	if acctErr != nil {
		return api.AccountAccessState{}, false, acctErr
	}
	state := api.AccountAccessState{
		MutedUntil:     acct.MutedUntil,
		BannedUntil:    acct.BannedUntil,
		LifecycleState: acct.LifecycleState,
	}
	if acct.UID != nil {
		state.UID = *acct.UID
	}
	// Legacy permanent restrictions can omit the corresponding deadline.
	if acct.RestrictionState == "muted" && state.MutedUntil == nil {
		state.MutedUntil = new(int64)
	}
	if acct.RestrictionState == "banned" && state.BannedUntil == nil {
		state.BannedUntil = new(int64)
	}
	return state, true, nil
}

// ListActiveSessions lists all non-revoked, non-expired interactive device sessions for accountID (newest first),
// excluding short-lived elevated step-up Bearer tokens.
func (s *Store) ListActiveSessions(ctx context.Context, accountID string, now int64) ([]api.SessionInfo, error) {
	if accountID == "" {
		return []api.SessionInfo{}, nil
	}
	var rows []sessionDoc
	if err := s.sessions().Find(
		ctx,
		datastore.And(
			datastore.Eq("accountId", accountID),
			datastore.Eq("revokedAt", nil),
			datastore.Gt("expiresAt", now),
			datastore.Ne("sessionKind", api.SessionKindElevated),
		),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("lastSeenAt"), datastore.Desc("createdAt")},
			Limit: 100,
		},
		&rows,
	); err != nil {
		return nil, err
	}
	out := make([]api.SessionInfo, 0, len(rows))
	for _, doc := range rows {
		if doc.SessionKind == api.SessionKindElevated {
			continue
		}
		out = append(out, api.SessionInfo{
			SessionID:         doc.SessionID,
			UserAgent:         doc.UserAgent,
			MaskedIP:          doc.MaskedIP,
			GeoCountry:        doc.GeoCountry,
			GeoRegion:         doc.GeoRegion,
			GeoCity:           doc.GeoCity,
			DeviceFingerprint: doc.DeviceFingerprint,
			Trusted:           doc.Trusted,
			TrustedAt:         doc.TrustedAt,
			CreatedAt:         doc.CreatedAt,
			LastSeenAt:        doc.LastSeenAt,
			ExpiresAt:         doc.ExpiresAt,
		})
	}
	return out, nil
}

// ListRecentSessionSignals returns prior interactive login device and GeoIP signals for anomaly detection.
func (s *Store) ListRecentSessionSignals(ctx context.Context, accountID string, limit int) ([]api.SessionSignal, error) {
	if accountID == "" {
		return nil, nil
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	var rows []sessionDoc
	if err := s.sessions().Find(
		ctx,
		datastore.And(
			datastore.Eq("accountId", accountID),
			datastore.Ne("sessionKind", api.SessionKindElevated),
		),
		datastore.FindOptions{
			Projection: []string{"deviceFingerprint", "geoCountry", "geoRegion", "trusted", "sessionKind"},
			Sort:       []datastore.SortField{datastore.Desc("createdAt")},
			Limit:      int64(limit),
		},
		&rows,
	); err != nil {
		return nil, err
	}
	out := make([]api.SessionSignal, 0, len(rows))
	for _, row := range rows {
		if row.SessionKind == api.SessionKindElevated {
			continue
		}
		out = append(out, api.SessionSignal{
			DeviceFingerprint: row.DeviceFingerprint,
			GeoCountry:        row.GeoCountry,
			GeoRegion:         row.GeoRegion,
			Trusted:           row.Trusted,
		})
	}
	return out, nil
}

// SetSessionTrusted marks or unmarks an active owned interactive device session as trusted.
func (s *Store) SetSessionTrusted(ctx context.Context, accountID, sessionID string, trusted bool, now int64) (bool, error) {
	if accountID == "" || sessionID == "" {
		return false, nil
	}
	var mut datastore.Mutation
	if trusted {
		mut = datastore.NewMutation().Set("trusted", true).Set("trustedAt", now)
	} else {
		mut = datastore.NewMutation().Set("trusted", false).Unset("trustedAt")
	}
	res, err := s.sessions().UpdateOne(
		ctx,
		datastore.And(
			datastore.Eq("accountId", accountID),
			datastore.Eq("sessionId", sessionID),
			datastore.Eq("revokedAt", nil),
			datastore.Gt("expiresAt", now),
			datastore.Ne("sessionKind", api.SessionKindElevated),
		),
		mut,
		false,
	)
	if err != nil {
		return false, err
	}
	return res.Matched == 1, nil
}

// RevokeSession marks one device session revoked, revokes any bound refresh token family,
// and invalidates its L1 cache entry.
func (s *Store) RevokeSession(ctx context.Context, sessionID string, now int64) error {
	if sessionID == "" {
		return nil
	}
	var prev sessionDoc
	err := s.sessions().FindOneAndUpdate(
		ctx,
		datastore.And(datastore.Eq("sessionId", sessionID), datastore.Eq("revokedAt", nil)),
		datastore.NewMutation().Set("revokedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: false, Projection: []string{"tokenHash", "familyId"}},
		&prev,
	)
	if err != nil && !errors.Is(err, datastore.ErrNotFound) {
		return err
	}
	if s.sessionCache != nil && prev.TokenHash != "" {
		s.sessionCache.Delete(prev.TokenHash)
	}
	return s.revokeRefreshTokensForSession(ctx, "", sessionID, prev.FamilyID, now)
}

// RevokeOwnedSession revokes a specific session belonging to accountID, revokes any bound
// refresh token family, and reports whether it matched.
func (s *Store) RevokeOwnedSession(ctx context.Context, accountID, sessionID string, now int64) (bool, error) {
	if accountID == "" || sessionID == "" {
		return false, nil
	}
	var prev sessionDoc
	err := s.sessions().FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("accountId", accountID),
			datastore.Eq("sessionId", sessionID),
			datastore.Eq("revokedAt", nil),
		),
		datastore.NewMutation().Set("revokedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: false, Projection: []string{"tokenHash", "familyId"}},
		&prev,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if s.sessionCache != nil && prev.TokenHash != "" {
		s.sessionCache.Delete(prev.TokenHash)
	}
	if err := s.revokeRefreshTokensForSession(ctx, accountID, sessionID, prev.FamilyID, now); err != nil {
		return false, err
	}
	return true, nil
}

// RevokeAllSessions revokes every active session and refresh token family for accountID
// except optional exceptSessionID, and immediately invalidates all affected session cache entries.
func (s *Store) RevokeAllSessions(ctx context.Context, accountID, exceptSessionID string, now int64) error {
	if accountID == "" {
		return nil
	}
	conds := []datastore.Filter{
		datastore.Eq("accountId", accountID),
		datastore.Eq("revokedAt", nil),
	}
	if exceptSessionID != "" {
		conds = append(conds, datastore.Ne("sessionId", exceptSessionID))
	}
	filter := datastore.And(conds...)
	var hashes []string
	var purgeAll bool
	if s.sessionCache != nil {
		hashes, purgeAll = s.collectTokenHashes(ctx, filter)
	}
	if _, err := s.sessions().UpdateMany(ctx, filter, datastore.NewMutation().Set("revokedAt", now)); err != nil {
		return err
	}
	if err := s.RevokeAllRefreshTokens(ctx, accountID, exceptSessionID, now); err != nil {
		return err
	}
	if s.sessionCache != nil {
		if purgeAll {
			s.sessionCache.Purge()
		} else {
			for _, h := range hashes {
				s.sessionCache.Delete(h)
			}
		}
	}
	return nil
}

func (s *Store) invalidateAccountSessions(ctx context.Context, accountID string) {
	if s.sessionCache == nil || accountID == "" {
		return
	}
	hashes, purgeAll := s.collectTokenHashes(ctx, datastore.And(datastore.Eq("accountId", accountID), datastore.Eq("revokedAt", nil)))
	if purgeAll {
		s.sessionCache.Purge()
		return
	}
	for _, h := range hashes {
		s.sessionCache.Delete(h)
	}
}

func (s *Store) collectTokenHashes(ctx context.Context, filter datastore.Filter) ([]string, bool) {
	const maxExact = 64
	var rows []struct {
		TokenHash string `store:"tokenHash"`
	}
	err := s.sessions().Find(
		ctx,
		filter,
		datastore.FindOptions{
			Projection: []string{"tokenHash"},
			Limit:      maxExact + 1,
		},
		&rows,
	)
	if err != nil {
		return nil, true
	}
	if len(rows) > maxExact {
		return nil, true
	}
	hashes := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.TokenHash != "" {
			hashes = append(hashes, row.TokenHash)
		}
	}
	return hashes, false
}
