package issue

import (
	"context"
	"errors"
	"sync"

	"github.com/matoous/go-nanoid/v2"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/store"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Accounts struct {
	Clock     clock.Source
	Random    entropy.Generator
	Store     *store.Store
	Admission admission.Policy
}

func (s *Accounts) CreateInvitation(ctx context.Context, uid int64, token string) http.Reply {
	cooling := false
	result := http.Reply{Cooling: &cooling, Message: "生成邀请码失败，非法用户！"}
	if token == "" || uid < 0 || uid > 1<<53-1 {
		return result
	}
	var allowed func() bool
	if s.Admission != nil {
		allowed = sync.OnceValue(func() bool { return admission.AllowOrigin(ctx, s.Admission, admission.Guarded) })
	}
	random := s.Random
	if random == nil {
		random = entropy.GenerateFunc(gonanoid.Generate)
	}
	for range 5 {
		code, err := invitationCode(random)
		if err != nil {
			result.Message = "生成邀请码失败，生成不重复的新邀请码失败"
			transport.ReportResult(ctx, transport.Failure(err))
			return result
		}
		invite, err := s.Store.CreateInvitation(ctx, uid, token, code, clock.Now(s.Clock).UnixMilli(), allowed)
		switch {
		case err == nil:
			result.Success = true
			result.Message = "生成邀请码成功"
			result.Invitation = invite
		case errors.Is(err, store.ErrOriginDenied):
			transport.ReportResult(ctx, transport.BusinessFailure)
		case mongo.IsDuplicateKeyError(err):
			continue
		case errors.Is(err, store.ErrNewAccountCooldown):
			cooling = true
			result.Success = true
			result.Message = "生成邀请码失败，未超出邀请码生成期限，正在冷却中（用户第一次创建邀请码）"
		case errors.Is(err, store.ErrInvitationCooldown):
			cooling = true
			result.Success = true
			result.Message = "生成邀请码失败，未超出邀请码生成期限，正在冷却中"
		case !errors.Is(err, mongo.ErrNoDocuments):
			result.Message = "生成邀请码失败，存储邀请码时出错"
		}
		return result
	}
	result.Message = "生成邀请码失败，生成不重复的新邀请码失败"
	return result
}

func invitationCode(random entropy.Generator) (string, error) {
	const alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	first, err := random.Generate(alphabet, 4)
	if err != nil {
		return "", err
	}
	second, err := random.Generate(alphabet, 4)
	if err != nil {
		return "", err
	}
	return "KIRA-" + first + "-" + second, nil
}
