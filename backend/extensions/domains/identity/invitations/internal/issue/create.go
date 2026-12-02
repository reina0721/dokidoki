package issue

import (
	"context"
	"errors"
	"github.com/matoous/go-nanoid/v2"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/store"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"time"
)

type Accounts struct{ Store *store.Store }

func (s *Accounts) CreateInvitation(ctx context.Context, uid int64, token string) http.Reply {
	cooling := false
	result := http.Reply{Cooling: &cooling, Message: "生成邀请码失败，非法用户！"}
	if token == "" || uid < 0 || uid > 1<<53-1 {
		return result
	}
	const alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	for range 5 {
		code := "KIRA-" + gonanoid.MustGenerate(alphabet, 4) + "-" + gonanoid.MustGenerate(alphabet, 4)
		invite, err := s.Store.CreateInvitation(ctx, uid, token, code, time.Now().UnixMilli())
		switch {
		case err == nil:
			result.Success = true
			result.Message = "生成邀请码成功"
			result.Invitation = invite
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
