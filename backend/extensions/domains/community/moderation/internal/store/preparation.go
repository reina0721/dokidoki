package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

// Preparation registers MongoDB index setup for all 15 private moderation collections.
func Preparation() docconn.Preparation {
	return docconn.Preparation{
		ID:       "moderation",
		Order:    59,
		Suborder: 1,
		Ensure: func(ctx context.Context, connection docconn.Connection) error {
			return EnsureIndexes(ctx, docconn.Database(connection))
		},
	}
}
