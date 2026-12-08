package compat_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func buildMaintenanceCommand(t *testing.T) (string, string) {
	t.Helper()
	work := mongotest.PrivateDir(t)
	name := "data-maintenance"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	binary := filepath.Join(work, name)
	build := exec.CommandContext(t.Context(), "go", "build", "-trimpath", "-o", binary, "./cmd/data-maintenance")
	build.Dir = filepath.Join("..", "..")
	build.Env = testcheckout.BuildEnv()
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build maintenance command: %v\n%s", err, output)
	}
	return work, binary
}

func TestDataMaintenanceCommandUsesPersistedAccountBinding(t *testing.T) {
	work, binary := buildMaintenanceCommand(t)
	dataDir := filepath.Join(work, "data")
	path := filepath.Join(work, "cutover.db")
	const target = "accounts_cutover"
	func() {
		srv, stop := fixtures.OpenZeroConfig(t, "dev", map[string]string{"DATA_DIR": dataDir})
		defer stop()
		admin := seedRuntimeConfigAdmin(t, t.Context(), srv.DataStore(t), 9101)
		put := func(route string, payload map[string]any) {
			t.Helper()
			status, _, _ := doRawJSON(t, srv, http.MethodPut, "/api/v1/admin/runtime-config/"+route, admin.token, payload)
			if status != http.StatusOK {
				t.Fatalf("persist %s: status %d", route, status)
			}
		}
		put("stores/"+target, map[string]any{"endpoint": map[string]string{"driver": "sqlite", "path": path}, "changeNote": "register accounts database"})
		topology, _ := fetchTopology(t, srv, admin.token)
		bindings := topology.Data.Topology.Bindings.Clone()
		if bindings.Extensions == nil {
			bindings.Extensions = map[string]string{}
		}
		bindings.Extensions["domains.accounts"] = target
		put("bindings", map[string]any{"bindings": bindings, "forceNonEmpty": true, "changeNote": "switch offline repair target"})
	}()

	open := func(id, path string) datastore.Store {
		return datastoretest.OpenEndpoint(t, "domains.accounts", storage.Endpoint{
			ID: id, Driver: "sqlite", Kind: storage.KindRelational, Locality: storage.LocalityEmbeddedLocal, Path: path,
		})
	}
	current := open(target, path)
	old := open("data_local", filepath.Join(dataDir, "data.db"))
	if err := current.Collection("user-auths").InsertOne(t.Context(), datastore.Document{
		"UUID": "cutover-fixture", "uid": int64(47321),
	}); err != nil {
		t.Fatal(err)
	}
	counter := func(store datastore.Store) int64 {
		t.Helper()
		n, err := store.EnsureSequenceAtLeast(t.Context(), "user", 0)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	oldValue := counter(old)
	if got := counter(current); got >= 47321 {
		t.Fatalf("invalid pre-repair counter %d", got)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary)
	cmd.Dir = work
	cmd.Env = append(testcheckout.RuntimeEnv(), "DATA_DIR="+dataDir, "MAINTENANCE_MODE=apply", "MAINTENANCE_REPAIR=accounts.uid")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("offline account repair failed: %v (%d bytes)", err, len(out))
	}
	if got := counter(current); got != 47321 {
		t.Errorf("persisted accounts binding: counter = %d, want 47321", got)
	}
	if got := counter(old); got != oldValue {
		t.Errorf("bootstrap database changed: counter moved from %d to %d", oldValue, got)
	}
}

func TestDataMaintenanceCommandUsesOnlySelectedDatabaseWork(t *testing.T) {
	work, binary := buildMaintenanceCommand(t)
	replica := mongotest.StartAuthReplica(t)
	const dbName = "maintenance_cmd_fixture"
	db := replica.Admin.Database(dbName)
	readerKey, writerKey, session := rand.Text(), rand.Text(), rand.Text()
	for _, u := range []struct{ name, role, key string }{{"reader", "read", readerKey}, {"writer", "readWrite", writerKey}} {
		err := db.RunCommand(replica.Context, bson.D{{Key: "createUser", Value: u.name}, {Key: "pwd", Value: u.key}, {Key: "roles", Value: bson.A{u.role}}}).Err()
		if err != nil {
			t.Fatal("could not provision isolated service identity")
		}
	}
	if _, err := db.Collection("user-auths").InsertOne(replica.Context, bson.M{"UUID": "fixture-private-owner", "uid": 41, "token": session}); err != nil {
		t.Fatal("could not seed restore row")
	}
	names := func() []string {
		got, err := db.ListCollectionNames(replica.Context, bson.M{})
		if err != nil {
			t.Fatal("cannot inspect collections")
		}
		slices.Sort(got)
		return got
	}
	initial := names()
	type reply struct {
		Mode        string
		Inspections []maintenance.Finding
		Repairs     []maintenance.RepairResult
	}
	run := func(control, mode, target, actor, secret string, wantOK bool) reply {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, binary)
		cmd.Dir = work
		// Credentials are persisted with the topology. Each service identity needs a separate control database.
		cmd.Env = append(testcheckout.RuntimeEnv(), "DATA_DIR="+filepath.Join(work, control), "DATABASE_URI="+replica.CredentialURI(dbName, actor, secret), "DATABASE_NAME="+dbName)
		if mode != "" {
			cmd.Env = append(cmd.Env, "MAINTENANCE_MODE="+mode)
		}
		if target != "" {
			cmd.Env = append(cmd.Env, "MAINTENANCE_REPAIR="+target)
		}
		var out, diagnostics bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &diagnostics
		err := cmd.Run()
		for _, value := range []string{session, readerKey, writerKey, "fixture-private-owner", "mongodb://"} {
			if bytes.Contains(out.Bytes(), []byte(value)) || bytes.Contains(diagnostics.Bytes(), []byte(value)) {
				t.Fatal("command disclosed a fixture secret")
			}
		}
		if (err == nil) != wantOK || ctx.Err() != nil {
			t.Fatalf("unexpected process exit for %q (stdout=%d bytes, stderr=%d bytes)", mode, out.Len(), diagnostics.Len())
		}
		var result reply
		if out.Len() > 0 && json.Unmarshal(out.Bytes(), &result) != nil {
			t.Fatal("invalid operator report")
		}
		return result
	}
	call := func(mode, target, actor, secret string, wantOK bool) reply {
		t.Helper()
		return run(actor, mode, target, actor, secret, wantOK)
	}
	diagnosis := call("", "", "reader", readerKey, true)
	if diagnosis.Mode != "inspect" || len(diagnosis.Inspections) == 0 {
		t.Fatal("default read-only inspection absent")
	}
	plan := call("plan", "accounts.uid", "reader", readerKey, true)
	if len(plan.Repairs) != 1 || plan.Repairs[0].State != "pending" {
		t.Fatal("missing account counter was not planned")
	}
	call("verify", "accounts.uid", "reader", readerKey, false)
	call("apply", "accounts.uid", "reader", readerKey, false)
	// A writer URI must not override the persisted read-only binding.
	run("reader", "apply", "accounts.uid", "writer", writerKey, false)
	call("plan", "unselected", "reader", readerKey, false)
	if !slices.Equal(initial, names()) {
		t.Fatal("dry-run or restricted command created a collection")
	}
	applied := call("apply", "accounts.uid", "writer", writerKey, true)
	if len(applied.Repairs) != 1 || applied.Repairs[0].Changed < 1 {
		t.Fatal("repair was not applied")
	}
	verified := call("verify", "accounts.uid", "reader", readerKey, true)
	if len(verified.Repairs) != 1 || verified.Repairs[0].State != "clean" {
		t.Fatal("read-only verification did not confirm recovery")
	}
	var counter struct {
		Value int64 `bson:"value"`
	}
	id := bson.D{{Key: "owner", Value: "domains.accounts"}, {Key: "key", Value: "user"}}
	if err := db.Collection("_dokidoki_sequences").FindOne(replica.Context, bson.M{"_id": id}).Decode(&counter); err != nil || counter.Value != 41 {
		t.Fatal("wrong account high-water mark")
	}
	replayed := call("apply", "accounts.uid", "writer", writerKey, true)
	if len(replayed.Repairs) != 1 || replayed.Repairs[0].Changed != 0 {
		t.Fatal("replay made an unnecessary write")
	}
}
