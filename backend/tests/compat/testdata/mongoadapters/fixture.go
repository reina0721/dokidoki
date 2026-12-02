package mongoadapters

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/system/mongo/api"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Database struct {
	DB *mongo.Database
	api.Adapters
}

func ForDatabase(db *mongo.Database) Database { return Database{DB: db} }

func (d Database) Database() *mongo.Database { return d.DB }
func (d Database) Within(ctx context.Context, fn func(context.Context) error) error {
	return api.Within(ctx, d.DB, fn)
}
func Adapters() api.Adapters { return api.Adapters{} }
