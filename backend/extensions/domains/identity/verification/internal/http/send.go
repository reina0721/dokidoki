package factorhttp

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/action"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/maillocale"
)

func addSend(out transport.Routes, j JSON, c Cookies, s Mail) error {
	send := func(bound bool) func(context.Context, FactorInput) any {
		return func(ctx context.Context, in FactorInput) any {
			in.Language = maillocale.Select(in.Locale)
			return mailReply(ctx, s.SendCode(ctx, action.Input(in), bound), bound)
		}
	}
	if err := route(out, "POST", "/user/sendGeneral2FAEmailVerificationCode", handler(j, c, send(true))); err != nil {
		return err
	}
	return route(out, "POST", "/user/sendGeneralEmailVerificationCode", handler(j, c, send(false)))
}
