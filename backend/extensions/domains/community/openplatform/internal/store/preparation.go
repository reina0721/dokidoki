package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

// Preparation returns the database.setup@1 preparation for domains.openplatform.
func Preparation() dbconn.Preparation {
	return dbconn.Preparation{
		ID:       "openplatform",
		Order:    62,
		Suborder: 0,
		Ensure: func(ctx context.Context, connection dbconn.Connection) error {
			return EnsureIndexes(ctx, dbconn.Database(connection))
		},
	}
}
