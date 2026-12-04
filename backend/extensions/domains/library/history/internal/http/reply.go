package httpapi

import (
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/history"
)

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
			return reply{Success: true, Message: "用户的浏览历史为空", Result: historyCards(r.Entries)}
		}
		return reply{Message: "获取用户浏览历史成功", Success: true, Result: historyCards(r.Entries)}
	case history.TitleInvalid:
		return reply{Message: "获取用户浏览历史时出错，请求参数不合法"}
	case history.SessionRejected:
		return reply{Message: "获取用户浏览历史时出错，用户校验失败"}
	case history.ReadFailed:
		return reply{Message: "获取用户浏览历史时出错，获取用户浏览历史数据失败"}
	}
	return reply{Message: "获取用户浏览历史时出错，获取用户浏览历史数据失败"}
}

type historyCard struct {
	RecordID    json.RawMessage `json:"_id,omitempty"`
	Anchor      json.RawMessage `json:"anchor,omitempty"`
	Category    json.RawMessage `json:"category,omitempty"`
	Description json.RawMessage `json:"description,omitempty"`
	Duration    json.RawMessage `json:"duration,omitempty"`
	ID          json.RawMessage `json:"id,omitempty"`
	Image       json.RawMessage `json:"image,omitempty"`
	LastUpdated json.RawMessage `json:"lastUpdateDateTime,omitempty"`
	Title       json.RawMessage `json:"title,omitempty"`
	UID         json.RawMessage `json:"uid,omitempty"`
	UploadDate  json.RawMessage `json:"uploadDate,omitempty"`
	Uploader    json.RawMessage `json:"uploader,omitempty"`
	UploaderID  json.RawMessage `json:"uploaderId,omitempty"`
	VideoID     json.RawMessage `json:"videoId,omitempty"`
	Watched     json.RawMessage `json:"watchedCount,omitempty"`
}

func historyCards(rows []api.Card) []historyCard {
	if rows == nil {
		return nil
	}
	out := make([]historyCard, len(rows))
	for i, row := range rows {
		out[i] = historyCard(row)
	}
	return out
}
