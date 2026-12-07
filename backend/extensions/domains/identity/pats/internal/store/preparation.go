package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

// Preparation returns the database.setup@1 preparation for domains.pats.
func Preparation() docconn.Preparation {
	return docconn.Preparation{
		ID:       "pats",
		Order:    20,
		Suborder: 18,
		Ensure: func(ctx context.Context, connection docconn.Connection) error {
			return EnsureIndexes(ctx, docconn.Database(connection))
		},
	}
}
