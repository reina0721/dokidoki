package store

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func roleSource(subject api.Subject, fields bson.D) (string, mongo.Pipeline, bool) {
	filter := accountFilter(subject)
	if filter == nil {
		return "", nil, false
	}
	return "user-auths", mongo.Pipeline{
		{{Key: "$match", Value: filter}},
		{{Key: "$project", Value: fields}},
	}, true
}

func (*Store) RolePathSource(subject api.Subject) (string, mongo.Pipeline, bool) {
	return roleSource(subject, bson.D{{Key: "roles", Value: 1}})
}

func (*Store) RoleDetailsSource(uid int64) (string, mongo.Pipeline, bool) {
	return roleSource(api.Subject{UID: &uid}, bson.D{{Key: "UUID", Value: 1}, {Key: "uid", Value: 1}, {Key: "roles", Value: 1}})
}
func (s *Store) SetRoles(ctx context.Context, subject api.Subject, roles []string, now int64) error {
	filter := accountFilter(subject)
	if filter == nil {
		return absentAccount{mongo.ErrNoDocuments}
	}
	if err := s.requireTransaction(ctx); err != nil {
		return err
	}
	res, err := s.db.Database().Collection("user-auths").UpdateOne(ctx, filter, bson.M{"$set": bson.M{"roles": roles, "editDateTime": now}})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return absentAccount{mongo.ErrNoDocuments}
	}
	return nil
}
