// Package admission defines optional instance-local admission for costly or
// credentialed operations. Domain owners decide when a subject is verified.
package admission

import (
	"context"
	"crypto/sha256"
	"strconv"
)

type Class string

const (
	Login       Class = "login"
	Register    Class = "register"
	Mail        Class = "mail"
	Signing     Class = "signing"
	Credentials Class = "credentials"
	Guarded     Class = "guarded"
	Secrets     Class = "secrets"
)

// The zero subject represents anonymous work. Values are comparable and hold
// no supplied credential or original identifier.
type Subject struct{ digest [32]byte }

// Key returns the stable domain-separated digest of an already verified subject.
// Anonymous work has no subject key. Digests are for private quotas only.
func (s Subject) Key() ([32]byte, bool) {
	return s.digest, s != (Subject{})
}

func VerifiedUUID(value string) Subject {
	if value == "" {
		return Subject{}
	}
	return Subject{sha256.Sum256([]byte("uuid\x00" + value))}
}

func VerifiedUID(value int64) Subject {
	if value < 0 {
		return Subject{}
	}
	return Subject{sha256.Sum256([]byte("uid\x00" + strconv.FormatInt(value, 10)))}
}

type Policy interface {
	Begin(context.Context, Class, Subject) (func(), bool)
	AllowOrigin(context.Context, Class) bool
}

func noop() {}

func Begin(ctx context.Context, p Policy, class Class, verified Subject) (func(), bool) {
	if p == nil {
		return noop, true
	}
	return p.Begin(ctx, class, verified)
}

func AllowOrigin(ctx context.Context, p Policy, class Class) bool {
	return p == nil || p.AllowOrigin(ctx, class)
}

// BeginSigning is called after session proof and before creating an upload.
func BeginSigning(ctx context.Context, p Policy, verified Subject) (func(), bool) {
	if !AllowOrigin(ctx, p, Signing) {
		return noop, false
	}
	return Begin(ctx, p, Signing, verified)
}
