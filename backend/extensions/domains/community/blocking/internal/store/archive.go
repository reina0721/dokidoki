package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (s *Blocks) archive(ctx context.Context, live *mongo.Collection, match bson.M, uuid string, uid int64) error {
	fields := bson.M{"type": 1, "value": 1, "operatorUid": 1, "operatorUUID": 1}
	var record bson.M
	err := live.FindOne(ctx, match, options.FindOne().SetProjection(fields)).Decode(&record)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return rules.ErrBlockMissing
	}
	if err != nil {
		return err
	}
	// Each removed record keeps its original _id, owner and target. The
	// archive timestamp records removal, independently of the insertion time.
	record["_operatorUid_"] = uid
	record["_operatorUUID_"] = uuid
	record["createDateTime"] = clock.Now(s.Clock).UnixMilli()
	record["__v"] = 0
	if _, err := dbconn.Database(s.DB).Collection("unblocklists").InsertOne(ctx, record); err != nil {
		return err
	}
	match["_id"] = record["_id"]
	res, err := live.DeleteOne(ctx, match)
	if err == nil && res.DeletedCount != 1 {
		return rules.ErrBlockMissing
	}
	return err
}
