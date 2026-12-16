package accounts

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/geoip"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/credentials"
	endpoint "github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/lifecycle"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/policy"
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
	return &registration.Accounts{
		Store: deps.Store, Tx: deps.Tx, Proofs: deps.Proofs,
		Invitations: deps.Invitations, Profiles: deps.Profiles,
	}, nil
}

type RegistrationInputs struct {
	Credentials api.CredentialStore
	Proofs      Proofs
	Invitations Invitations
	Profiles    Profiles
	Audit       audit.Recorder
	Passwords   *Passwords
	Admission   admission.Policy
	Clock       clock.Source
	Random      entropy.Generator
}

func BindRegistrationSources(in RegistrationInputs) (result Registration, err error) {
	return &registration.Accounts{
		Clock: in.Clock, Random: in.Random, Passwords: in.Passwords.accountWork(),
		Admission: in.Admission, Audit: in.Audit, Store: in.Credentials,
		Proofs: in.Proofs, Invitations: in.Invitations, Profiles: in.Profiles,
	}, nil
}

type Guard = endpoint.Guard
type Cookies = endpoint.CookiePolicy
type UsernameLookup = session.UsernameLookup
type MagicLinkVerifier = session.MagicLinkVerifier
type SecurityAlerter = session.SecurityAlerter
type ActiveRegionToucher = session.ActiveRegionToucher
type CredentialRevocationHooks = lifecycle.CredentialRevocationHooks

func NewCredentialRevocationHooks() *CredentialRevocationHooks {
	return lifecycle.NewCredentialRevocationHooks()
}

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
	Routes         transport.Routes
	Registration   Registration
	Credentials    api.CredentialStore
	Proofs         Proofs
	Guard          Guard
	Cookies        Cookies
	Responder      transport.Responder
	Audit          audit.Recorder
	Passwords      *Passwords
	Admission      admission.Policy
	Clock          clock.Source
	Random         entropy.Generator
	PeerExtractor  geoip.PeerExtractor
	GeoIP          geoip.Lookup
	SecurityAlert  SecurityAlerter
	UsernameLookup UsernameLookup
	ActiveRegion    ActiveRegionToucher
	Enqueuer        jobs.Enqueuer
	RuntimeCfg      runtimecfg.Reader
	RevocationHooks *CredentialRevocationHooks
}

func BindHTTPSources(in HTTPInputs) error {
	revocationHooks := in.RevocationHooks.Seal()
	if rtStore, ok := in.Credentials.(api.RefreshTokenStore); ok {
		revocationHooks = append([]access.CredentialRevocationHook{{
			ID: "accounts.refresh-tokens",
			RevokeAccountCredentials: func(ctx context.Context, accountID, reason string, atMillis int64) error {
				if reason == access.RevokeReasonLogoutAll || reason == access.RevokeReasonPasswordChange {
					// LogoutAll and ChangePassword already cascade with exact exceptSessionID semantics.
					return nil
				}
				return rtStore.RevokeAllRefreshTokens(ctx, accountID, "", atMillis)
			},
		}}, revocationHooks...)
	}
	guard := policy.NewGuard(in.RuntimeCfg, in.Credentials, in.Clock)
	sessions := &session.Accounts{
		Clock: in.Clock, Random: in.Random, Passwords: in.Passwords.accountWork(),
		Admission: in.Admission, Audit: in.Audit, Store: in.Credentials, Proofs: in.Proofs,
		UsernameLookup: in.UsernameLookup, SecurityAlert: in.SecurityAlert,
		ActiveRegion: in.ActiveRegion, Enqueuer: in.Enqueuer,
		RevocationHooks: revocationHooks, Policy: guard,
	}
	changes := &credentials.Accounts{
		Clock: in.Clock, Random: in.Random, Passwords: in.Passwords.accountWork(),
		Admission: in.Admission, Audit: in.Audit, Store: in.Credentials, Proofs: in.Proofs,
		RevocationHooks: revocationHooks,
	}
	return endpoint.Register(in.Routes, endpoint.Actions{
		RegistrationAction: in.Registration,
		Sessions:           sessions,
		Changes:            changes,
		PeerExtractor:      in.PeerExtractor,
		GeoIP:              in.GeoIP,
	}, in.Guard, in.Cookies, in.Responder)
}

type SecurityHTTPInputs struct {
	Routes         transport.Routes
	Credentials    api.CredentialStore
	Proofs         Proofs
	Guard          Guard
	Cookies        Cookies
	Responder      transport.Responder
	Audit          audit.Recorder
	Passwords      *Passwords
	Admission      admission.Policy
	Clock          clock.Source
	Random         entropy.Generator
	PeerExtractor  geoip.PeerExtractor
	GeoIP          geoip.Lookup
	MagicLink      MagicLinkVerifier
	SecurityAlert  SecurityAlerter
	UsernameLookup UsernameLookup
	ActiveRegion   ActiveRegionToucher
	Enqueuer       jobs.Enqueuer
	RuntimeCfg     runtimecfg.Reader
}

func BindSecurityHTTP(in SecurityHTTPInputs) error {
	guard := policy.NewGuard(in.RuntimeCfg, in.Credentials, in.Clock)
	sessions := &session.Accounts{
		Clock: in.Clock, Random: in.Random, Passwords: in.Passwords.accountWork(),
		Admission: in.Admission, Audit: in.Audit, Store: in.Credentials, Proofs: in.Proofs,
		UsernameLookup: in.UsernameLookup, MagicLink: in.MagicLink,
		SecurityAlert: in.SecurityAlert, ActiveRegion: in.ActiveRegion,
		Enqueuer: in.Enqueuer, Policy: guard,
	}
	return endpoint.RegisterSecurity(in.Routes, endpoint.SecurityActions{
		Operations:    sessions,
		PeerExtractor: in.PeerExtractor,
		GeoIP:         in.GeoIP,
	}, in.Guard, in.Cookies, in.Responder)
}
