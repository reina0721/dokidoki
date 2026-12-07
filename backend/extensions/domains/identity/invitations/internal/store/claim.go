package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

func (s *Store) Available(ctx context.Context, code string) (bool, error) {
	if !api.ValidCode(code) {
		return false, nil
	}
	inv, err := s.Invitation(docconn.Independent(ctx), code)
	if errors.Is(err, api.ErrNotFound) {
		return false, nil
	}
	return err == nil && !inv.Disabled && inv.Assignee == nil, err
}

// Claim atomically claims an available invitation in invitations' own routed store
// using single-document compare-and-swap (decoupled from any caller transaction).
func (s *Store) Claim(ctx context.Context, code string, uid int64, uuid string, at int64) (bool, error) {
	db := docconn.Database(s.Database)
	if db == nil {
		return false, errors.New("invitation store unavailable")
	}
	opCtx := docconn.Independent(ctx)
	col := db.Collection(invitations, options.Collection().SetWriteConcern(writeconcern.Majority()))
	result, err := col.UpdateOne(
		opCtx,
		bson.M{"invitationCode": code, "disabled": false, "assignee": nil},
		bson.M{"$set": bson.M{"assignee": uid, "assigneeUUID": uuid, "usedDateTime": at, "editDateTime": at}},
	)
	if err != nil {
		return false, err
	}
	return result.MatchedCount == 1, nil
}

// ReleaseClaim compensates a failed registration saga by releasing an invitation
// claimed specifically by assigneeUUID.
func (s *Store) ReleaseClaim(ctx context.Context, code, assigneeUUID string) error {
	if code == "" || assigneeUUID == "" {
		return nil
	}
	db := docconn.Database(s.Database)
	if db == nil {
		return errors.New("invitation store unavailable")
	}
	opCtx := docconn.Independent(ctx)
	col := db.Collection(invitations, options.Collection().SetWriteConcern(writeconcern.Majority()))
	_, err := col.UpdateOne(
		opCtx,
		bson.M{"invitationCode": code, "assigneeUUID": assigneeUUID},
		bson.M{"$unset": bson.M{"assignee": "", "assigneeUUID": "", "usedDateTime": ""}},
	)
	return err
}
