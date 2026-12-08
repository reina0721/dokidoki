package poolprobe

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

func Register(out datastore.SchemaSink) error {
	return out.AddSchema(datastore.SchemaSpec{
		ID:          "pool-probe",
		Collections: []datastore.CollectionSpec{{Name: "pool_probe"}},
		Seed: func(ctx context.Context, store datastore.Store) error {
			return store.Collection("pool_probe").InsertOne(ctx, datastore.Document{
				"_id": "startup", "driver": store.ActiveDriver(),
			})
		},
	})
}
