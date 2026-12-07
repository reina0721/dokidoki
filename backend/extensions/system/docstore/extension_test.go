package docstore_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"

	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	extension "github.com/reina0721/dokidoki/backend/extensions/system/docstore"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type registration struct {
	unit   host.Unit
	probes []storageport.ReadinessProbe
}

func (r *registration) Add(u host.Unit) error                        { r.unit = u; return nil }
func (r *registration) AddProbe(p storageport.ReadinessProbe) error  { r.probes = append(r.probes, p); return nil }

func testRouter(uri, dbName string) storageport.Router {
	return storageport.NewRouter(storageport.Topology{
		ClusterMode: storageport.ClusterSingleNode,
		Stores: map[string]storageport.Endpoint{
			"ctrl": {
				ID: "ctrl", Driver: "sqlite", Kind: storageport.KindRelational,
				Locality: storageport.LocalityEmbeddedLocal, Path: ":memory:",
			},
			"main_doc": {
				ID: "main_doc", Driver: "mongodb", Kind: storageport.KindDocument,
				Locality: storageport.LocalityNetworkShared, URI: uri, Database: dbName, Timeout: "4s",
			},
		},
		Bindings: storageport.Bindings{
			Config:  "ctrl",
			Default: "main_doc",
		},
	})
}

func TestDocstoreNoOpWhenNoDocumentStoresBound(t *testing.T) {
	router := storageport.NewRouter(storageport.Topology{
		ClusterMode: storageport.ClusterSingleNode,
		Stores: map[string]storageport.Endpoint{
			"ctrl": {
				ID: "ctrl", Driver: "sqlite", Kind: storageport.KindRelational,
				Locality: storageport.LocalityEmbeddedLocal, Path: ":memory:",
			},
		},
		Bindings: storageport.Bindings{Config: "ctrl"},
	})
	var rec registration
	bound, err := extension.RegisterPool(extension.PoolInputs{
		Units: &rec, Topology: router, Setups: extension.NewSetups(), Probes: &rec,
	})
	if err != nil {
		t.Fatalf("RegisterPool: %v", err)
	}
	conn, err := bound.Connection(spi.ConsumerScope{UnitID: "domains.sample.store", ManifestID: "domains.sample", Group: "sample"})
	if err != nil || conn != nil {
		t.Fatalf("expected nil connection when no document store bound, got conn=%v err=%v", conn, err)
	}
	app, err := host.New(host.Plan{Units: []host.Unit{rec.unit}}, host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatalf("zero-docstore start failed: %v", err)
	}
	defer func() { _ = app.Stop(context.Background()) }()
	if len(rec.probes) != 1 || rec.probes[0].Check(t.Context()) != nil {
		t.Fatalf("expected healthy no-op docstore probe, got %v", rec.probes)
	}
}

func TestPoolAndAggregatedProbeShareThePublishedDatabase(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping MongoDB-backed test in -short (L1) mode")
	}
	uri := os.Getenv("DOKIDOKI_TEST_MONGODB_URI")
	if uri == "" {
		t.Fatal("dedicated replica set required")
	}
	router := testRouter(uri, "dokidoki_test_"+bson.NewObjectID().Hex())
	var record registration
	bound, err := extension.RegisterPool(extension.PoolInputs{
		Units: &record, Topology: router, Setups: extension.NewSetups(), Probes: &record,
	})
	if err != nil {
		t.Fatal(err)
	}
	scope := spi.ConsumerScope{UnitID: "domains.sample.store", ManifestID: "domains.sample", Group: "site"}
	native, err := bound.Connection(scope)
	if err != nil || native == nil {
		t.Fatalf("scoped connection failed: %v", err)
	}
	tx, err := bound.Transactor(scope)
	if err != nil || tx == nil {
		t.Fatalf("scoped transactor failed: %v", err)
	}
	if len(record.probes) != 1 || record.probes[0].Check(t.Context()) == nil {
		t.Fatal("unstarted docstore reported ready")
	}
	app, err := host.New(host.Plan{Units: []host.Unit{record.unit}}, host.Options{})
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
	if err := record.probes[0].Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := app.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	if record.probes[0].Check(t.Context()) == nil {
		t.Fatal("readiness retained a released pool")
	}
}

func TestPassiveSetupNativeFacetsAndPrimaryProbe(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping MongoDB-backed test in -short (L1) mode")
	}
	uri := os.Getenv("DOKIDOKI_TEST_MONGODB_URI")
	if uri == "" {
		t.Fatal("dedicated test replica set is required")
	}
	router := testRouter(uri, "dokidoki_test_"+bson.NewObjectID().Hex())
	recv := extension.NewSetups()
	var fixture registration
	bound, err := extension.RegisterPool(extension.PoolInputs{
		Units: &fixture, Topology: router, Setups: recv, Probes: &fixture,
	})
	if err != nil || fixture.unit.ID != "system.docstore.pool" {
		t.Fatal("invalid binding", err, fixture.unit.ID)
	}
	scope := spi.ConsumerScope{UnitID: "domains.sample.store", ManifestID: "domains.sample", Group: "site"}
	native, err := bound.Connection(scope)
	if err != nil || docconn.Database(native) != nil {
		t.Fatal("invalid unstarted connection", err)
	}
	tx, err := bound.Transactor(scope)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Within(t.Context(), func(context.Context) error { t.Fatal("invoked before publication"); return nil }); err == nil {
		t.Fatal("unstarted transaction accepted")
	}
	var setups int
	err = recv.AddScopedSetup(scope, extension.Preparation{ID: "input", Order: 1, Ensure: func(ctx context.Context, conn docconn.Connection) error {
		db := docconn.Database(conn)
		setups++
		coll := db.Collection("samples")
		_, err := coll.Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "name", Value: -1}}, Options: options.Index().SetName("alias_desc").SetUnique(true)})
		if err != nil {
			return err
		}
		return (docconn.Adapters{}).EnsureUniqueFields(ctx, coll, "name")
	}})
	if err != nil {
		t.Fatal(err)
	}
	app, err := host.New(host.Plan{Units: []host.Unit{fixture.unit}}, host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err = app.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	db := docconn.Database(native)
	var users sync.WaitGroup
	for range 12 {
		users.Go(func() {
			if got := docconn.Database(native); got == nil || got != db {
				t.Error("consumer did not borrow the published database")
			}
		})
	}
	users.Wait()
	if setups != 1 || len(app.Resources()) != 1 {
		t.Fatal("consumers must share one initialized pool", setups, app.Resources())
	}
	t.Cleanup(func() {
		if err := app.Stop(context.Background()); err != nil {
			t.Error(err)
		}
	})
	t.Cleanup(func() {
		if err := db.Drop(context.Background()); err != nil {
			t.Error(err)
		}
	})
	if err = fixture.probes[0].Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	coll := (docconn.Adapters{}).Documents(db, "samples")
	if err = tx.Within(t.Context(), func(ctx context.Context) error {
		_, e := coll.InsertOne(ctx, bson.M{"name": "one", "object": bson.M{"value": 1}})
		return e
	}); err != nil {
		t.Fatal(err)
	}
	rows, err := (docconn.Adapters{}).AggregateRows(t.Context(), coll, bson.A{bson.M{"$project": bson.M{"object": 1, "_id": 0}}}, (docconn.Adapters{}).SimpleCollation())
	if err != nil || len(rows) != 1 {
		t.Fatal("missing aggregate rows", err)
	}
	if _, ok := rows[0]["object"].(bson.M); !ok {
		t.Fatalf("unexpected nested document type %T", rows[0]["object"])
	}
	var indexes []struct{ Name string }
	cursor, err := coll.Indexes().List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err = cursor.All(t.Context(), &indexes); err != nil {
		t.Fatal(err)
	}
	if len(indexes) != 2 || indexes[1].Name != "alias_desc" {
		t.Fatal("equivalent index replaced or duplicated", indexes)
	}
	if _, err = coll.Indexes().CreateOne(t.Context(), mongo.IndexModel{Keys: bson.D{{Key: "conflict", Value: 1}}, Options: options.Index().SetName("existing_nonunique")}); err != nil {
		t.Fatal(err)
	}
	if err = (docconn.Adapters{}).EnsureUniqueFields(t.Context(), coll, "conflict"); err == nil || !strings.Contains(err.Error(), "existing_nonunique") {
		t.Fatal("existing conflict not reported", err)
	}
	if _, err = coll.InsertOne(t.Context(), bson.M{"name": "two"}); err != nil {
		t.Fatal("existing conflicting index was modified", err)
	}
	var unexpected bool
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if err = tx.Within(canceled, func(context.Context) error { unexpected = true; return nil }); !errors.Is(err, context.Canceled) || unexpected {
		t.Fatal("canceled caller invoked", err)
	}
}
