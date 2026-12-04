// Package api contains the account capabilities used by the selected product units.
package api

import (
	"context"
)

type Subject = struct {
	UUID string
	UID  *int64
}

type Subjects interface {
	HintUUID(context.Context, int64, string) (string, error)
	TargetUUID(context.Context, float64) (string, error)
	UIDs(context.Context, []float64) ([]struct {
		UID  int64
		UUID string
	}, error)
	ValidSession(context.Context, Subject, string) (bool, error)
	ProfileAccount(context.Context, Subject, string) (string, int64, error)
}

type Factors interface {
	ValidEmail(string) bool
	FactorSession(context.Context, string, string) (string, string, string, string, string, error)
	FactorByEmail(context.Context, string) (string, string, string, string, string, error)
	EnrollFactor(context.Context, string, string, string, int64) error
	FinishTOTPLogin(context.Context, string, string, bool, int64) error
	DisableFactor(context.Context, string, string, string, string, int64) error
}

type Bootstrap interface {
	RotateHints(context.Context, func() string) (int64, error)
}
type Roles interface {
	SetRoles(context.Context, Subject, []string, int64) error
}
type SessionLock interface {
	LockSession(context.Context, string, string) (int64, func() error, error)
}

// InvitationIssuer serializes an issuer's weekly allowance on the same transaction session.
type InvitationIssuer interface {
	LockIssuer(context.Context, int64, string) (uuid string, created int64, restore func() error, err error)
}

// Credentials carries the values on which the credential compare-and-swap depends.
// The BSON document and its storage tags are private to the account store.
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
	BySession(context.Context, string, string) (Credentials, error)
	NextUID(context.Context) (int64, error)
	InsertAccount(context.Context, Credentials) error
	Logout(context.Context, string, string, string, string, int64) error
	SetEmail(context.Context, Credentials, string, int64) error
	SetPassword(context.Context, Credentials, string, string, string, int64) error
}

type UIDSequence interface {
	NextUID(context.Context) (int64, error)
}
type SessionRotation interface {
	LogoutMatched(context.Context, string, string, string, string, int64) (bool, error)
}
