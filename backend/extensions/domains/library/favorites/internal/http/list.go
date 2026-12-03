package httpapi

import "net/http"

func (h Handlers) uid(raw string) int64 {
	uid, ok := h.Cookies.DecimalPrefix(raw)
	if !ok {
		return -1
	}
	return uid
}
func (h Handlers) List(w http.ResponseWriter, r *http.Request) {
	c := h.Cookies.Read(r)
	h.JSON.Write(w, renderList(h.Service.Folders(r.Context(), h.uid(c.UID), c.Token)))
}
