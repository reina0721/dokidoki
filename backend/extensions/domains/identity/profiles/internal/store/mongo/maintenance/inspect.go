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
	return port.Inspection{ID: "profiles", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		return reader.InspectMongo(ctx, []plan{
			{ID: "profiles.profile-uuid", Collection: "user-infos", Keys: bson.D{{Key: "UUID", Value: 0}}, Unique: true},
			{ID: "profiles.profile-uid", Collection: "user-infos", Keys: bson.D{{Key: "uid", Value: 0}}, Unique: true},
			{ID: "profiles.profile-username", Collection: "user-infos", Keys: bson.D{{Key: "username", Value: 0}}, Unique: true},
			{ID: "profiles.settings-uuid", Collection: "user-settings", Keys: bson.D{{Key: "UUID", Value: 0}}, Unique: true},
			{ID: "profiles.settings-uid", Collection: "user-settings", Keys: bson.D{{Key: "uid", Value: 0}}, Unique: true},
		})
	}}
}
