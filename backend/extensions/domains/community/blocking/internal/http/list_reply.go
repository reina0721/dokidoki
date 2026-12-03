package http

import (
	"context"
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/list"
)

type BlockListReply struct {
	Success        bool          `json:"success"`
	Message        string        `json:"message"`
	BlocklistCount *int64        `json:"blocklistCount,omitempty"`
	Result         *[]entryReply `json:"result,omitempty"`
}

type entryReply struct {
	ID       json.Marshaler `json:"_id,omitempty"`
	Avatar   json.Marshaler `json:"avatar,omitempty"`
	Created  json.Marshaler `json:"createDateTime,omitempty"`
	Tag      json.Marshaler `json:"tag,omitempty"`
	Kind     json.Marshaler `json:"type,omitempty"`
	UID      json.Marshaler `json:"uid,omitempty"`
	Nickname json.Marshaler `json:"userNickname,omitempty"`
	Username json.Marshaler `json:"username,omitempty"`
	Value    json.Marshaler `json:"value,omitempty"`
}

func renderList(ctx context.Context, p list.Page) BlockListReply {
	r := BlockListReply{}
	result := transport.BusinessFailure
	switch p.State {
	case list.MissingSession, list.InvalidSession:
		invalid := int64(-1)
		r.BlocklistCount = &invalid
		r.Message = "获取黑名单失败，用户未登录"
		if p.State == list.InvalidSession {
			r.Message = "获取黑名单失败，用户 Token 不合法"
		}
		if p.Err != nil {
			result = transport.Failure(p.Err)
		}
	case list.InvalidKind:
		r.Message = "获取黑名单失败，黑名单类型不合法"
	case list.Listed:
		result = transport.Succeeded
		r.Success = true
		r.Message = "获取黑名单成功，长度为零"
		var rows []entryReply
		if p.Rows != nil {
			rows = make([]entryReply, len(p.Rows))
			for i, row := range p.Rows {
				rows[i] = entryReply(row)
			}
		}
		r.Result = &rows
		if p.Count > 0 {
			r.Message = "获取黑名单成功"
			r.BlocklistCount = &p.Count
		}
	default:
		result = transport.Failure(p.Err)
		r.Message = "获取黑名单失败，查询数据失败"
	}
	transport.ReportResult(ctx, result)
	return r
}
