package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func (s *Store) SetRoles(ctx context.Context, subject api.Subject, roles []string, now int64) error {
	filter := accountFilter(subject)
	if filter == nil {
		return absentAccount{mongo.ErrNoDocuments}
	}
	if err := s.requireTransaction(ctx); err != nil {
		return err
	}
	res, err := dbconn.Database(s.db).Collection("user-auths").UpdateOne(ctx, filter, bson.M{"$set": bson.M{"roles": roles, "editDateTime": now}})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return absentAccount{mongo.ErrNoDocuments}
	}
	return nil
}
