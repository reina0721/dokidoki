package accounts

import (
	"context"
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
	return &registration.Accounts{Store: deps.Store, Tx: deps.Tx, Proofs: deps.Proofs, Invitations: deps.Invitations, Profiles: deps.Profiles}, nil
}

type Cookies = endpoint.CookiePolicy
type JSON = endpoint.JSON
type HTTPDependencies struct {
	Registration Registration
	Store        api.CredentialStore
	Subjects     api.Subjects
	Proofs       Proofs
	Cookies      Cookies
	JSON         JSON
}

func RegisterHTTP(routes transport.Routes, deps HTTPDependencies) error {
	sessions := &session.Accounts{Store: deps.Store, Identity: deps.Subjects, Proofs: deps.Proofs}
	changes := &credentials.Accounts{Store: deps.Store, Proofs: deps.Proofs}
	return endpoint.Register(routes, endpoint.Actions{RegistrationAction: deps.Registration, Sessions: sessions, Changes: changes}, deps.Cookies, deps.JSON)
}
