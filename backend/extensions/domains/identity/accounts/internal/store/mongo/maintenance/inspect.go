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
	return port.Inspection{ID: "accounts", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		return reader.InspectMongo(ctx, []plan{
			{ID: "accounts.uuid", Collection: "user-auths", Keys: bson.D{{Key: "UUID", Value: 0}}, Unique: true},
			{ID: "accounts.uid", Collection: "user-auths", Keys: bson.D{{Key: "uid", Value: 0}}, Unique: true},
			{ID: "accounts.email", Collection: "user-auths", Keys: bson.D{{Key: "email", Value: 0}}, Unique: true},
			{ID: "accounts.email-lower", Collection: "user-auths", Keys: bson.D{{Key: "emailLowerCase", Value: 0}}, Unique: true},
			{ID: "accounts.token", Collection: "user-auths", Keys: bson.D{{Key: "token", Value: 0}}, Unique: true},
		})
	}}
}
