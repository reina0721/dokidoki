package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// LockIssuer verifies the issuer account and session token in accounts' own routed store
// without sharing a database transaction with domains.invitations.
func (s *Store) LockIssuer(ctx context.Context, uid int64, token string) (string, int64, func() error, error) {
	opCtx := docconn.Independent(ctx)
	filter := bson.M{"uid": uid}
	if token != "" {
		filter["token"] = token
	}
	var issuer struct {
		UUID    string `bson:"UUID"`
		Created int64  `bson:"userCreateDateTime"`
	}
	err := s.accounts().FindOne(
		opCtx,
		filter,
		options.FindOne().SetProjection(bson.M{"UUID": 1, "userCreateDateTime": 1}),
	).Decode(&issuer)
	if err != nil {
		return "", 0, nil, normalizeMissing(err)
	}
	return issuer.UUID, issuer.Created, func() error { return nil }, nil
}
