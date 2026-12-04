// Package store checks the genuine transaction and seeded row in the staged extension.
package store

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func CheckTransaction(ctx context.Context, connection dbconn.Connection) error {
	if mongo.SessionFromContext(ctx) == nil {
		return errors.New("missing transaction session or operation")
	}
	return dbconn.Database(connection).Collection("sequence-values").FindOne(ctx, bson.M{"_id": "video"}).Err()
}
