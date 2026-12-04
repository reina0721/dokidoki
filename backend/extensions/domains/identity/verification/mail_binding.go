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
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/email"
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
	Mailer    api.ClassifiedMailer
	Logger    *slog.Logger
	Storage   api.DeliveryStorage
}

func BindMailSender(in MailInputs) (result *Sender, err error) {
	cfg, err := in.Settings.normalized()
	if err != nil {
		return nil, err
	}
	if in.Storage == nil || in.Runtime == nil || in.Templates == nil {
		return nil, errors.New("verification mail dependencies unavailable")
	}
	sender := &Sender{sender: &email.Sender{Service: in.Runtime.use, Challenges: in.Runtime.repo, Templates: mailTemplates{in.Templates}, Deliveries: in.Storage, Classified: in.Mailer, ExpiryCopy: cfg.ExpiryCopy}}
	unit := host.Unit{ID: "domains.verification.mail"}
	unit.Init = func(ctx context.Context, _ host.ResourceScope, _ host.TaskScope) error {
		if err := in.Storage.Prepare(ctx); err != nil {
			return err
		}
		if in.Logger == nil || cfg.ExpiryCopy != "v1" {
			return nil
		}
		limits := in.Runtime.use.Limits
		const legacyCopyTTL = 30 * time.Minute
		if limits.Email.TTL != legacyCopyTTL {
			in.Logger.WarnContext(ctx, "general verification email expiry copy mismatch")
		}
		if limits.FactorEmail.TTL != legacyCopyTTL {
			in.Logger.WarnContext(ctx, "two-factor verification email expiry copy mismatch")
		}
		return nil
	}
	if err := in.Units.Add(unit); err != nil {
		return nil, err
	}
	return sender, nil
}
