package verification

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"time"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type MailSettings struct{ ExpiryCopy string }

func (s MailSettings) normalized() (MailSettings, error) {
	s.ExpiryCopy = cmp.Or(s.ExpiryCopy, "v1")
	switch s.ExpiryCopy {
	case "v1", "v2":
		return s, nil
	default:
		return MailSettings{}, &configport.FieldError{Field: "VERIFICATION_MAIL_EXPIRY_COPY"}
	}
}

func LoadMail(ctx context.Context, s configport.Section) (MailSettings, error) {
	if err := ctx.Err(); err != nil {
		return MailSettings{}, err
	}
	var cfg MailSettings
	if version, ok := s.Lookup("VERIFICATION_MAIL_EXPIRY_COPY"); ok {
		cfg.ExpiryCopy = version
	}
	return cfg.normalized()
}

type MailInputs struct {
	Units     spi.UnitSink
	Settings  MailSettings
	Runtime   *Runtime
	Templates *Templates
	Mailer    api.Mailer
	Logger    *slog.Logger
	Storage   api.DeliveryStorage
}

func BindMailSender(in MailInputs) (result *Sender, err error) {
	if in.Storage == nil {
		return nil, errors.New("verification delivery storage unavailable")
	}
	return bindMail(in.Units, in.Settings, in.Runtime, in.Templates, in.Mailer, in.Logger, nil, in.Storage)
}

func BindMail(out spi.UnitSink, cfg MailSettings, p *Runtime, t *Templates, m api.Mailer, log *slog.Logger) (*Sender, error) {
	return bindMail(out, cfg, p, t, m, log, nil, nil)
}

func bindMail(out spi.UnitSink, cfg MailSettings, p *Runtime, t *Templates, m api.Mailer, log *slog.Logger, challenges api.EmailRepository, delivery api.DeliveryStorage) (*Sender, error) {
	cfg, err := cfg.normalized()
	if err != nil {
		return nil, err
	}
	sender, err := RegisterMail(p, t, m)
	if err != nil {
		return nil, err
	}
	if challenges != nil {
		sender.sender.Challenges = challenges
	}
	sender.sender.Deliveries = delivery
	sender.sender.ExpiryCopy = cfg.ExpiryCopy
	unit := host.Unit{ID: "domains.verification.mail"}
	unit.Init = func(ctx context.Context, _ host.ResourceScope, _ host.TaskScope) error {
		if delivery != nil {
			if err := delivery.Prepare(ctx); err != nil {
				return err
			}
		}
		if log == nil || cfg.ExpiryCopy != "v1" {
			return nil
		}
		limits := p.use.Limits
		const legacyCopyTTL = 30 * time.Minute
		if limits.Email.TTL != legacyCopyTTL {
			log.WarnContext(ctx, "general verification email expiry copy mismatch")
		}
		if limits.FactorEmail.TTL != legacyCopyTTL {
			log.WarnContext(ctx, "two-factor verification email expiry copy mismatch")
		}
		return nil
	}
	if err := out.Add(unit); err != nil {
		return nil, err
	}
	return sender, nil
}
