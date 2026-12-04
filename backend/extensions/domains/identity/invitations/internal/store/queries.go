package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

func (s *Store) Invitation(ctx context.Context, code string) (api.Invitation, error) {
	var invitation Invitation
	err := dbconn.Database(s.Database).Collection(invitations, options.Collection().SetReadPreference(readpref.Primary())).FindOne(ctx, bson.M{"invitationCode": code}).Decode(&invitation)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.Invitation{}, api.ErrNotFound
	}
	return api.Invitation(invitation), err
}
func (s *Store) MyInvitations(ctx context.Context, uid int64) ([]api.InvitationListItem, error) {
	cursor, err := dbconn.Database(s.Database).Collection(invitations).Find(ctx, bson.M{"creatorUid": uid}, options.Find().SetProjection(bson.M{
		"creatorUid": 1, "invitationCode": 1, "generationDateTime": 1, "isPending": 1, "assignee": 1, "usedDateTime": 1,
	}))
	if err != nil {
		return nil, err
	}
	rows := []InvitationListItem{}
	err = cursor.All(ctx, &rows)
	if err != nil {
		return nil, err
	}
	items := make([]api.InvitationListItem, 0, len(rows))
	for _, row := range rows {
		var id []byte
		if row.ID != nil {
			id, err = json.Marshal(row.ID)
			if err != nil {
				return nil, err
			}
		}
		items = append(items, api.InvitationListItem{ID: id, CreatorUID: row.CreatorUID, Code: row.Code, Generated: row.Generated, Pending: row.Pending, Assignee: row.Assignee, Used: row.Used})
	}
	return items, nil
}
