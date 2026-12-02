package review

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/http"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Store interface {
	Edit(context.Context, string, string, string, string) (bson.M, error)
	DeleteOwned(context.Context, string, string) error
	Approve(context.Context, string) (acknowledged, changed bool, err error)
	AdminDelete(context.Context, string) (acknowledged, changed bool, err error)
}

type Commands struct {
	Store Store
	Audit audit.Recorder
}

var approveAction = audit.Define("feedgroup.approve")
var deleteAction = audit.Define("feedgroup.delete")

func (s Commands) Change(ctx context.Context, action httpapi.FeedGroupAction, owner string, in httpapi.FeedGroupInput) httpapi.FeedGroupReply {
	var err error
	var group bson.M
	switch action {
	case httpapi.GroupEdit:
		group, err = s.Store.Edit(ctx, owner, in.ID, in.Name, in.Cover)
		if err != nil {
			reply := action.Reply("失败，更新失败", false)
			if fault.Is(err, mongo.ErrNoDocuments) {
				return reply
			}
			return reply.Failed(err)
		}
	case httpapi.GroupDelete:
		if err := s.Store.DeleteOwned(ctx, in.ID, owner); err != nil {
			return action.Reply("失败，删除失败", false).Failed(err)
		}
	case httpapi.GroupAdminDelete, httpapi.GroupApprove:
		var acknowledged, changed bool
		eventAction := deleteAction
		if action == httpapi.GroupApprove {
			eventAction = approveAction
			acknowledged, changed, err = s.Store.Approve(ctx, in.ID)
		} else {
			acknowledged, changed, err = s.Store.AdminDelete(ctx, in.ID)
		}
		if s.Audit != nil {
			outcome := audit.Unconfirmed
			switch {
			case err != nil:
				outcome = audit.WriteFailure(err)
			case acknowledged && changed:
				outcome = audit.Succeeded
			case acknowledged:
				outcome = audit.Unchanged
			}
			audit.Emit(ctx, s.Audit, audit.Event{Action: eventAction, Actor: audit.UUID(owner), Object: audit.Ref("group", in.ID), Outcome: outcome})
		}
		if err != nil {
			return action.Reply("失败，更新失败", false).Failed(err)
		}
		return httpapi.GroupApprove.Reply("成功", false).Completed()
	}
	reply := action.Reply("成功", true)
	reply.Group = group
	return reply
}
