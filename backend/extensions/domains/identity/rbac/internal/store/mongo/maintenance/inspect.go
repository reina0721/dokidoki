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
	return port.Inspection{ID: "rbac", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		return reader.InspectMongo(ctx, []plan{
			{ID: "rbac.api-path", Collection: "rbac-api-lists", Keys: bson.D{{Key: "apiPath", Value: 0}}, Unique: true},
			{ID: "rbac.api-id", Collection: "rbac-api-lists", Keys: bson.D{{Key: "apiPathUuid", Value: 0}}, Unique: true},
			{ID: "rbac.role-name", Collection: "rbac-roles", Keys: bson.D{{Key: "roleName", Value: 0}}, Unique: true},
			{ID: "rbac.role-id", Collection: "rbac-roles", Keys: bson.D{{Key: "roleUuid", Value: 0}}, Unique: true},
		})
	}}
}
