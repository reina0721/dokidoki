package api

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/naturalkey"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Sequences struct{}
type StableKeys struct{}

// AdvanceSequence applies the owner's existing update and returns its postimage.
// The caller selects the key, update operator or pipeline, and insert policy.
func (Sequences) AdvanceSequence(ctx context.Context, db *mongo.Database, key string, update any, upsert bool) (int64, error) {
	opts := options.FindOneAndUpdate().SetReturnDocument(options.After)
	if upsert {
		opts.SetUpsert(true)
	}
	var row struct {
		Value int64 `bson:"sequenceValue"`
	}
	err := db.Collection("sequence-values").FindOneAndUpdate(ctx, bson.M{"_id": key}, update, opts).Decode(&row)
	return row.Value, err
}

func (StableKeys) StableDocumentID(parts ...string) bson.ObjectID {
	return bson.ObjectID(naturalkey.Digest12(parts...))
}
