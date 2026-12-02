package factorhttp

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

func addSend(out transport.Routes, j JSON, c Cookies, s Mail) error {
	if err := route(out, "POST", "/user/sendGeneral2FAEmailVerificationCode", handler(j, c, func(ctx context.Context, in FactorInput) any { return s.SendCode(ctx, in, true) })); err != nil {
		return err
	}
	if err := route(out, "POST", "/user/sendGeneralEmailVerificationCode", handler(j, c, func(ctx context.Context, in FactorInput) any { return s.SendCode(ctx, in, false) })); err != nil {
		return err
	}
	return nil
}
