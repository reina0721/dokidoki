package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

const (
	realnameCollection  = "user-realname-verifications"
	youthModeCollection = "user-youth-modes"
)

func Preparation() dbconn.Preparation {
	return dbconn.Preparation{
		ID:       "compliance",
		Order:    20,
		Suborder: 8,
		Ensure: func(ctx context.Context, connection dbconn.Connection) error {
			db := dbconn.Database(connection)
			adapters := dbconn.Adapters{}
			if err := adapters.EnsureUniqueFields(ctx, db.Collection(realnameCollection), "accountId", "documentHash"); err != nil {
				return err
			}
			return adapters.EnsureUniqueFields(ctx, db.Collection(youthModeCollection), "accountId")
		},
	}
}
