// Package binding connects external integration fixtures to their disposable database.
package binding

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"github.com/reina0721/dokidoki/backend/extensions/system/docstore/internal/session"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Connection = docconn.Connection
type Adapters = docconn.Adapters

func ForDatabase(db *mongo.Database) Connection {
	return docconn.New(func() *mongo.Database { return db })
}
func Within(ctx context.Context, db *mongo.Database, fn func(context.Context) error) error {
	return session.Within(ctx, db, fn)
}
