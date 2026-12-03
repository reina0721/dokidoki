package factorhttp

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/action"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

type State = api.FactorStates
type FactorOperations interface {
	CreateFactor(ctx context.Context, in action.Input, isTOTP bool) action.Factor
	ConfirmTOTP(ctx context.Context, in action.Input) action.Factor
	DeleteFactor(ctx context.Context, in action.Input, isTOTP bool) action.Factor
}

type Mail interface {
	SendCode(context.Context, action.Input, bool) action.Delivery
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
	byEmail := func(ctx context.Context, in FactorInput) any { return stateReply(ctx, s.StateByEmail(ctx, in.Email)) }
	bySession := func(ctx context.Context, in FactorInput) any {
		return stateReply(ctx, s.StateBySession(ctx, in.UUID, in.Token))
	}
	if err := route(out, "GET", "/user/checkUserHave2FAByEmail", handler(j, c, byEmail)); err != nil {
		return err
	}
	return route(out, "GET", "/user/checkUserHave2FAByUUID", handler(j, c, bySession))
}

func stateReply(ctx context.Context, state api.FactorState) FactorResponse {
	reply := FactorResponse{Have2FA: new(false)}
	outcome := transport.BusinessFailure
	if state.Cause != nil {
		outcome = transport.Failure(state.Cause)
	}
	switch state.Condition {
	case api.FactorEmailRequired:
		reply.Message = "通过 Email 检查用户是否已开启 2FA 身份验证器失败，邮箱为空"
	case api.FactorAccountUnavailable:
		reply.Message = "通过 Email 检查用户是否已开启 2FA 身份验证器失败，未找到用户数据"
	case api.FactorSessionUnavailable:
		reply.Message = "通过 UUID 检查用户是否已开启 2FA 身份验证器失败，非法用户"
	case api.FactorDisabled:
		reply.Success, reply.Message = true, "用户未开启 2FA"
	case api.FactorEmailEnabled:
		reply.Success, reply.Message, reply.Type = true, "用户已开启 Email 2FA", "email"
		*reply.Have2FA = true
	case api.FactorTOTPEnabled:
		reply.Success, reply.Message, reply.Type, reply.Created = true, "用户已开启 TOTP 2FA", "totp", state.Created
		*reply.Have2FA = true
	default:
		reply.Message = "获取 TOTP 身份验证器失败"
		if state.Cause == nil {
			outcome = transport.DependencyFailure
		}
	}
	Report(ctx, reply.Success, outcome)
	return reply
}
