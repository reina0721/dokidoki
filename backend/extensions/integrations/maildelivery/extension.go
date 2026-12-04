package maildelivery

import (
	"context"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	settings "github.com/reina0721/dokidoki/backend/extensions/integrations/maildelivery/internal"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/maildelivery/internal/delivery"
)

type Settings = settings.Settings

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	cfg, err := settings.Load(ctx, s)
	if err == nil {
		cfg.Budget, err = dependency.LoadPolicy(s, "EMAIL_DELIVERY_DEPENDENCY_POLICY", "DEPENDENCY_SMTP_POLICY")
	}
	return cfg, err
}

type Message = struct{ Recipient, Subject, HTML string }

// Receipt is the observed result of this one attempt. An interrupted confirmation can be unknown.
type Receipt = struct{ Stage string }
type Delivery interface {
	Deliver(context.Context, Message) (Receipt, error)
}
type Inputs struct {
	Settings Settings
	Observer telemetry.Observer
	Gates    dependency.Factory
}

func BindChannels(in Inputs) (sender Delivery, err error) {
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "mail.deliver"}, in.Settings.Budget)
	if err != nil {
		return nil, err
	}
	return &senderView{transport: delivery.NewGated(in.Settings, in.Observer, gate)}, nil
}

type senderView struct{ transport *delivery.Mailer }

func (s *senderView) Deliver(ctx context.Context, m Message) (Receipt, error) {
	stage, err := s.transport.Submit(ctx, m.Recipient, m.Subject, m.HTML)
	return Receipt{Stage: stage}, err
}
