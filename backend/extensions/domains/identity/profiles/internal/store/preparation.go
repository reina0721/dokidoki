package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

func Preparation() docconn.Preparation {
	return docconn.Preparation{ID: "profiles", Order: 20, Suborder: 1, Ensure: func(ctx context.Context, connection docconn.Connection) error {
		db := docconn.Database(connection)
		indexes := docconn.Adapters{}
		return Ensure(indexes)(ctx, db)
	}}
}
