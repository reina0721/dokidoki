package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

func Preparation() dbconn.Preparation {
	return dbconn.Preparation{ID: "invitations", Order: 20, Suborder: 2, Ensure: func(ctx context.Context, connection dbconn.Connection) error {
		db := dbconn.Database(connection)
		indexes := dbconn.Adapters{}
		return indexes.EnsureUniqueFields(ctx, db.Collection("user-invitation-codes"), "invitationCode")
	}}
}
