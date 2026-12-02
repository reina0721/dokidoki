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
	return BindRegistration(deps.Store, deps.Tx, deps.Proofs, deps.Invitations, deps.Profiles, nil)
}

func BindRegistration(store api.CredentialStore, tx transaction.Transactor, proofs Proofs, invitations Invitations, profiles Profiles, recorder audit.Recorder) (Registration, error) {
	return RegisterRegistrationPolicy(store, tx, proofs, invitations, profiles, recorder, nil, nil)
}

func RegisterRegistrationPolicy(store api.CredentialStore, tx transaction.Transactor, proofs Proofs, invitations Invitations, profiles Profiles, recorder audit.Recorder, passwords *Passwords, policy admission.Policy) (Registration, error) {
	return BindRegistrationSources(store, tx, proofs, invitations, profiles, recorder, passwords, policy, nil, nil)
}

func BindRegistrationSources(store api.CredentialStore, tx transaction.Transactor, proofs Proofs, invitations Invitations, profiles Profiles, recorder audit.Recorder, passwords *Passwords, policy admission.Policy, wall clock.Source, random entropy.Generator) (Registration, error) {
	return &registration.Accounts{Clock: wall, Random: random, Passwords: passwords.accountWork(), Admission: policy, Audit: recorder, Store: store, Tx: tx, Proofs: proofs, Invitations: invitations, Profiles: profiles}, nil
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
	return BindHTTP(routes, deps.Registration, deps.Store, deps.Subjects, deps.Proofs, deps.Cookies, deps.JSON, nil)
}

func BindHTTP(routes transport.Routes, registration Registration, store api.CredentialStore, subjects api.Subjects, proofs Proofs, cookies Cookies, json JSON, recorder audit.Recorder) error {
	return RegisterHTTPPolicy(routes, registration, store, subjects, proofs, cookies, json, recorder, nil, nil)
}

func RegisterHTTPPolicy(routes transport.Routes, registration Registration, store api.CredentialStore, subjects api.Subjects, proofs Proofs, cookies Cookies, json JSON, recorder audit.Recorder, passwords *Passwords, policy admission.Policy) error {
	return BindHTTPSources(routes, registration, store, subjects, proofs, cookies, json, recorder, passwords, policy, nil, nil)
}

func BindHTTPSources(routes transport.Routes, registration Registration, store api.CredentialStore, subjects api.Subjects, proofs Proofs, cookies Cookies, json JSON, recorder audit.Recorder, passwords *Passwords, policy admission.Policy, wall clock.Source, random entropy.Generator) error {
	sessions := &session.Accounts{Clock: wall, Random: random, Passwords: passwords.accountWork(), Admission: policy, Audit: recorder, Store: store, Identity: subjects, Proofs: proofs}
	changes := &credentials.Accounts{Clock: wall, Random: random, Passwords: passwords.accountWork(), Admission: policy, Audit: recorder, Store: store, Proofs: proofs}
	return endpoint.Register(routes, endpoint.Actions{RegistrationAction: registration, Sessions: sessions, Changes: changes}, cookies, json)
}
