// Package sessionguard supplies the selected proofs to protected routes.
package sessionguard

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/api"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/internal/cookie"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/internal/guard"
)

func LoadCookies(ctx context.Context, section configport.Section) (string, error) {
	return cookie.Domain(ctx, section)
}
func RegisterCookies(domain string) (api.CookiePolicy, error) {
	return BindCookies(CookieInputs{Domain: domain})
}

type CookieInputs struct {
	Domain string
	Clock  clock.Source
}

func BindCookies(in CookieInputs) (result api.CookiePolicy, err error) {
	return cookie.WithClock("", in.Domain, in.Clock), nil
}

type decisions struct {
	api.SessionVerifier
	api.PathPermission
}

func Register(sessions api.SessionVerifier, permissions api.PathPermission) (*api.Auth, error) {
	return BindAdmission(AuthInputs{Subjects: sessions, Permissions: permissions})
}

type AuthInputs struct {
	Subjects    api.SessionVerifier
	Permissions api.PathPermission
	Audit       audit.Recorder
	Admission   admission.Policy
}

func BindAdmission(in AuthInputs) (result *api.Auth, err error) {
	if in.Subjects == nil || in.Permissions == nil {
		return nil, errors.New("sessionguard requires session verification and path permission")
	}
	return guard.NewPolicyAuth(decisions{in.Subjects, in.Permissions}, in.Audit, in.Admission), nil
}
