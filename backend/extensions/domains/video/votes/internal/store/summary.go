package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

const (
	upvotes   = "video-upvotes"
	downvotes = "video-downvotes"
)

type Database = dbconn.Connection

type Votes struct{ DB Database }

func (v Votes) Direction(ctx context.Context, videoID, uid int64, down bool) (int64, bool, error) {
	collection := upvotes
	if down {
		collection = downvotes
	}
	var mine any = false
	if uid > 0 {
		mine = bson.M{"$eq": bson.A{"$uid", uid}}
	}
	query := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"videoId": videoID, "invalidFlag": false}}},
		{{Key: "$group", Value: bson.M{"_id": nil, "count": bson.M{"$sum": 1}, "mine": bson.M{"$max": mine}}}},
	}
	cur, err := dbconn.Database(v.DB).Collection(collection).Aggregate(ctx, query)
	if err != nil {
		return 0, false, err
	}
	var rows []struct {
		Count int64 `bson:"count"`
		Mine  bool  `bson:"mine"`
	}
	if err = cur.All(ctx, &rows); err != nil || len(rows) == 0 {
		return 0, false, err
	}
	return rows[0].Count, rows[0].Mine, nil
}

type Subject = struct {
	UUID string
	UID  *int64
}
type Accounts interface {
	ProfileAccount(context.Context, Subject, string) (string, int64, error)
}
type Viewer struct{ Accounts Accounts }

func (v Viewer) ViewerUID(ctx context.Context, uuid string) (int64, error) {
	_, uid, err := v.Accounts.ProfileAccount(ctx, Subject{UUID: uuid}, "")
	if errors.Is(err, mongo.ErrNoDocuments) {
		return uid, nil
	}
	return uid, err
}

// Reader joins the two operations used to compute a vote summary.
type Reader struct {
	Votes
	Viewer
}
