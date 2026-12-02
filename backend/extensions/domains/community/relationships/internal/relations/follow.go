package relations

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	wire "github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/store"
)

type Store interface {
	Target(context.Context, int64) (string, error)
	Change(context.Context, string, string, int64, bool) error
	Stats(context.Context, string) (int64, int64, error)
	List(context.Context, string, string, string, bool, int64, int64) (int64, []map[string]any, error)
}
type Feed struct{ Store Store }

func (s *Feed) Target(ctx context.Context, uid int64) (string, error) {
	return s.Store.Target(ctx, uid)
}

func (s *Feed) Follow(ctx context.Context, uuid, token string, uid int64, remove bool) wire.FeedReply {
	op := "关注用户"
	if remove {
		op = "取消关注用户"
	}
	if uid <= 0 {
		return wire.FeedReply{Message: op + "失败：参数不合法。"}
	}
	err := s.Store.Change(ctx, uuid, token, uid, remove)
	switch {
	case err == nil:
		return wire.FeedReply{Success: true, Message: op + "成功！"}
	case errors.Is(err, store.ErrFollowSelf):
		if remove {
			return wire.FeedReply{Message: "取消关注用户失败：不能取消关注自己。"}
		}
		return wire.FeedReply{Message: "关注用户失败：不能自己关注自己。"}
	case errors.Is(err, store.ErrOriginDenied):
		transport.ReportResult(ctx, transport.BusinessFailure)
		return wire.FeedReply{Message: op + "失败，非法用户"}
	case errors.Is(err, store.ErrInvalidSession):
		return wire.FeedReply{Message: op + "失败，非法用户"}
	case errors.Is(err, store.ErrFollowTarget):
		return wire.FeedReply{Message: op + "失败，被关注用户不存在。"}
	case errors.Is(err, store.ErrFollowExists):
		return wire.FeedReply{Message: "关注用户失败，用户已被关注。"}
	case errors.Is(err, store.ErrFollowMissing):
		return wire.FeedReply{Message: "取消关注用户失败，读取关注数据失败。"}
	case errors.Is(err, store.ErrFollowArchive):
		return wire.FeedReply{Message: "取消关注用户失败，记录处理失败。"}
	default:
		return wire.FeedReply{Message: op + "时出错：未知原因。"}
	}
}
