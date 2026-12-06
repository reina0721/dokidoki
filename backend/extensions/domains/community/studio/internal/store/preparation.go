package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

// Preparation registers MongoDB index setup for all 16 studio private collections.
func Preparation() dbconn.Preparation {
	return dbconn.Preparation{
		ID:       "studio",
		Order:    58,
		Suborder: 0,
		Ensure: func(ctx context.Context, connection dbconn.Connection) error {
			return EnsureIndexes(ctx, dbconn.Database(connection))
		},
	}
}
