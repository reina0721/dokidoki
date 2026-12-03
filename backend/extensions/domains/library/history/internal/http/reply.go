package httpapi

import "github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/history"

type reply struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Result  any    `json:"result,omitempty"`
}

func renderMerge(r history.MergeResult) reply {
	switch r.Outcome {
	case history.Merged:
		return reply{Message: "更新或创建用户浏览历史成功", Success: true, Result: r.Entry}
	case history.AccountUnreadable:
		return reply{Message: "更新或创建用户浏览历史时出错，用户校验失败"}
	case history.OriginRejected:
		return reply{Message: "更新或创建用户浏览历史时出错，用户校验失败"}
	case history.EntryInvalid:
		return reply{Message: "更新或创建用户浏览历史时出错，参数不合法"}
	case history.OwnerMismatch:
		return reply{Message: "更新或创建用户浏览历史时出错，更新历史记录的目标用户与当前登录用户不一致，不允许更新其他用户的历史记录！"}
	case history.MissingSession:
		return reply{Message: "更新或创建用户浏览历史时出错，用户校验失败"}
	case history.MissingUID:
		return reply{Message: "更新或创建用户浏览历史时出错，UID 不存在"}
	case history.MergeFailed:
		return reply{Message: "更新或创建用户浏览历史时出错，插入数据时出错"}
	}
	return reply{Message: "更新或创建用户浏览历史时出错，插入数据时出错"}
}
func renderList(r history.Listing) reply {
	switch r.Outcome {
	case history.Listed:
		if len(r.Entries) == 0 {
			return reply{Success: true, Message: "用户的浏览历史为空", Result: r.Entries}
		}
		return reply{Message: "获取用户浏览历史成功", Success: true, Result: r.Entries}
	case history.TitleInvalid:
		return reply{Message: "获取用户浏览历史时出错，请求参数不合法"}
	case history.SessionRejected:
		return reply{Message: "获取用户浏览历史时出错，用户校验失败"}
	case history.ReadFailed:
		return reply{Message: "获取用户浏览历史时出错，获取用户浏览历史数据失败"}
	}
	return reply{Message: "获取用户浏览历史时出错，获取用户浏览历史数据失败"}
}
