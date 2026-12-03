package smtp

import (
	"context"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	smtpconfig "github.com/reina0721/dokidoki/backend/extensions/integrations/smtp/internal"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/smtp/internal/delivery"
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
type Sender struct{ transport *delivery.SMTPMailer }

func Register(s Settings) (*Sender, error) { return BindChannels(Inputs{Settings: s}) }

type Inputs struct {
	Settings Settings
	Observer telemetry.Observer
	Gates    dependency.Factory
}

func BindChannels(in Inputs) (sender *Sender, err error) {
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "mail.deliver", LegacyMetric: "smtp"}, in.Settings.Budget)
	if err != nil {
		return nil, err
	}
	return &Sender{transport: delivery.NewGated(in.Settings, in.Observer, gate)}, nil
}

func (s *Sender) SendVerification(ctx context.Context, recipient, subject, html string) error {
	return s.transport.SendVerification(ctx, recipient, subject, html)
}

// SendVerificationResult also returns the observed outcome of this one SMTP
// attempt: pre_send, rejected, accepted, or unknown.
func (s *Sender) SendVerificationResult(ctx context.Context, recipient, subject, html string) (string, error) {
	return s.transport.SendVerificationResult(ctx, recipient, subject, html)
}
