package store

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (s *Blocks) ReserveWrite(ctx context.Context) error {
	session := mongo.SessionFromContext(ctx)
	if session == nil || !session.TransactionRunning() || session.Client() != s.DB.Database().Client() {
		return errors.New("block write requires the current transaction")
	}
	return nil
}
func (s *Blocks) Change(ctx context.Context, uuid string, uid int64, m rules.BlockMutation, value string, now int64) error {
	if err := s.ReserveWrite(ctx); err != nil {
		return err
	}
	live := s.DB.Database().Collection("blocklists")
	match := bson.M{"operatorUUID": uuid, "type": m.Kind, "value": value}
	if m.Remove {
		return s.archive(ctx, live, match, uuid, uid, now)
	}
	return s.insert(ctx, live, match, uid, m.MaxBeforeInsert, now)
}
func (s *Blocks) insert(ctx context.Context, live *mongo.Collection, match bson.M, uid, maxBefore, now int64) error {
	count, err := live.CountDocuments(ctx, bson.M{"operatorUUID": match["operatorUUID"], "type": match["type"]}, options.Count().SetLimit(maxBefore+1))
	if err != nil {
		return err
	}
	if count > maxBefore {
		return rules.ErrBlockQuota
	}
	err = live.FindOne(ctx, match, options.FindOne().SetProjection(bson.M{"_id": 1})).Err()
	if err == nil {
		return rules.ErrBlockExists
	}
	if !errors.Is(err, mongo.ErrNoDocuments) {
		return err
	}
	match["operatorUid"] = uid
	match["createDateTime"] = now
	match["__v"] = 0
	_, err = live.InsertOne(ctx, match)
	return err
}
