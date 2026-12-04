// Package maintenance contains this owner's native read-only maintenance plans.
package maintenance

import (
	"context"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type plan = struct {
	ID, Collection string
	Keys           bson.D
	Fields         []string
	Unique, Legacy bool
}
type Inspector interface {
	InspectMongo(context.Context, []plan) ([]port.Finding, error)
}

func Inspection(reader Inspector) port.Inspection {
	return port.Inspection{ID: "blocking", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		return reader.InspectMongo(ctx, []plan{
			{ID: "blocking.created", Collection: "blocklists", Keys: bson.D{{Key: "createDateTime", Value: -1}}},
			{ID: "blocking.rule", Collection: "blocklists", Keys: bson.D{{Key: "operatorUUID", Value: 0}, {Key: "type", Value: 0}, {Key: "value", Value: 0}}},
			{ID: "blocking.list", Collection: "blocklists", Keys: bson.D{{Key: "operatorUUID", Value: 0}, {Key: "type", Value: 0}, {Key: "createDateTime", Value: -1}}},
		})
	}}
}
