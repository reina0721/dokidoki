package arch_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

func TestIdentityStorageReplacedAcrossProofRegistrationAndInvitation(t *testing.T) {
	f := platformCheckout(t, "identity-transaction-replacement")
	const shape = "identitystore"
	if err := testcheckout.Copy(f.dir, filepath.Join(f.root, "tests/arch/testdata/identity-storage")); err != nil {
		t.Fatal(err)
	}
	const base = "extensions/domains/identity/"
	paths := []string{"accounts/internal/store", "accounts/internal/maintenance", "invitations/internal/store", "invitations/internal/maintenance", "verification/internal/store", "verification/internal/maintenance"}
	native := f.command("native owner closure", "go", []string{"list", "-deps", "./" + base + "accounts", "./" + base + "invitations", "./" + base + "verification"}, 0)
	for _, p := range paths {
		if !bytes.Contains(native, []byte(product+"/"+base+p)) {
			t.Fatal("missing native control", p)
		}
		f.remove(base + p)
	}

	// Remove the unselected bindings together with every implementation they open. The same neutral
	// route and use-case packages continue to compile without build constraints.
	for _, p := range []string{"accounts/persistence.go", "accounts/setup.go", "accounts/index_maintenance.go", "accounts/repair_maintenance.go", "accounts/retention.go",
		"invitations/persistence.go", "invitations/setup.go", "invitations/index_maintenance.go",
		"verification/magic_link.go", "verification/persistence.go", "verification/setup.go", "verification/delivery_statements.go", "verification/index_maintenance.go", "verification/retention.go"} {
		f.remove(base + p)
	}
	f.remove("extensions/system/datastore")

	// A selected runtime with no storage owner must fail during assembly, before
	// opening the durable replacement or running the first HTTP request.
	path := filepath.Join(f.dir, "extensions/catalog", shape, "profile.json")
	selected, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var incomplete spi.Profile
	if err = json.Unmarshal(selected, &incomplete); err != nil {
		t.Fatal(err)
	}
	incomplete.Selected = slices.DeleteFunc(incomplete.Selected, func(id string) bool { return id == "platform.paperaccounts.store" })
	raw, err := json.Marshal(incomplete)
	if err != nil {
		t.Fatal(err)
	}
	writeRemovalFile(t, path, raw)
	f.command("generate incomplete identity", f.tool, []string{"generate", "-root", f.dir, "-profile", shape}, 0)
	reject := f.command("check incomplete identity", f.tool, []string{"check", "-root", f.dir, "-profile", shape}, 1)
	if !bytes.Contains(reject, []byte("verification.factor-storage")) {
		t.Fatal("failed check did not identify the absent factor owner", string(reject))
	}
	bad := filepath.Join(f.binDir, exeName("incompleteidentity"))
	f.command("compile incomplete identity", "go", []string{"build", "-p=3", "-mod=readonly", "-o", bad, "./cmd/" + shape}, 0)
	rejected := f.command("reject incomplete identity before lifecycle", bad, nil, 2)
	if !bytes.Contains(rejected, []byte("verification.factor-storage")) {
		t.Fatal("unexpected assembly error", string(rejected))
	}
	if _, err := os.Stat(filepath.Join(f.dir, "independent-store.json")); !os.IsNotExist(err) {
		t.Fatal("incomplete identity touched replacement state", err)
	}
	writeRemovalFile(t, path, selected)
	for _, mode := range []string{"generate", "check"} {
		f.command(mode+" independent identity", f.tool, []string{mode, "-root", f.dir, "-profile", shape}, 0)
	}
	f.startCold()
	exe := filepath.Join(f.binDir, exeName(shape))
	f.command("cold independent identity", "go", []string{"build", "-p=3", "-mod=readonly", "-o", exe, "./cmd/" + shape}, 0)
	deps := f.command("independent identity closure", "go", []string{"list", "-deps", "-test", "./cmd/" + shape}, 0)
	image, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range append(paths, "go.mongodb.org/mongo-driver/") {
		if bytes.Contains(deps, []byte(key)) || bytes.Contains(image, []byte(key)) {
			t.Fatal("native implementation leaked", key)
		}
	}
	for _, want := range []string{"committed", "restored"} {
		if got := strings.TrimSpace(string(f.command("run independent "+want, exe, nil, 0))); got != want {
			t.Fatal("wrong independent result", got)
		}
	}
	content, err := os.ReadFile(filepath.Join(f.dir, "independent-store.json"))
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		UID         int64
		Email, Name string
		Claimed     bool
	}
	if err = json.Unmarshal(content, &result); err != nil {
		t.Fatal(err)
	}
	if result.UID != 2 || result.Name != "accepted" || result.Email != "accepted@example.test" || !result.Claimed {
		t.Fatal("persisted registration mismatch", result)
	}
}
