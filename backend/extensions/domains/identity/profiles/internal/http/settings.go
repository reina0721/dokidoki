package httpapi

import (
	"net/http"
)

func (h Handlers) settings(r *routeList) {
	r.Post("/user/settings", func(w http.ResponseWriter, r *http.Request) {
		body, ok := h.body(w, r)
		if !ok {
			return
		}
		c := h.Cookies.Read(r)
		h.write(w, h.Settings.GetSettings(r.Context(), profileFallback(c.UUID, body, "uuid"), profileFallback(c.Token, body, "token")))
	})
	r.Post("/user/settings/update", func(w http.ResponseWriter, r *http.Request) {
		body, ok := h.body(w, r)
		if !ok {
			return
		}
		c := h.Cookies.Read(r)
		uid, ok := h.Cookies.DecimalPrefix(c.UID)
		if !ok {
			uid = -1
		}
		h.write(w, h.Settings.UpdateSettings(r.Context(), uid, c.Token, body))
	})
}
