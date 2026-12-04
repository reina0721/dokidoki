package store

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/naturalkey"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/watch"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readconcern"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
	"strconv"
	"time"
)

func watchDocuments(o watch.Observation) (bson.M, bson.M) {
	start, end := o.Window()
	now := o.At.UnixMilli()
	match := bson.M{"UUID": o.UUID, "uid": o.UID, "videoId": o.Video, "watchDateTime": bson.M{"$gte": start, "$lte": end}}
	id := naturalkey.Digest12(o.UUID, strconv.FormatInt(o.UID, 10), strconv.FormatInt(o.Video, 10), strconv.FormatInt(start, 10))
	insert := bson.M{"_id": bson.ObjectID(id), "watchDateTime": now, "editDateTime": now, "editBy": o.UUID, "createDateTime": now, "createBy": o.UUID, "__v": 0}
	return match, bson.M{"$setOnInsert": insert}
}
func (w Writer) RecordWatch(ctx context.Context, uuid string, uid, videoID int64, now time.Time) error {
	return w.Write(ctx, watch.Observation{UUID: uuid, UID: uid, Video: videoID, At: now})
}
func (w Writer) Write(ctx context.Context, o watch.Observation) error {
	if _, err := w.Boundary.View(ctx); err != nil {
		return err
	}
	match, update := watchDocuments(o)
	result, err := w.Database.Database().Collection("video-watch-records").UpdateOne(ctx, match, update, options.UpdateOne().SetUpsert(true))
	if err == nil && !result.Acknowledged {
		return errors.New("watch write was not acknowledged")
	}
	return err
}
func (w Writer) Independent(ctx context.Context) bool {
	view, err := w.Boundary.View(ctx)
	return err != nil || view != transaction.Public
}

// Every positive shared result refers to a primary majority-acknowledged write
// or a pre-existing majority-visible fact satisfying the same inclusive day range.
func (w Writer) Shared(ctx context.Context, o watch.Observation, seal func() bool) (bool, error) {
	view, err := w.Boundary.View(ctx)
	if err != nil {
		return false, err
	}
	if view != transaction.Public {
		return false, transaction.ErrAlreadyJoined
	}
	coll := w.Database.Database().Collection("video-watch-records", options.Collection().SetReadConcern(readconcern.Majority()).SetReadPreference(readpref.Primary()).SetWriteConcern(writeconcern.Majority()))
	match, update := watchDocuments(o)
	write, cancel := context.WithTimeout(ctx, 8*time.Second)
	result, err := coll.UpdateOne(write, match, update, options.UpdateOne().SetUpsert(true))
	cancel()
	return confirmWatch(ctx, coll, match, update, result, err, seal())
}
func confirmWatch(ctx context.Context, coll *mongo.Collection, match, update bson.M, result *mongo.UpdateResult, err error, joined bool) (bool, error) {
	if err == nil && (result.UpsertedCount == 1 || !joined) {
		return true, nil
	}
	if err != nil && !unknownWatch(err) {
		return false, err
	}
	read, finish := context.WithTimeout(ctx, 2*time.Second)
	defer finish()
	count, readErr := coll.CountDocuments(read, match, options.Count().SetLimit(2))
	if readErr != nil {
		return false, readErr
	}
	if count == 0 {
		if err != nil {
			return false, err
		}
		return false, errors.New("watch record disappeared before confirmation")
	}
	// Equivalent duplicate legacy rows do not establish which individual call was
	// satisfied. Keep their original synchronous UpdateOne for all followers.
	if count > 1 && err != nil {
		// The original attempt has no definite acknowledgement. Reissue its own
		// idempotent update before settling the leader; followers still write separately.
		retry, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		_, retryErr := coll.UpdateOne(retry, match, update, options.UpdateOne().SetUpsert(true))
		return false, retryErr
	}
	return count == 1, nil
}
func unknownWatch(err error) bool {
	var server mongo.ServerError
	var write mongo.WriteException
	return errors.Is(err, context.DeadlineExceeded) || mongo.IsNetworkError(err) || mongo.IsTimeout(err) || mongo.IsDuplicateKeyError(err) ||
		errors.As(err, &server) && (server.HasErrorLabel("RetryableWriteError") || server.HasErrorLabel("UnknownTransactionCommitResult")) ||
		errors.As(err, &write) && write.WriteConcernError != nil
}
func (w Writer) RecordHistory(ctx context.Context, uuid string, uid, videoID int64, now time.Time) error {
	_, err := w.save(ctx, uuid, uid, "video", strconv.FormatInt(videoID, 10), nil, false, now.UnixMilli())
	return err
}
