package mongoonly_test

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/mongoonly"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestGeneratedMongoOnlyPool(t *testing.T) {
	uri := os.Getenv("DOKIDOKI_TEST_MONGODB_URI")
	if uri == "" {
		t.Fatal("dedicated writable replica set required")
	}
	ctx, db := mongotest.MongoDatabase(t, 0)
	catalog := mongoonly.Catalog()
	if !slices.Equal(catalog.Profile.Selected, []string{
		"integrations.datastore-mongo.driver",
		"system.datastore.coordinator",
		"system.poolprobe",
		"system.storage.readiness",
		"system.storage.router",
	}) {
		t.Fatalf("unexpected selection: %v", catalog.Profile.Selected)
	}
	plan, err := assemble.Build(t.Context(), catalog, func(context.Context, []string) (map[string]string, error) {
		return map[string]string{"DATABASE_URI": uri, "DATABASE_NAME": db.Name(), "DATA_DIR": t.TempDir()}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	app, err := host.New(plan, host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := app.Stop(context.Background()); err != nil {
			t.Error(err)
		}
	}()
	if !app.Ready() || len(app.ActiveTasks()) != 0 {
		t.Fatal("isolated pool failed readiness or started an unrelated worker")
	}
	if err := db.Collection("pool_probe").FindOne(ctx, bson.M{"_id": "startup", "driver": "mongodb"}).Err(); err != nil {
		t.Fatalf("could not read marker from isolated pool: %v", err)
	}
	if resources := app.Resources(); len(resources) != 1 || resources[0].Name != "datastore-pools" {
		t.Fatalf("expected one pool resource, got %+v", resources)
	}
	for _, r := range app.Resources() {
		if r.Node != "system.datastore.coordinator" {
			t.Fatalf("unexpected resource owner: %+v", r)
		}
	}
	if err := app.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	if resources := app.Resources(); len(resources) != 1 || resources[0].Status != "released" {
		t.Fatalf("datastore coordinator resource not released: %+v", resources)
	}
}
