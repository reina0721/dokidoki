package httpapi

import "net/http"

func (h Handler) search(w http.ResponseWriter, r *http.Request) {
	pattern := r.URL.Query().Get("tagName")
	if pattern == "" {
		h.JSON.Write(w, reply{Message: "搜索视频 TAG 时出错，参数错误"})
		return
	}
	if valid, _ := h.Patterns.Classify(pattern); !valid {
		h.JSON.Write(w, reply{Message: "搜索视频 TAG 时出错，未知原因"})
		return
	}
	rows, err := h.Store.Search(r.Context(), pattern)
	h.result(w, "搜索", rows, err)
}
