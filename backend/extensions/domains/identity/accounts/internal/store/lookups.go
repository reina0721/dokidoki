package store

import (
	"context"
	"crypto/subtle"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/identifier"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (s *Store) HintUUID(ctx context.Context, uid int64, hint string) (string, error) {
	if uid <= 0 || uid > identifier.MaxUID || hint == "" {
		return "", nil
	}
	cur, err := s.accounts().Find(ctx, bson.M{"uid": uid}, options.Find().SetLimit(2).SetProjection(bson.M{"_id": 0, "UUID": 1, "userDataBootstrapHint": 1}))
	if err != nil {
		return "", err
	}
	var rows []struct {
		UUID string `bson:"UUID"`
		Hint string `bson:"userDataBootstrapHint"`
	}
	if err = cur.All(ctx, &rows); err != nil {
		return "", err
	}
	if len(rows) != 1 || subtle.ConstantTimeCompare([]byte(rows[0].Hint), []byte(hint)) != 1 {
		return "", nil
	}
	return rows[0].UUID, nil
}
func (s *Store) TargetUUID(ctx context.Context, uid float64) (string, error) {
	var row struct {
		UUID string `bson:"UUID"`
	}
	err := dbconn.Database(s.db).Collection("user-auths").FindOne(ctx, bson.M{"uid": uid}, options.FindOne().SetProjection(bson.M{"UUID": 1})).Decode(&row)
	return row.UUID, normalizeMissing(err)
}
func (s *Store) UIDs(ctx context.Context, uids []float64) ([]struct {
	UID  int64
	UUID string
}, error) {
	cur, err := dbconn.Database(s.db).Collection("user-auths").Find(ctx, bson.M{"uid": bson.M{"$in": uids}}, options.Find().SetProjection(bson.M{"_id": 0, "uid": 1, "UUID": 1}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var rows []struct {
		UID  int64
		UUID string
	}
	for cur.Next(ctx) {
		var row struct {
			UID  int64  `bson:"uid"`
			UUID string `bson:"UUID"`
		}
		if err = cur.Decode(&row); err != nil {
			return nil, err
		}
		rows = append(rows, struct {
			UID  int64
			UUID string
		}(row))
	}
	return rows, cur.Err()
}
