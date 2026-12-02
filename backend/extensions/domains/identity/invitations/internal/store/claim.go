package store

import (
	"context"
	"errors"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"regexp"
)

var Format = regexp.MustCompile(`^KIRA-[A-Z0-9]{4}-[A-Z0-9]{4}$`)

func (s *Store) Available(ctx context.Context, code string) (bool, error) {
	if !Format.MatchString(code) {
		return false, nil
	}
	inv, err := s.Invitation(ctx, code)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return false, nil
	}
	return err == nil && !inv.Disabled && inv.Assignee == nil, err
}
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
func (*Store) InvitationProfileProjection() mongo.Pipeline {
	return mongo.Pipeline{
		{{Key: "$lookup", Value: bson.D{
			{Key: "from", Value: invitations},
			{Key: "localField", Value: "UUID"},
			{Key: "foreignField", Value: "assigneeUUID"},
			{Key: "pipeline", Value: mongo.Pipeline{{{Key: "$project", Value: bson.M{"_id": 0, "invitationCode": 1}}}}},
			{Key: "as", Value: "invitation"},
		}}},
		{{Key: "$unwind", Value: bson.D{{Key: "path", Value: "$invitation"}, {Key: "preserveNullAndEmptyArrays", Value: true}}}},
	}
}
