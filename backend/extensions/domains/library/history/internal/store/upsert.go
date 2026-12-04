package store

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/naturalkey"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"strconv"
)

type Writer struct{ conn dbconn.Connection }

func NewWriter(conn dbconn.Connection) Writer { return Writer{conn} }
func database(conn dbconn.Connection) (*mongo.Database, error) {
	db := dbconn.Database(conn)
	if db == nil {
		return nil, errors.New("history database unavailable")
	}
	return db, nil
}
func singleDocument(result *mongo.SingleResult) (map[string]any, error) {
	var row map[string]any
	err := result.Decode(&row)
	return row, err
}
func (w Writer) save(ctx context.Context, uuid string, uid int64, category, id string, anchor *string, setAnchor bool, now int64) (map[string]any, error) {
	match := bson.M{"UUID": uuid, "uid": uid, "category": category, "id": id}
	fields := bson.M{"lastUpdateDateTime": now, "editDateTime": now}
	if setAnchor {
		fields["anchor"] = anchor
	}
	insert := bson.M{"_id": bson.ObjectID(naturalkey.Digest12(uuid, strconv.FormatInt(uid, 10), category, id)), "__v": 0}
	opts := options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)
	db, err := database(w.conn)
	if err != nil {
		return nil, err
	}
	coll := dbconn.Adapters{}.Documents(db, "browsing-histories")
	row, err := singleDocument(coll.FindOneAndUpdate(ctx, match, bson.M{"$set": fields, "$setOnInsert": insert}, opts))
	if mongo.IsDuplicateKeyError(err) {
		return singleDocument(coll.FindOneAndUpdate(ctx, match, bson.M{"$set": fields}, options.FindOneAndUpdate().SetReturnDocument(options.After)))
	}
	return row, err
}
