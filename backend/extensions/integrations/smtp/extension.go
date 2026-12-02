package smtp

import (
	"context"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	smtpconfig "github.com/reina0721/dokidoki/backend/extensions/integrations/smtp/internal"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/smtp/internal/delivery"
)

type Settings = smtpconfig.SMTP

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	return smtpconfig.Load(ctx, s)
}

// Sender submits rendered messages over the configured SMTP connection.
type Sender struct{ transport *delivery.SMTPMailer }

func Register(s Settings) (*Sender, error) { return &Sender{transport: delivery.New(s)}, nil }

func (s *Sender) SendVerification(ctx context.Context, recipient, subject, html string) error {
	return s.transport.SendVerification(ctx, recipient, subject, html)
}
