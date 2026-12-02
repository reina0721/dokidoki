package http

import (
	stdhttp "net/http"
)

func (e endpoints) email() stdhttp.HandlerFunc {
	return accountBody(e.web, func(w stdhttp.ResponseWriter, r *stdhttp.Request, in EmailChange) Reply {
		c := e.cookies.Read(r)
		reply := e.actions.ChangeEmail(r.Context(), c.UUID, c.Token, in)
		if reply.Success {
			e.cookies.WriteEmail(w, in.New)
		}
		return reply
	})
}

func (e endpoints) password() stdhttp.HandlerFunc {
	return accountBody(e.web, func(_ stdhttp.ResponseWriter, r *stdhttp.Request, in PasswordChange) Reply {
		c := e.cookies.Read(r)
		return e.actions.ChangePassword(r.Context(), c.UUID, c.Token, in)
	})
}

func (e endpoints) recover() stdhttp.HandlerFunc {
	return accountBody(e.web, func(_ stdhttp.ResponseWriter, r *stdhttp.Request, in PasswordRecovery) Reply {
		return e.actions.RecoverPassword(r.Context(), in)
	})
}
