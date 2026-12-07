// Package maintenance contains this owner's native read-only maintenance plans.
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
	return port.Inspection{ID: "favorites", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		return reader.InspectMongo(ctx, []docconn.IndexPlan{
			{ID: "favorites.id", Collection: "favorites", Keys: bson.D{{Key: "favoritesId", Value: 0}}, Unique: true},
			{ID: "favorites.owner", Collection: "favorites", Keys: bson.D{{Key: "creator", Value: 0}}},
			{ID: "favorites.account", Collection: "favorites", Keys: bson.D{{Key: "ownerAccountId", Value: 0}, {Key: "createdAt", Value: 0}}},
			{ID: "favorites.updated", Collection: "favorites", Keys: bson.D{{Key: "ownerAccountId", Value: 0}, {Key: "updatedAt", Value: 0}, {Key: "favoritesId", Value: 0}}},
			{ID: "favorites.item.unique", Collection: "favorite-items", Keys: bson.D{{Key: "favoriteId", Value: 0}, {Key: "videoUuid", Value: 0}}, Unique: true},
			{ID: "favorites.item.list", Collection: "favorite-items", Keys: bson.D{{Key: "favoriteId", Value: 0}, {Key: "addedAt", Value: 0}, {Key: "videoUuid", Value: 0}}},
			{ID: "favorites.item.weight", Collection: "favorite-items", Keys: bson.D{{Key: "favoriteId", Value: 0}, {Key: "sortWeight", Value: 0}, {Key: "addedAt", Value: 0}}},
			{ID: "favorites.sub.unique", Collection: "favorite-subscriptions", Keys: bson.D{{Key: "favoriteId", Value: 0}, {Key: "subscriberAccountId", Value: 0}}, Unique: true},
			{ID: "favorites.sub.list", Collection: "favorite-subscriptions", Keys: bson.D{{Key: "subscriberAccountId", Value: 1}, {Key: "createdAt", Value: -1}}},
			{ID: "favorites.collab.unique", Collection: "favorite-collaborators", Keys: bson.D{{Key: "favoriteId", Value: 0}, {Key: "collaboratorAccountId", Value: 0}}, Unique: true},
			{ID: "favorites.collab.member", Collection: "favorite-collaborators", Keys: bson.D{{Key: "collaboratorAccountId", Value: 1}, {Key: "createdAt", Value: -1}}},
			{ID: "favorites.collab.logs", Collection: "favorite-collab-logs", Keys: bson.D{{Key: "favoriteId", Value: 1}, {Key: "createdAt", Value: -1}}},
		})
	}}
}
