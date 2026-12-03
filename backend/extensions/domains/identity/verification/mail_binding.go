package verification

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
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

// BindMail checks the selected copy against the same effective limits used
// to verify codes. The standalone RegisterMail constructor stays available.
func BindMail(out spi.UnitSink, cfg MailSettings, p *Runtime, t *Templates, m api.Mailer, log *slog.Logger) (*Sender, error) {
	return BindMailWait(out, cfg, p, t, m, log, nil)
}

func BindMailWait(out spi.UnitSink, cfg MailSettings, p *Runtime, t *Templates, m api.Mailer, log *slog.Logger, waiter clock.Waiter) (*Sender, error) {
	return bindMail(out, cfg, p, t, m, log, waiter, nil)
}

// BindReliableMail selects the receipt store only for this mail sender. Proof
// verification and standalone senders keep their original repositories.
type MailInputs struct {
	Units      spi.UnitSink
	Settings   MailSettings
	Runtime    *Runtime
	Templates  *Templates
	Mailer     api.Mailer
	Logger     *slog.Logger
	Waiter     clock.Waiter
	Statements *DeliveryStatements
}

func BindMailSender(in MailInputs) (result *Sender, err error) {
	if in.Statements == nil {
		return nil, errors.New("verification delivery statements unavailable")
	}
	return bindMail(in.Units, in.Settings, in.Runtime, in.Templates, in.Mailer, in.Logger, in.Waiter, in.Statements)
}

func BindReliableMail(out spi.UnitSink, cfg MailSettings, p *Runtime, t *Templates, m api.Mailer, log *slog.Logger, waiter clock.Waiter, statements *DeliveryStatements) (*Sender, error) {
	return BindMailSender(MailInputs{
		Units:      out,
		Settings:   cfg,
		Runtime:    p,
		Templates:  t,
		Mailer:     m,
		Logger:     log,
		Waiter:     waiter,
		Statements: statements,
	})
}

func bindMail(out spi.UnitSink, cfg MailSettings, p *Runtime, t *Templates, m api.Mailer, log *slog.Logger, waiter clock.Waiter, statements *DeliveryStatements) (*Sender, error) {
	cfg, err := cfg.normalized()
	if err != nil {
		return nil, err
	}
	sender, err := RegisterMail(p, t, m)
	if err != nil {
		return nil, err
	}
	if waiter != nil || statements != nil {
		// Only the mail reservation consumes a retry wait. The proof reader
		// retains its original repository and transaction provider.
		repo := *p.repo
		ch := *repo.Challenges
		ch.Waiter = waiter
		ch.Statements = statements
		if statements != nil {
			sender.sender.Deliveries = &ch
		}
		repo.Challenges = &ch
		sender.sender.Challenges = &repo
	}
	sender.sender.ExpiryCopy = cfg.ExpiryCopy
	unit := host.Unit{ID: "domains.verification.mail"}
	unit.Init = func(ctx context.Context, _ host.ResourceScope, _ host.TaskScope) error {
		if statements != nil {
			if err := statements.Prepare(ctx); err != nil {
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
