package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/credentials"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/identifier"
)

var _ api.RefreshTokenStore = (*Store)(nil)

type refreshTokenDoc struct {
	FamilyID          string    `store:"familyId"`
	SessionID         string    `store:"sessionId"`
	AccountID         string    `store:"accountId"`
	UID               int64     `store:"uid"`
	TokenHash         string    `store:"tokenHash"`
	ConsumedAt        *int64    `store:"consumedAt,omitempty"`
	RevokedAt         *int64    `store:"revokedAt,omitempty"`
	CreatedAt         int64     `store:"createdAt"`
	ExpiresAt         int64     `store:"expiresAt"`
	ExpiresAtDate     time.Time `store:"expiresAtDate,omitempty"`
	UserAgent         string    `store:"userAgent,omitempty"`
	DeviceFingerprint string    `store:"deviceFingerprint,omitempty"`
	MaskedIP          string    `store:"maskedIp,omitempty"`
}

func (s *Store) refreshTokens() datastore.Collection {
	return s.store.Collection("user_refresh_tokens")
}

func (s *Store) withinOrJoin(ctx context.Context, fn func(context.Context) error) error {
	if s.store == nil {
		return fn(ctx)
	}
	if _, active, err := transaction.HandleFrom(ctx, s.store.Owner()); err == nil && active {
		return fn(ctx)
	}
	return s.store.WithinTx(ctx, fn)
}

// CreateBearerSessionWithMeta persists a short-lived non-elevated Bearer access session in user_sessions
// paired with a 90-day rotating refresh token family in user_refresh_tokens inside one local transaction.
func (s *Store) CreateBearerSessionWithMeta(ctx context.Context, accountID string, uid int64, rawAccessToken, rawRefreshToken string, meta api.SessionMeta, now, accessExpiresAt, refreshExpiresAt int64) (string, string, error) {
	sessionID, err := identifier.NewAccountID()
	if err != nil {
		return "", "", err
	}
	familyID, err := identifier.NewAccountID()
	if err != nil {
		return "", "", err
	}
	// Normal interactive Bearer access tokens must NEVER carry SessionKindElevated so
	// DirectSessionResolver (RequireBearerOnly) continues to reject them.
	sess := sessionDoc{
		SessionID:         sessionID,
		FamilyID:          familyID,
		AccountID:         accountID,
		UID:               uid,
		SessionKind:       "",
		TokenHash:         credentials.HashSessionToken(rawAccessToken),
		UserAgent:         meta.UserAgent,
		MaskedIP:          meta.MaskedIP,
		IPHash:            meta.IPHash,
		GeoCountry:        meta.GeoCountry,
		GeoRegion:         meta.GeoRegion,
		GeoCity:           meta.GeoCity,
		DeviceFingerprint: meta.DeviceFingerprint,
		CreatedAt:         now,
		LastSeenAt:        now,
		ExpiresAt:         accessExpiresAt,
		ExpiresAtDate:     time.UnixMilli(accessExpiresAt).UTC(),
	}
	rt := refreshTokenDoc{
		FamilyID:          familyID,
		SessionID:         sessionID,
		AccountID:         accountID,
		UID:               uid,
		TokenHash:         credentials.HashSessionToken(rawRefreshToken),
		CreatedAt:         now,
		ExpiresAt:         refreshExpiresAt,
		ExpiresAtDate:     time.UnixMilli(refreshExpiresAt).UTC(),
		UserAgent:         meta.UserAgent,
		DeviceFingerprint: meta.DeviceFingerprint,
		MaskedIP:          meta.MaskedIP,
	}
	if err := s.withinOrJoin(ctx, func(txCtx context.Context) error {
		if err := s.sessions().InsertOne(txCtx, sess); err != nil {
			return err
		}
		return s.refreshTokens().InsertOne(txCtx, rt)
	}); err != nil {
		return "", "", err
	}
	return sessionID, familyID, nil
}

// RotateRefreshToken atomically consumes an active refresh token, mints/extends a 30-minute
// non-elevated access token and a 90-day replacement refresh token in the same family, and
// immediately revokes the entire session family if an already-consumed refresh token is replayed.
func (s *Store) RotateRefreshToken(ctx context.Context, rawRefreshToken, newRawAccessToken, newRawRefreshToken string, meta api.SessionMeta, now, accessExpiresAt, refreshExpiresAt int64) (api.RefreshRotationResult, error) {
	trimmed := strings.TrimSpace(rawRefreshToken)
	if trimmed == "" {
		return api.RefreshRotationResult{Status: api.RefreshInvalid}, nil
	}
	oldRefreshHash := credentials.HashSessionToken(trimmed)

	var rtDoc refreshTokenDoc
	err := s.refreshTokens().FindOne(ctx, datastore.Eq("tokenHash", oldRefreshHash), datastore.FindOneOptions{}, &rtDoc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.RefreshRotationResult{Status: api.RefreshInvalid}, nil
	}
	if err != nil {
		return api.RefreshRotationResult{}, err
	}

	// Token-family replay detection: re-presenting a consumed refresh token compromises the family.
	if rtDoc.ConsumedAt != nil {
		if err := s.revokeRefreshFamily(ctx, rtDoc.AccountID, rtDoc.FamilyID, rtDoc.SessionID, now); err != nil {
			return api.RefreshRotationResult{}, err
		}
		return api.RefreshRotationResult{
			Status:    api.RefreshReplayRevoked,
			AccountID: rtDoc.AccountID,
			UID:       rtDoc.UID,
			SessionID: rtDoc.SessionID,
			FamilyID:  rtDoc.FamilyID,
		}, nil
	}
	if rtDoc.RevokedAt != nil || rtDoc.ExpiresAt <= now {
		return api.RefreshRotationResult{Status: api.RefreshInvalid}, nil
	}

	record, acctErr := s.ByAccountID(ctx, rtDoc.AccountID)
	if api.IsMissing(acctErr) {
		_ = s.revokeRefreshFamily(ctx, rtDoc.AccountID, rtDoc.FamilyID, rtDoc.SessionID, now)
		return api.RefreshRotationResult{Status: api.RefreshInvalid}, nil
	}
	if acctErr != nil {
		return api.RefreshRotationResult{}, acctErr
	}
	if record.UUID == "" || record.UID == nil || record.IsAnonymized() {
		_ = s.revokeRefreshFamily(ctx, rtDoc.AccountID, rtDoc.FamilyID, rtDoc.SessionID, now)
		return api.RefreshRotationResult{Status: api.RefreshInvalid}, nil
	}
	if record.IsMemorialized() {
		_ = s.revokeRefreshFamily(ctx, record.UUID, rtDoc.FamilyID, rtDoc.SessionID, now)
		return api.RefreshRotationResult{
			Status:    api.RefreshAccountMemorialized,
			AccountID: record.UUID,
			UID:       *record.UID,
		}, nil
	}
	if record.IsBanned(now) {
		_ = s.revokeRefreshFamily(ctx, record.UUID, rtDoc.FamilyID, rtDoc.SessionID, now)
		return api.RefreshRotationResult{
			Status:      api.RefreshAccountBanned,
			AccountID:   record.UUID,
			UID:         *record.UID,
			BannedUntil: record.BannedUntil,
		}, nil
	}
	if record.IsDeactivating() {
		_ = s.revokeRefreshFamily(ctx, record.UUID, rtDoc.FamilyID, rtDoc.SessionID, now)
		return api.RefreshRotationResult{
			Status:              api.RefreshAccountDeactivating,
			AccountID:           record.UUID,
			UID:                 *record.UID,
			ScheduledDeletionAt: record.ScheduledDeletionAt,
		}, nil
	}

	var (
		out                   api.RefreshRotationResult
		oldAccessHash         string
		cacheInvalidateHashes []string
		cachePurgeAll         bool
	)
	txErr := s.withinOrJoin(ctx, func(txCtx context.Context) error {
		var claimed refreshTokenDoc
		casErr := s.refreshTokens().FindOneAndUpdate(
			txCtx,
			datastore.And(
				datastore.Eq("tokenHash", oldRefreshHash),
				datastore.Eq("consumedAt", nil),
				datastore.Eq("revokedAt", nil),
				datastore.Gt("expiresAt", now),
			),
			datastore.NewMutation().Set("consumedAt", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: false},
			&claimed,
		)
		if errors.Is(casErr, datastore.ErrNotFound) {
			var raced refreshTokenDoc
			if rErr := s.refreshTokens().FindOne(txCtx, datastore.Eq("tokenHash", oldRefreshHash), datastore.FindOneOptions{}, &raced); rErr == nil && raced.ConsumedAt != nil {
				hashes, purge, revErr := s.revokeRefreshFamilyTx(txCtx, raced.AccountID, raced.FamilyID, raced.SessionID, now)
				if revErr != nil {
					return revErr
				}
				cacheInvalidateHashes, cachePurgeAll = hashes, purge
				out = api.RefreshRotationResult{
					Status:    api.RefreshReplayRevoked,
					AccountID: raced.AccountID,
					UID:       raced.UID,
					SessionID: raced.SessionID,
					FamilyID:  raced.FamilyID,
				}
				return nil
			}
			out = api.RefreshRotationResult{Status: api.RefreshInvalid}
			return nil
		}
		if casErr != nil {
			return casErr
		}

		var sess sessionDoc
		sErr := s.sessions().FindOne(txCtx, datastore.Eq("sessionId", claimed.SessionID), datastore.FindOneOptions{}, &sess)
		if sErr != nil && !errors.Is(sErr, datastore.ErrNotFound) {
			return sErr
		}
		if sErr == nil && sess.RevokedAt != nil {
			hashes, purge, revErr := s.revokeRefreshFamilyTx(txCtx, record.UUID, claimed.FamilyID, claimed.SessionID, now)
			if revErr != nil {
				return revErr
			}
			cacheInvalidateHashes, cachePurgeAll = hashes, purge
			out = api.RefreshRotationResult{Status: api.RefreshInvalid}
			return nil
		}

		ua := meta.UserAgent
		if ua == "" {
			ua = claimed.UserAgent
		}
		fp := meta.DeviceFingerprint
		if fp == "" {
			fp = claimed.DeviceFingerprint
		}
		mip := meta.MaskedIP
		if mip == "" {
			mip = claimed.MaskedIP
		}

		newAccessHash := credentials.HashSessionToken(newRawAccessToken)
		newRefreshHash := credentials.HashSessionToken(newRawRefreshToken)
		accessExpDate := time.UnixMilli(accessExpiresAt).UTC()

		if sErr == nil {
			oldAccessHash = sess.TokenHash
			mut := datastore.NewMutation().
				Set("tokenHash", newAccessHash).
				Set("familyId", claimed.FamilyID).
				Set("sessionKind", "").
				Set("lastSeenAt", now).
				Set("expiresAt", accessExpiresAt).
				Set("expiresAtDate", accessExpDate)
			if ua != "" {
				mut = mut.Set("userAgent", ua)
			}
			if mip != "" {
				mut = mut.Set("maskedIp", mip)
			}
			if meta.IPHash != "" {
				mut = mut.Set("ipHash", meta.IPHash)
			}
			if meta.GeoCountry != "" {
				mut = mut.Set("geoCountry", meta.GeoCountry)
			}
			if meta.GeoRegion != "" {
				mut = mut.Set("geoRegion", meta.GeoRegion)
			}
			if meta.GeoCity != "" {
				mut = mut.Set("geoCity", meta.GeoCity)
			}
			if fp != "" {
				mut = mut.Set("deviceFingerprint", fp)
			}
			uRes, uErr := s.sessions().UpdateOne(
				txCtx,
				datastore.And(datastore.Eq("sessionId", claimed.SessionID), datastore.Eq("revokedAt", nil)),
				mut,
				false,
			)
			if uErr != nil {
				return uErr
			}
			if uRes.Matched != 1 {
				out = api.RefreshRotationResult{Status: api.RefreshInvalid}
				return nil
			}
		} else {
			createdAt := claimed.CreatedAt
			if createdAt <= 0 {
				createdAt = now
			}
			if iErr := s.sessions().InsertOne(txCtx, sessionDoc{
				SessionID:         claimed.SessionID,
				FamilyID:          claimed.FamilyID,
				AccountID:         record.UUID,
				UID:               *record.UID,
				SessionKind:       "",
				TokenHash:         newAccessHash,
				UserAgent:         ua,
				MaskedIP:          mip,
				IPHash:            meta.IPHash,
				GeoCountry:        meta.GeoCountry,
				GeoRegion:         meta.GeoRegion,
				GeoCity:           meta.GeoCity,
				DeviceFingerprint: fp,
				CreatedAt:         createdAt,
				LastSeenAt:        now,
				ExpiresAt:         accessExpiresAt,
				ExpiresAtDate:     accessExpDate,
			}); iErr != nil {
				return iErr
			}
		}

		if iErr := s.refreshTokens().InsertOne(txCtx, refreshTokenDoc{
			FamilyID:          claimed.FamilyID,
			SessionID:         claimed.SessionID,
			AccountID:         record.UUID,
			UID:               *record.UID,
			TokenHash:         newRefreshHash,
			CreatedAt:         now,
			ExpiresAt:         refreshExpiresAt,
			ExpiresAtDate:     time.UnixMilli(refreshExpiresAt).UTC(),
			UserAgent:         ua,
			DeviceFingerprint: fp,
			MaskedIP:          mip,
		}); iErr != nil {
			return iErr
		}

		out = api.RefreshRotationResult{
			Status:           api.RefreshRotated,
			AccountID:        record.UUID,
			UID:              *record.UID,
			SessionID:        claimed.SessionID,
			FamilyID:         claimed.FamilyID,
			AccessToken:      newRawAccessToken,
			RefreshToken:     newRawRefreshToken,
			ExpiresAt:        accessExpiresAt,
			RefreshExpiresAt: refreshExpiresAt,
		}
		return nil
	})
	if txErr != nil {
		return api.RefreshRotationResult{}, txErr
	}

	if s.sessionCache != nil {
		if oldAccessHash != "" {
			s.sessionCache.Delete(oldAccessHash)
		}
		if cachePurgeAll {
			s.sessionCache.Purge()
		} else {
			for _, h := range cacheInvalidateHashes {
				s.sessionCache.Delete(h)
			}
		}
	}
	return out, nil
}

// RevokeRefreshToken revokes the refresh token family and associated user_sessions row matching rawRefreshToken
// for accountID (when accountID is non-empty, cross-account tokens are ignored).
func (s *Store) RevokeRefreshToken(ctx context.Context, accountID, rawRefreshToken string, now int64) error {
	trimmed := strings.TrimSpace(rawRefreshToken)
	if trimmed == "" {
		return nil
	}
	tokenHash := credentials.HashSessionToken(trimmed)
	var doc refreshTokenDoc
	err := s.refreshTokens().FindOne(ctx, datastore.Eq("tokenHash", tokenHash), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if accountID != "" && doc.AccountID != accountID {
		return nil
	}
	return s.revokeRefreshFamily(ctx, doc.AccountID, doc.FamilyID, doc.SessionID, now)
}

// RevokeAllRefreshTokens revokes all active refresh tokens for accountID except optional exceptSessionID.
func (s *Store) RevokeAllRefreshTokens(ctx context.Context, accountID, exceptSessionID string, now int64) error {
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
	_, err := s.refreshTokens().UpdateMany(ctx, datastore.And(conds...), datastore.NewMutation().Set("revokedAt", now))
	return err
}

func (s *Store) revokeRefreshTokensForSession(ctx context.Context, accountID, sessionID, familyID string, now int64) error {
	if sessionID == "" && familyID == "" {
		return nil
	}
	var match []datastore.Filter
	if sessionID != "" {
		match = append(match, datastore.Eq("sessionId", sessionID))
	}
	if familyID != "" {
		match = append(match, datastore.Eq("familyId", familyID))
	}
	var target datastore.Filter
	if len(match) == 1 {
		target = match[0]
	} else {
		target = datastore.Or(match...)
	}
	conds := []datastore.Filter{target, datastore.Eq("revokedAt", nil)}
	if accountID != "" {
		conds = append(conds, datastore.Eq("accountId", accountID))
	}
	_, err := s.refreshTokens().UpdateMany(ctx, datastore.And(conds...), datastore.NewMutation().Set("revokedAt", now))
	return err
}

func (s *Store) revokeRefreshFamily(ctx context.Context, accountID, familyID, sessionID string, now int64) error {
	var hashes []string
	var purgeAll bool
	err := s.withinOrJoin(ctx, func(txCtx context.Context) error {
		h, p, revErr := s.revokeRefreshFamilyTx(txCtx, accountID, familyID, sessionID, now)
		if revErr != nil {
			return revErr
		}
		hashes, purgeAll = h, p
		return nil
	})
	if err != nil {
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

func (s *Store) revokeRefreshFamilyTx(ctx context.Context, accountID, familyID, sessionID string, now int64) ([]string, bool, error) {
	if err := s.revokeRefreshTokensForSession(ctx, accountID, sessionID, familyID, now); err != nil {
		return nil, false, err
	}
	var match []datastore.Filter
	if familyID != "" {
		match = append(match, datastore.Eq("familyId", familyID))
	}
	if sessionID != "" {
		match = append(match, datastore.Eq("sessionId", sessionID))
	}
	if len(match) == 0 {
		return nil, false, nil
	}
	var target datastore.Filter
	if len(match) == 1 {
		target = match[0]
	} else {
		target = datastore.Or(match...)
	}
	conds := []datastore.Filter{target, datastore.Eq("revokedAt", nil)}
	if accountID != "" {
		conds = append(conds, datastore.Eq("accountId", accountID))
	}
	sessFilter := datastore.And(conds...)
	var hashes []string
	var purgeAll bool
	if s.sessionCache != nil {
		hashes, purgeAll = s.collectTokenHashes(ctx, sessFilter)
	}
	if _, err := s.sessions().UpdateMany(ctx, sessFilter, datastore.NewMutation().Set("revokedAt", now)); err != nil {
		return nil, false, err
	}
	return hashes, purgeAll, nil
}
