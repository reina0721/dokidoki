package store

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/watch"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readconcern"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

func watchDocuments(o watch.Observation) (bson.M, bson.M) {
	start, _ := o.Window()
	now := o.At.UnixMilli()
	match := bson.M{
		"accountId": o.UUID,
		"videoId":   o.Video,
		"watchDay":  start,
	}
	insert := bson.M{
		"accountId":     o.UUID,
		"uid":           o.UID,
		"videoId":       o.Video,
		"watchDay":      start,
		"watchDateTime": now,
		"createdAt":     now,
	}
	return match, bson.M{"$setOnInsert": insert}
}

func (w Writer) RecordWatch(ctx context.Context, accountID string, uid, videoID int64, now time.Time) error {
	return w.Write(ctx, watch.Observation{UUID: accountID, UID: uid, Video: videoID, At: now})
}

func (w Writer) Write(ctx context.Context, o watch.Observation) error {
	match, update := watchDocuments(o)
	db, err := database(w.conn)
	if err != nil {
		return err
	}
	result, err := db.Collection("video-watch-records").UpdateOne(docconn.Independent(ctx), match, update, options.UpdateOne().SetUpsert(true))
	if err == nil && !result.Acknowledged {
		return errors.New("watch write was not acknowledged")
	}
	if mongo.IsDuplicateKeyError(err) {
		return nil
	}
	return err
}

func (w Writer) Independent(ctx context.Context) bool { return mongo.SessionFromContext(ctx) != nil }

func (w Writer) Shared(ctx context.Context, o watch.Observation, seal func() bool) (bool, error) {
	db, err := database(w.conn)
	if err != nil {
		return false, err
	}
	coll := db.Collection("video-watch-records", options.Collection().SetReadConcern(readconcern.Majority()).SetReadPreference(readpref.Primary()).SetWriteConcern(writeconcern.Majority()))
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
	if mongo.IsDuplicateKeyError(err) {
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
	if count > 1 && err != nil {
		retry, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		_, retryErr := coll.UpdateOne(retry, match, update, options.UpdateOne().SetUpsert(true))
		return false, retryErr
	}
	return count >= 1, nil
}

func unknownWatch(err error) bool {
	var server mongo.ServerError
	var write mongo.WriteException
	return errors.Is(err, context.DeadlineExceeded) || mongo.IsNetworkError(err) || mongo.IsTimeout(err) ||
		errors.As(err, &server) && (server.HasErrorLabel("RetryableWriteError") || server.HasErrorLabel("UnknownTransactionCommitResult")) ||
		errors.As(err, &write) && write.WriteConcernError != nil
}

func (w Writer) RecordHistory(ctx context.Context, accountID string, uid, videoID int64, now time.Time) error {
	return w.RecordHistoryWithTitle(ctx, accountID, uid, videoID, "", now)
}

func (w Writer) RecordHistoryWithTitle(ctx context.Context, accountID string, uid, videoID int64, title string, now time.Time) error {
	in := api.UpsertInput{
		AccountID:  accountID,
		UID:        uid,
		TargetType: api.TargetVideo,
		TargetID:   strconv.FormatInt(videoID, 10),
		Now:        now.UnixMilli(),
	}
	if title != "" {
		in.Title = &title
	}
	_, err := w.Upsert(ctx, in)
	return err
}
