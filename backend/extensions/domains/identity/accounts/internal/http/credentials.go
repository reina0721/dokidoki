package http

import (
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/security"
	stdhttp "net/http"
)

func (e endpoints) email() stdhttp.HandlerFunc {
	return accountBody(e.web, func(w stdhttp.ResponseWriter, r *stdhttp.Request, in EmailChange) Reply {
		c := e.cookies.Read(r)
		reply := changeReply(e.actions.ChangeEmail(r.Context(), c.UUID, c.Token, security.EmailChange(in)))
		if reply.Success {
			e.cookies.WriteEmail(w, in.New)
		}
		return reply
	})
}

func (e endpoints) password() stdhttp.HandlerFunc {
	return accountBody(e.web, func(_ stdhttp.ResponseWriter, r *stdhttp.Request, in PasswordChange) Reply {
		c := e.cookies.Read(r)
		return changeReply(e.actions.ChangePassword(r.Context(), c.UUID, c.Token, security.PasswordChange(in)))
	})
}

func (e endpoints) recover() stdhttp.HandlerFunc {
	return accountBody(e.web, func(_ stdhttp.ResponseWriter, r *stdhttp.Request, in PasswordRecovery) Reply {
		return changeReply(e.actions.RecoverPassword(r.Context(), security.PasswordRecovery(in)))
	})
}

func changeReply(r security.Change) Reply {
	var reply Reply
	switch r.Code {
	case security.InvalidEmailChange:
		reply.Message = "用户邮箱更新失败，请求参数不合法"
	case security.EmailSessionUnavailable:
		reply.Message = "用户邮箱更新失败，用户不合法"
	case security.EmailOriginDenied:
		reply.Message = "用户邮箱更新失败，请求参数不合法"
	case security.EmailUnchanged:
		reply.Message = "更新用户邮箱失败，旧邮箱和新邮箱不能相同"
	case security.OldEmailMismatch:
		reply.Message = "更新用户邮箱失败，无法找到正确的用户"
	case security.EmailPasswordMismatch:
		reply.Message = "更新用户邮箱失败，用户密码不正确"
	case security.EmailPasswordCheckFailed:
		reply.Message = "更新用户邮箱失败，用户密码不正确"
	case security.OldEmailProofFailed:
		reply.Message = "更新用户邮箱失败，用户验证失败：" + ProofFailureText
	case security.NewEmailProofFailed:
		reply.Message = "更新用户邮箱失败，新邮箱验证码验证失败：" + ProofFailureText
	case security.EmailWriteFailed:
		reply.Message = "用户邮箱更新失败，更新用户身份时出错"
	case security.EmailChanged:
		reply.Message = "用户邮箱更新成功"
	case security.InvalidPasswordChange:
		reply.Message = "修改密码失败，参数不合法！"
	case security.PasswordSessionUnavailable:
		reply.Message = "修改密码失败，用户验证未通过！"
	case security.PasswordOriginDenied:
		reply.Message = "修改密码失败，参数不合法！"
	case security.PasswordHashBusy:
		reply.Message = "修改密码时出错，更新密码失败"
	case security.PasswordProofFailed:
		reply.Message = "修改密码失败，2FA 验证未通过：" + ProofFailureText
	case security.OldPasswordMismatch:
		reply.Message = "修改密码失败，旧密码不正确"
	case security.OldPasswordCheckFailed:
		reply.Message = "修改密码失败，旧密码不正确"
	case security.PasswordWriteFailed:
		reply.Message = "修改密码时出错，更新密码失败"
	case security.PasswordChanged:
		reply.Message = "密码已更新！"
	case security.InvalidRecovery:
		reply.Message = "找回密码失败，参数不合法！"
	case security.RecoveryOriginDenied:
		reply.Message = "找回密码失败，参数不合法！"
	case security.RecoveryHashBusy:
		reply.Message = "找回密码失败，更新密码失败"
	case security.RecoveryProofFailed:
		reply.Message = "找回密码时出错，验证失败：" + ProofFailureText
	case security.RecoveryWriteFailed:
		reply.Message = "找回密码失败，更新密码失败"
	case security.PasswordRecovered:
		reply.Message = "找回密码成功，密码已更新！"
	default:
		return Result(false, "修改密码时出错，更新密码失败").Unavailable()
	}
	if r.Committed() {
		reply.Success = true
		return reply
	}
	reply.result = transport.FailureKind(r.Disposition)
	return reply
}
