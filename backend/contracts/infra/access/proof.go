// Package access defines the modern session resolution and logical permission
// contracts shared across authentication and authorization boundaries.
package access

import "context"

// AuthMethod identifies how the current principal authenticated.
type AuthMethod string

const (
	AuthCookie AuthMethod = "cookie"
	AuthBearer AuthMethod = "bearer"
)

// Principal is the authenticated identity produced by SessionResolver.
type Principal struct {
	AccountID   string
	UID         int64
	SessionID   string
	AuthMethod  AuthMethod
	MutedUntil  *int64 // UnixMilli; nil = not muted, <=0 = permanent mute, >0 = expires at timestamp
	BannedUntil *int64 // UnixMilli; nil = not banned, <=0 = permanent ban, >0 = expires at timestamp
}

// IsMuted reports whether the principal is actively muted at nowMillis.
func (p Principal) IsMuted(nowMillis int64) bool {
	if p.MutedUntil == nil {
		return false
	}
	return *p.MutedUntil <= 0 || *p.MutedUntil > nowMillis
}

// IsBanned reports whether the principal is actively banned at nowMillis.
func (p Principal) IsBanned(nowMillis int64) bool {
	if p.BannedUntil == nil {
		return false
	}
	return *p.BannedUntil <= 0 || *p.BannedUntil > nowMillis
}

// SessionResolver verifies an opaque session token (cookie or Bearer) and
// returns the owning Principal. Implementations may apply bounded short-TTL L1 caching.
type SessionResolver func(ctx context.Context, rawToken string) (Principal, bool, error)

// DirectSessionResolver verifies an opaque session token directly against primary storage,
// bypassing any read-through session cache (used by RequireBearerOnly high-sensitivity routes).
type DirectSessionResolver func(ctx context.Context, rawToken string) (Principal, bool, error)

// PermissionCheck evaluates whether Principal holds a logical permission code
// (for example "admin.secrets.read"). Implementations may apply bounded short-TTL L1 caching.
type PermissionCheck func(ctx context.Context, principal Principal, permission string) (bool, error)

// DirectPermissionCheck evaluates RBAC permissions directly against primary storage,
// bypassing any read-through permission cache (used by RequireBearerOnly high-sensitivity routes).
type DirectPermissionCheck func(ctx context.Context, principal Principal, permission string) (bool, error)
