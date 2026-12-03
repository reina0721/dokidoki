package http

import (
	"context"
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/relations"
)

type FeedReply struct {
	Success        bool   `json:"success"`
	Message        string `json:"message"`
	FollowingCount *int64 `json:"followingCount,omitempty"`
	FollowerCount  *int64 `json:"followerCount,omitempty"`
	TotalCount     *int64 `json:"totalCount,omitempty"`
	Result         any    `json:"result,omitempty"`
}

func renderChange(ctx context.Context, r relations.Change) FeedReply {
	op := "关注用户"
	if r.Remove {
		op = "取消关注用户"
	}
	switch r.State {
	case relations.Changed:
		return FeedReply{Success: true, Message: op + "成功！"}
	case relations.InvalidTarget:
		return FeedReply{Message: op + "失败：参数不合法。"}
	case relations.Self:
		if r.Remove {
			return FeedReply{Message: "取消关注用户失败：不能取消关注自己。"}
		}
		return FeedReply{Message: "关注用户失败：不能自己关注自己。"}
	case relations.OriginRejected:
		transport.ReportResult(ctx, transport.BusinessFailure)
		return FeedReply{Message: op + "失败，非法用户"}
	case relations.SessionRejected:
		return FeedReply{Message: op + "失败，非法用户"}
	case relations.TargetAbsent:
		return FeedReply{Message: op + "失败，被关注用户不存在。"}
	case relations.AlreadyFollowing:
		return FeedReply{Message: "关注用户失败，用户已被关注。"}
	case relations.NotFollowing:
		return FeedReply{Message: "取消关注用户失败，读取关注数据失败。"}
	case relations.ArchiveFailed:
		return FeedReply{Message: "取消关注用户失败，记录处理失败。"}
	default:
		return FeedReply{Message: op + "时出错：未知原因。"}
	}
}
func renderTotals(r relations.Totals) FeedReply {
	switch r.State {
	case relations.Read:
		return FeedReply{Success: true, Message: "获取关注统计成功", FollowingCount: &r.Following, FollowerCount: &r.Fans}
	case relations.InvalidPage:
		return FeedReply{Message: "获取关注统计失败：参数不合法"}
	case relations.MissingTarget:
		return FeedReply{Message: "获取关注统计失败：目标用户不存在"}
	default:
		return FeedReply{Message: "获取关注统计失败，查询数据失败"}
	}
}
func renderPage(r relations.Page) FeedReply {
	kind := "关注列表"
	if r.Fans {
		kind = "粉丝列表"
	}
	switch r.State {
	case relations.Read:
		return FeedReply{Success: true, Message: "获取" + kind + "成功", TotalCount: &r.Count, Result: listRows(r.Rows)}
	case relations.InvalidPage:
		return FeedReply{Message: "获取" + kind + "失败：参数不合法"}
	case relations.MissingTarget:
		return FeedReply{Message: "获取关注列表失败：目标用户不存在"}
	case relations.Private:
		return FeedReply{Message: "获取" + kind + "失败：没有权限查看该用户的" + kind}
	default:
		return FeedReply{Message: "获取" + kind + "失败：查询数据失败"}
	}
}

type listRow struct {
	ID       json.RawMessage `json:"_id,omitempty"`
	Avatar   json.RawMessage `json:"avatar,omitempty"`
	Created  json.RawMessage `json:"followingCreateTime,omitempty"`
	UID      json.RawMessage `json:"uid,omitempty"`
	Nickname json.RawMessage `json:"userNickname,omitempty"`
	Username json.RawMessage `json:"username,omitempty"`
}

func listRows(rows []relations.Row) []listRow {
	if rows == nil {
		return nil
	}
	out := make([]listRow, len(rows))
	for i, row := range rows {
		out[i] = listRow(row)
	}
	return out
}
