// Package maintenance contains assets' native read-only index maintenance plan.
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
	return port.Inspection{ID: "assets", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		return reader.InspectMongo(ctx, []docconn.IndexPlan{
			{ID: "assets.reservations.status", Collection: "media-asset-reservations", Keys: bson.D{{Key: "status", Value: 0}, {Key: "createdAt", Value: 0}}},
			{ID: "assets.reservations.expiry", Collection: "media-asset-reservations", Keys: bson.D{{Key: "expiresAt", Value: 0}}},
			{ID: "assets.reservations.owner", Collection: "media-asset-reservations", Keys: bson.D{{Key: "owner", Value: 0}, {Key: "purpose", Value: 0}}},
			{ID: "assets.references.owner", Collection: "media-asset-references", Keys: bson.D{{Key: "owner", Value: 0}, {Key: "purpose", Value: 0}}},
			{ID: "assets.references.stage", Collection: "media-asset-references", Keys: bson.D{{Key: "entityStage", Value: 0}}},
		})
	}}
}
