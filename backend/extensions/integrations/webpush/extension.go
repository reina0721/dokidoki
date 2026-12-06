// Package webpush provides browser Web Push and mobile device push notification delivery.
package webpush

import (
	"context"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/push"
	senderimpl "github.com/reina0721/dokidoki/backend/extensions/integrations/webpush/internal/sender"
)

type Settings = senderimpl.Settings

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	return senderimpl.Load(ctx, s)
}

type Inputs struct {
	Settings Settings
	Client   *http.Client
	Clock    clock.Source
	Gates    dependency.Factory
}

func Bind(in Inputs) (sender push.Sender, err error) {
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "push.delivery"}, dependency.Policy{})
	if err != nil {
		return nil, err
	}
	return senderimpl.New(in.Settings, in.Client, in.Clock).WithGate(gate), nil
}
