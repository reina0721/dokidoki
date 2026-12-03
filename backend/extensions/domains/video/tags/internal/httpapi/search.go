package httpapi

import "net/http"

func (h Handler) search(w http.ResponseWriter, r *http.Request) {
	pattern := r.URL.Query().Get("tagName")
	h.result(w, "搜索", h.Catalog.Search(r.Context(), pattern))
}
