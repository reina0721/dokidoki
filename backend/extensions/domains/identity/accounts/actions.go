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

type RegistrationDependencies struct {
	Store       api.CredentialStore
	Tx          transaction.Transactor
	Proofs      Proofs
	Invitations Invitations
	Profiles    Profiles
}

func RegisterRegistration(deps RegistrationDependencies) (Registration, error) {
	return BindRegistrationSources(RegistrationInputs{
		Credentials: deps.Store, Transactions: deps.Tx, Proofs: deps.Proofs,
		Invitations: deps.Invitations, Profiles: deps.Profiles,
	})
}

type RegistrationInputs struct {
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
	return &registration.Accounts{
		Clock: in.Clock, Random: in.Random, Passwords: in.Passwords.accountWork(),
		Admission: in.Admission, Audit: in.Audit, Store: in.Credentials,
		Tx: in.Transactions, Proofs: in.Proofs, Invitations: in.Invitations, Profiles: in.Profiles,
	}, nil
}

type Guard = endpoint.Guard
type Cookies = endpoint.CookiePolicy

type HTTPDependencies struct {
	Registration Registration
	Store        api.CredentialStore
	Proofs       Proofs
	Guard        Guard
	Cookies      Cookies
	Responder    transport.Responder
}

func RegisterHTTP(routes transport.Routes, deps HTTPDependencies) error {
	return BindHTTPSources(HTTPInputs{
		Routes: routes, Registration: deps.Registration, Credentials: deps.Store,
		Proofs: deps.Proofs, Guard: deps.Guard, Cookies: deps.Cookies, Responder: deps.Responder,
	})
}

type HTTPInputs struct {
	Routes       transport.Routes
	Registration Registration
	Credentials  api.CredentialStore
	Proofs       Proofs
	Guard        Guard
	Cookies      Cookies
	Responder    transport.Responder
	Audit        audit.Recorder
	Passwords    *Passwords
	Admission    admission.Policy
	Clock        clock.Source
	Random       entropy.Generator
}

func BindHTTPSources(in HTTPInputs) error {
	sessions := &session.Accounts{
		Clock: in.Clock, Random: in.Random, Passwords: in.Passwords.accountWork(),
		Admission: in.Admission, Audit: in.Audit, Store: in.Credentials, Proofs: in.Proofs,
	}
	changes := &credentials.Accounts{
		Clock: in.Clock, Random: in.Random, Passwords: in.Passwords.accountWork(),
		Admission: in.Admission, Audit: in.Audit, Store: in.Credentials, Proofs: in.Proofs,
	}
	return endpoint.Register(in.Routes, endpoint.Actions{
		RegistrationAction: in.Registration,
		Sessions:           sessions,
		Changes:            changes,
	}, in.Guard, in.Cookies, in.Responder)
}
