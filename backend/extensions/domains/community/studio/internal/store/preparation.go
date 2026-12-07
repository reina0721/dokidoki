package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

// Preparation registers MongoDB index setup for all 16 studio private collections.
func Preparation() docconn.Preparation {
	return docconn.Preparation{
		ID:       "studio",
		Order:    58,
		Suborder: 0,
		Ensure: func(ctx context.Context, connection docconn.Connection) error {
			return EnsureIndexes(ctx, docconn.Database(connection))
		},
	}
}
