package profile

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/identity"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Store interface {
	Self(context.Context, string, string) (Fields, error)
	Bootstrap(context.Context, int64, string) (Fields, error)
	PublicProfile(context.Context, int64, string, string) (Fields, Visibility, error)
	Exists(context.Context, int64) (bool, error)
	SaveProfile(context.Context, string, int64, Fields) (Fields, error)
}
type Service struct {
	Clock    clock.Source
	Names    api.Names
	Store    Store
	Accounts identity.Accounts
}

func (s Service) Self(ctx context.Context, uuid, token string) Reply {
	if uuid == "" || token == "" {
		return Reply{Message: "通过 UUID 获取用户信息失败，uuid 或 token 为空"}
	}
	row, err := s.Store.Self(ctx, uuid, token)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return Reply{Message: "通过 UUID 获取用户信息时失败，用户的 token 校验未通过，非法用户！"}
	}
	if err != nil {
		return Reply{Message: "通过 UID 获取用户信息时失败，查询数据时出错"}
	}
	return Reply{Success: true, Message: "获取用户信息成功", Result: row}
}

func (s Service) Bootstrap(ctx context.Context, uid int64, hint string) Reply {
	if hint == "" {
		return Reply{Message: "根据 uid 和标识获取用户初始化数据失败，uid 或 userDataBootstrapHint 为空"}
	}
	row, err := s.Store.Bootstrap(ctx, uid, hint)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return Reply{Message: "根据 uid 和标识获取用户初始化数据失败，用户的 userDataBootstrapHint 校验未通过，非法用户！"}
	}
	if err != nil {
		return Reply{Message: "通过 UID 获取用户信息时失败，查询数据时出错"}
	}
	return Reply{Success: true, Message: "获取用户信息成功", Result: row}
}

func (s Service) Public(ctx context.Context, uid int64, viewer, token string) Reply {
	row, state, err := s.Store.PublicProfile(ctx, uid, viewer, token)
	out := Reply{IsBlocked: &state.Blocked, IsBlockedByOther: &state.ByOther, IsHidden: &state.Hidden}
	switch {
	case err != nil:
		out.Message = "获取用户信息时失败，结果异常"
	case state.Blocked && state.ByOther:
		out.Success = true
		out.Message = "获取用户信息时失败，你与该用户已双向屏蔽"
	case state.Blocked:
		out.Success = true
		out.Message = "获取用户信息时失败，你已屏蔽该用户"
	default:
		out.Success = true
		out.Message = "获取用户信息成功"
		out.Result = row
	}
	return out
}

func (s Service) Exists(ctx context.Context, uid int64, valid bool) Reply {
	exists := false
	out := Reply{Exists: &exists, Message: "获取用户是否存在时失败，请求参数不合法"}
	if !valid || uid == 0 {
		return out
	}
	ok, err := s.Store.Exists(ctx, uid)
	if err != nil {
		out.Message = "获取用户是否存在时失败，查询失败"
		return out
	}
	exists = ok
	out.Success = true
	if ok {
		out.Message = "用户存在"
	} else {
		out.Message = "用户不存在"
	}
	return out
}
