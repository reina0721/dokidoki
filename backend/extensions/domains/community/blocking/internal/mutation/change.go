package mutation

import (
	"context"
	"errors"
	"strings"

	wire "github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
)

type Store interface {
	Write(context.Context, string, string, rules.BlockMutation) error
}
type Actions struct {
	Store    Store
	Patterns rules.Pattern
}

func (s Actions) Write(ctx context.Context, uuid, token string, kind rules.BlockKind, remove bool, input wire.BlockWriteInput) wire.BlockWriteResult {
	params, ok := rules.ActionFor(kind)
	if !ok {
		return wire.BlockWriteResult{Message: "黑名单类型不合法"}
	}
	m := rules.BlockMutation{Kind: kind, Remove: remove, MaxBeforeInsert: params.Limit}
	op := params.Add
	if remove {
		op = params.Remove
	}
	resp := wire.BlockWriteResult{}
	if kind == rules.BlockRegex && !remove {
		resp.UnsafeRegex = new(bool)
	}
	valid, safe := rules.Target(s.Patterns, &m, input)
	switch {
	case !valid:
		resp.Message = op + "失败，" + op + "请求载荷不合法"
		if !remove && (kind == rules.BlockUser || kind == rules.BlockTag || kind == rules.BlockRegex) {
			resp.Message = op + "请求载荷不合法"
		}
		return resp
	case !safe:
		resp.Message = op + "失败，用户输入了一个不安全的关键词"
		if resp.UnsafeRegex != nil {
			*resp.UnsafeRegex = true
			resp.Message = op + "失败，用户输入了一个不安全的正则表达式"
		}
		return resp
	}
	err := s.Store.Write(ctx, uuid, token, m)
	if err == nil {
		resp.Success = true
		resp.Message = op + "成功"
		return resp
	}
	reason := "查询数据失败"
	switch {
	case errors.Is(err, rules.ErrBlockUserMissing):
		reason = "用户不存在"
	case errors.Is(err, rules.ErrBlockSelf):
		reason = "不能" + strings.TrimSuffix(op, "用户") + "自己"
		if remove && kind == rules.BlockUser {
			reason = "不能取消自己的屏蔽"
		}
	case errors.Is(err, rules.ErrBlockSession):
		reason = "用户 Token 不合法"
	case errors.Is(err, rules.ErrBlockQuota):
		reason = "屏蔽列表已达上限"
		if kind == rules.BlockHide {
			reason = "隐藏列表已达上限"
		}
	case errors.Is(err, rules.ErrBlockExists):
		reason = params.Duplicate
	case errors.Is(err, rules.ErrBlockMissing):
		reason = params.Absent
	}
	resp.Message = op + "失败，" + reason
	return resp
}
