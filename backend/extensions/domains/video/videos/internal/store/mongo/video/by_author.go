package persistence

import (
	"context"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func (v Reader) ByAuthor(ctx context.Context, uid int64) ([]map[string]any, error) {
	return v.rows(ctx, bson.A{bson.M{"$match": bson.M{"uploaderId": uid, "pendingReview": false}}, bson.M{"$project": fields(cardFields + " videoPart editDateTime")}})
}
