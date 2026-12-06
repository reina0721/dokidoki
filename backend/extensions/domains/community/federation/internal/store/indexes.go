package store

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	colActors         = "federation-actors"
	colFollowers      = "federation-followers"
	colActivities     = "federation-activities"
	colDomainPolicies = "federation-domain-policies"
)

// EnsureIndexes installs unique and query indexes across all four federation collections.
func EnsureIndexes(ctx context.Context, db *mongo.Database) error {
	if db == nil {
		return nil
	}
	specs := []struct {
		col    string
		models []mongo.IndexModel
	}{
		{
			col: colActors,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "accountId", Value: 1}}, Options: options.Index().SetName("accountId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "handleLower", Value: 1}}, Options: options.Index().SetName("handleLower_unique").SetUnique(true)},
				{
					Keys: bson.D{{Key: "did", Value: 1}},
					Options: options.Index().
						SetName("did_unique").
						SetUnique(true).
						SetPartialFilterExpression(bson.M{"did": bson.M{"$gt": ""}}),
				},
			},
		},
		{
			col: colFollowers,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "localHandleLower", Value: 1}, {Key: "remoteActorId", Value: 1}}, Options: options.Index().SetName("handle_remoteActor_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "localHandleLower", Value: 1}, {Key: "status", Value: 1}, {Key: "createdAt", Value: -1}}, Options: options.Index().SetName("handle_status_created")},
			},
		},
		{
			col: colActivities,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "activityId", Value: 1}}, Options: options.Index().SetName("activityId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "localHandleLower", Value: 1}, {Key: "direction", Value: 1}, {Key: "createdAt", Value: -1}}, Options: options.Index().SetName("handle_direction_created")},
				{Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "createdAt", Value: -1}}, Options: options.Index().SetName("account_created")},
			},
		},
		{
			col: colDomainPolicies,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "domain", Value: 1}}, Options: options.Index().SetName("domain_unique").SetUnique(true)},
			},
		},
	}
	for _, sp := range specs {
		if _, err := db.Collection(sp.col).Indexes().CreateMany(ctx, sp.models); err != nil {
			return err
		}
	}
	return nil
}
