package compat_test

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

func TestMailDeliveryReviewCommandOnSQLite(t *testing.T) {
	work := testcheckout.PrivateDir(t)
	name := "mail-delivery-ops"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	bin := filepath.Join(work, name)
	build := exec.CommandContext(t.Context(), "go", "build", "-trimpath", "-o", bin, "./cmd/mail-delivery-ops")
	build.Dir = filepath.Join("..", "..")
	build.Env = testcheckout.BuildEnv()
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build mail-delivery-ops: %v\n%s", err, out)
	}

	dataDir := filepath.Join(work, "data")
	ds := datastoretest.OpenEndpoint(t, "domains.verification", storage.Endpoint{
		ID:       "data_local",
		Driver:   "sqlite",
		Kind:     storage.KindRelational,
		Locality: storage.LocalityEmbeddedLocal,
		Path:     filepath.Join(dataDir, "data.db"),
	}, datastore.SchemaSpec{
		ID:          "verification",
		Collections: []datastore.CollectionSpec{{Name: "verification-delivery-statements", PrimaryKey: "_id"}},
	})
	at := time.Now().UTC().Add(-time.Hour).Truncate(time.Millisecond)
	before := at.Add(time.Minute).Format(time.RFC3339Nano)
	id := datastore.NewID()
	if err := ds.Collection("verification-delivery-statements").InsertOne(t.Context(), datastore.Document{
		"_id":         id,
		"kind":        "general",
		"reservedAt":  at,
		"outcome":     "reserved",
		"restoration": "pending",
		"open":        true,
		"revision":    int64(1),
	}); err != nil {
		t.Fatalf("seed statement: %v", err)
	}

	type receipt struct {
		ID       string
		Revision int64
	}
	type result struct {
		Items        []receipt
		Acknowledged *bool
	}
	call := func(action, rid string, rev int) result {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), bin)
		cmd.Dir = work
		cmd.Env = append(testcheckout.RuntimeEnv(),
			"DATA_DIR="+dataDir,
			"VERIFICATION_DELIVERY_ACTION="+action,
			"VERIFICATION_DELIVERY_BEFORE="+before,
		)
		if rid != "" {
			cmd.Env = append(cmd.Env, "VERIFICATION_DELIVERY_ID="+rid)
		}
		if rev != 0 {
			cmd.Env = append(cmd.Env, "VERIFICATION_DELIVERY_REVISION="+strconv.Itoa(rev))
		}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("mail-delivery-ops %s failed: %v\n%s", action, err, out)
		}
		var res result
		if err := json.Unmarshal(out, &res); err != nil {
			t.Fatalf("decode %s output: %v\n%s", action, err, out)
		}
		return res
	}

	listed := call("list", "", 0)
	if len(listed.Items) != 1 || listed.Items[0].ID != id || listed.Items[0].Revision != 1 {
		t.Fatalf("unexpected list result: %+v", listed)
	}
	acked := call("acknowledge", id, 1)
	if acked.Acknowledged == nil || !*acked.Acknowledged {
		t.Fatalf("expected acknowledge=true, got %+v", acked)
	}
	after := call("list", "", 0)
	if len(after.Items) != 0 {
		t.Fatalf("expected empty open list after acknowledge, got %+v", after.Items)
	}
}
