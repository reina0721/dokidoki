package arch_test

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

func TestMongoPoolWithoutHTTPReceiver(t *testing.T) {
	f := productCheckout(t, "mongo-only", true)
	f.remove("extensions/system/http")
	fixture := filepath.Join(f.root, "tests/arch/testdata/mongo-only")
	if err := testcheckout.Copy(filepath.Join(f.dir, "extensions/system/poolprobe"), filepath.Join(fixture, "poolprobe")); err != nil {
		t.Fatal(err)
	}
	writeRemovalProfile(f, "mongoonly", []string{
		"integrations.datastore-mongo.driver",
		"system.datastore.coordinator",
		"system.poolprobe",
		"system.storage.readiness",
		"system.storage.router",
	})
	f.catalog("generate", "mongoonly", 0)
	f.catalog("check", "mongoonly", 0)
	for dest, src := range map[string]string{
		"tests/mongoonly/lifecycle_test.go":   filepath.Join(fixture, "lifecycle_test.go"),
		"tests/support/mongotest/database.go": filepath.Join(f.root, "tests/support/mongotest/database.go"),
	} {
		data, err := testcheckout.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		writeRemovalFile(t, filepath.Join(f.dir, dest), data)
	}
	deps := f.command("list Mongo-only product closure", "go", []string{"list", "-mod=readonly", "-deps", "-test", "-f", "{{.ImportPath}}", "./tests/mongoonly"}, 0)
	for _, dep := range strings.Fields(string(deps)) {
		for _, owner := range []string{"extensions/system/http", "extensions/system/outboundhttp", "extensions/system/observability", "extensions/domains"} {
			if under(dep, product+"/"+owner) {
				t.Fatal("Mongo-only product imports unrelated owner", dep)
			}
		}
	}
	out := f.databaseTest("start and drain Mongo-only product", "mongoonly")
	if !bytes.Contains(out, []byte("--- PASS: TestGeneratedMongoOnlyPool ")) {
		t.Fatal("Mongo-only fixture did not execute")
	}
}
