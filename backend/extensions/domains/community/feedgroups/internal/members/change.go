package members

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/store"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Store interface {
	Create(context.Context, string, string, string, string, []float64) error
	Members(context.Context, string, string, []float64, bool) (bson.M, error)
}
type Actions struct{ Store Store }

func (s Actions) Change(ctx context.Context, action httpapi.FeedGroupAction, owner string, in httpapi.FeedGroupInput) httpapi.FeedGroupReply {
	var err error
	var group bson.M
	ids := in.MemberIDs
	if action == httpapi.GroupCreate {
		ids = in.InitialIDs
	}
	if len(ids) > 50 {
		msg := "失败，一次性添加的 UID 太多了"
		if action == httpapi.GroupRemove {
			msg = "失败，一次性移除的 UID 太多了"
		}
		reply := action.Reply(msg, false)
		*reply.TooMany = true
		return reply
	}
	if action == httpapi.GroupCreate {
		err = s.Store.Create(ctx, owner, uuid.NewString(), in.Name, in.InitialCover, ids)
	} else {
		group, err = s.Store.Members(ctx, owner, in.ID, ids, action == httpapi.GroupRemove)
	}
	switch {
	case errors.Is(err, store.ErrGroupMembers):
		return action.Reply("失败，UUID 列表不合法", false)
	case errors.Is(err, mongo.ErrNoDocuments):
		return action.Reply("失败，更新的动态列表不存在或者不是由当前用户创建", false)
	case errors.Is(err, store.ErrGroupCapacity):
		reply := action.Reply("失败，动态分组中用户太多了", false)
		*reply.Overload = true
		return reply
	case err != nil:
		return action.Reply("时出错：未知原因。", false)
	case action == httpapi.GroupCreate:
		return action.Reply("成功。", true)
	}
	reply := action.Reply("成功", true)
	reply.Group = group
	return reply
}
