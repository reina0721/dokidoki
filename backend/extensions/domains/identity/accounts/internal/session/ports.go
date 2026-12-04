package session

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/credentials"
)

type Proofs interface {
	VerifyLoginTOTP(context.Context, string, string, string) error
	VerifyEmail(context.Context, string, string, string) error
}
type Accounts struct {
	Rotation  api.SessionRotation
	Clock     clock.Source
	Random    entropy.Generator
	Admission admission.Policy
	Passwords *credentials.Passwords
	Audit     audit.Recorder
	Store     api.CredentialStore
	Identity  api.Subjects
	Proofs    Proofs
}
