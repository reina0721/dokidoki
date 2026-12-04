package store

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/identifier"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func accountFilter(subject api.Subject) bson.M {
	if subject.UID != nil {
		if subject.UUID != "" || *subject.UID < 0 || *subject.UID > identifier.MaxUID {
			return nil
		}
		return bson.M{"uid": *subject.UID}
	}
	if subject.UUID == "" {
		return nil
	}
	return bson.M{"UUID": subject.UUID}
}
func (s *Store) ValidSession(ctx context.Context, subject api.Subject, token string) (bool, error) {
	filter := accountFilter(subject)
	if filter == nil || token == "" {
		return false, nil
	}
	filter["token"] = token
	count, err := s.accounts().CountDocuments(ctx, filter,
		options.Count().SetLimit(2).SetCollation(&options.Collation{Locale: "simple"}))
	return count == 1 && err == nil, err
}
func (p *Store) ProfileAccount(ctx context.Context, subject api.Subject, token string) (string, int64, error) {
	filter := accountFilter(subject)
	if filter == nil {
		return "", 0, absentAccount{mongo.ErrNoDocuments}
	}
	if token != "" {
		filter["token"] = token
	}
	var a struct {
		UUID string `bson:"UUID"`
		UID  int64  `bson:"uid"`
	}
	err := p.accounts().FindOne(ctx, filter, options.FindOne().SetProjection(bson.M{"UUID": 1, "uid": 1}).SetCollation(&options.Collation{Locale: "simple"})).Decode(&a)
	return a.UUID, a.UID, normalizeMissing(err)
}
