package session

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
)

var _ api.SessionIssuer = (*Accounts)(nil)

func cloneInt64Ptr(v *int64) *int64 {
	if v == nil {
		return nil
	}
	cp := *v
	return &cp
}

// IssueVerifiedSession validates account lifecycle and restriction status for an
// already-verified authentication factor, optionally cancels an active cooling-off
// deactivation, creates a session with enriched client metadata, and triggers
// anomaly detection, security alert notifications, and active region updates.
func (s *Accounts) IssueVerifiedSession(ctx context.Context, in api.SessionIssueInput) (api.SessionIssueResult, error) {
	if s.Store == nil {
		return api.SessionIssueResult{Decision: api.SessionDecisionSessionCreateFailed}, errors.New("credential store unavailable")
	}
	accountID := strings.TrimSpace(in.AccountID)
	if accountID == "" {
		return api.SessionIssueResult{Decision: api.SessionDecisionAccountMissing}, nil
	}
	record, err := s.Store.ByAccountID(ctx, accountID)
	if api.IsMissing(err) {
		return api.SessionIssueResult{Decision: api.SessionDecisionAccountMissing}, nil
	}
	if err != nil {
		return api.SessionIssueResult{Decision: api.SessionDecisionSessionCreateFailed}, err
	}
	if record.UUID == "" || record.UID == nil || record.IsAnonymized() {
		return api.SessionIssueResult{Decision: api.SessionDecisionAccountMissing}, nil
	}

	now := clock.Now(s.Clock).UnixMilli()
	if record.IsMemorialized() {
		return api.SessionIssueResult{
			Decision:  api.SessionDecisionAccountMemorialized,
			AccountID: record.UUID,
			UID:       *record.UID,
		}, nil
	}
	if record.IsBanned(now) {
		return api.SessionIssueResult{
			Decision:    api.SessionDecisionAccountBanned,
			AccountID:   record.UUID,
			UID:         *record.UID,
			BannedUntil: cloneInt64Ptr(record.BannedUntil),
		}, nil
	}
	if record.IsDeactivating() {
		if record.ScheduledDeletionAt == nil || *record.ScheduledDeletionAt <= now {
			return api.SessionIssueResult{Decision: api.SessionDecisionAccountMissing}, nil
		}
		if !in.CancelDeactivation {
			return api.SessionIssueResult{
				Decision:            api.SessionDecisionAccountDeactivating,
				AccountID:           record.UUID,
				UID:                 *record.UID,
				ScheduledDeletionAt: cloneInt64Ptr(record.ScheduledDeletionAt),
			}, nil
		}
		canceled, cancelErr := s.cancelDeactivationOnLogin(ctx, record.UUID, now)
		if cancelErr != nil {
			return api.SessionIssueResult{
				Decision:  api.SessionDecisionSessionCreateFailed,
				AccountID: record.UUID,
				UID:       *record.UID,
			}, cancelErr
		}
		if !canceled {
			return api.SessionIssueResult{Decision: api.SessionDecisionAccountMissing}, nil
		}
	}

	meta := api.SessionMeta(in.Meta)
	meta.DeviceFingerprint = strings.TrimSpace(meta.DeviceFingerprint)
	sessionID, rawToken, expiresAt, err := s.issueSessionAndAlerts(ctx, record, meta, in.Locale, now)
	if err != nil {
		return api.SessionIssueResult{
			Decision:  api.SessionDecisionSessionCreateFailed,
			AccountID: record.UUID,
			UID:       *record.UID,
		}, err
	}
	return api.SessionIssueResult{
		Decision:  api.SessionDecisionAuthenticated,
		AccountID: record.UUID,
		UID:       *record.UID,
		SessionID: sessionID,
		RawToken:  rawToken,
		ExpiresAt: expiresAt,
	}, nil
}

// LookupByIdentifier resolves an account by email address, positive numeric UID,
// or username (via profiles.username-lookup@1).
func (s *Accounts) LookupByIdentifier(ctx context.Context, rawIdentifier string) (api.IdentifierAccount, bool, error) {
	if s.Store == nil {
		return api.IdentifierAccount{}, false, errors.New("credential store unavailable")
	}
	record, found, invalid, err := s.resolveAccountByIdentifier(ctx, rawIdentifier)
	if err != nil {
		return api.IdentifierAccount{}, false, err
	}
	if invalid || !found || record.UUID == "" || record.UID == nil || record.IsAnonymized() {
		return api.IdentifierAccount{}, false, nil
	}
	return api.IdentifierAccount{
		AccountID: record.UUID,
		UID:       *record.UID,
		Email:     record.Email,
		Roles:     slices.Clone(record.Roles),
	}, true, nil
}
