package indexrepair

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"strconv"
)

type Review struct {
	*Ledger
	Boundary interface{ RequireJoined(context.Context) error }
}

func (r Review) BeginReview(ctx context.Context, id int64, intent api.ReviewIntent) (int64, error) {
	if e := r.Boundary.RequireJoined(ctx); e != nil {
		return 0, e
	}
	if !validID(id) || intent.OperationID == "" {
		return 0, errID
	}
	if err := r.Fence(ctx, id); err != nil {
		return 0, err
	}
	db, e := r.database()
	if e != nil {
		return 0, e
	}
	work := bson.M{"generation": bson.M{"$add": bson.A{bson.M{"$ifNull": bson.A{"$generation", int64(0)}}, int64(1)}}, "state": "waiting", "dirty": false, "attempts": 0, "token": bson.NilObjectID, "reason": "", "dueAt": after(r.cfg.Hold), "waitingSince": "$$NOW", "syncUntil": after(max(r.cfg.Hold, r.cfg.Lease)), "review": bson.M{"$literal": bson.M{"operation": intent.OperationID, "publish": intent.Publish, "source": bson.M{"title": []byte(intent.Source.Title), "description": []byte(intent.Source.Description), "category": []byte(intent.Source.Category), "tags": []byte(intent.Source.Tags)}, "identity": intent.Identity, "revision": intent.Revision, "actor": intent.Actor, "uid": intent.UID, "change": int(intent.Change)}}}
	var rec record
	e = db.Collection(WorkCollection).FindOneAndUpdate(ctx, bson.M{"_id": id}, bson.A{bson.M{"$set": work}}, options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)).Decode(&rec)
	if e != nil {
		return 0, e
	}
	if rec.Generation < 1 {
		return 0, errors.New("invalid review generation")
	}
	return rec.Generation, nil
}
func (r Review) active(ctx context.Context, id, g int64, update any) error {
	if e := r.Boundary.RequireJoined(ctx); e != nil {
		return e
	}
	if !validID(id) || g < 1 {
		return errID
	}
	db, e := r.database()
	if e != nil {
		return e
	}
	res, e := db.Collection(WorkCollection).UpdateOne(ctx, bson.M{"_id": id, "generation": g, "state": "waiting", "dirty": bson.M{"$ne": true}, "$expr": bson.M{"$gt": bson.A{"$syncUntil", "$$NOW"}}}, update)
	if e != nil {
		return e
	}
	if res.MatchedCount != 1 {
		return transaction.ErrConflict
	}
	return nil
}
func (r Review) GuardReview(ctx context.Context, id, g int64) error {
	return r.active(ctx, id, g, bson.M{"$inc": bson.M{"commitFence": int64(1)}})
}
func receiptKey(id, g int64) string {
	return "review/" + strconv.FormatInt(id, 10) + "/" + strconv.FormatInt(g, 10)
}
func (r Review) ConfirmReview(ctx context.Context, id, g int64) error {
	if e := r.active(ctx, id, g, bson.A{bson.M{"$set": clean()}}); e != nil {
		return e
	}
	db, e := r.database()
	if e != nil {
		return e
	}
	var work struct{ Review struct{ Operation string } }
	if e = db.Collection(WorkCollection).FindOne(ctx, bson.M{"_id": id, "generation": g}, options.FindOne().SetProjection(bson.M{"review.operation": 1})).Decode(&work); e != nil {
		return e
	}
	_, e = db.Collection(fenceCollection).InsertOne(ctx, bson.M{"_id": receiptKey(id, g), "operation": work.Review.Operation})
	return e
}
func (r Review) ReviewCommitted(ctx context.Context, id, g int64, op string) (bool, error) {
	if !validID(id) || g < 1 || op == "" {
		return false, errID
	}
	db, e := r.database()
	if e != nil {
		return false, e
	}
	e = db.Collection(fenceCollection).FindOne(ctx, bson.M{"_id": receiptKey(id, g), "operation": op}, options.FindOne().SetProjection(bson.M{"_id": 1})).Err()
	if errors.Is(e, mongo.ErrNoDocuments) {
		return false, nil
	}
	return e == nil, e
}
