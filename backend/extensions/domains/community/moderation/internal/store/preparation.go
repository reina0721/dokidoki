package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

// Preparation registers MongoDB index setup for all 15 private moderation collections.
func Preparation() dbconn.Preparation {
	return dbconn.Preparation{
		ID:       "moderation",
		Order:    59,
		Suborder: 1,
		Ensure: func(ctx context.Context, connection dbconn.Connection) error {
			return EnsureIndexes(ctx, dbconn.Database(connection))
		},
	}
}
