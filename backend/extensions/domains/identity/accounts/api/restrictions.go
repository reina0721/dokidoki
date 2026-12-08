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

// Restrictions exposes account access state and paginated moderation queries.
type Restrictions interface {
	LookupAccessState(ctx context.Context, accountID string) (AccountAccessState, bool, error)
	ListRestricted(ctx context.Context, state string, page, pageSize int, now int64) ([]RestrictedAccount, int64, error)
}
