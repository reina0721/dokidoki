package driver

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

var _ datastore.SequenceScanner = (*Backend)(nil)

// Embedded IDs occupy a different BSON type from every legacy string key.
// Field order is part of the identity and of the owner's lexical scan order.
type sequenceID struct {
	Owner string `bson:"owner"`
	Key   string `bson:"key"`
}
type sequenceValue struct {
	Value int64 `bson:"value"`
}

func (b *Backend) sequences() *mongo.Collection {
	return b.db.Collection(sequencesCollection, options.Collection().SetReadPreference(readpref.Primary()))
}

func (b *Backend) NextSequence(ctx context.Context, owner, key string, step int64) (int64, error) {
	if step < 0 {
		return 0, fmt.Errorf("%w: sequence step must be non-negative", datastore.ErrInvalidQuery)
	}
	return b.updateSequence(ctx, owner, key, "$inc", max(1, step))
}

func (b *Backend) EnsureSequenceAtLeast(ctx context.Context, owner, key string, floor int64) (int64, error) {
	return b.updateSequence(ctx, owner, key, "$max", floor)
}

func (b *Backend) updateSequence(ctx context.Context, owner, key, op string, amount int64) (int64, error) {
	if strings.TrimSpace(key) == "" {
		return 0, fmt.Errorf("%w: sequence key is required", datastore.ErrInvalidQuery)
	}
	ctx, err := b.resolveCtx(ctx, owner)
	if err != nil {
		return 0, err
	}
	coll := b.sequences()
	filter := bson.D{{Key: "_id", Value: sequenceID{Owner: owner, Key: key}}}
	var result sequenceValue
	opts := options.FindOneAndUpdate().SetReturnDocument(options.After)
	if amount <= 0 {
		err = coll.FindOne(ctx, filter).Decode(&result)
	} else {
		update := bson.M{op: bson.M{"value": amount}}
		err = coll.FindOneAndUpdate(ctx, filter, update, opts).Decode(&result)
	}
	if !errors.Is(err, mongo.ErrNoDocuments) {
		return result.Value, mapMongoErr(err)
	}

	// Import the high-water mark once. The pipeline uses the winning writer's
	// value if another allocator inserted the scoped row during the legacy read.
	var legacy sequenceValue
	err = coll.FindOne(ctx, bson.M{"_id": key}).Decode(&legacy)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return 0, mapMongoErr(err)
	}
	if amount <= 0 {
		return legacy.Value, nil
	}
	if op == "$inc" {
		op = "$add"
	}
	current := bson.M{"$ifNull": bson.A{"$value", legacy.Value}}
	init := mongo.Pipeline{bson.D{{Key: "$set", Value: bson.M{"value": bson.M{op: bson.A{current, amount}}}}}}
	for i := 0; i < maxSequenceRetries; i++ {
		err = coll.FindOneAndUpdate(ctx, filter, init, opts.SetUpsert(true)).Decode(&result)
		if err == nil {
			return result.Value, nil
		}
		retry, mapped := classifySequenceInitErr(err, mongo.SessionFromContext(ctx) != nil)
		if !retry {
			return 0, mapped
		}
	}
	return 0, fmt.Errorf("%w: %w", datastore.ErrSequenceRace, err)
}

func classifySequenceInitErr(err error, inSession bool) (retry bool, mapped error) {
	if !mongo.IsDuplicateKeyError(err) {
		return false, mapMongoErr(err)
	}
	if inSession {
		// An upsert duplicate-key inside a multi-document transaction aborts the active
		// MongoDB transaction; return retryable ErrSequenceRace instead of terminal ErrDuplicateKey
		// so transaction retry loops converge cleanly on concurrent first initialization.
		return false, fmt.Errorf("%w: %w", datastore.ErrSequenceRace, err)
	}
	return true, nil
}

type sequenceStream struct {
	cur   *mongo.Cursor
	key   string
	value int64
}

func (s *sequenceStream) next(ctx context.Context) error {
	if !s.cur.Next(ctx) {
		s.key = ""
		return mapMongoErr(s.cur.Err())
	}
	var row struct {
		ID    bson.RawValue `bson:"_id"`
		Value int64         `bson:"value"`
	}
	if err := s.cur.Decode(&row); err != nil {
		return mapMongoErr(err)
	}
	if key, ok := row.ID.StringValueOK(); ok {
		s.key = key
	} else {
		var id sequenceID
		if err := row.ID.Unmarshal(&id); err != nil {
			return err
		}
		s.key = id.Key
	}
	if s.key == "" {
		return fmt.Errorf("%w: empty stored sequence key", datastore.ErrInvalidQuery)
	}
	s.value = row.Value
	return nil
}

// ScanSequences merges two ordered cursors. Unscoped keys are filtered by the migration schema.
func (b *Backend) ScanSequences(ctx context.Context, owner string, fn func(string, int64) error) (err error) {
	if fn == nil || strings.TrimSpace(owner) == "" {
		return fmt.Errorf("%w: sequence owner and callback required", datastore.ErrInvalidQuery)
	}
	ctx, err = b.resolveCtx(ctx, owner)
	if err != nil {
		return err
	}
	coll := b.sequences()
	opts := options.Find().SetSort(bson.D{{Key: "_id", Value: 1}}).SetBatchSize(128)
	var streams [2]sequenceStream
	for i, filter := range []bson.M{{"_id.owner": owner}, {"_id": bson.M{"$type": "string"}}} {
		cur, findErr := coll.Find(ctx, filter, opts)
		if findErr != nil {
			return mapMongoErr(findErr)
		}
		defer func() { err = errors.Join(err, cur.Close(ctx)) }()
		streams[i].cur = cur
		if err := streams[i].next(ctx); err != nil {
			return err
		}
	}
	a, bare := &streams[0], &streams[1]
	for a.key != "" || bare.key != "" {
		if err := ctx.Err(); err != nil {
			return err
		}
		key, val := a.key, a.value
		if key == "" || (bare.key != "" && bare.key < key) {
			key, val = bare.key, bare.value
		} else if bare.key == key {
			val = max(val, bare.value)
		}
		if err := fn(key, val); err != nil {
			return err
		}
		for i := range streams {
			if streams[i].key == key {
				if err := streams[i].next(ctx); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
