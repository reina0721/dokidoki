package store

import (
	"context"
	"errors"
	"strings"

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

func (s *Store) AdminListInvitations(ctx context.Context, q api.AdminListQuery) (api.InvitationPage, error) {
	if s.Store == nil {
		return api.InvitationPage{}, errors.New("invitation store unavailable")
	}
	clauses := make([]datastore.Filter, 0, 4)
	switch q.Status {
	case "available":
		clauses = append(clauses, datastore.Eq("disabled", false), datastore.Eq("assignee", nil))
	case "used":
		clauses = append(clauses, datastore.Ne("assignee", nil))
	case "disabled":
		clauses = append(clauses, datastore.Eq("disabled", true), datastore.Eq("assignee", nil))
	}
	if q.CreatorUID > 0 {
		clauses = append(clauses, datastore.Eq("creatorUid", q.CreatorUID))
	}
	if q.AssigneeUID > 0 {
		clauses = append(clauses, datastore.Eq("assignee", q.AssigneeUID))
	}
	if keyword := strings.TrimSpace(q.Query); keyword != "" {
		clauses = append(clauses, datastore.Contains("invitationCode", strings.ToUpper(keyword), true))
	}
	filter := datastore.And(clauses...)
	col := s.Store.Collection(invitations)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return api.InvitationPage{}, err
	}
	if total == 0 {
		return api.InvitationPage{Items: []api.InvitationListItem{}, Total: 0}, nil
	}
	page := q.Page
	if page < 1 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize < 1 {
		pageSize = 20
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
