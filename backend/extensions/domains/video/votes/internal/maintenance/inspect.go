// Package maintenance contains votes' native read-only index maintenance plan.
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
	return port.Inspection{ID: "votes", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		return reader.InspectMongo(ctx, []docconn.IndexPlan{
			{ID: "votes.identity", Collection: "video-votes", Keys: bson.D{{Key: "videoUuid", Value: 0}, {Key: "accountId", Value: 0}}, Unique: true},
			{ID: "votes.tally", Collection: "video-votes", Keys: bson.D{{Key: "videoUuid", Value: 0}, {Key: "direction", Value: 0}}},
		})
	}}
}
