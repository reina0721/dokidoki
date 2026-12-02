// Package sessionguard supplies the selected proofs to protected routes.
package sessionguard

import (
	"context"
	"errors"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/api"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/internal/cookie"
)

func LoadCookies(ctx context.Context, section configport.Section) (string, error) {
	return cookie.Domain(ctx, section)
}
func RegisterCookies(domain string) (api.CookiePolicy, error) {
	return api.NewCookiePolicy("", domain), nil
}

type decisions struct {
	api.SessionVerifier
	api.PathPermission
}

func Register(sessions api.SessionVerifier, permissions api.PathPermission) (*api.Auth, error) {
	if sessions == nil || permissions == nil {
		return nil, errors.New("sessionguard requires session verification and path permission")
	}
	return api.NewAuth(decisions{sessions, permissions}), nil
}
