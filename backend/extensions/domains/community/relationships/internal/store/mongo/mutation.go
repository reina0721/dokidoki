package store

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/relations"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
	"strings"
)

type Database interface{ Database() *mongo.Database }
type ProfileSource interface{ CommunityProfileSourceV1() string }
type Feed struct {
	DB       Database
	Profiles ProfileSource
}

func (f *Feed) primary(name string) *mongo.Collection {
	return f.DB.Database().Collection(name, options.Collection().SetReadPreference(readpref.Primary()))
}

func (f *Feed) ChangeEdge(tx context.Context, actor, target string, remove bool, now int64) error {
	if err := f.ReserveWrite(tx); err != nil {
		return err
	}
	c := f.DB.Database().Collection("followings")
	match := bson.M{"followerUuid": actor, "followingUuid": target}

	if remove {
		cur, err := c.Find(tx, match, options.Find().SetLimit(2).SetProjection(documentFields("followerUuid followingUuid followingType isFavorite followingEditDateTime followingCreateTime")))
		if err != nil {
			return err
		}
		var rows []bson.M
		if err := cur.All(tx, &rows); err != nil {
			return err
		}
		if len(rows) != 1 {
			return relations.ErrFollowMissing
		}
		record := rows[0]
		record["unfollowingReasonType"], record["unfollowingDateTime"], record["unfollowingEditDateTime"], record["unfollowingCreateTime"] = "normal", now, now, now
		record["__v"] = 0
		if _, err := f.DB.Database().Collection("unfollowings").InsertOne(tx, record); err != nil {
			if mongo.IsDuplicateKeyError(err) {
				return relations.ErrFollowArchive
			}
			return err
		}
		match["_id"] = record["_id"]
		res, err := c.DeleteOne(tx, match)
		if err != nil {
			return err
		}
		if res.DeletedCount != 1 {
			return relations.ErrFollowMissing
		}
	} else {
		err := c.FindOne(tx, match, options.FindOne().SetProjection(bson.M{"_id": 1})).Err()
		if err == nil {
			return relations.ErrFollowExists
		}
		if !errors.Is(err, mongo.ErrNoDocuments) {
			return err
		}
		match["followingType"], match["isFavorite"], match["followingEditDateTime"], match["followingCreateTime"], match["__v"] = "normal", false, now, now, 0
		if _, err = c.InsertOne(tx, match); err != nil {
			return err
		}
	}
	return nil
}
func documentFields(names string) bson.M {
	out := bson.M{}
	for _, name := range strings.Fields(names) {
		out[name] = 1
	}
	return out
}

func (f *Feed) ReserveWrite(ctx context.Context) error {
	s := mongo.SessionFromContext(ctx)
	if s == nil || !s.TransactionRunning() || s.Client() != f.DB.Database().Client() {
		return errors.New("relationship write requires the current transaction")
	}
	return nil
}
