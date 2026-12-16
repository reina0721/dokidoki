// Package api defines vendor-neutral domain models, errors, and narrow cross-leaf
// ports for WebAuthn / Passkey (FIDO2) authentication (domains.passkeys).
package api

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"time"
)

const (
	// ChallengeKindRegistration identifies a credential creation ceremony challenge.
	ChallengeKindRegistration = "registration"
	// ChallengeKindLogin identifies a credential assertion ceremony challenge.
	ChallengeKindLogin = "login"
	// ChallengeKindElevate identifies an authenticated step-up elevation ceremony challenge.
	ChallengeKindElevate = "elevate"

	// SessionDecision values matching accounts.session-issuer@1.0.0.
	SessionDecisionAuthenticated       = "authenticated"
	SessionDecisionInvalidInput        = "invalid_input"
	SessionDecisionAccountMissing      = "account_missing"
	SessionDecisionAccountBanned       = "account_banned"
	SessionDecisionAccountMemorialized = "account_memorialized"
	SessionDecisionAccountDeactivating = "account_deactivating"
	SessionDecisionSessionCreateFailed = "session_create_failed"
)

var (
	ErrNotFound            = errors.New("passkey credential not found")
	ErrLimitReached        = errors.New("passkey credential limit reached")
	ErrDuplicateCredential = errors.New("passkey credential already registered")
	ErrChallengeInvalid    = errors.New("passkey challenge is invalid, expired, or already used")
)

// CredentialRecord represents one persisted WebAuthn / Passkey credential owned by an account.
// RawID and PublicKey are internal verification material and must never be serialized to
// user-facing HTTP responses or personal data exports.
type CredentialRecord struct {
	CredentialID      string
	AccountID         string
	RawID             []byte
	PublicKey         []byte
	AttestationType   string
	AttestationFormat string
	Transports        []string
	AAGUID            string
	SignCount         uint32
	CloneWarning      bool
	BackupEligible    bool
	BackupState       bool
	UserPresent       bool
	UserVerified      bool
	Label             string
	CreatedAt         int64
	LastUsedAt        int64
}

// CreateCredentialInput carries validated fields for persisting a newly attested passkey.
type CreateCredentialInput struct {
	Credential CredentialRecord
	MaxPerUser int
}

// ChallengeRecord represents one single-use WebAuthn ceremony challenge persisted in the datastore.
type ChallengeRecord struct {
	ChallengeID     string
	Kind            string
	AccountID       string
	SessionDataJSON string
	ExpiresAt       time.Time
	Used            bool
	CreatedAt       int64
}

// AssertionUpdate captures post-verification credential state updates persisted after login.
type AssertionUpdate struct {
	CredentialID string
	SignCount    uint32
	CloneWarning bool
	BackupState  bool
	UserPresent  bool
	UserVerified bool
	LastUsedAt   int64
}

// SessionIssueMeta structurally matches accounts.session-issuer@1.0.0 via unnamed struct alias.
type SessionIssueMeta = struct {
	UserAgent         string
	MaskedIP          string
	IPHash            string
	GeoCountry        string
	GeoRegion         string
	GeoCity           string
	DeviceFingerprint string
}

// SessionIssueInput structurally matches accounts.session-issuer@1.0.0 via unnamed struct alias.
type SessionIssueInput = struct {
	AccountID          string
	Factor             string
	CancelDeactivation bool
	Locale             string
	TokenDelivery      string
	ClientPlatform     string
	Meta               SessionIssueMeta
}

// SessionIssueResult structurally matches accounts.session-issuer@1.0.0 via unnamed struct alias.
type SessionIssueResult = struct {
	Decision            string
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

// IdentifierAccount structurally matches accounts.session-issuer@1.0.0 via unnamed struct alias.
type IdentifierAccount = struct {
	AccountID string
	UID       int64
	Email     string
	Roles     []string
}

// SessionIssuer structurally matches accounts.session-issuer@1.0.0.
type SessionIssuer interface {
	IssueVerifiedSession(ctx context.Context, in SessionIssueInput) (SessionIssueResult, error)
	IssueElevatedSession(ctx context.Context, in SessionIssueInput) (SessionIssueResult, error)
	LookupByIdentifier(ctx context.Context, identifier string) (IdentifierAccount, bool, error)
}

// AccountSummary structurally matches accounts.directory@1 via unnamed struct alias.
type AccountSummary = domain.AccountSummary

// AccountDirectory structurally matches the subset of accounts.directory@1 needed for passkey registration display.
type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
}

// Store defines the persistence operations owned by domains.passkeys.
type Store interface {
	CreateChallenge(ctx context.Context, kind, accountID, sessionDataJSON string, expiresAt time.Time, nowMillis int64) (ChallengeRecord, error)
	ConsumeChallenge(ctx context.Context, challengeID, kind, expectedAccountID string, now time.Time) (ChallengeRecord, error)
	CreateCredential(ctx context.Context, in CreateCredentialInput) (CredentialRecord, error)
	ListCredentialsByAccount(ctx context.Context, accountID string) ([]CredentialRecord, error)
	FindCredentialByID(ctx context.Context, credentialID string) (CredentialRecord, bool, error)
	RenameCredential(ctx context.Context, accountID, credentialID, label string) (CredentialRecord, error)
	DeleteCredential(ctx context.Context, accountID, credentialID string) error
	RecordAssertion(ctx context.Context, update AssertionUpdate) error
	ExportAccountData(ctx context.Context, accountID string) ([]CredentialRecord, error)
	CleanupAccountData(ctx context.Context, accountID string) error
}
