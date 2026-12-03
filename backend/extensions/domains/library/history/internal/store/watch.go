package store

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/naturalkey"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"strconv"
	"time"
)

func (w Writer) RecordWatch(ctx context.Context, uuid string, uid, videoID int64, now time.Time) error {
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	match := bson.M{"UUID": uuid, "uid": uid, "videoId": videoID, "watchDateTime": bson.M{"$gte": start.UnixMilli(), "$lte": start.AddDate(0, 0, 1).UnixMilli()}}
	insert := bson.M{"_id": bson.ObjectID(naturalkey.Digest12(uuid, strconv.FormatInt(uid, 10), strconv.FormatInt(videoID, 10), strconv.FormatInt(start.UnixMilli(), 10))), "watchDateTime": now.UnixMilli(), "editDateTime": now.UnixMilli(), "editBy": uuid, "createDateTime": now.UnixMilli(), "createBy": uuid, "__v": 0}
	_, err := w.Database.Database().Collection("video-watch-records").UpdateOne(ctx, match, bson.M{"$setOnInsert": insert}, options.UpdateOne().SetUpsert(true))
	return err
}

func (w Writer) RecordHistory(ctx context.Context, uuid string, uid, videoID int64, now time.Time) error {
	_, err := w.save(ctx, uuid, uid, "video", strconv.FormatInt(videoID, 10), nil, false, now.UnixMilli())
	return err
}
