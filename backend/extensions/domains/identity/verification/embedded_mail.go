//go:build !dokidoki_independent_store

package verification

import (
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/mongo/factor"
	"log/slog"
)

func BindMailWait(out spi.UnitSink, cfg MailSettings, p *Runtime, t *Templates, m api.Mailer, log *slog.Logger, wait clock.Waiter) (*Sender, error) {
	if wait == nil {
		return BindMail(out, cfg, p, t, m, log)
	}
	native, ok := p.repo.(*factor.Repository)
	if !ok {
		return nil, errors.New("verification native wait source unavailable")
	}
	return bindMail(out, cfg, p, t, legacyDelivery(m, false), log, native.WithDelivery(wait, nil), nil)
}

func BindReliableMail(out spi.UnitSink, cfg MailSettings, p *Runtime, t *Templates, m api.Mailer, log *slog.Logger, wait clock.Waiter, statements *DeliveryStatements) (*Sender, error) {
	if statements == nil || p == nil {
		return nil, errors.New("verification delivery statements unavailable")
	}
	native, ok := p.repo.(*factor.Repository)
	if !ok {
		return nil, errors.New("verification native receipt binding unavailable")
	}
	return bindMail(out, cfg, p, t, legacyDelivery(m, true), log, nil, native.WithDelivery(wait, statements))
}
