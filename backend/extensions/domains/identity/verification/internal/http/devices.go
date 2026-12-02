package factorhttp

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

func addDevices(out transport.Routes, j JSON, c Cookies, s FactorOperations) error {
	if err := route(out, "POST", "/user/createTotpAuthenticator", handler(j, c, func(ctx context.Context, in FactorInput) any { return s.CreateFactor(ctx, in, true) })); err != nil {
		return err
	}
	if err := route(out, "POST", "/user/createEmailAuthenticator", handler(j, c, func(ctx context.Context, in FactorInput) any { return s.CreateFactor(ctx, in, false) })); err != nil {
		return err
	}
	if err := route(out, "POST", "/user/confirmUserTotpAuthenticator", handler(j, c, func(ctx context.Context, in FactorInput) any { return s.ConfirmTOTP(ctx, in) })); err != nil {
		return err
	}
	if err := route(out, "DELETE", "/user/deleteTotpAuthenticatorByTotpVerificationCodeController", handler(j, c, func(ctx context.Context, in FactorInput) any { return s.DeleteFactor(ctx, in, true) })); err != nil {
		return err
	}
	if err := route(out, "DELETE", "/user/deleteUserEmailAuthenticator", handler(j, c, func(ctx context.Context, in FactorInput) any { return s.DeleteFactor(ctx, in, false) })); err != nil {
		return err
	}
	return nil
}
