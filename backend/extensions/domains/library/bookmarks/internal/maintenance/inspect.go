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
	return port.Inspection{ID: "bookmarks", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		return reader.InspectMongo(ctx, []docconn.IndexPlan{
			{ID: "bookmarks.id", Collection: "user-bookmarks", Keys: bson.D{{Key: "bookmarkId", Value: 1}}, Unique: true},
			{ID: "bookmarks.recent", Collection: "user-bookmarks", Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "createdAt", Value: -1}}},
			{ID: "bookmarks.target", Collection: "user-bookmarks", Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "targetType", Value: 1}, {Key: "targetId", Value: 1}}},
			{ID: "bookmarks.tags", Collection: "user-bookmarks", Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "tags", Value: 1}}},
		})
	}}
}
