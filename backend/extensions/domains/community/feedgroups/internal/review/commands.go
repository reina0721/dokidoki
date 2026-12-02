package review

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/http"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type Store interface {
	Edit(context.Context, string, string, string, string) (bson.M, error)
	DeleteOwned(context.Context, string, string) error
	Approve(context.Context, string) error
	AdminDelete(context.Context, string) error
}
type Commands struct{ Store Store }

func (s Commands) Change(ctx context.Context, action httpapi.FeedGroupAction, owner string, in httpapi.FeedGroupInput) httpapi.FeedGroupReply {
	var err error
	var group bson.M
	switch action {
	case httpapi.GroupEdit:
		group, err = s.Store.Edit(ctx, owner, in.ID, in.Name, in.Cover)
		if err != nil {
			return action.Reply("失败，更新失败", false)
		}
	case httpapi.GroupDelete:
		if err := s.Store.DeleteOwned(ctx, in.ID, owner); err != nil {
			return action.Reply("失败，删除失败", false)
		}
	case httpapi.GroupAdminDelete, httpapi.GroupApprove:
		if action == httpapi.GroupApprove {
			err = s.Store.Approve(ctx, in.ID)
		} else {
			err = s.Store.AdminDelete(ctx, in.ID)
		}
		if err != nil {
			return action.Reply("失败，更新失败", false)
		}
		return httpapi.GroupApprove.Reply("成功", false)
	}
	reply := action.Reply("成功", true)
	reply.Group = group
	return reply
}
