package accounts

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/credentials"
	endpoint "github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/registration"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/session"
)

type Registration = api.Registration
type Proofs interface {
	VerifyEmail(context.Context, string, string, string) error
	VerifyAccount(context.Context, string, string, string, string) error
	VerifyLoginTOTP(context.Context, string, string, string) error
}
type Invitations = registration.Invitations
type Profiles = registration.Profiles
type RegistrationInputs struct {
	UIDs         api.UIDSequence
	Credentials  api.CredentialStore
	Transactions transaction.Transactor
	Proofs       Proofs
	Invitations  Invitations
	Profiles     Profiles
	Audit        audit.Recorder
	Passwords    *Passwords
	Admission    admission.Policy
	Clock        clock.Source
	Random       entropy.Generator
}

func BindRegistrationSources(in RegistrationInputs) (result Registration, err error) {
	return &registration.Accounts{UIDs: in.UIDs, Clock: in.Clock, Random: in.Random, Passwords: in.Passwords.accountWork(), Admission: in.Admission, Audit: in.Audit, Store: in.Credentials, Tx: in.Transactions, Proofs: in.Proofs, Invitations: in.Invitations, Profiles: in.Profiles}, nil
}

type Cookies = endpoint.CookiePolicy
type JSON = endpoint.JSON
type HTTPInputs struct {
	Rotation     api.SessionRotation
	Routes       transport.Routes
	Registration Registration
	Credentials  api.CredentialStore
	Subjects     api.Subjects
	Proofs       Proofs
	Cookies      Cookies
	JSON         JSON
	Audit        audit.Recorder
	Passwords    *Passwords
	Admission    admission.Policy
	Clock        clock.Source
	Random       entropy.Generator
}

func BindHTTPSources(in HTTPInputs) error {
	sessions := &session.Accounts{Rotation: in.Rotation, Clock: in.Clock, Random: in.Random, Passwords: in.Passwords.accountWork(), Admission: in.Admission, Audit: in.Audit, Store: in.Credentials, Identity: in.Subjects, Proofs: in.Proofs}
	changes := &credentials.Accounts{Clock: in.Clock, Random: in.Random, Passwords: in.Passwords.accountWork(), Admission: in.Admission, Audit: in.Audit, Store: in.Credentials, Proofs: in.Proofs}
	return endpoint.Register(in.Routes, endpoint.Actions{RegistrationAction: in.Registration, Sessions: sessions, Changes: changes}, in.Cookies, in.JSON)
}
