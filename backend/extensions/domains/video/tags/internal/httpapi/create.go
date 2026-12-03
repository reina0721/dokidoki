package httpapi

import (
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/catalog"
	"net/http"
)

func (h Handler) create() http.HandlerFunc {
	reject := func(w http.ResponseWriter) {
		h.JSON.Encode(w, map[string]any{"success": false, "message": "创建视频 TAG 时出错，用户未登录或未通过验证"})
	}
	return h.Guard.Protect(true, reject, func(w http.ResponseWriter, r *http.Request, _ Subject) (func(), bool) {
		var input struct {
			Encoded json.RawMessage `json:"tagNameList"`
			Names   []language      `json:"-" validate:"min=1,dive"`
		}
		typed, ok := h.JSON.Decode(w, r, &input, true)
		if !ok {
			return nil, false
		}
		if !typed || json.Unmarshal(input.Encoded, &input.Names) != nil || !h.Validator.ValidDTO(input) {
			h.JSON.Write(w, reply{Message: "创建视频 TAG 时出错，请求参数不正确"})
			return nil, false
		}
		return func() {
			creation := h.Catalog.Create(r.Context(), languages(input.Names))
			if creation.State == catalog.InvalidInput {
				h.JSON.Write(w, reply{Message: "创建视频 TAG 时出错，请求参数不正确"})
				return
			}
			if creation.State != catalog.Completed {
				h.JSON.Write(w, reply{Message: "创建视频 TAG 时出错，获取 TAG 编号时出错"})
				return
			}
			h.JSON.Write(w, reply{Success: true, Message: "创建视频 TAG 成功", Result: map[string]any{"tagId": creation.ID, "tagNameList": input.Encoded}})
		}, true
	})
}
