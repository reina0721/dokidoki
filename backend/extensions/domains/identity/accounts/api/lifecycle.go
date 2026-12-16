package api

import (
	"context"
	"strings"
	"time"
)

const (
	RegistrationModeInviteOnly = "invite_only"
	RegistrationModeOpen       = "open"
	RegistrationModeQuizPass   = "quiz_pass"

	MemorialCommentsOpen          = "open"
	MemorialCommentsFollowersOnly = "followers_only"
	MemorialCommentsClosed        = "closed"

	SessionKindInteractive = "interactive"
	SessionKindElevated    = "elevated"

	TokenDeliveryCookie = "cookie"
	TokenDeliveryBearer = "bearer"

	BearerAccessTokenTTL = 30 * time.Minute
	RefreshTokenTTL      = 90 * 24 * time.Hour
)

// ResolveTokenDelivery determines whether a sign-in or registration request selects
// native/desktop Bearer token delivery (30m accessToken + 90d rotating refreshToken)
// or default browser HttpOnly Cookie delivery (30d dokidoki_session).
// An unknown non-empty tokenDelivery value returns valid=false (HTTP 422).
func ResolveTokenDelivery(rawTokenDelivery, rawClientPlatform string) (bearer bool, valid bool) {
	td := strings.ToLower(strings.TrimSpace(rawTokenDelivery))
	if td != "" && td != TokenDeliveryCookie && td != TokenDeliveryBearer {
		return false, false
	}
	switch strings.ToLower(strings.TrimSpace(rawClientPlatform)) {
	case "android", "desktop", "ios", "native":
		return true, true
	}
	return td == TokenDeliveryBearer, true
}

// AccountLifecycle is the narrow cross-leaf projection exposed via accounts.lifecycle@1.0.0.
// Declared as an unnamed struct alias so sibling leaves bind statically without
// importing accounts/api.
type AccountLifecycle = struct {
	State                 string
	MemorializedAt        int64
	MemorialCommentPolicy string
}

// Lifecycle exposes narrow read-only lifecycle and memorial-state lookups for sibling domains.
type Lifecycle interface {
	GetLifecycle(ctx context.Context, accountID string) (AccountLifecycle, bool, error)
	BatchLifecycle(ctx context.Context, accountIDs []string) (map[string]AccountLifecycle, error)
}

// SessionMeta captures non-PII client network, offline GeoIP, device attributes, and session kind.
// An empty SessionKind or SessionKindInteractive represents an ordinary 30-day login session;
// SessionKindElevated represents a short-lived 15-minute step-up Bearer session.
type SessionMeta struct {
	UserAgent         string
	MaskedIP          string
	IPHash            string
	GeoCountry        string
	GeoRegion         string
	GeoCity           string
	DeviceFingerprint string
	SessionKind       string
}

// SessionSignal captures prior login signals used for anomalous-login detection.
type SessionSignal struct {
	DeviceFingerprint string
	GeoCountry        string
	GeoRegion         string
	Trusted           bool
}

// RegistrationPolicy describes the current registration admission mode.
type RegistrationPolicy struct {
	Mode      string
	UpdatedAt int64
	UpdatedBy string
}

// QuizQuestion represents one question in the entrance quiz bank.
type QuizQuestion struct {
	QuestionID   string
	Prompt       string
	Options      []string
	CorrectIndex int
	Active       bool
}

// DeactivationRecord describes an account's scheduled cooling-off deactivation state.
type DeactivationRecord struct {
	AccountID               string
	UID                     int64
	LifecycleState          string
	DeactivationRequestedAt int64
	CoolingOffDays          int
	ScheduledDeletionAt     int64
}

// MemorialRecord describes an account's memorialization state.
type MemorialRecord struct {
	AccountID             string
	UID                   int64
	LifecycleState        string
	MemorializedAt        *int64
	MemorialReason        string
	MemorialCommentPolicy string
}

// IdentifierLookup extends CredentialStore with numeric UID lookups.
type IdentifierLookup interface {
	ByUID(ctx context.Context, uid int64) (Credentials, error)
}

// SessionSecurityStore extends CredentialStore with enriched session metadata and device trust.
type SessionSecurityStore interface {
	CreateSessionWithMeta(ctx context.Context, accountID string, uid int64, rawToken string, meta SessionMeta, now, expiresAt int64) (string, error)
	ListRecentSessionSignals(ctx context.Context, accountID string, limit int) ([]SessionSignal, error)
	SetSessionTrusted(ctx context.Context, accountID, sessionID string, trusted bool, now int64) (bool, error)
}

// RegistrationPolicyStore extends CredentialStore with dynamic registration mode and entrance quiz storage.
type RegistrationPolicyStore interface {
	GetRegistrationPolicy(ctx context.Context) (RegistrationPolicy, error)
	SetRegistrationPolicy(ctx context.Context, mode, updatedBy string, now int64) (RegistrationPolicy, error)
	ListQuizQuestions(ctx context.Context, activeOnly bool) ([]QuizQuestion, error)
	ReplaceQuizQuestions(ctx context.Context, questions []QuizQuestion, updatedBy string, now int64) ([]QuizQuestion, error)
	CreateQuizPass(ctx context.Context, tokenHash string, score int, passed bool, now, expiresAt int64) error
	CheckQuizPass(ctx context.Context, tokenHash string, now int64) (bool, error)
	ConsumeQuizPass(ctx context.Context, tokenHash string, now int64) (bool, error)
}

// LifecycleManagerStore extends CredentialStore with deactivation cooling-off and memorialization state transitions.
type LifecycleManagerStore interface {
	RequestDeactivation(ctx context.Context, accountID string, coolingOffDays int, now, scheduledDeletionAt int64) (DeactivationRecord, error)
	CancelDeactivation(ctx context.Context, accountID string, now int64) (bool, error)
	ListDueDeactivations(ctx context.Context, now int64, limit int) ([]string, error)
	FinalizeDeactivation(ctx context.Context, accountID string, now int64) (bool, error)
	SetMemorialized(ctx context.Context, uid int64, reason, commentPolicy, actorID string, now int64) (MemorialRecord, error)
	ClearMemorialized(ctx context.Context, uid int64, actorID string, now int64) (MemorialRecord, error)
}

// RefreshStatus classifies the outcome of a rotating refresh token exchange.
type RefreshStatus uint8

const (
	RefreshInvalid RefreshStatus = iota
	RefreshRotated
	RefreshReplayRevoked
	RefreshAccountBanned
	RefreshAccountMemorialized
	RefreshAccountDeactivating
)

// RefreshRotationResult captures the result of RotateRefreshToken.
type RefreshRotationResult struct {
	Status              RefreshStatus
	AccountID           string
	UID                 int64
	SessionID           string
	FamilyID            string
	AccessToken         string
	RefreshToken        string
	ExpiresAt           int64
	RefreshExpiresAt    int64
	BannedUntil         *int64
	ScheduledDeletionAt *int64
}

// RefreshTokenStore extends CredentialStore with short-lived Bearer access sessions
// paired with 90-day rotating refresh token families and replay family revocation.
type RefreshTokenStore interface {
	CreateBearerSessionWithMeta(ctx context.Context, accountID string, uid int64, rawAccessToken, rawRefreshToken string, meta SessionMeta, now, accessExpiresAt, refreshExpiresAt int64) (sessionID string, familyID string, err error)
	RotateRefreshToken(ctx context.Context, rawRefreshToken, newRawAccessToken, newRawRefreshToken string, meta SessionMeta, now, accessExpiresAt, refreshExpiresAt int64) (RefreshRotationResult, error)
	RevokeRefreshToken(ctx context.Context, accountID, rawRefreshToken string, now int64) error
	RevokeAllRefreshTokens(ctx context.Context, accountID, exceptSessionID string, now int64) error
}
