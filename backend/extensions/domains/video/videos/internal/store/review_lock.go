package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// LockedVideo keeps the complete preimage, including an existing review lock or an explicit null.
type LockedVideo struct {
	Row        map[string]any
	selector   bson.M
	collection *mongo.Collection
}

func (w Writer) LockVideo(tx context.Context, id int64, publicOnly bool) (LockedVideo, error) {
	videos := w.Docs.Documents(dbconn.Database(w.DB), "videos")
	match := bson.M{"videoId": id}
	if publicOnly {
		match["pendingReview"] = false
	}
	var previous map[string]any
	err := videos.FindOneAndUpdate(tx, match, bson.M{"$set": bson.M{"_reviewIndexLock": bson.NewObjectID()}}).Decode(&previous)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return LockedVideo{}, api.ErrNotFound
	}
	if err != nil {
		return LockedVideo{}, err
	}
	return LockedVideo{Row: previous, selector: bson.M{"_id": previous["_id"], "videoId": id}, collection: videos}, nil
}

func (v LockedVideo) Approve(tx context.Context) error {
	_, err := v.collection.UpdateOne(tx, v.selector, bson.M{"$set": bson.M{"pendingReview": false}, "$inc": bson.M{"_publicDetailRevision": int64(1)}})
	return err
}

func (v LockedVideo) RestoreLock(tx context.Context) error {
	update := bson.M{"$unset": bson.M{"_reviewIndexLock": ""}}
	if old, exists := v.Row["_reviewIndexLock"]; exists {
		update = bson.M{"$set": bson.M{"_reviewIndexLock": old}}
	}
	_, err := v.collection.UpdateOne(tx, v.selector, update)
	return err
}
