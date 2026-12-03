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
	return smtpconfig.Load(ctx, s)
}

// Sender submits rendered messages over the configured SMTP connection.
type Sender struct{ transport *delivery.SMTPMailer }

func Register(s Settings) (*Sender, error) { return BindChannels(Inputs{Settings: s}) }

type Inputs struct {
	Settings Settings
	Observer telemetry.Observer
	Channels dependency.Channels
}

func BindChannels(in Inputs) (sender *Sender, err error) {
	var gate dependency.Gate
	if in.Channels != nil {
		gate = in.Channels.Channel("smtp")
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
