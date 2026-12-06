// Package captcha provides a vendor-neutral human-verification challenge adapter.
package captcha

import (
	"context"
	"net/http"

	captchacontract "github.com/reina0721/dokidoki/backend/contracts/infra/captcha"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	verifierimpl "github.com/reina0721/dokidoki/backend/extensions/integrations/captcha/internal/verifier"
)

type Settings = verifierimpl.Settings

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	return verifierimpl.Load(ctx, s)
}

type Inputs struct {
	Settings Settings
	Client   *http.Client
	Clock    clock.Source
	Gates    dependency.Factory
}

func Bind(in Inputs) (verifier captchacontract.Verifier, err error) {
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "captcha.verify"}, dependency.Policy{})
	if err != nil {
		return nil, err
	}
	return verifierimpl.New(in.Settings, in.Client, in.Clock).WithGate(gate), nil
}
