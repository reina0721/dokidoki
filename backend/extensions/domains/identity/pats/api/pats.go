// Package api defines vendor-neutral domain models, errors, and narrow ports
// for Personal Access Tokens (domains.pats).
package api

import (
	"context"
	"errors"
)

const (
	// TokenPrefix is the mandatory prefix recognized by sessionguard for PAT authentication.
	TokenPrefix = "dk_pat_"
	// DisplayPrefixLen is the safe leading substring retained for user identification.
	DisplayPrefixLen = 12
)

var (
	ErrNotFound     = errors.New("pat not found")
	ErrLimitReached = errors.New("personal access token limit reached")
	ErrDuplicate    = errors.New("personal access token hash conflict")
	ErrClosed       = errors.New("pat resolver already closed")
)

// TokenRecord represents one persisted Personal Access Token.
// TokenHash is strictly internal for lookup and MUST NEVER be serialized
// to user-facing HTTP responses or personal data exports.
type TokenRecord struct {
	TokenID     string
	AccountID   string
	UID         int64
	Name        string
	TokenPrefix string
	TokenHash   string
	Scopes      []string
	ExpiresAt   int64
	LastUsedAt  *int64
	CreatedAt   int64
	RevokedAt   *int64
}

// CreateTokenInput holds validated attributes for persisting a new PAT.
type CreateTokenInput struct {
	AccountID   string
	UID         int64
	Name        string
	TokenPrefix string
	TokenHash   string
	Scopes      []string
	ExpiresAt   int64
	MaxActive   int
	Now         int64
}

// AccountAccessState is the current account projection for credential checks.
type AccountAccessState = struct {
	UID            int64
	MutedUntil     *int64
	BannedUntil    *int64
	LifecycleState string
}

// AccountRestrictions consumes the primary read from accounts.restrictions@1.
type AccountRestrictions interface {
	LookupAccessState(ctx context.Context, accountID string) (AccountAccessState, bool, error)
}

// Store defines the persistence operations owned by domains.pats.
type Store interface {
	CreateToken(ctx context.Context, in CreateTokenInput) (TokenRecord, error)
	ListByAccount(ctx context.Context, accountID string) ([]TokenRecord, error)
	FindByHash(ctx context.Context, tokenHash string) (TokenRecord, bool, error)
	RevokeToken(ctx context.Context, accountID, tokenID string, now int64) (TokenRecord, error)
	RevokeAllForAccount(ctx context.Context, accountID string, now int64) error
	BatchUpdateLastUsed(ctx context.Context, updates map[string]int64) error
	ExportAccountData(ctx context.Context, accountID string) ([]TokenRecord, error)
	CleanupAccountData(ctx context.Context, accountID string) error
}
