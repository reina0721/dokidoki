package persistence

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Sequence interface {
	AdvanceSequence(context.Context, *mongo.Database, string, any, bool) (int64, error)
}

// SequenceFor supplies the native operation only to embeddings without a selected
// sequence capability. Both paths use the owner's single allocation policy.
func SequenceFor(selected Sequence) Sequence {
	if selected != nil {
		return selected
	}
	return nativeSequence{}
}

type nativeSequence struct{}

func (nativeSequence) AdvanceSequence(ctx context.Context, db *mongo.Database, key string, update any, upsert bool) (int64, error) {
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
