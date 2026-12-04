package store

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

func (s *Store) Invitation(ctx context.Context, code string) (api.Invitation, error) {
	var invitation Invitation
	err := s.Database.Database().Collection(invitations, options.Collection().SetReadPreference(readpref.Primary())).FindOne(ctx, bson.M{"invitationCode": code}).Decode(&invitation)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.Invitation{}, api.ErrNotFound
	}
	return api.Invitation(invitation), err
}
func (s *Store) MyInvitations(ctx context.Context, uid int64) ([]api.InvitationListItem, error) {
	cursor, err := s.Database.Database().Collection(invitations).Find(ctx, bson.M{"creatorUid": uid}, options.Find().SetProjection(bson.M{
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

func (s *Store) ProfileInvitationCodes(ctx context.Context, uuids []string) (map[string][]json.RawMessage, error) {
	result := make(map[string][]json.RawMessage)
	if len(uuids) == 0 {
		return result, nil
	}
	cur, err := s.Database.Database().Collection(ProfileSource).Find(ctx, bson.M{"assigneeUUID": bson.M{"$in": uuids}}, options.Find().SetProjection(bson.M{"_id": 0, "assigneeUUID": 1, "invitationCode": 1}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		var row bson.M
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		uuid, ok := row["assigneeUUID"].(string)
		if !ok {
			continue
		}
		var code json.RawMessage
		if v, ok := row["invitationCode"]; ok {
			code, err = json.Marshal(v)
			if err != nil {
				return nil, err
			}
		}
		result[uuid] = append(result[uuid], code)
	}
	return result, cur.Err()
}

const ProfileSource = "invitation_profile_links_v1"

func (*Store) ProfileInvitationSourceV1() string { return ProfileSource }
