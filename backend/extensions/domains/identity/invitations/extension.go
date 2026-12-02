package invitations

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/store"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Database interface{ Database() *mongo.Database }
type Preparation = struct {
	ID       string
	Order    int
	Suborder int
	Ensure   func(context.Context, *mongo.Database) error
}
type SetupSink interface{ AddSetup(Preparation) error }
type Indexes interface {
	EnsureUniqueFields(context.Context, *mongo.Collection, ...string) error
}

func RegisterSetups(out SetupSink, indexes Indexes) error {
	return out.AddSetup(Preparation{ID: "invitations", Order: 20, Suborder: 2, Ensure: func(ctx context.Context, db *mongo.Database) error {
		return indexes.EnsureUniqueFields(ctx, db.Collection("user-invitation-codes"), "invitationCode")
	}})
}
func RegisterClaim(db Database) (api.Claims, api.ProfileProjection, error) {
	s := &store.Store{Database: db}
	return s, s, nil
}
