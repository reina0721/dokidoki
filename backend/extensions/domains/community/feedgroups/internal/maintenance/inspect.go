// Package maintenance contains feedgroups' native read-only index maintenance plan.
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
	return port.Inspection{ID: "feedgroups", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		return reader.InspectMongo(ctx, []docconn.IndexPlan{
			{ID: "feedgroups.id", Collection: "feed-groups", Keys: bson.D{{Key: "feedGroupUuid", Value: 0}}, Unique: true},
			{ID: "feedgroups.owner", Collection: "feed-groups", Keys: bson.D{{Key: "feedGroupCreatorUuid", Value: 0}, {Key: "createDateTime", Value: 0}, {Key: "feedGroupUuid", Value: 0}}},
			{ID: "feedgroups.owner-member", Collection: "feed-groups", Keys: bson.D{{Key: "feedGroupCreatorUuid", Value: 0}, {Key: "uuidList", Value: 0}}},
			{ID: "feedgroups.pending", Collection: "feed-groups", Keys: bson.D{{Key: "isUpdatedAfterReview", Value: 0}, {Key: "createDateTime", Value: 0}, {Key: "feedGroupUuid", Value: 0}}},
		})
	}}
}
