package profile

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/fields"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/identity"
)

func (s Service) Update(ctx context.Context, actor string, patch Fields) Reply {
	name, ok := patch["username"].(string)
	if !ok {
		return Reply{Message: "更新用户数据时失败，未知异常"}
	}
	name = NormalizeUsername(name)
	if name != "" {
		check := s.Username(ctx, name, actor)
		if !check.Success || !*check.IsAvailableUsername {
			return Reply{Message: "更新用户信息失败，用户重名"}
		}
	}
	if nick, _ := patch["userNickname"].(string); nick != "" && !validProfileName(nick) {
		return Reply{Message: "更新用户信息失败，用户昵称不合法"}
	}
	if signature, _ := patch["signature"].(string); profileLength(signature) > 200 {
		return Reply{Message: "更新用户信息失败，用户签名过长，最大长度为 200 个字符"}
	}
	_, uid, err := s.Accounts.ProfileAccount(ctx, identity.Subject{UUID: actor}, "")
	if err != nil {
		return Reply{Message: "更新用户数据时失败，非法用户！"}
	}
	patch["username"] = name
	patch["isUpdatedAfterReview"] = true
	patch["editOperatorUUID"] = actor
	patch["editDateTime"] = clock.Now(s.Clock).UnixMilli()
	row, err := s.Store.SaveProfile(ctx, actor, uid, fields.WithIDs(patch))
	if err != nil {
		return Reply{Message: "更新用户信息失败，没有返回用户数据"}
	}
	return Reply{Success: true, Message: "更新用户信息成功", Result: row}
}
