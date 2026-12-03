package httpapi

import (
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/transport"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/catalog"
)

type JSON interface {
	Decode(http.ResponseWriter, *http.Request, any, bool) (bool, bool)
	Encode(http.ResponseWriter, any)
	Write(http.ResponseWriter, any)
}
type Subject = struct {
	UUID string
	UID  *int64
}
type Guard interface {
	Protect(bool, func(http.ResponseWriter), func(http.ResponseWriter, *http.Request, Subject) (func(), bool)) http.HandlerFunc
}
type Validator interface{ ValidDTO(any, ...string) bool }
type Patterns interface{ Classify(string) (bool, bool) }
type Handler struct {
	Catalog   catalog.Catalog
	JSON      JSON
	Guard     Guard
	Validator Validator
}
type reply struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Result  any    `json:"result,omitempty"`
}

func (h Handler) Register(out transport.Routes) error {
	for _, item := range []struct {
		method, path string
		handle       http.HandlerFunc
	}{
		{"POST", "/video/tag/create", transport.CookieMutation(h.create())}, {"GET", "/video/tag/search", h.search}, {"POST", "/video/tag/get", h.byID},
	} {
		id := item.method + " " + item.path
		if err := out.AddRoute(transport.Route{ID: id, Method: item.method, Path: item.path, OperationOwner: "video-tag", OperationName: id, Handle: item.handle}); err != nil {
			return err
		}
	}
	return nil
}

func (h Handler) result(w http.ResponseWriter, action string, selection catalog.Selection) {
	if selection.State == catalog.InvalidInput {
		h.JSON.Write(w, reply{Message: action + "视频 TAG 时出错，参数错误"})
		return
	}
	if selection.State == catalog.InvalidPattern {
		h.JSON.Write(w, reply{Message: "搜索视频 TAG 时出错，未知原因"})
		return
	}
	if selection.State != catalog.Completed {
		h.JSON.Write(w, reply{Message: action + "视频 TAG 时出错，数据查询出错"})
		return
	}
	type tag struct {
		ID           objectID   `json:"_id,omitempty"`
		TagID        int64      `json:"tagId"`
		TagNameList  []language `json:"tagNameList"`
		EditDateTime int64      `json:"editDateTime,omitempty"`
	}
	items := selection.Tags
	rows := make([]tag, len(items))
	for i, item := range items {
		rows[i] = tag{objectID(item.ID), item.TagID, renderLanguages(item.TagNameList), item.EditDateTime}
	}
	message := action + "视频 TAG 成功"
	if len(rows) == 0 {
		message = action + "视频 TAG 的结果为空"
	}
	h.JSON.Write(w, reply{Success: true, Message: message, Result: rows})
}
