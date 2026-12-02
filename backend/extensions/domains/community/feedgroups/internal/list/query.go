package list

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/http"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type Store interface {
	List(context.Context, string) ([]bson.M, error)
}
type Query struct{ Store Store }

func (s Query) List(ctx context.Context, owner string) httpapi.FeedGroupReply {
	list, err := s.Store.List(ctx, owner)
	if err != nil {
		return httpapi.GroupList.Reply("时出错，未知原因", false).Failed(err)
	}
	reply := httpapi.GroupList.Reply("成功", true)
	reply.Result = list
	return reply
}
