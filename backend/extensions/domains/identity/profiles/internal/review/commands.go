package review

import (
	"context"
	"fmt"
	"math"
	"slices"

	"github.com/matoous/go-nanoid/v2"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/identity"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

const accountAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

type Store interface {
	Reviews(context.Context, Query) ([]profile.Fields, int64, error)
	Approve(context.Context, string) error
	SaveProfile(context.Context, string, int64, profile.Fields) (profile.Fields, error)
}
type Service struct {
	Clock     clock.Source
	Random    entropy.Generator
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
	out := profile.Reply{Disposition: audit.Denied, TotalCount: &count}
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
		out.Disposition = audit.Failed
		out.Message = prefix + "失败，查询数据失败"
		return out
	}
	out.Disposition = audit.Allowed
	count = total
	out.Success = true
	out.Message = prefix + "成功"
	out.Result = rows
	return out
}

func (s Service) Approve(ctx context.Context, uuid string) profile.Reply {
	if err := s.Store.Approve(ctx, uuid); err != nil {
		outcome := audit.WriteFailure(err)
		if fault.Is(err, mongo.ErrNoDocuments) {
			outcome = audit.Denied
		}
		return profile.Reply{Disposition: outcome, Message: "管理员通过用户信息审核失败，向数据库更新数据失败"}
	}
	return profile.Reply{Disposition: audit.Succeeded, Success: true, Message: "管理员通过用户信息审核成功"}
}

func (s Service) Clear(ctx context.Context, actor string, uid int64) profile.Reply {
	uuid, _, err := s.Accounts.ProfileAccount(ctx, identity.Subject{UID: &uid}, "")
	if err != nil || uuid == "" {
		return profile.Reply{Disposition: lookupOutcome(err), Message: "管理员清空某个用户的信息失败，UUID 不存在"}
	}
	patch := profile.Fields{"userNickname": "[cleaned]", "avatar": "", "userBannerImage": "", "signature": "", "gender": "", "label": bson.A{}, "userBirthday": "", "userProfileMarkdown": "", "userLinkedAccounts": bson.A{}, "userWebsite": bson.M{"websiteName": "", "websiteUrl": ""}, "isUpdatedAfterReview": false, "editOperatorUUID": actor, "editDateTime": clock.Now(s.Clock).UnixMilli()}
	for attempt := 0; attempt < 5; attempt++ {
		suffix, generateErr := s.generate(6)
		if generateErr != nil {
			return profile.Reply{Disposition: audit.Failed, Message: "管理员清空某个用户的信息失败，向数据库更新数据失败"}
		}
		patch["username"] = uuid + "_" + suffix
		_, err = s.Store.SaveProfile(ctx, uuid, uid, patch)
		if !mongo.IsDuplicateKeyError(err) {
			break
		}
	}
	if err != nil {
		return profile.Reply{Disposition: audit.WriteFailure(err), Message: "管理员清空某个用户的信息失败，向数据库更新数据失败"}
	}
	return profile.Reply{Disposition: audit.Succeeded, Success: true, Message: "管理员清空某个用户的信息成功"}
}

func (s Service) PrepareEdit(ctx context.Context, uid int64, patch profile.Fields) (string, profile.Reply) {
	name, ok := patch["username"].(string)
	if !ok {
		return "", profile.Reply{Disposition: audit.Denied, Message: "管理员编辑用户信息时出错，未知错误"}
	}
	if name != "" {
		available := s.Names.Username(ctx, profile.NormalizeUsername(name), "")
		if !available.Success {
			return "", profile.Reply{Disposition: audit.Failed, Message: "管理员编辑用户信息失败，用户名不可用"}
		}
		if !*available.IsAvailableUsername {
			return "", profile.Reply{Disposition: audit.Denied, Message: "管理员编辑用户信息失败，用户名不可用"}
		}
	}
	uuid, _, err := s.Accounts.ProfileAccount(ctx, identity.Subject{UID: &uid}, "")
	if err != nil || uuid == "" {
		return "", profile.Reply{Disposition: lookupOutcome(err), Message: "管理员编辑用户信息失败，UUID 不存在"}
	}
	return uuid, profile.Reply{}
}

func (s Service) Edit(ctx context.Context, actor, uuid string, uid int64, patch profile.Fields) profile.Reply {
	patch["editOperatorUUID"] = actor
	patch["editDateTime"] = clock.Now(s.Clock).UnixMilli()
	_, err := s.Store.SaveProfile(ctx, uuid, uid, patch)
	if err != nil {
		return profile.Reply{Disposition: audit.WriteFailure(err), Message: "管理员编辑用户信息失败，向数据库更新数据失败"}
	}
	return profile.Reply{Disposition: audit.Succeeded, Success: true, Message: "管理员编辑用户信息成功"}
}

func RotationFailure(err error) profile.Reply {
	return profile.Reply{Disposition: audit.WriteFailure(err), Message: "管理员重置所有用户的 userDataBootstrapHint 时出错，未知错误"}
}

func (s Service) Rotate(ctx context.Context) profile.Reply {
	count, err := s.rotateHints(ctx)
	if err != nil {
		return RotationFailure(err)
	}
	outcome := audit.Succeeded
	if count == 0 {
		outcome = audit.Unchanged
	}
	return profile.Reply{Disposition: outcome, Success: true, Message: fmt.Sprintf("userDataBootstrapHint 轮换完成，一共轮换了 %d 条用户数据", count)}
}

func lookupOutcome(err error) audit.Outcome {
	if err == nil || fault.Is(err, mongo.ErrNoDocuments) {
		return audit.Denied
	}
	return audit.Failed
}

func (s Service) generate(n int) (string, error) {
	if s.Random == nil {
		return gonanoid.Generate(accountAlphabet, n)
	}
	return s.Random.Generate(accountAlphabet, n)
}

func (s Service) rotateHints(ctx context.Context) (count int64, err error) {
	newHint := func() (string, error) { return s.generate(64) }
	if store, ok := s.Bootstrap.(interface {
		RotateHintsWith(context.Context, func() (string, error), clock.Source) (int64, error)
	}); ok {
		return store.RotateHintsWith(ctx, newHint, s.Clock)
	}

	// The original synchronous callback cannot return an error. Unwind only
	// our generation failure, never a panic from the provider itself.
	var generationErr error
	stop := new(int)
	defer func() {
		if v := recover(); v != nil && v != stop {
			panic(v)
		}
		if generationErr != nil {
			count, err = 0, generationErr
		}
	}()
	return s.Bootstrap.RotateHints(ctx, func() string {
		if generationErr != nil {
			panic(stop)
		}
		hint, e := newHint()
		if e != nil {
			generationErr = e
			panic(stop)
		}
		return hint
	})
}
