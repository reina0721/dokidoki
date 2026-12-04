package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (s *Store) IssuedSince(ctx context.Context, uid, cutoff int64) (bool, error) {
	err := s.Database.Database().Collection(invitations).FindOne(ctx, bson.M{"creatorUid": uid, "generationDateTime": bson.M{"$gt": cutoff}}, options.FindOne().SetProjection(bson.M{"_id": 1})).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return false, nil
	}
	return err == nil, err
}
func (s *Store) InsertInvitation(ctx context.Context, inv api.Invitation) error {
	_, err := s.Database.Database().Collection(invitations).InsertOne(ctx, Invitation(inv))
	if mongo.IsDuplicateKeyError(err) {
		return errors.Join(api.ErrCodeTaken, err)
	}
	return err
}
