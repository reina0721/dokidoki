package store

import (
	"context"
	"errors"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func (s *Store) Claim(ctx context.Context, code string, uid int64, uuid string, at int64) (bool, error) {
	db := s.Database.Database()
	session := mongo.SessionFromContext(ctx)
	if session == nil || !session.TransactionRunning() {
		return false, errors.New("active invitation transaction required")
	}
	if session.Client() != db.Client() {
		return false, mongo.ErrWrongClient
	}
	result, err := db.Collection(invitations).UpdateOne(ctx, bson.M{"invitationCode": code, "disabled": false, "assignee": nil}, bson.M{"$set": bson.M{"assignee": uid, "assigneeUUID": uuid, "usedDateTime": at, "editDateTime": at}})
	if err != nil {
		return false, err
	}
	return result.MatchedCount == 1, nil
}
