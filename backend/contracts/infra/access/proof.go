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
	AccountID  string
	UID        int64
	SessionID  string
	AuthMethod AuthMethod
}

// SessionResolver verifies an opaque session token (cookie or Bearer) and
// returns the owning Principal.
type SessionResolver func(ctx context.Context, rawToken string) (Principal, bool, error)

// PermissionCheck evaluates whether Principal holds a logical permission code
// (for example "admin.secrets.read").
type PermissionCheck func(ctx context.Context, principal Principal, permission string) (bool, error)
