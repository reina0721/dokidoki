package store

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"testing"
)

func TestSenderAndUploaderReturnFactsWithoutNativeNoRow(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	adapter := mongoadapters.ForDatabase(db)
	p := SenderFacts{Database: adapter, Adapter: adapter}
	if row, err := p.CommentSender(ctx, 7); row != nil || err != nil {
		t.Fatal(row, err)
	}
	if ok, err := p.HasUploader(ctx, "u"); ok || err != nil {
		t.Fatal(ok, err)
	}
	if _, err := db.Collection("user-infos").InsertOne(ctx, bson.M{"uid": float64(7), "UUID": "u", "username": nil, "gender": "x", "internalExample": "hidden"}); err != nil {
		t.Fatal(err)
	}
	row, err := p.CommentSender(ctx, 7)
	if err != nil || row == nil || row["username"] == nil || row["gender"] == nil || row["internalExample"] != nil {
		t.Fatal(row, err)
	}
	if ok, err := p.HasUploader(ctx, "u"); !ok || err != nil {
		t.Fatal(ok, err)
	}
	stop, cancel := context.WithCancel(ctx)
	cancel()
	if row, err := p.CommentSender(stop, 7); row != nil || !errors.Is(err, context.Canceled) {
		t.Fatal(row, err)
	}
	if ok, err := p.HasUploader(stop, "u"); ok || !errors.Is(err, context.Canceled) {
		t.Fatal(ok, err)
	}
}
