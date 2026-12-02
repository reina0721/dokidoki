package http

import (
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
		reply := Reply{Success: result.Success, Message: result.Message, UUID: result.UUID, UID: result.UID, Token: result.Token}
		if reply.Success {
			e.cookies.Write(w, Cookies{UID: strconv.FormatInt(*reply.UID, 10), UUID: reply.UUID, Token: reply.Token, Email: in.Email, BootstrapHint: "undefined"})
		}
		return reply
	})
}
