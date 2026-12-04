package arch_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

// Exercise the independent receipt inspector in a source checkout that physically lacks
// the public listener, both external delivery adapters, the video domain and data migrations.
func TestReceiptInspectorSurvivesRemovalOfUnrelatedOwners(t *testing.T) {
	f := productCheckout(t, "receipt-inspector-only", false)
	for _, dir := range []string{"extensions/system/http", "extensions/integrations/maildelivery", "extensions/integrations/videosearch", "extensions/domains/video/videos", "extensions/system/mongomaintenance"} {
		f.remove(dir)
	}
	const command = "cmd/mail-delivery-ops"
	if err := testcheckout.Copy(filepath.Join(f.dir, command), filepath.Join(f.root, command)); err != nil {
		t.Fatal(err)
	}
	f.catalog("generate", "maildeliveryops", 0)
	f.catalog("check", "maildeliveryops", 0)
	exe := filepath.Join(f.binDir, exeName("receipt-inspector"))
	f.command("build the standalone review command", "go", []string{"build", "-mod=readonly", "-trimpath", "-o", exe, "./" + command}, 0)
	_, db := mongotest.MongoDatabase(t, 0)
	out := f.command("list unresolved receipts on an isolated empty database", exe, nil, 0, "MONGODB_URI="+os.Getenv("DOKIDOKI_TEST_MONGODB_URI"), "MONGODB_NAME="+db.Name())
	var result struct {
		Action string
		Items  *[]json.RawMessage
	}
	if json.Unmarshal(out, &result) != nil || result.Action != "list" || result.Items == nil || len(*result.Items) != 0 {
		t.Fatal("the independent receipt inspector did not return its empty list")
	}
	collections, err := db.ListCollectionNames(t.Context(), map[string]any{})
	if err != nil || len(collections) != 0 {
		t.Fatal("read-only receipt inspection changed the empty database")
	}
	writeMatrixEvidence(t, f.data.Case, f.data.Commands)
}
