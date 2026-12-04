// Package api contains the account capabilities used by the selected product units.
package api

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
)

type Factors interface {
	ValidEmail(string) bool
	FactorSession(context.Context, string, string) (string, string, string, string, string, error)
	FactorByEmail(context.Context, string) (string, string, string, string, string, error)
	EnrollFactor(context.Context, string, string, string, int64) error
	FinishTOTPLogin(context.Context, string, string, bool, int64) error
	DisableFactor(context.Context, string, string, string, string, int64) error
}

type Roles interface {
	SetRoles(context.Context, string, []string, int64) error
}
type SessionLock interface {
	LockSession(context.Context, string, string) (int64, func() error, error)
}

// InvitationIssuer serializes an issuer's weekly allowance on the same transaction session.
type InvitationIssuer interface {
	LockIssuer(context.Context, int64, string) (uuid string, created int64, restore func() error, err error)
}

// Credentials carries the values on which the credential compare-and-swap depends.
// The account store owns the persisted representation.
type Credentials struct {
	UUID                             string   `json:"-"`
	UID                              *int64   `json:"-"`
	Email, EmailLower, Password      string   `json:"-"`
	PasswordHint                     *string  `json:"-"`
	Token, Hint                      string   `json:"-"`
	Roles                            []string `json:"-"`
	Factor                           string   `json:"-"`
	Created, PasswordUpdated, Edited int64    `json:"-"`
	Version                          int      `json:"-"`
}

type CredentialStore interface {
	EmailExists(context.Context, string) (bool, error)
	ByEmail(context.Context, string) (Credentials, error)
	ByAccountID(context.Context, string) (Credentials, error)
	BySession(context.Context, string, string) (Credentials, error)
	NextUID(context.Context) (int64, error)
	AssignSpecificUID(context.Context, string, int64) error
	InsertAccount(context.Context, Credentials) error
	CreateSession(ctx context.Context, accountID string, uid int64, rawToken, userAgent string, now, expiresAt int64) (string, error)
	ResolveSession(ctx context.Context, rawToken string) (access.Principal, bool, error)
	RevokeSession(ctx context.Context, sessionID string, now int64) error
	RevokeAllSessions(ctx context.Context, accountID, exceptSessionID string, now int64) error
	Logout(context.Context, string, string, string, string, int64) error
	SetEmail(context.Context, Credentials, string, int64) error
	SetPassword(context.Context, Credentials, string, string, string, int64) error
}
