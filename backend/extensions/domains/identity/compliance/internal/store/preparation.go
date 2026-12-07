package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

const (
	realnameCollection  = "user-realname-verifications"
	youthModeCollection = "user-youth-modes"
)

func Preparation() docconn.Preparation {
	return docconn.Preparation{
		ID:       "compliance",
		Order:    20,
		Suborder: 8,
		Ensure: func(ctx context.Context, connection docconn.Connection) error {
			db := docconn.Database(connection)
			adapters := docconn.Adapters{}
			if err := adapters.EnsureUniqueFields(ctx, db.Collection(realnameCollection), "accountId", "documentHash"); err != nil {
				return err
			}
			return adapters.EnsureUniqueFields(ctx, db.Collection(youthModeCollection), "accountId")
		},
	}
}
