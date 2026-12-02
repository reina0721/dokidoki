package history

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
)

type Reply struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Result  any    `json:"result,omitempty"`
}

type Subject = struct {
	UUID string
	UID  *int64
}
type Accounts interface {
	ProfileAccount(context.Context, Subject, string) (string, int64, error)
	ValidSession(context.Context, Subject, string) (bool, error)
}
type Validator interface{ ValidDTO(any, ...string) bool }
type Merges interface {
	MergeBrowsingHistory(context.Context, string, int64, string, string, *string, int64) (map[string]any, error)
}
type Filtering interface {
	FilterBrowsingHistory(context.Context, int64, string) ([]map[string]any, error)
}
type Service struct {
	Clock      clock.Source
	Policy     admission.Policy
	Accounts   Accounts
	Validation Validator
	Merges     Merges
	Filter     Filtering
}
type HistoryEntry struct {
	UUID     string  `json:"uuid" validate:"required"`
	Category string  `json:"category" validate:"oneof=video photo comment"`
	ID       string  `json:"id" validate:"required"`
	Anchor   *string `json:"anchor"`
}

func (s Service) Merge(ctx context.Context, cookieUUID, token string, in HistoryEntry) Reply {
	if !s.Validation.ValidDTO(in) {
		return Reply{Message: "更新或创建用户浏览历史时出错，参数不合法"}
	}
	if in.UUID != cookieUUID {
		return Reply{Message: "更新或创建用户浏览历史时出错，更新历史记录的目标用户与当前登录用户不一致，不允许更新其他用户的历史记录！"}
	}
	if token == "" {
		return Reply{Message: "更新或创建用户浏览历史时出错，用户校验失败"}
	}
	_, uid, err := s.Accounts.ProfileAccount(ctx, Subject{UUID: cookieUUID}, token)
	if err != nil {
		return Reply{Message: "更新或创建用户浏览历史时出错，用户校验失败"}
	}
	if uid <= 0 {
		return Reply{Message: "更新或创建用户浏览历史时出错，UID 不存在"}
	}
	if !admission.AllowOrigin(ctx, s.Policy, admission.Guarded) {
		return Reply{Message: "更新或创建用户浏览历史时出错，用户校验失败"}
	}
	row, err := s.Merges.MergeBrowsingHistory(ctx, cookieUUID, uid, in.Category, in.ID, in.Anchor, clock.Now(s.Clock).UnixMilli())
	if err != nil {
		return Reply{Message: "更新或创建用户浏览历史时出错，插入数据时出错"}
	}
	return Reply{true, "更新或创建用户浏览历史成功", row}
}
