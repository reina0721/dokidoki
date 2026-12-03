package http

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	stdhttp "net/http"
	"strconv"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
)

type Cookies = struct{ UID, UUID, Token, Email, BootstrapHint string }
type CookiePolicy interface {
	Read(*stdhttp.Request) Cookies
	DecimalPrefix(string) (int64, bool)
	Write(stdhttp.ResponseWriter, Cookies)
	Clear(stdhttp.ResponseWriter)
	WriteEmail(stdhttp.ResponseWriter, string)
}
type JSON interface {
	Read(stdhttp.ResponseWriter, *stdhttp.Request, any) bool
	Write(stdhttp.ResponseWriter, any)
}

func accountBody[T any](webbody JSON, action func(stdhttp.ResponseWriter, *stdhttp.Request, T) Reply) stdhttp.HandlerFunc {
	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		var input T
		if !webbody.Read(w, r, &input) {
			return
		}
		writeReply(r.Context(), webbody, w, action(w, r, input))
	}
}

func accountCookieUID(cookies CookiePolicy, c Cookies) int64 {
	uid, ok := cookies.DecimalPrefix(c.UID)
	if !ok {
		return -1
	}
	return uid
}
func (e endpoints) register() stdhttp.HandlerFunc {
	return accountBody(e.web, func(w stdhttp.ResponseWriter, r *stdhttp.Request, in Registration) Reply {
		result := e.actions.Register(r.Context(), api.RegistrationInput{
			Email: in.Email, Username: in.Username, VerificationCode: in.VerificationCode,
			PasswordHash: in.PasswordHash, InvitationCode: in.InvitationCode,
			PasswordHint: in.PasswordHint, Nickname: in.Nickname,
		})
		reply := registrationReply(result)
		if reply.Success {
			e.cookies.Write(w, Cookies{UID: strconv.FormatInt(*reply.UID, 10), UUID: reply.UUID, Token: reply.Token, Email: in.Email, BootstrapHint: "undefined"})
		}
		return reply
	})
}

func registrationReply(result api.RegistrationResult) Reply {
	var message string
	switch result.State {
	case api.AccountRegistered:
		return Reply{Success: true, Message: "用户注册成功", UUID: result.UUID, UID: result.UID, Token: result.Token}
	case api.RegistrationInvalid, api.RegistrationOriginDenied, api.RegistrationBusy:
		message = "用户注册失败：提交的用户信息不合法"
	case api.InvitationCheckFailed, api.InvitationUnavailable:
		message = "用户注册失败：未提供邀请码或邀请码无效"
	case api.RegistrationEmailTaken:
		message = "用户注册失败：用户邮箱重复"
	case api.RegistrationEmailCheckFailed:
		message = "用户注册失败：用户邮箱查重时出现异常"
	case api.RegistrationProofFailed:
		message = "用户注册失败：用户邮箱查重时出现异常：" + ProofFailureText
	default:
		message = "用户注册失败：无法保存用户资料"
	}
	reply := Reply{Message: message}
	if result.Disposition != fault.NoFailure {
		reply.result = transport.FailureKind(result.Disposition)
		return reply
	}
	if result.Cause != nil {
		return reply.Failed(result.Cause)
	}
	switch result.State {
	case api.RegistrationInvalid, api.RegistrationOriginDenied, api.RegistrationBusy, api.InvitationUnavailable, api.RegistrationEmailTaken:
		return reply.Rejected()
	default:
		return reply.Unavailable()
	}
}
