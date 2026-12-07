package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Writer struct{ conn docconn.Connection }

func NewWriter(conn docconn.Connection) Writer { return Writer{conn: conn} }

type historyDoc struct {
	AccountID  string `bson:"accountId"`
	UID        int64  `bson:"uid"`
	TargetType string `bson:"targetType"`
	TargetID   string `bson:"targetId"`
	Anchor     string `bson:"anchor,omitempty"`
	Title      string `bson:"title,omitempty"`
	UpdatedAt  int64  `bson:"updatedAt"`
}

func toAPIEntry(d historyDoc) api.Entry {
	return api.Entry{
		AccountID:  d.AccountID,
		UID:        d.UID,
		TargetType: d.TargetType,
		TargetID:   d.TargetID,
		Anchor:     d.Anchor,
		Title:      d.Title,
		UpdatedAt:  d.UpdatedAt,
	}
}

func database(conn docconn.Connection) (*mongo.Database, error) {
	db := docconn.Database(conn)
	if db == nil {
		return nil, errors.New("history database unavailable")
	}
	return db, nil
}

// Upsert records or refreshes a browsing history entry without clobbering existing
// anchor or title fields when omitted (nil).
func (w Writer) Upsert(ctx context.Context, in api.UpsertInput) (api.Entry, error) {
	db, err := database(w.conn)
	if err != nil {
		return api.Entry{}, err
	}
	match := bson.M{
		"accountId":  in.AccountID,
		"targetType": in.TargetType,
		"targetId":   in.TargetID,
	}
	set := bson.M{
		"uid":       in.UID,
		"updatedAt": in.Now,
	}
	if in.Anchor != nil {
		set["anchor"] = *in.Anchor
	}
	if in.Title != nil {
		set["title"] = *in.Title
	}
	opts := options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)
	coll := db.Collection("browsing-histories")
	var doc historyDoc
	err = coll.FindOneAndUpdate(ctx, match, bson.M{
		"$set": set,
		"$setOnInsert": bson.M{
			"accountId":  in.AccountID,
			"targetType": in.TargetType,
			"targetId":   in.TargetID,
			"createdAt":  in.Now,
		},
	}, opts).Decode(&doc)
	if mongo.IsDuplicateKeyError(err) {
		err = coll.FindOneAndUpdate(ctx, match, bson.M{"$set": set}, options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&doc)
	}
	if err != nil {
		return api.Entry{}, err
	}
	return toAPIEntry(doc), nil
}

func (w Writer) DeleteEntry(ctx context.Context, accountID, targetType, targetID string) error {
	db, err := database(w.conn)
	if err != nil {
		return err
	}
	_, err = db.Collection("browsing-histories").DeleteOne(ctx, bson.M{
		"accountId":  accountID,
		"targetType": targetType,
		"targetId":   targetID,
	})
	return err
}

func (w Writer) ClearAll(ctx context.Context, accountID string) error {
	db, err := database(w.conn)
	if err != nil {
		return err
	}
	_, err = db.Collection("browsing-histories").DeleteMany(ctx, bson.M{
		"accountId": accountID,
	})
	return err
}
