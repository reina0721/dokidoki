package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

// Preparation returns the database.setup@1 preparation for domains.vanity.
func Preparation() docconn.Preparation {
	return docconn.Preparation{
		ID:       "vanity",
		Order:    59,
		Suborder: 3,
		Ensure: func(ctx context.Context, connection docconn.Connection) error {
			return EnsureIndexes(ctx, docconn.Database(connection))
		},
	}
}
