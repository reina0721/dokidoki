package factorhttp

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/action"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

func addDevices(out transport.Routes, j JSON, c Cookies, s FactorOperations) error {
	if err := route(out, "POST", "/user/createTotpAuthenticator", handler(j, c, func(ctx context.Context, in FactorInput) any {
		return factorReply(ctx, s.CreateFactor(ctx, action.Input(in), true), true, true)
	})); err != nil {
		return err
	}
	if err := route(out, "POST", "/user/createEmailAuthenticator", handler(j, c, func(ctx context.Context, in FactorInput) any {
		return factorReply(ctx, s.CreateFactor(ctx, action.Input(in), false), false, true)
	})); err != nil {
		return err
	}
	if err := route(out, "POST", "/user/confirmUserTotpAuthenticator", handler(j, c, func(ctx context.Context, in FactorInput) any {
		return factorReply(ctx, s.ConfirmTOTP(ctx, action.Input(in)), true, false)
	})); err != nil {
		return err
	}
	if err := route(out, "DELETE", "/user/deleteTotpAuthenticatorByTotpVerificationCodeController", handler(j, c, func(ctx context.Context, in FactorInput) any {
		return factorReply(ctx, s.DeleteFactor(ctx, action.Input(in), true), true, false)
	})); err != nil {
		return err
	}
	if err := route(out, "DELETE", "/user/deleteUserEmailAuthenticator", handler(j, c, func(ctx context.Context, in FactorInput) any {
		return factorReply(ctx, s.DeleteFactor(ctx, action.Input(in), false), false, false)
	})); err != nil {
		return err
	}
	return nil
}
