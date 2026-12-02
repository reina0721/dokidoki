package session

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
)

type Proofs interface {
	VerifyLoginTOTP(context.Context, string, string, string) error
	VerifyEmail(context.Context, string, string, string) error
}
type Accounts struct {
	Store    api.CredentialStore
	Identity api.Subjects
	Proofs   Proofs
}
