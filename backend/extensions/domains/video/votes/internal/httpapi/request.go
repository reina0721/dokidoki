package httpapi

import (
	"math"
	"net/http"
)

func voteID(w http.ResponseWriter, r *http.Request, cookies Cookies, codec JSON, label string) (int64, bool) {
	var data struct {
		ID any `json:"videoId"`
	}
	typed, ok := codec.Decode(w, r, &data, true)
	if !ok {
		return 0, false
	}
	var id int64
	if typed {
		switch n := data.ID.(type) {
		case float64:
			if n > 0 && n < math.MaxInt64 {
				id = int64(n)
			}
		case string:
			id, _ = cookies.DecimalPrefix(n)
		}
	}
	if id <= 0 {
		codec.Write(w, Reply{Message: label + "失败，参数异常"})
		return 0, false
	}
	return id, true
}
