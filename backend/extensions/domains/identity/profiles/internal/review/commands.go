package review

import (
	"context"
	"fmt"
	"github.com/matoous/go-nanoid/v2"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/identity"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"math"
	"slices"
	"time"
)

const accountAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

type Store interface {
	Reviews(context.Context, Query) ([]profile.Fields, int64, error)
	Approve(context.Context, string) error
	SaveProfile(context.Context, string, int64, profile.Fields) (profile.Fields, error)
}
type Service struct {
	Store     Store
	Accounts  identity.Accounts
	Bootstrap identity.Bootstrap
	Names     interface {
		Username(context.Context, string, string) profile.Reply
	}
}

func (s Service) Reviews(ctx context.Context, q Query, order string) profile.Reply {
	prefix := "管理员获取用户信息"
	if q.BlockedOnly {
		prefix = "获取所有被封禁用户的信息"
	}
	var count int64
	out := profile.Reply{TotalCount: &count}
	if !slices.Contains([]string{"uid", "createDateTime", "editDateTime", "username", "userNickname"}, q.Sort) || (order != "ascend" && order != "descend") {
		out.Message = prefix + "失败，排序参数不合法"
		return out
	}
	if q.Page < 1 || q.Size < 1 || q.Page-1 > math.MaxInt64/q.Size {
		out.Message = prefix + "失败，请求参数不合法"
		return out
	}
	rows, total, err := s.Store.Reviews(ctx, q)
	if err != nil {
		out.Message = prefix + "失败，查询数据失败"
		return out
	}
	count = total
	out.Success = true
	out.Message = prefix + "成功"
	out.Result = rows
	return out
}

func (s Service) Approve(ctx context.Context, uuid string) profile.Reply {
	if err := s.Store.Approve(ctx, uuid); err != nil {
		return profile.Reply{Message: "管理员通过用户信息审核失败，向数据库更新数据失败"}
	}
	return profile.Reply{Success: true, Message: "管理员通过用户信息审核成功"}
}

func (s Service) Clear(ctx context.Context, actor string, uid int64) profile.Reply {
	uuid, _, err := s.Accounts.ProfileAccount(ctx, identity.Subject{UID: &uid}, "")
	if err != nil || uuid == "" {
		return profile.Reply{Message: "管理员清空某个用户的信息失败，UUID 不存在"}
	}
	patch := profile.Fields{"userNickname": "[cleaned]", "avatar": "", "userBannerImage": "", "signature": "", "gender": "", "label": bson.A{}, "userBirthday": "", "userProfileMarkdown": "", "userLinkedAccounts": bson.A{}, "userWebsite": bson.M{"websiteName": "", "websiteUrl": ""}, "isUpdatedAfterReview": false, "editOperatorUUID": actor, "editDateTime": time.Now().UnixMilli()}
	for attempt := 0; attempt < 5; attempt++ {
		patch["username"] = uuid + "_" + gonanoid.MustGenerate(accountAlphabet, 6)
		_, err = s.Store.SaveProfile(ctx, uuid, uid, patch)
		if !mongo.IsDuplicateKeyError(err) {
			break
		}
	}
	if err != nil {
		return profile.Reply{Message: "管理员清空某个用户的信息失败，向数据库更新数据失败"}
	}
	return profile.Reply{Success: true, Message: "管理员清空某个用户的信息成功"}
}

func (s Service) PrepareEdit(ctx context.Context, uid int64, patch profile.Fields) (string, profile.Reply) {
	name, ok := patch["username"].(string)
	if !ok {
		return "", profile.Reply{Message: "管理员编辑用户信息时出错，未知错误"}
	}
	if name != "" {
		available := s.Names.Username(ctx, profile.NormalizeUsername(name), "")
		if !available.Success || !*available.IsAvailableUsername {
			return "", profile.Reply{Message: "管理员编辑用户信息失败，用户名不可用"}
		}
	}
	uuid, _, err := s.Accounts.ProfileAccount(ctx, identity.Subject{UID: &uid}, "")
	if err != nil || uuid == "" {
		return "", profile.Reply{Message: "管理员编辑用户信息失败，UUID 不存在"}
	}
	return uuid, profile.Reply{}
}

func (s Service) Edit(ctx context.Context, actor, uuid string, uid int64, patch profile.Fields) profile.Reply {
	patch["editOperatorUUID"] = actor
	patch["editDateTime"] = time.Now().UnixMilli()
	_, err := s.Store.SaveProfile(ctx, uuid, uid, patch)
	if err != nil {
		return profile.Reply{Message: "管理员编辑用户信息失败，向数据库更新数据失败"}
	}
	return profile.Reply{Success: true, Message: "管理员编辑用户信息成功"}
}

func (s Service) Rotate(ctx context.Context) profile.Reply {
	count, err := s.Bootstrap.RotateHints(ctx, func() string { return gonanoid.MustGenerate(accountAlphabet, 64) })
	if err != nil {
		return profile.Reply{Message: "管理员重置所有用户的 userDataBootstrapHint 时出错，未知错误"}
	}
	return profile.Reply{Success: true, Message: fmt.Sprintf("userDataBootstrapHint 轮换完成，一共轮换了 %d 条用户数据", count)}
}
