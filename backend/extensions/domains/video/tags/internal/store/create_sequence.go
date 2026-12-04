package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func nextTagID(tx context.Context, db *mongo.Database) (int64, error) {
	var last struct {
		ID int64 `bson:"tagId"`
	}
	find := options.FindOne().SetSort(bson.D{{Key: "tagId", Value: -1}}).SetProjection(bson.M{"_id": 0, "tagId": 1})
	err := db.Collection("video-tags").FindOne(tx, bson.M{}, find).Decode(&last)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return 0, err
	}
	advance := mongo.Pipeline{{{Key: "$set", Value: bson.M{"sequenceValue": bson.M{"$add": bson.A{bson.M{"$max": bson.A{"$sequenceValue", last.ID}}, 1}}}}}}
	var next struct {
		TagID int64 `bson:"sequenceValue"`
	}
	err = db.Collection("sequence-values").FindOneAndUpdate(tx, bson.M{"_id": "video-tag"}, advance,
		options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&next)
	return next.TagID, err
}

func (s Store) Create(ctx context.Context, names []api.TagLanguage) (int64, error) {
	tag := (Snapshots{}).Snapshot(api.TagSnapshot{TagNameList: names, EditDateTime: clock.Now(s.Clock).UnixMilli()})
	doc, err := storedTag(tag)
	if err != nil {
		return 0, err
	}
	db := dbconn.Database(s.DB)
	err = s.Tx.Within(ctx, func(tx context.Context) error {
		id, err := nextTagID(tx, db)
		if err != nil {
			return err
		}
		doc.TagID = id
		_, err = db.Collection("video-tags").InsertOne(tx, bson.M{"_id": doc.ID, "tagId": id,
			"tagNameList": doc.TagNameList, "editDateTime": doc.EditDateTime, "__v": 0})
		return err
	})
	return doc.TagID, err
}
