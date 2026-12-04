// Package maintenance contains votes' native read-only index maintenance plan.
package maintenance

import (
	"context"

	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type inspector interface {
	InspectMongo(context.Context, []dbconn.IndexPlan) ([]port.Finding, error)
}

func Inspection(conn dbconn.Connection) port.Inspection {
	return inspection(dbconn.NewReader(conn))
}

func inspection(reader inspector) port.Inspection {
	return port.Inspection{ID: "votes", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		return reader.InspectMongo(ctx, []dbconn.IndexPlan{
			{ID: "votes.identity", Collection: "video-votes", Keys: bson.D{{Key: "videoUuid", Value: 0}, {Key: "accountId", Value: 0}}, Unique: true},
			{ID: "votes.tally", Collection: "video-votes", Keys: bson.D{{Key: "videoUuid", Value: 0}, {Key: "direction", Value: 0}}},
		})
	}}
}
