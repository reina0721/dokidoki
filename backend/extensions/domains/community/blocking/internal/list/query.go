package list

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/transport"

	wire "github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
)

type Store interface {
	List(context.Context, string, wire.BlockListQuery) ([]map[string]any, int64, error)
}
type Query struct {
	Store    Store
	Identity rules.Identity
}

func (b Query) List(ctx context.Context, uuid, token string, q wire.BlockListQuery) wire.BlockListReply {
	invalid := int64(-1)
	if uuid == "" || token == "" {
		transport.ReportResult(ctx, transport.BusinessFailure)
		return wire.BlockListReply{Message: "获取黑名单失败，用户未登录", BlocklistCount: &invalid}
	}
	valid, err := b.Identity.ValidSession(ctx, rules.Subject{UUID: uuid}, token)
	if err != nil || !valid {
		result := transport.BusinessFailure
		if err != nil {
			result = transport.Failure(err)
		}
		transport.ReportResult(ctx, result)
		return wire.BlockListReply{Message: "获取黑名单失败，用户 Token 不合法", BlocklistCount: &invalid}
	}
	switch q.Type {
	case rules.BlockUser, rules.BlockHide, rules.BlockTag, rules.BlockKeyword, rules.BlockRegex:
	default:
		transport.ReportResult(ctx, transport.BusinessFailure)
		return wire.BlockListReply{Message: "获取黑名单失败，黑名单类型不合法"}
	}
	rows, count, err := b.Store.List(ctx, uuid, q)
	if err != nil {
		transport.ReportResult(ctx, transport.Failure(err))
		return wire.BlockListReply{Message: "获取黑名单失败，查询数据失败"}
	}
	transport.ReportResult(ctx, transport.Succeeded)
	reply := wire.BlockListReply{Success: true, Message: "获取黑名单成功，长度为零", Result: &rows}
	if count > 0 {
		reply.Message = "获取黑名单成功"
		reply.BlocklistCount = &count
	}
	return reply
}
