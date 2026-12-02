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

func Register(s Settings) (*Sender, error) { return Bind(s, nil) }

func Bind(s Settings, observer telemetry.Observer) (*Sender, error) {
	return BindChannels(s, observer, nil)
}

func BindChannels(s Settings, observer telemetry.Observer, channels dependency.Channels) (*Sender, error) {
	var gate dependency.Gate
	if channels != nil {
		gate = channels.Channel("smtp")
	}
	return &Sender{transport: delivery.NewGated(s, observer, gate)}, nil
}

func (s *Sender) SendVerification(ctx context.Context, recipient, subject, html string) error {
	return s.transport.SendVerification(ctx, recipient, subject, html)
}

// SendVerificationResult also returns the observed outcome of this one SMTP
// attempt: pre_send, rejected, accepted, or unknown.
func (s *Sender) SendVerificationResult(ctx context.Context, recipient, subject, html string) (string, error) {
	return s.transport.SendVerificationResult(ctx, recipient, subject, html)
}
