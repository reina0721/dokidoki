package review

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/api"
)

type Store interface {
	Update(context.Context, string, string, string, string) (*api.Group, error)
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

func (s Commands) Change(ctx context.Context, action Action, owner string, in Input) Change {
	var err error
	var group *api.Group
	switch action {
	case Edit:
		group, err = s.Store.Update(ctx, owner, in.ID, in.Name, in.Cover)
		if err != nil {

			if fault.Is(err, api.ErrMissing) {
				return Change{State: Missing}
			}
			return Change{State: WriteFailed, Err: err}
		}
	case Delete:
		if err := s.Store.DeleteOwned(ctx, in.ID, owner); err != nil {
			return Change{State: WriteFailed, Err: err}
		}
	case AdminDelete, Approve:
		var acknowledged, changed bool
		eventAction := deleteAction
		if action == Approve {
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
			return Change{State: WriteFailed, Err: err}
		}
		return Change{State: Reviewed, Acknowledged: acknowledged, Changed: changed}
	}
	return Change{State: Applied, Group: group}
}

type Action uint8

const (
	Edit Action = iota
	Delete
	Approve
	AdminDelete
)

type Input struct{ ID, Name, Cover string }
type State uint8

const (
	Missing State = iota
	WriteFailed
	Applied
	Reviewed
)

type Change struct {
	State                 State
	Group                 *api.Group
	Err                   error
	Acknowledged, Changed bool
}
