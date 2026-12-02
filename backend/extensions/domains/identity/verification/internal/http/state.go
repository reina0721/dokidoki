package factorhttp

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

type State interface {
	FactorState(ctx context.Context, uuid, token, email string, byEmail bool) (bool, string, *bool, string, *int64)
}
type FactorOperations interface {
	CreateFactor(ctx context.Context, in FactorInput, isTOTP bool) FactorResponse
	ConfirmTOTP(ctx context.Context, in FactorInput) FactorResponse
	DeleteFactor(ctx context.Context, in FactorInput, isTOTP bool) FactorResponse
}

type Mail interface {
	SendCode(context.Context, FactorInput, bool) SendCodeResponse
}

func Add(out transport.Routes, j JSON, c Cookies, state State, s FactorOperations, sender Mail) error {
	if err := addStates(out, j, c, state); err != nil {
		return err
	}
	if err := addDevices(out, j, c, s); err != nil {
		return err
	}
	return addSend(out, j, c, sender)
}
func addStates(out transport.Routes, j JSON, c Cookies, s State) error {
	read := func(byEmail bool) func(context.Context, FactorInput) any {
		return func(ctx context.Context, in FactorInput) any {
			ok, message, have, kind, created := s.FactorState(ctx, in.UUID, in.Token, in.Email, byEmail)
			return FactorResponse{Success: ok, Message: message, Have2FA: have, Type: kind, Created: created}
		}
	}
	if err := route(out, "GET", "/user/checkUserHave2FAByEmail", handler(j, c, read(true))); err != nil {
		return err
	}
	if err := route(out, "GET", "/user/checkUserHave2FAByUUID", handler(j, c, read(false))); err != nil {
		return err
	}
	return nil
}
