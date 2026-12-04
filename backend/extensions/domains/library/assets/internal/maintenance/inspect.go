// Package maintenance contains assets' native read-only index maintenance plan.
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
	return port.Inspection{ID: "assets", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		return reader.InspectMongo(ctx, []dbconn.IndexPlan{
			{ID: "assets.reservations.status", Collection: "media-asset-reservations", Keys: bson.D{{Key: "status", Value: 0}, {Key: "createdAt", Value: 0}}},
			{ID: "assets.reservations.expiry", Collection: "media-asset-reservations", Keys: bson.D{{Key: "expiresAt", Value: 0}}},
			{ID: "assets.reservations.owner", Collection: "media-asset-reservations", Keys: bson.D{{Key: "owner", Value: 0}, {Key: "purpose", Value: 0}}},
			{ID: "assets.references.owner", Collection: "media-asset-references", Keys: bson.D{{Key: "owner", Value: 0}, {Key: "purpose", Value: 0}}},
			{ID: "assets.references.stage", Collection: "media-asset-references", Keys: bson.D{{Key: "entityStage", Value: 0}}},
		})
	}}
}
