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
	return port.Inspection{ID: "profiles", Version: 1, Inspect: func(ctx context.Context) ([]port.Finding, error) {
		return reader.InspectMongo(ctx, []docconn.IndexPlan{
			{ID: "profiles.profile-uuid", Collection: "user-infos", Keys: bson.D{{Key: "UUID", Value: 0}}, Unique: true},
			{ID: "profiles.profile-uid", Collection: "user-infos", Keys: bson.D{{Key: "uid", Value: 0}}, Unique: true},
			{ID: "profiles.profile-username", Collection: "user-infos", Keys: bson.D{{Key: "username", Value: 0}}, Unique: true},
			{ID: "profiles.profile-pending-uid", Collection: "user-infos", Keys: bson.D{{Key: "isUpdatedAfterReview", Value: 1}, {Key: "uid", Value: 1}}},
			{ID: "profiles.profile-edit-time", Collection: "user-infos", Keys: bson.D{{Key: "editDateTime", Value: -1}, {Key: "UUID", Value: -1}}},
			{ID: "profiles.settings-uuid", Collection: "user-settings", Keys: bson.D{{Key: "UUID", Value: 0}}, Unique: true},
			{ID: "profiles.settings-uid", Collection: "user-settings", Keys: bson.D{{Key: "uid", Value: 0}}, Unique: true},
			{ID: "profiles.visitors-unique", Collection: "space-visitors", Keys: bson.D{{Key: "spaceAccountId", Value: 0}, {Key: "visitorAccountId", Value: 0}}, Unique: true},
			{ID: "profiles.visitors-recent", Collection: "space-visitors", Keys: bson.D{{Key: "spaceAccountId", Value: 0}, {Key: "visitedAt", Value: -1}}},
			{ID: "profiles.visitors-ttl", Collection: "space-visitors", Keys: bson.D{{Key: "visitedAtDate", Value: 1}}},
		})
	}}
}
