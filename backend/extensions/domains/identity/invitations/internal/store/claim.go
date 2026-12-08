package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/api"
)

func (s *Store) Available(ctx context.Context, code string) (bool, error) {
	if !api.ValidCode(code) {
		return false, nil
	}
	if s.Store == nil {
		return false, errors.New("invitation store unavailable")
	}
	inv, err := s.Invitation(s.Store.DetachTx(ctx), code)
	if errors.Is(err, api.ErrNotFound) {
		return false, nil
	}
	return err == nil && !inv.Disabled && inv.Assignee == nil, err
}

// Claim atomically claims an available invitation in invitations' own routed store
// using single-document compare-and-swap (decoupled from any caller transaction).
func (s *Store) Claim(ctx context.Context, code string, uid int64, uuid string, at int64) (bool, error) {
	if s.Store == nil {
		return false, errors.New("invitation store unavailable")
	}
	opCtx := s.Store.DetachTx(ctx)
	result, err := s.Store.Collection(invitations).UpdateOne(
		opCtx,
		datastore.And(
			datastore.Eq("invitationCode", code),
			datastore.Eq("disabled", false),
			datastore.Eq("assignee", nil),
		),
		datastore.NewMutation().
			Set("assignee", uid).
			Set("assigneeUUID", uuid).
			Set("usedDateTime", at).
			Set("editDateTime", at),
		false,
	)
	if err != nil {
		return false, err
	}
	return result.Matched == 1, nil
}

// ReleaseClaim compensates a failed registration saga by releasing an invitation
// claimed specifically by assigneeUUID.
func (s *Store) ReleaseClaim(ctx context.Context, code, assigneeUUID string) error {
	if code == "" || assigneeUUID == "" {
		return nil
	}
	if s.Store == nil {
		return errors.New("invitation store unavailable")
	}
	opCtx := s.Store.DetachTx(ctx)
	_, err := s.Store.Collection(invitations).UpdateOne(
		opCtx,
		datastore.And(
			datastore.Eq("invitationCode", code),
			datastore.Eq("assigneeUUID", assigneeUUID),
		),
		datastore.NewMutation().Unset("assignee", "assigneeUUID", "usedDateTime"),
		false,
	)
	return err
}
