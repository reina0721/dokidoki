package httpapi

import "github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/internal/folders"

type reply struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Result  any    `json:"result,omitempty"`
}

func renderCreation(r folders.Creation) reply {
	switch r.Outcome {
	case folders.Created:
		return reply{Message: "创建收藏夹成功", Success: true, Result: present(*r.Folder)}
	case folders.TitleInvalid:
		return reply{Message: "创建收藏夹失败，数据校验失败"}
	case folders.SessionRejected:
		return reply{Message: "创建收藏夹失败，用户校验失败"}
	case folders.OriginRejected:
		return reply{Message: "创建收藏夹失败，用户校验失败"}
	case folders.FieldInvalid:
		return reply{Message: "创建收藏夹失败，数据存储时出错"}
	case folders.StoreFailed:
		return reply{Message: "创建收藏夹失败，数据存储时出错"}
	}
	return reply{Message: "创建收藏夹失败，数据存储时出错"}
}
func renderList(r folders.Listing) reply {
	switch r.Outcome {
	case folders.Listed:
		if len(r.Folders) == 0 {
			return reply{Success: true, Message: "收藏夹列表为空", Result: presentFolders(r.Folders)}
		}
		return reply{Message: "获取收藏夹列表成功", Success: true, Result: presentFolders(r.Folders)}
	case folders.SessionRejected:
		return reply{Message: "获取收藏夹失败，用户校验失败"}
	case folders.ListFailed:
		return reply{Message: "获取收藏夹失败，请求收藏夹数据时出错"}
	}
	return reply{Message: "获取收藏夹失败，请求收藏夹数据时出错"}
}
