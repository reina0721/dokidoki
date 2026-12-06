// Package realname defines vendor-neutral real-name identity verification contracts.
package realname

import (
	"context"
	"errors"
)

var (
	ErrUnavailable     = errors.New("real-name verification provider unavailable")
	ErrInvalidDocument = errors.New("invalid identity document")
	ErrRejected        = errors.New("real-name verification rejected")
)

type Request struct {
	FullName       string
	DocumentType   string // "national_id", "passport", etc.
	DocumentNumber string
}

type Result struct {
	Verified       bool
	Adult          bool
	BirthYearMonth string // "YYYY-MM"
	ProviderRef    string
	MaskedName     string
	MaskedDocument string
}

type Provider interface {
	Verify(ctx context.Context, req Request) (Result, error)
}
