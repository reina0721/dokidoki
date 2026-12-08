package mongoonly_test

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/mongoonly"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestGeneratedMongoOnlyPool(t *testing.T) {
	uri := os.Getenv("DOKIDOKI_TEST_MONGODB_URI")
	if uri == "" {
		t.Fatal("dedicated writable replica set required")
	}
	db := "dokidoki_test_" + bson.NewObjectID().Hex()
	catalog := mongoonly.Catalog()
	if !slices.Equal(catalog.Profile.Selected, []string{"system.storage.router", "system.storage.readiness", "system.datastore.coordinator", "integrations.datastore-mongo.driver"}) {
		t.Fatal("unexpected selection")
	}
	plan, err := assemble.Build(t.Context(), catalog, func(context.Context, []string) (map[string]string, error) {
		return map[string]string{"DATABASE_URI": uri, "DATABASE_NAME": db, "DATA_DIR": t.TempDir()}, nil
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
	for _, r := range app.Resources() {
		if r.Node != "system.datastore.coordinator" {
			t.Fatalf("unexpected resource owner: %+v", r)
		}
	}
	if err := app.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, r := range app.Resources() {
		if r.Status != "released" {
			t.Fatalf("datastore coordinator resource not released: %+v", r)
		}
	}
}
