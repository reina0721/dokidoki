// Package maintenance contains relationships' native read-only index maintenance plan.
package maintenance

import (
	"context"

	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type inspector interface {
	InspectMongo(context.Context, []docconn.IndexPlan) ([]port.Finding, error)
}

func Inspection(conn docconn.Connection) port.Inspection {
	return inspection(docconn.NewReader(conn))
}

func inspection(reader inspector) port.Inspection {
	return port.Inspection{ID: "relationships", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		return reader.InspectMongo(ctx, []docconn.IndexPlan{
			{ID: "relationships.edge", Collection: "followings", Keys: bson.D{{Key: "followerUuid", Value: 0}, {Key: "followingUuid", Value: 0}}, Unique: true},
			{ID: "relationships.following", Collection: "followings", Keys: bson.D{{Key: "followerUuid", Value: 0}, {Key: "followingCreateTime", Value: 0}, {Key: "_id", Value: 0}}},
			{ID: "relationships.followers", Collection: "followings", Keys: bson.D{{Key: "followingUuid", Value: 0}, {Key: "followingCreateTime", Value: 0}, {Key: "_id", Value: 0}}},
			{ID: "relationships.special_followers", Collection: "followings", Keys: bson.D{{Key: "followingUuid", Value: 0}, {Key: "relationType", Value: 0}, {Key: "followerUuid", Value: 0}}},
			{ID: "relationships.following_by_type", Collection: "followings", Keys: bson.D{{Key: "followerUuid", Value: 0}, {Key: "relationType", Value: 0}, {Key: "followingCreateTime", Value: 0}, {Key: "_id", Value: 0}}},
			{ID: "relationships.aliases.pair", Collection: "relationship-aliases", Keys: bson.D{{Key: "ownerAccountId", Value: 0}, {Key: "targetAccountId", Value: 0}}, Unique: true},
			{ID: "relationships.aliases.owner", Collection: "relationship-aliases", Keys: bson.D{{Key: "ownerAccountId", Value: 0}, {Key: "updatedAt", Value: 0}, {Key: "_id", Value: 0}}},
		})
	}}
}
