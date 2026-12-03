package httpapi

import "net/http"

func (h ReadHandlers) search(w http.ResponseWriter, r *http.Request) {
	writePage(r.Context(), w, h.JSON, h.Service.Search(r.Context(), r.URL.Query().Get("keyword")))
}
func (h ReadHandlers) tags(w http.ResponseWriter, r *http.Request) {
	var input map[string]any
	if h.JSON.Read(w, r, &input) {
		writePage(r.Context(), w, h.JSON, h.Service.Tags(r.Context(), tagIDs(input)))
	}
}
