package delivery

import (
	"context"
	"crypto/tls"
	"errors"
	"strconv"

	smtpconfig "github.com/reina0721/dokidoki/backend/extensions/integrations/smtp/internal"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/smtp/internal/client"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/smtp/internal/message"
)

type SMTPMailer struct {
	settings smtpconfig.SMTP
	TLS      *tls.Config
}

func New(c smtpconfig.SMTP) *SMTPMailer {
	return &SMTPMailer{settings: c, TLS: &tls.Config{ServerName: c.Host, MinVersion: tls.VersionTLS12}}
}
func (m *SMTPMailer) SendVerification(ctx context.Context, to, subject, html string) error {
	c := m.settings
	port, err := strconv.Atoi(c.Port)
	if err != nil || c.Host == "" || c.Username == "" || c.Password == "" || c.From == "" {
		return errors.New("SMTP configuration is incomplete")
	}
	msg, err := message.Render(c.From, to, subject, html)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, client.Timeout)
	defer cancel()
	cSMTP, err := client.New(ctx, c, port, m.TLS)
	if err != nil {
		return err
	}
	err = cSMTP.DialAndSendWithContext(ctx, msg)
	if msg.IsDelivered() {
		return nil // A failed QUIT cannot invalidate a code already accepted by DATA.
	}
	return err
}
