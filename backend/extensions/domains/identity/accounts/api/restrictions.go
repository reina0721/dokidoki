package api

import "context"

// RestrictedAccount is the narrow cross-leaf projection exposed via accounts.restrictions@1
// so identity/profiles can serve GET /api/v1/admin/users/blocked without reading user-auths directly.
type RestrictedAccount = struct {
	AccountID         string
	UID               int64
	Email             string
	Roles             []string
	RestrictionState  string
	MutedUntil        *int64
	BannedUntil       *int64
	RestrictionReason string
	RestrictedAt      *int64
}

// AccountAccessState is the current account projection for credential checks.
type AccountAccessState = struct {
	UID            int64
	MutedUntil     *int64
	BannedUntil    *int64
	LifecycleState string
}

// AccountAccessSnapshot is the authoritative per-account restriction and lifecycle
// projection exposed via accounts.restrictions@1 for admin user listings and drawers.
type AccountAccessSnapshot = struct {
	AccountID               string
	UID                     int64
	Email                   string
	Roles                   []string
	RestrictionState        string
	MutedUntil              *int64
	BannedUntil             *int64
	RestrictionReason       string
	RestrictedAt            *int64
	LifecycleState          string
	DeactivationRequestedAt *int64
	ScheduledDeletionAt     *int64
	MemorializedAt          *int64
	MemorialReason          string
	MemorialCommentPolicy   string
}

// Restrictions exposes account access state and paginated moderation queries.
type Restrictions interface {
	LookupAccessState(ctx context.Context, accountID string) (AccountAccessState, bool, error)
	ListRestricted(ctx context.Context, state string, page, pageSize int, now int64) ([]RestrictedAccount, int64, error)
	BatchAccountStates(ctx context.Context, accountIDs []string, now int64) (map[string]AccountAccessSnapshot, error)
	ListByLifecycleState(ctx context.Context, lifecycleState string, page, pageSize int) ([]AccountAccessSnapshot, int64, error)
	SearchAccountIDsByEmail(ctx context.Context, query string, limit int) ([]string, error)
}
