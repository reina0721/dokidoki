package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/store/visibility"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// BlockRelations checks outgoing rules for the viewer and incoming block rules
// from the target using both UUID and legacy numeric UID owner keys.
func BlockRelations(ctx context.Context, db *mongo.Database, viewer, target string, targetUID int64) (visibility.ProfileBlockState, error) {
	var state visibility.ProfileBlockState
	if db == nil || viewer == "" || (target == "" && targetUID <= 0) {
		return state, nil
	}
	branches := bson.A{}
	if target != "" {
		branches = append(branches,
			bson.M{"operatorUUID": viewer, "type": bson.M{"$in": bson.A{"block", "hide"}}, "value": target},
			bson.M{"operatorUUID": target, "type": "block", "value": viewer},
		)
	}
	if targetUID > 0 {
		branches = append(branches, bson.M{"operatorUid": targetUID, "value": viewer, "type": "block"})
	}
	filter := bson.M{"$or": branches}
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
		if target != "" && rule.Owner == viewer && rule.Value == target {
			if rule.Type == "hide" {
				state.Hidden = true
			} else {
				state.Blocked = true
			}
		}
		if rule.Type == "block" && rule.Value == viewer {
			if (target != "" && rule.Owner == target) || (targetUID > 0 && rule.UID != nil && *rule.UID == targetUID) {
				state.ByOther = true
			}
		}
	}
	return state, cursor.Err()
}
