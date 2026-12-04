package maildelivery

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/mail"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	smtpconfig "github.com/reina0721/dokidoki/backend/extensions/integrations/maildelivery/internal"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/maildelivery/internal/delivery"
)

type Settings = smtpconfig.SMTP

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	cfg, err := smtpconfig.Load(ctx, s)
	if err == nil {
		cfg.Budget, err = dependency.LoadPolicy(s, "EMAIL_DELIVERY_DEPENDENCY_POLICY", "DEPENDENCY_SMTP_POLICY")
	}
	return cfg, err
}

// Sender submits rendered messages over the configured SMTP connection.
type sender struct{ transport *delivery.SMTPMailer }

type Inputs struct {
	Sources  telemetry.Sources
	Settings Settings
	Observer telemetry.Observer
	Gates    dependency.Factory
}

func BindChannels(in Inputs) (result mail.Deliverer, err error) {
	telemetry.SelectSource(in.Sources, "integrations.mail-delivery.send")
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "mail.deliver"}, in.Settings.Budget)
	if err != nil {
		return nil, err
	}
	return &sender{transport: delivery.NewGated(in.Settings, in.Observer, gate)}, nil
}

func (s *sender) Deliver(ctx context.Context, msg mail.RenderedMessage) (mail.DeliveryOutcome, error) {
	outcome, err := s.transport.SendVerificationResult(ctx, msg.Recipient, msg.Subject, msg.HTML)
	return mail.DeliveryOutcome(outcome), err
}
