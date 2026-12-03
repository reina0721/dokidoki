package httpapi

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/history"
	"net/http"
)

func (h Handlers) uid(raw string) int64 {
	uid, ok := h.Cookies.DecimalPrefix(raw)
	if !ok {
		return -1
	}
	return uid
}
func (h Handlers) Filter(w http.ResponseWriter, r *http.Request) {
	c := h.Cookies.Read(r)
	build := func() any {
		return renderList(h.Service.History(r.Context(), h.uid(c.UID), c.Token, r.URL.Query().Get("videoTitle")))
	}
	if h.Lists != nil {
		h.Lists.WriteList(w, r, build, renderList(history.Listing{Outcome: history.ReadFailed}))
		return
	}
	h.JSON.Write(w, build())
}
