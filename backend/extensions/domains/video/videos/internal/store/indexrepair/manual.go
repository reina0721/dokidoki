package indexrepair

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/indexstate"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type ManualItem = indexstate.ManualItem

// Manual returns one operator page plus a lookahead row in stable numeric order.
func (l *Ledger) Manual(ctx context.Context, afterID int64) ([]ManualItem, error) {
	if afterID < 0 || afterID > maxID {
		return nil, errID
	}
	db, err := l.database()
	if err != nil {
		return nil, err
	}
	filter := bson.M{"state": "manual", "_id": bson.M{"$gt": afterID, "$lte": maxID}}
	ctx = independent(ctx)
	// Historical rows may contain raw errors or a malformed value. Restrict
	// the projection on the server so those fields never reach the operator.
	allowed := append(failureClasses(), "expired", "unknown")
	projection := bson.M{"_id": 0, "id": "$_id", "attempts": 1, "reason": bson.M{"$cond": bson.A{
		bson.M{"$in": bson.A{"$reason", allowed}}, "$reason", "unknown",
	}}}
	cur, err := db.Collection(WorkCollection).Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "_id", Value: 1}}).SetLimit(33).SetProjection(projection))
	if err != nil {
		return nil, err
	}
	items := []ManualItem{}
	if err := cur.All(ctx, &items); err != nil {
		return nil, err
	}
	return items, nil
}
