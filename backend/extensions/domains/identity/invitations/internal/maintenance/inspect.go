// Package maintenance contains this owner's native read-only maintenance plans.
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
	return port.Inspection{ID: "invitations", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		return reader.InspectMongo(ctx, []docconn.IndexPlan{
			{ID: "invitations.code", Collection: "user-invitation-codes", Keys: bson.D{{Key: "invitationCode", Value: 0}}, Unique: true},
			{ID: "invitations.creator-generated", Collection: "user-invitation-codes", Keys: bson.D{{Key: "creatorUid", Value: 1}, {Key: "generationDateTime", Value: -1}}},
		})
	}}
}
