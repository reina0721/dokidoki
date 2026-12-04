// Package sessionguard supplies the selected proofs to protected routes.
package sessionguard

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/api"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/internal/cookie"
)

func LoadCookies(ctx context.Context, section configport.Section) (string, error) {
	return cookie.Domain(ctx, section)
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
