package relations

import (
	"context"
	"errors"

	wire "github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/store"
)

func (s *Feed) Stats(ctx context.Context, uid int64) wire.FeedReply {
	if uid <= 0 {
		return wire.FeedReply{Message: "获取关注统计失败：参数不合法"}
	}
	target, err := s.Store.Target(ctx, uid)
	if errors.Is(err, store.ErrFollowTarget) {
		return wire.FeedReply{Message: "获取关注统计失败：目标用户不存在"}
	}
	if err != nil {
		return wire.FeedReply{Message: "获取关注统计失败，查询数据失败"}
	}
	following, fans, err := s.Store.Stats(ctx, target)
	if err != nil {
		return wire.FeedReply{Message: "获取关注统计失败，查询数据失败"}
	}
	return wire.FeedReply{Success: true, Message: "获取关注统计成功", FollowingCount: &following, FollowerCount: &fans}
}

func (s *Feed) List(ctx context.Context, viewer, token string, uid, page, size int64, fans bool) wire.FeedReply {
	kind := "关注列表"
	if fans {
		kind = "粉丝列表"
	}
	if uid <= 0 || page <= 0 || size <= 0 {
		return wire.FeedReply{Message: "获取" + kind + "失败：参数不合法"}
	}
	target, err := s.Store.Target(ctx, uid)
	if errors.Is(err, store.ErrFollowTarget) {
		return wire.FeedReply{Message: "获取关注列表失败：目标用户不存在"}
	}
	if err != nil {
		return wire.FeedReply{Message: "获取" + kind + "失败：查询数据失败"}
	}
	count, list, err := s.Store.List(ctx, target, viewer, token, fans, page, size)
	if errors.Is(err, store.ErrFollowPrivate) {
		return wire.FeedReply{Message: "获取" + kind + "失败：没有权限查看该用户的" + kind}
	}
	if err != nil {
		return wire.FeedReply{Message: "获取" + kind + "失败：查询数据失败"}
	}
	return wire.FeedReply{Success: true, Message: "获取" + kind + "成功", TotalCount: &count, Result: list}
}
