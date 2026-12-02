package httpapi

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
	"net/http"
	"strconv"
)

func (h Handlers) self(r *routeList) {
	r.Post("/user/self", func(w http.ResponseWriter, r *http.Request) {
		body, ok := h.body(w, r)
		if !ok {
			return
		}
		c := h.Cookies.Read(r)
		reply := h.Profile.Self(r.Context(), profileFallback(c.UUID, body, "uuid"), profileFallback(c.Token, body, "token"))
		if row, ok := reply.Result.(profile.Fields); reply.Success && ok {
			uid, ok := profileNumber(row["uid"])
			hint, _ := row["userDataBootstrapHint"].(string)
			if ok && admission.AllowOrigin(r.Context(), h.Policy, admission.Guarded) {
				h.Cookies.Refresh(w, strconv.FormatInt(uid, 10), hint)
			}
		} else if admission.AllowOrigin(r.Context(), h.Policy, admission.Guarded) {
			h.Cookies.Clear(w)
		}
		h.write(w, reply)
	})
	r.Post("/user/getUserBootstrapDataByHintController", func(w http.ResponseWriter, r *http.Request) {
		body, ok := h.body(w, r)
		if !ok {
			return
		}
		c := h.Cookies.Read(r)
		uid := int64(-1)
		rawUID := profileFallback(c.UID, body, "uid")
		if rawUID != "" {
			if n, valid := h.Cookies.DecimalPrefix(rawUID); valid {
				uid = n
			}
		} else if n, valid := profileNumber(body["uid"]); valid && n != 0 {
			uid = n
		}
		h.write(w, h.Profile.Bootstrap(r.Context(), uid, profileFallback(c.BootstrapHint, body, "userDataBootstrapHint")))
	})
	r.Get("/user/info", func(w http.ResponseWriter, r *http.Request) {
		uid, ok := h.Cookies.DecimalPrefix(r.URL.Query().Get("uid"))
		if !ok {
			uid = -1
		}
		c := h.Cookies.Read(r)
		h.write(w, h.Profile.Public(r.Context(), uid, c.UUID, c.Token))
	})
	r.Get("/user/exists", func(w http.ResponseWriter, r *http.Request) {
		raw := r.URL.Query().Get("uid")
		if raw == "" {
			raw = "-1"
		}
		uid, ok := h.Cookies.DecimalPrefix(raw)
		h.write(w, h.Profile.Exists(r.Context(), uid, ok))
	})
	r.Get("/user/checkUsername", func(w http.ResponseWriter, r *http.Request) {
		h.write(w, h.Profile.Username(r.Context(), r.URL.Query().Get("username"), ""))
	})
}
