package httpapi

import "net/http"

func (h Handler) byID(w http.ResponseWriter, r *http.Request) {
	var input struct {
		IDs []float64 `json:"tagId"`
	}
	typed, ok := h.JSON.Decode(w, r, &input, true)
	if !ok {
		return
	}
	if !typed || len(input.IDs) == 0 {
		h.JSON.Write(w, reply{Message: "获取视频 TAG 时出错，参数错误"})
		return
	}
	rows, err := h.Store.ByIDs(r.Context(), input.IDs)
	h.result(w, "获取", rows, err)
}
