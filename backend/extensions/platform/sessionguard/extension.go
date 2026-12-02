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
	return BindCookies(domain, nil)
}
func BindCookies(domain string, source clock.Source) (api.CookiePolicy, error) {
	return cookie.WithClock("", domain, source), nil
}

type decisions struct {
	api.SessionVerifier
	api.PathPermission
}

func Register(sessions api.SessionVerifier, permissions api.PathPermission) (*api.Auth, error) {
	return Bind(sessions, permissions, nil)
}

func Bind(sessions api.SessionVerifier, permissions api.PathPermission, recorder audit.Recorder) (*api.Auth, error) {
	return BindAdmission(sessions, permissions, recorder, nil)
}
func BindAdmission(sessions api.SessionVerifier, permissions api.PathPermission, recorder audit.Recorder, policy admission.Policy) (*api.Auth, error) {
	if sessions == nil || permissions == nil {
		return nil, errors.New("sessionguard requires session verification and path permission")
	}
	return guard.NewPolicyAuth(decisions{sessions, permissions}, recorder, policy), nil
}
