package httpapi

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/internal/folders"
	"net/http"
)

func (h Handlers) uid(raw string) int64 {
	uid, ok := h.Cookies.DecimalPrefix(raw)
	if !ok {
		return -1
	}
	return uid
}
func (h Handlers) List(w http.ResponseWriter, r *http.Request) {
	c := h.Cookies.Read(r)
	build := func() any { return renderList(h.Service.Folders(r.Context(), h.uid(c.UID), c.Token)) }
	if h.Lists != nil {
		h.Lists.WriteList(w, r, build, renderList(folders.Listing{Outcome: folders.ListFailed}))
		return
	}
	h.JSON.Write(w, build())
}
