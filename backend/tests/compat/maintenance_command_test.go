package compat_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestDataMaintenanceCommandUsesOnlySelectedDatabaseWork(t *testing.T) {
	work := mongotest.PrivateDir(t)
	binary := buildCommand(t, work, "data-maintenance")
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
	// Install the production account view in this disposable database. The
	// reporting identity can find that view but cannot read its source rows.
	plans, err := os.ReadFile(filepath.Join("..", "..", "tools", "retentionviews", "views.json"))
	if err != nil {
		t.Fatal(err)
	}
	var views []json.RawMessage
	if err := json.Unmarshal(plans, &views); err != nil {
		t.Fatal(err)
	}
	const accountView = "retention-accounts-auth"
	for _, view := range views {
		var command bson.D
		if err := bson.UnmarshalExtJSON(view, false, &command); err != nil {
			t.Fatal(err)
		}
		if command[0].Value == accountView {
			if err := db.RunCommand(t.Context(), command).Err(); err != nil {
				t.Fatal("could not install account view")
			}
			break
		}
	}
	grant := bson.M{"resource": bson.M{"db": dbName, "collection": accountView}, "actions": bson.A{"find"}}
	reporterKey := rand.Text()
	if err := db.RunCommand(t.Context(), bson.D{{Key: "createRole", Value: "report"}, {Key: "privileges", Value: bson.A{grant}}, {Key: "roles", Value: bson.A{}}}).Err(); err != nil {
		t.Fatal("could not provision reporting role")
	}
	if err := db.RunCommand(t.Context(), bson.D{{Key: "createUser", Value: "reporter"}, {Key: "pwd", Value: reporterKey}, {Key: "roles", Value: bson.A{"report"}}}).Err(); err != nil {
		t.Fatal("could not provision reporting identity")
	}
	if err := replica.Client(t, dbName, "reporter", reporterKey).Database(dbName).Collection("user-auths").FindOne(t.Context(), bson.M{}).Err(); !isDeniedReceiptRead(err) {
		t.Fatal("reporter can read protected source")
	}
	initial := names()
	type reply struct {
		Mode        string
		Inspections []maintenance.Finding
		Repairs     []maintenance.RepairResult
	}
	call := func(scenario, mode, target, actor, secret string, wantOK bool) reply {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, binary)
		cmd.Dir = work
		cmd.Env = append(testcheckout.RuntimeEnv(), "MONGODB_URI="+replica.CredentialURI(dbName, actor, secret), "MONGODB_NAME="+dbName)
		if mode != "" {
			cmd.Env = append(cmd.Env, "MONGO_MAINTENANCE_MODE="+mode)
		}
		if target != "" {
			if mode == "retention" {
				cmd.Env = append(cmd.Env, "MONGO_MAINTENANCE_REPORT="+target)
			} else {
				cmd.Env = append(cmd.Env, "MONGO_MAINTENANCE_REPAIR="+target)
			}
		}
		var capture processReport
		capture.attach(cmd)
		err := cmd.Run()
		capture.check(t, "maintenance-"+scenario, err, session, readerKey, writerKey, reporterKey, "fixture-private-owner", "mongodb://", "invalid-private-input")
		if (err == nil) != wantOK || ctx.Err() != nil {
			t.Fatalf("unexpected process exit for %q", mode)
		}
		out := &capture.stdout
		var result reply
		if out.Len() > 0 && json.Unmarshal(out.Bytes(), &result) != nil {
			t.Fatal("invalid operator report")
		}
		return result
	}
	diagnosis := call("inspect", "", "", "reader", readerKey, true)
	if diagnosis.Mode != "inspect" || len(diagnosis.Inspections) == 0 {
		t.Fatal("default read-only inspection absent")
	}
	call("retention-incomplete-views", "retention", "", "reader", readerKey, false)
	call("retention", "retention", "accounts", "reporter", reporterKey, true)
	plan := call("plan", "plan", "accounts.uid", "reader", readerKey, true)
	if len(plan.Repairs) != 1 || plan.Repairs[0].State != "pending" {
		t.Fatal("missing account counter was not planned")
	}
	call("verify-pending", "verify", "accounts.uid", "reader", readerKey, false)
	call("apply-denied", "apply", "accounts.uid", "reader", readerKey, false)
	call("unselected", "plan", "unselected", "reader", readerKey, false)
	call("invalid-mode", "invalid-private-input", "", "reader", readerKey, false)
	if !slices.Equal(initial, names()) {
		t.Fatal("dry-run or restricted command created a collection")
	}
	applied := call("apply", "apply", "accounts.uid", "writer", writerKey, true)
	if len(applied.Repairs) != 1 || applied.Repairs[0].Changed < 1 {
		t.Fatal("repair was not applied")
	}
	verified := call("verify-clean", "verify", "accounts.uid", "reader", readerKey, true)
	if len(verified.Repairs) != 1 || verified.Repairs[0].State != "clean" {
		t.Fatal("read-only verification did not confirm recovery")
	}
	var counter struct {
		Value int64 `bson:"sequenceValue"`
	}
	if err := db.Collection("sequence-values").FindOne(replica.Context, bson.M{"_id": "user"}).Decode(&counter); err != nil || counter.Value != 41 {
		t.Fatal("wrong account high-water mark")
	}
	replayed := call("replay", "apply", "accounts.uid", "writer", writerKey, true)
	if len(replayed.Repairs) != 1 || replayed.Repairs[0].Changed != 0 {
		t.Fatal("replay made an unnecessary write")
	}
	checkpoints := db.Collection("maintenance-checkpoints")
	filter := bson.M{"_id": "accounts.uid"}
	var prior struct {
		Version               int
		Digest, Status, Owner string
		Fence                 int64
	}
	if err := checkpoints.FindOne(replica.Context, filter).Decode(&prior); err != nil || prior.Version != 1 || prior.Status != "complete" || prior.Fence != 1 || prior.Digest == "" || prior.Owner == "" {
		t.Fatal("successful repair lost its versioned checkpoint")
	}
	// Recreate a stopped owner just before its first batch. A live lease must
	// reject a new process. Once expired, that process can resume the same definition.
	set := bson.M{"stage": 0, "cursor": int64(0), "pageAfter": nil, "checked": int64(0), "pending": int64(0), "changed": int64(0), "invalid": int64(0), "status": "running", "leaseUntil": time.Now().Add(time.Hour)}
	if _, err := checkpoints.UpdateOne(replica.Context, filter, bson.M{"$set": set}); err != nil {
		t.Fatal("seed live lease")
	}
	call("lease-busy", "apply", "accounts.uid", "writer", writerKey, false)
	if _, err := checkpoints.UpdateOne(replica.Context, filter, bson.M{"$set": bson.M{"leaseUntil": time.Unix(1, 0)}}); err != nil {
		t.Fatal("expire fixture lease")
	}
	call("lease-resumed", "apply", "accounts.uid", "writer", writerKey, true)
	var resumed struct {
		Fence                 int64
		Status, Digest, Owner string
	}
	if err := checkpoints.FindOne(replica.Context, filter).Decode(&resumed); err != nil || resumed.Fence != prior.Fence+1 || resumed.Status != "complete" || resumed.Owner == prior.Owner || resumed.Digest != prior.Digest {
		t.Fatal("repair did not resume under a new fence")
	}

}
