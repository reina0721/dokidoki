package http

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/mutation"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
	"strings"
)

type BlockWriteResult struct {
	Success     bool   `json:"success"`
	Message     string `json:"message"`
	UnsafeRegex *bool  `json:"unsafeRegex,omitempty"`
}
type BlockWriteInput = rules.BlockWriteInput

func RenderChange(ctx context.Context, c mutation.Change) BlockWriteResult {
	p, ok := actionFor(c.Kind)
	if !ok || c.State == mutation.InvalidKind {
		transport.ReportResult(ctx, transport.BusinessFailure)
		return BlockWriteResult{Message: "黑名单类型不合法"}
	}
	op := p.Add
	if c.Remove {
		op = p.Remove
	}
	r := BlockWriteResult{}
	if c.Kind == rules.BlockRegex && !c.Remove {
		r.UnsafeRegex = new(bool)
	}
	reason := ""
	result := transport.BusinessFailure
	switch c.State {
	case mutation.InvalidTarget:
		reason = op + "请求载荷不合法"
		if !c.Remove && (c.Kind == rules.BlockUser || c.Kind == rules.BlockTag || c.Kind == rules.BlockRegex) {
			r.Message = reason
		}
	case mutation.UnsafePattern:
		reason = "用户输入了一个不安全的关键词"
		if r.UnsafeRegex != nil {
			*r.UnsafeRegex = true
			reason = "用户输入了一个不安全的正则表达式"
		}
	case mutation.Applied:
		result = transport.Succeeded
		r.Success = true
		r.Message = op + "成功"
	case mutation.UserMissing:
		reason = "用户不存在"
	case mutation.Self:
		reason = "不能" + strings.TrimSuffix(op, "用户") + "自己"
		if c.Remove && c.Kind == rules.BlockUser {
			reason = "不能取消自己的屏蔽"
		}
	case mutation.InvalidSession:
		reason = "用户 Token 不合法"
	case mutation.Quota:
		reason = "屏蔽列表已达上限"
		if c.Kind == rules.BlockHide {
			reason = "隐藏列表已达上限"
		}
	case mutation.Exists:
		reason = p.Duplicate
	case mutation.Absent:
		reason = p.Absent
	default:
		reason = "查询数据失败"
		result = transport.Failure(c.Err)
	}
	if r.Message == "" {
		r.Message = op + "失败，" + reason
	}
	transport.ReportResult(ctx, result)
	return r
}
