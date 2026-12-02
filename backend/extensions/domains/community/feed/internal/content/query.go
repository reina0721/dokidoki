package content

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/http"
)

type Subject = struct {
	UUID string
	UID  *int64
}
type Identity interface {
	ValidSession(context.Context, Subject, string) (bool, error)
}
type Source interface {
	Authors(ctx context.Context, owner, group string) ([]string, error)
	Content(ctx context.Context, authors []string, page, size int64) (int64, []map[string]any, error)
}
type Feed struct {
	Store    Source
	Identity Identity
}

func (s *Feed) Content(ctx context.Context, actor, token, group string, page, size int64) httpapi.FeedReply {
	reply := httpapi.FeedReply{IsLonely: false, Message: "获取动态内容失败，参数不合法"}
	if page < 0 || size < 1 || size > 200 {
		return reply
	}
	ok, err := s.Identity.ValidSession(ctx, Subject{UUID: actor}, token)
	if !ok || err != nil {
		reply.Message = "获取动态内容失败，非法用户"
		return reply
	}
	authors, err := s.Store.Authors(ctx, actor, group)
	if err != nil || len(authors) == 0 {
		reason, empty, failed := "noFollowing", "你没有关注任何用户", "获取动态内容失败，查询用户关注的用户失败"
		if group != "" {
			reason, empty, failed = "noUserInFeedGroup", "你选择动态分组中没有用户", "获取动态内容失败，查询动态分组中的用户失败"
		}
		reply.IsLonely = map[string]bool{reason: true}
		if err != nil {
			reply.Message = failed
			return reply
		}
		reply.Success, reply.Message, reply.Result = true, empty, httpapi.FeedContent{Content: []map[string]any{}}
		return reply
	}
	count, rows, err := s.Store.Content(ctx, authors, page, size)
	if err != nil {
		reply.Message = "获取动态内容失败，查询视频数据失败"
		return reply
	}
	reply.Success, reply.Message, reply.Result = true, "获取动态内容成功", httpapi.FeedContent{Count: count, Content: rows}
	if count == 0 {
		reply.Message = "获取动态内容成功，长度为零"
	}
	return reply
}
