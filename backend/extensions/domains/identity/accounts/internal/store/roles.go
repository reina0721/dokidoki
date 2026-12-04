package store

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func (s *Store) SetRoles(ctx context.Context, accountID string, roles []string, now int64) error {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return absentAccount{mongo.ErrNoDocuments}
	}
	if err := s.requireTransaction(ctx); err != nil {
		return err
	}
	res, err := dbconn.Database(s.db).Collection("user-auths").UpdateOne(ctx, bson.M{"UUID": accountID}, bson.M{"$set": bson.M{"roles": roles, "editDateTime": now}})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return absentAccount{mongo.ErrNoDocuments}
	}
	return nil
}
