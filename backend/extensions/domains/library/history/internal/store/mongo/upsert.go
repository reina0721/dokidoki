package store

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/naturalkey"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"strconv"
)

type Database interface{ Database() *mongo.Database }
type CollectionSource interface {
	Documents(*mongo.Database, string, ...options.Lister[options.CollectionOptions]) *mongo.Collection
}
type Documents interface {
	CollectionSource
	AggregateRows(context.Context, *mongo.Collection, bson.A, ...options.Lister[options.AggregateOptions]) ([]map[string]any, error)
	SimpleCollation() *options.AggregateOptionsBuilder
}
type Writer struct {
	Boundary interface {
		View(context.Context) (transaction.View, error)
	}
	Database Database
	Docs     CollectionSource
}

func singleDocument(result *mongo.SingleResult) (map[string]any, error) {
	var row map[string]any
	err := result.Decode(&row)
	return row, err
}
func (w Writer) save(ctx context.Context, uuid string, uid int64, category, id string, anchor *string, setAnchor bool, now int64) (map[string]any, error) {
	if _, err := w.contextView(ctx); err != nil {
		return nil, err
	}
	match := bson.M{"UUID": uuid, "uid": uid, "category": category, "id": id}
	fields := bson.M{"lastUpdateDateTime": now, "editDateTime": now}
	if setAnchor {
		fields["anchor"] = anchor
	}
	insert := bson.M{"_id": bson.ObjectID(naturalkey.Digest12(uuid, strconv.FormatInt(uid, 10), category, id)), "__v": 0}
	opts := options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)
	coll := w.Docs.Documents(w.Database.Database(), "browsing-histories")
	row, err := singleDocument(coll.FindOneAndUpdate(ctx, match, bson.M{"$set": fields, "$setOnInsert": insert}, opts))
	if mongo.IsDuplicateKeyError(err) {
		return singleDocument(coll.FindOneAndUpdate(ctx, match, bson.M{"$set": fields}, options.FindOneAndUpdate().SetReturnDocument(options.After)))
	}
	return row, err
}

func (w Writer) contextView(ctx context.Context) (transaction.View, error) {
	if w.Boundary != nil {
		return w.Boundary.View(ctx)
	}
	// Direct native embedders can pass driver sessions without a kernel host.
	s := mongo.SessionFromContext(ctx)
	if s == nil {
		return transaction.Public, nil
	}
	if s.Client() != w.Database.Database().Client() {
		return transaction.Public, mongo.ErrWrongClient
	}
	if s.TransactionRunning() {
		return transaction.Active, nil
	}
	return transaction.Private, nil
}
