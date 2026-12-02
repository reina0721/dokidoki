package store

import (
	"context"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

func (s *Store) Invitation(ctx context.Context, code string) (Invitation, error) {
	var invitation Invitation
	err := s.Database.Database().Collection(invitations, options.Collection().SetReadPreference(readpref.Primary())).FindOne(ctx, bson.M{"invitationCode": code}).Decode(&invitation)
	return invitation, err
}
func (s *Store) MyInvitations(ctx context.Context, uid int64) ([]InvitationListItem, error) {
	cursor, err := s.Database.Database().Collection(invitations).Find(ctx, bson.M{"creatorUid": uid}, options.Find().SetProjection(bson.M{
		"creatorUid": 1, "invitationCode": 1, "generationDateTime": 1, "isPending": 1, "assignee": 1, "usedDateTime": 1,
	}))
	if err != nil {
		return nil, err
	}
	rows := []InvitationListItem{}
	err = cursor.All(ctx, &rows)
	return rows, err
}
