// Package maintenance contains this owner's native read-only maintenance plans.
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
	return port.Inspection{ID: "blocking", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		return reader.InspectMongo(ctx, []dbconn.IndexPlan{
			{ID: "blocking.id", Collection: "blocklists", Keys: bson.D{{Key: "ruleId", Value: 0}}, Unique: true},
			{ID: "blocking.created", Collection: "blocklists", Keys: bson.D{{Key: "createDateTime", Value: -1}}},
			{ID: "blocking.rule", Collection: "blocklists", Keys: bson.D{{Key: "operatorUUID", Value: 0}, {Key: "type", Value: 0}, {Key: "value", Value: 0}}, Unique: true},
			{ID: "blocking.list", Collection: "blocklists", Keys: bson.D{{Key: "operatorUUID", Value: 0}, {Key: "type", Value: 0}, {Key: "createDateTime", Value: -1}}},
			{ID: "blocking.incoming", Collection: "blocklists", Keys: bson.D{{Key: "operatorUid", Value: 0}, {Key: "value", Value: 0}, {Key: "type", Value: 0}}},
		})
	}}
}
