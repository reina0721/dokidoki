package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

// Preparation returns the database.setup@1 preparation for domains.vanity.
func Preparation() dbconn.Preparation {
	return dbconn.Preparation{
		ID:       "vanity",
		Order:    59,
		Suborder: 3,
		Ensure: func(ctx context.Context, connection dbconn.Connection) error {
			return EnsureIndexes(ctx, dbconn.Database(connection))
		},
	}
}
