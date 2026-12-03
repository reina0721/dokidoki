package query

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/api"
)

type ListState uint8

const (
	ListDenied ListState = iota
	ListFailed
	Listed
)

type List struct {
	State ListState
	Rows  []api.InvitationListItem
	Cause error
}

func (s *Accounts) MyInvitations(ctx context.Context, uid int64, token string) List {
	ok, err := s.Identity.ValidSession(ctx, Subject{UID: &uid}, token)
	if err != nil || !ok {
		return List{State: ListDenied, Cause: err}
	}
	rows, err := s.Store.MyInvitations(ctx, uid)
	if err != nil {
		return List{State: ListFailed, Cause: err}
	}
	return List{State: Listed, Rows: rows}
}

type AssigneeState uint8

const (
	InvalidInvitation AssigneeState = iota
	Unassigned
	UserNotFound
	UserLookupFailed
	UserFound
)

type Assignee struct {
	State AssigneeState
	UID   int64
	UUID  string
	Cause error
}

func (s *Accounts) InvitationUser(ctx context.Context, code string) Assignee {
	if !api.ValidCode(code) {
		return Assignee{State: InvalidInvitation}
	}
	invite, err := s.Store.Invitation(ctx, code)
	if errors.Is(err, api.ErrNotFound) {
		return Assignee{State: UserNotFound, Cause: err}
	}
	if err != nil {
		return Assignee{State: UserLookupFailed, Cause: err}
	}
	if !invite.Disabled && invite.Assignee == nil {
		return Assignee{State: Unassigned}
	}
	if invite.Assignee == nil || *invite.Assignee == 0 || invite.AssigneeUUID == "" {
		return Assignee{State: UserNotFound}
	}
	return Assignee{State: UserFound, UID: *invite.Assignee, UUID: invite.AssigneeUUID}
}
