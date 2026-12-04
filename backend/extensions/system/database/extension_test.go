package database_test

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	extension "github.com/reina0721/dokidoki/backend/extensions/system/database"
	"github.com/reina0721/dokidoki/backend/extensions/system/database/api"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type section struct {
	values map[string]string
	keys   []string
}

func (s *section) Lookup(k string) (string, bool) {
	s.keys = append(s.keys, k)
	v, ok := s.values[k]
	return v, ok
}

func TestLoadUsesOnlyDeclaredFieldsAndPreservesConfig(t *testing.T) {
	var manifest spi.Manifest
	if err := manifestfile.Read("extension.json", &manifest); err != nil {
		t.Fatal(err)
	}
	pool := slices.IndexFunc(manifest.Units, func(unit spi.Declaration) bool {
		return unit.ID == "system.database.pool"
	})
	if pool < 0 {
		t.Fatal("missing system.database.pool in extension manifest")
	}
	fields := slices.Clone(manifest.Units[pool].Config)
	supplied := &section{values: map[string]string{"DATABASE_NAME": "media", "DATABASE_USERNAME": "reader", "DATABASE_PASSWORD": "fixture-secret", "PREVIOUS_CONNECTION_HOST": "first.invalid:27017,second.invalid:27017"}}
	cfg, err := extension.LoadSelected(t.Context(), supplied)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(fields)
	slices.Sort(supplied.keys)
	supplied.keys = slices.Compact(supplied.keys)
	if !slices.Equal(fields, supplied.keys) {
		t.Fatal("configuration declarations differ from reads", supplied.keys)
	}
	if cfg.URI != "mongodb://first.invalid:27017,second.invalid:27017/" || cfg.Password != "fixture-secret" || cfg.Name != "media" || cfg.Timeout != 8*time.Second || cfg.MaxPoolSize != 100 || cfg.AppName != "DokiDoki" {
		t.Fatal("cluster defaults changed")
	}
	for _, tt := range []struct{ field, value string }{
		{"DATABASE_NAME", ""}, {"PREVIOUS_CONNECTION_PROTOCOL", "unknown"}, {"PREVIOUS_CONNECTION_HOST", "unsafe@host"}, {"DATABASE_MAX_POOL_SIZE", "4294967296"}, {"DATABASE_TIMEOUT", "0s"}, {"DATABASE_TLS_KEY_BASE64", "bad"}, {"DATABASE_TIMEOUT", "fixture-secret"},
	} {
		values := maps.Clone(supplied.values)
		values[tt.field] = tt.value
		if _, err = extension.LoadSelected(t.Context(), &section{values: values}); err == nil || strings.Contains(err.Error(), "fixture-secret") {
			t.Fatal("unrejected or unsafe configuration", tt.field, err)
		}
	}
	supplied.values["DATABASE_URI"] = "mongodb://127.0.0.1/"
	direct, err := extension.LoadSelected(t.Context(), supplied)
	if err != nil || direct.URI != "mongodb://127.0.0.1/" || direct.Username != "" || direct.Password != "" {
		t.Fatal("explicit URI credential precedence", err)
	}
}

type registration struct {
	unit  host.Unit
	probe transport.Probe
}

func (r *registration) Add(u host.Unit) error            { r.unit = u; return nil }
func (r *registration) AddProbe(p transport.Probe) error { r.probe = p; return nil }

func TestPoolAndOptionalReadinessShareThePublishedDatabase(t *testing.T) {
	uri := os.Getenv("DOKIDOKI_TEST_MONGODB_URI")
	if uri == "" {
		t.Fatal("dedicated replica set required")
	}
	cfg := api.Config{URI: uri, Name: "dokidoki_test_" + bson.NewObjectID().Hex(), Timeout: 4 * time.Second}
	var record registration
	bound, err := extension.RegisterPool(extension.PoolInputs{Units: &record, Settings: cfg, Setups: extension.NewSetups()})
	native, transaction := bound.Connection, bound.Transactor
	if err != nil || transaction == nil || record.probe.Check != nil {
		t.Fatal("pool acquired an HTTP dependency", err)
	}
	// An independently supplied database capability need not expose the pool's methods.
	check, err := extension.RegisterWriteReadiness(native)
	if err != nil || check == nil || check(t.Context()) == nil {
		t.Fatal("unstarted socket reported ready", err)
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
	if err := check(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := app.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	if check(t.Context()) == nil {
		t.Fatal("readiness retained a released pool")
	}
}

func TestPassiveSetupNativeFacetsAndPrimaryProbe(t *testing.T) {
	uri := os.Getenv("DOKIDOKI_TEST_MONGODB_URI")
	if uri == "" {
		t.Fatal("dedicated test replica set is required")
	}
	cfg := api.Config{URI: uri, Name: "dokidoki_test_" + bson.NewObjectID().Hex(), Timeout: 4 * time.Second}
	recv := extension.NewSetups()
	var fixture registration
	bound, err := extension.RegisterPool(extension.PoolInputs{Units: &fixture, Settings: cfg, Setups: recv})
	native, tx := bound.Connection, bound.Transactor
	check, probeErr := extension.RegisterWriteReadiness(native)
	if err != nil || dbconn.Database(native) != nil || fixture.unit.ID != "system.database.pool" || probeErr != nil || check(t.Context()) == nil {
		t.Fatal("invalid unstarted binding", err)
	}
	if err := tx.Within(t.Context(), func(context.Context) error { t.Fatal("invoked before publication"); return nil }); err == nil {
		t.Fatal("unstarted transaction accepted")
	}
	// A consumer binds after its provider and can still declare a passive setup.
	var setups int
	err = recv.AddSetup(extension.Preparation{ID: "input", Order: 1, Ensure: func(ctx context.Context, conn dbconn.Connection) error {
		db := dbconn.Database(conn)
		setups++
		coll := db.Collection("samples")
		_, err := coll.Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "name", Value: -1}}, Options: options.Index().SetName("alias_desc").SetUnique(true)})
		if err != nil {
			return err
		}
		return (dbconn.Adapters{}).EnsureUniqueFields(ctx, coll, "name")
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
	db := dbconn.Database(native)
	var users sync.WaitGroup
	for range 12 {
		users.Go(func() {
			if got := dbconn.Database(native); got == nil || got != db {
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
	// The database must be dropped before the pool releases its only client.
	t.Cleanup(func() {
		if err := db.Drop(context.Background()); err != nil {
			t.Error(err)
		}
	})
	if err = check(t.Context()); err != nil {
		t.Fatal(err)
	}
	coll := (dbconn.Adapters{}).Documents(db, "samples")
	if err = tx.Within(t.Context(), func(ctx context.Context) error {
		_, e := coll.InsertOne(ctx, bson.M{"name": "one", "object": bson.M{"value": 1}})
		return e
	}); err != nil {
		t.Fatal(err)
	}
	rows, err := (dbconn.Adapters{}).AggregateRows(t.Context(), coll, bson.A{bson.M{"$project": bson.M{"object": 1, "_id": 0}}}, (dbconn.Adapters{}).SimpleCollation())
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
	if err = (dbconn.Adapters{}).EnsureUniqueFields(t.Context(), coll, "conflict"); err == nil || !strings.Contains(err.Error(), "existing_nonunique") {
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
