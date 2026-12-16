package api

import "context"

const (
	SessionDecisionAuthenticated       = "authenticated"
	SessionDecisionInvalidInput        = "invalid_input"
	SessionDecisionAccountMissing      = "account_missing"
	SessionDecisionAccountBanned       = "account_banned"
	SessionDecisionAccountMemorialized = "account_memorialized"
	SessionDecisionAccountDeactivating = "account_deactivating"
	SessionDecisionSessionCreateFailed = "session_create_failed"
)

// SessionIssueMeta captures non-PII client network, offline GeoIP, and device attributes
// for cross-leaf session issuance.
// Declared as an unnamed struct alias so sibling leaves bind statically without
// importing accounts/api.
type SessionIssueMeta = struct {
	UserAgent         string
	MaskedIP          string
	IPHash            string
	GeoCountry        string
	GeoRegion         string
	GeoCity           string
	DeviceFingerprint string
}

// SessionIssueInput specifies the verified account and client metadata for issuing a session.
// Declared as an unnamed struct alias so sibling leaves bind statically without
// importing accounts/api.
type SessionIssueInput = struct {
	AccountID          string
	Factor             string
	CancelDeactivation bool
	Locale             string
	TokenDelivery      string
	ClientPlatform     string
	Meta               SessionIssueMeta
}

// SessionIssueResult describes the outcome of cross-leaf verified session issuance.
// Declared as an unnamed struct alias so sibling leaves bind statically without
// importing accounts/api.
type SessionIssueResult = struct {
	Decision            string // "authenticated", "invalid_input", "account_missing", "account_banned", "account_memorialized", "account_deactivating", "session_create_failed"
	AccountID           string
	UID                 int64
	SessionID           string
	RawToken            string
	ExpiresAt           int64
	RefreshToken        string
	RefreshExpiresAt    int64
	BannedUntil         *int64
	ScheduledDeletionAt *int64
}

// IdentifierAccount is the narrow cross-leaf projection returned by LookupByIdentifier.
// Declared as an unnamed struct alias so sibling leaves bind statically without
// importing accounts/api.
type IdentifierAccount = struct {
	AccountID string
	UID       int64
	Email     string
	Roles     []string
}

// SessionIssuer exposes cross-leaf verified session issuance, step-up elevated Bearer
// session issuance, and identifier lookup via accounts.session-issuer@1.0.0.
type SessionIssuer interface {
	IssueVerifiedSession(ctx context.Context, in SessionIssueInput) (SessionIssueResult, error)
	IssueElevatedSession(ctx context.Context, in SessionIssueInput) (SessionIssueResult, error)
	LookupByIdentifier(ctx context.Context, identifier string) (IdentifierAccount, bool, error)
}
