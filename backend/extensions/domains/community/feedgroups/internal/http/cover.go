package httpapi

import (
	"net/http"
)

func (h Handler) writeCover(w http.ResponseWriter, r *http.Request, owner string) {
	reply := h.Cover(r.Context(), owner)
	if reply == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	h.JSON.Write(w, reply)
}
