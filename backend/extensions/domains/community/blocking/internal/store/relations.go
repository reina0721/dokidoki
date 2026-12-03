package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/store/visibility"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// BlockRelations uses the owner's UUID for outgoing rules and the numeric UID
// for incoming rules. Existing records can have only one owner identifier.
func BlockRelations(ctx context.Context, db *mongo.Database, viewer, target string, targetUID int64) (visibility.ProfileBlockState, error) {
	var state visibility.ProfileBlockState
	filter := bson.M{"$or": bson.A{
		bson.M{"operatorUUID": viewer, "value": target, "type": bson.M{"$in": bson.A{"block", "hide"}}},
		bson.M{"operatorUid": targetUID, "value": viewer, "type": "block"},
	}}
	cursor, err := db.Collection("blocklists").Find(ctx, filter, options.Find().SetProjection(bson.M{"type": 1, "operatorUUID": 1, "operatorUid": 1, "value": 1}))
	if err != nil {
		return state, err
	}
	defer cursor.Close(ctx)
	for cursor.Next(ctx) {
		var rule struct {
			Type  string `bson:"type"`
			Owner string `bson:"operatorUUID"`
			UID   *int64 `bson:"operatorUid"`
			Value string `bson:"value"`
		}
		if err := cursor.Decode(&rule); err != nil {
			return state, err
		}
		if rule.Owner == viewer && rule.Value == target {
			if rule.Type == "hide" {
				state.Hidden = true
			} else {
				state.Blocked = true
			}
		}
		if rule.UID != nil && *rule.UID == targetUID && rule.Value == viewer && rule.Type == "block" {
			state.ByOther = true
		}
	}
	return state, cursor.Err()
}
