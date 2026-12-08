package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/api"
)

func (s *Store) Invitation(ctx context.Context, code string) (api.Invitation, error) {
	if s.Store == nil {
		return api.Invitation{}, errors.New("invitation store unavailable")
	}
	var invitation Invitation
	err := s.Store.Collection(invitations).FindOne(ctx, datastore.Eq("invitationCode", code), datastore.FindOneOptions{}, &invitation)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Invitation{}, api.ErrNotFound
	}
	return api.Invitation(invitation), err
}

func (s *Store) MyInvitations(ctx context.Context, uid int64, page, pageSize int) (api.InvitationPage, error) {
	if s.Store == nil {
		return api.InvitationPage{}, errors.New("invitation store unavailable")
	}
	col := s.Store.Collection(invitations)
	filter := datastore.Eq("creatorUid", uid)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return api.InvitationPage{}, err
	}
	if total == 0 {
		return api.InvitationPage{Items: []api.InvitationListItem{}, Total: 0}, nil
	}
	skip := int64(page-1) * int64(pageSize)
	var rows []Invitation
	if err := col.Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:       []datastore.SortField{datastore.Desc("generationDateTime"), datastore.Desc("invitationId")},
			Skip:       skip,
			Limit:      int64(pageSize),
			Projection: []string{"invitationId", "creatorUid", "invitationCode", "generationDateTime", "disabled", "assignee", "assigneeUUID", "usedDateTime"},
		},
		&rows,
	); err != nil {
		return api.InvitationPage{}, err
	}
	items := make([]api.InvitationListItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, api.InvitationListItem{
			InvitationID: row.InvitationID,
			CreatorUID:   row.CreatorUID,
			Code:         row.Code,
			Generated:    row.Generated,
			Disabled:     row.Disabled,
			Assignee:     row.Assignee,
			AssigneeUUID: row.AssigneeUUID,
			Used:         row.Used,
		})
	}
	return api.InvitationPage{Items: items, Total: total}, nil
}

func (s *Store) DisableInvitation(ctx context.Context, code string, now int64) error {
	if s.Store == nil {
		return errors.New("invitation store unavailable")
	}
	res, err := s.Store.Collection(invitations).UpdateOne(
		ctx,
		datastore.Eq("invitationCode", code),
		datastore.NewMutation().Set("disabled", true).Set("editDateTime", now),
		false,
	)
	if err != nil {
		return err
	}
	if res.Matched == 0 {
		return api.ErrNotFound
	}
	return nil
}
