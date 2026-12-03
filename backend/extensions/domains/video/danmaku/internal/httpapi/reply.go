package httpapi

import "github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/playback"

type Reply struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Danmaku any    `json:"danmaku,omitempty"`
}

func renderEmission(r playback.Emission) Reply {
	switch r.State {
	case playback.ActorUnavailable:
		return Reply{Message: "弹幕发送失败，用户ID不存在"}
	case playback.VideoUnavailable:
		return Reply{Message: "弹幕发送失败，检查视频是否被屏蔽失败"}
	case playback.AuthorUnavailable:
		return Reply{Message: "弹幕发送失败，检查视频是否被屏蔽失败"}
	case playback.RelationUnavailable:
		return Reply{Message: "弹幕发送失败，检查视频是否被屏蔽失败"}
	case playback.BlockedByAuthor:
		return Reply{Message: "弹幕发送失败，用户被其他用户屏蔽"}
	case playback.AuthorBlocked:
		return Reply{Message: "弹幕发送失败，用户已屏蔽上传者"}
	case playback.Sent:
		return Reply{Success: true, Message: "弹幕发送成功！", Danmaku: Input(r.Input)}
	default:
		return Reply{Message: "弹幕发送失败，存储弹幕数据失败"}
	}
}
func renderListing(list playback.Listing) Reply {
	if list.Err != nil {
		return Reply{Message: "获取弹幕列表失败，查询失败"}
	}
	message := "获取弹幕列表成功"
	if len(list.Rows) == 0 {
		message = "弹幕列表为空"
	}
	return Reply{Success: true, Message: message, Danmaku: presentPage(list.Rows)}
}
