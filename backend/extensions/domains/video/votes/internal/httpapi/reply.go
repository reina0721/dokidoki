package httpapi

import (
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/ballot"
)

type Reply struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Up      *int64 `json:"videoUpvoteCount,omitempty"`
	Down    *int64 `json:"videoDownvoteCount,omitempty"`
}

func actionLabels(direction ballot.Direction, action ballot.Action) (string, string) {
	label := "点赞"
	if direction == ballot.Down {
		label = "点踩"
	}
	operation := "视频" + label
	if action == ballot.Cancel {
		operation = "取消" + operation
	}
	return label, operation
}
func Render(result ballot.Result) Reply {
	label, operation := actionLabels(result.Direction, result.Action)
	if result.Err != nil {
		reason := "未知错误"
		switch {
		case errors.Is(result.Err, api.ErrMissingUID):
			reason = "获取用户 UID 失败"
		case errors.Is(result.Err, api.ErrInvalidSession):
			reason = "用户校验未通过"
		case errors.Is(result.Err, api.ErrAbsent):
			reason = "用户未" + label
		case errors.Is(result.Err, api.ErrExists):
			reason = "用户已" + label
		}
		return Reply{Message: operation + "失败，" + reason}
	}
	out := Reply{Success: true, Message: operation + "成功"}
	if result.Direction == ballot.Down {
		out.Down = &result.Count
	} else {
		out.Up = &result.Count
	}
	return out
}
