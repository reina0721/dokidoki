package arch_test

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
)

func storageOrchestratorDepsViolations(deps []string) []string {
	var bad []string
	for _, dep := range deps {
		if vendorSDK(dep) {
			bad = append(bad, dep)
		}
	}
	return bad
}

func storageNamespaceViolations(manifests []spi.Manifest) []string {
	var issues []string
	for _, m := range manifests {
		if m.ID == "system.database" {
			issues = append(issues, "manifest "+m.ID+" occupies retired universal database namespace; use engine-scoped system.docstore or system.sqlstore")
		}
		for _, u := range m.Units {
			for _, p := range u.Provides {
				if p.Name == "database.connection" || p.Name == "transaction.within" {
					issues = append(issues, u.ID+" provides retired capability "+p.Name+"; use engine-scoped docstore.* or sqlstore.*")
				}
				if (p.Name == "storage.topology" || p.Name == "storage.write-readiness") && m.ID != "system.storage" {
					issues = append(issues, u.ID+" in "+m.ID+" usurps universal capability "+p.Name+" owned exclusively by system.storage")
				}
			}
			for _, a := range u.Accepts {
				if a.Slot == "database.setup" {
					issues = append(issues, u.ID+" accepts retired slot database.setup; use docstore.setup or sqlstore.setup")
				}
				if a.Slot == "storage.probes" && m.ID != "system.storage" {
					issues = append(issues, u.ID+" in "+m.ID+" usurps universal slot storage.probes owned exclusively by system.storage")
				}
			}
		}
	}
	return issues
}

func crossLeafSessionCheckViolation(relPath string, src []byte) string {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, relPath, src, 0)
	if err != nil {
		return "parse error: " + err.Error()
	}
	var found string
	ast.Inspect(f, func(n ast.Node) bool {
		if found != "" {
			return false
		}
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if sel.Sel.Name == "SessionFromContext" || sel.Sel.Name == "requireTransaction" {
			found = relPath + ": forbidden cross-leaf shared transaction check (" + sel.Sel.Name + ")"
			return false
		}
		return true
	})
	return found
}

// TestStorageOrchestratorIsEngineAgnostic enforces that contracts/infra/storage and
// extensions/system/storage remain 100% engine-neutral with zero database vendor SDK links.
func TestStorageOrchestratorIsEngineAgnostic(t *testing.T) {
	root := projectRoot(t)
	// Negative control: verify the guard flags vendor SDK leakage.
	neg := storageOrchestratorDepsViolations([]string{
		"context",
		"go.mongodb.org/mongo-driver/v2/mongo",
		"modernc.org/sqlite",
		"github.com/jackc/pgx/v5",
		"database/sql",
	})
	if len(neg) != 4 {
		t.Fatalf("negative control failed: expected 4 vendor leaks caught, got %v", neg)
	}

	data := goOutput(t, root, "list", "-mod=readonly", "-deps", "-json=ImportPath,Deps",
		product+"/contracts/infra/storage/...",
		"./extensions/system/storage/...",
		"./extensions/system/sqlstore/...",
	)
	dec := json.NewDecoder(bytes.NewReader(data))
	for dec.More() {
		var pkg struct {
			ImportPath string
			Deps       []string
		}
		if err := dec.Decode(&pkg); err != nil {
			t.Fatal(err)
		}
		switch {
		case under(pkg.ImportPath, product+"/contracts/infra/storage"), under(pkg.ImportPath, product+"/extensions/system/storage"):
			if leaks := storageOrchestratorDepsViolations(pkg.Deps); len(leaks) > 0 {
				t.Errorf("%s must stay engine-agnostic but links vendor SDKs: %v", pkg.ImportPath, leaks)
			}
		case under(pkg.ImportPath, product+"/extensions/system/sqlstore"):
			for _, dep := range pkg.Deps {
				if under(dep, "go.mongodb.org/mongo-driver") {
					t.Errorf("%s must not link MongoDB driver (%s)", pkg.ImportPath, dep)
				}
			}
		}
	}
}

// TestEngineHostsNeverClaimUniversalStorageNamespace ensures MongoDB (docstore) and
// SQL (sqlstore) remain equal peers under engine-agnostic system.storage, and no legacy
// system.database / extensions/internal/dbconn paths exist.
func TestEngineHostsNeverClaimUniversalStorageNamespace(t *testing.T) {
	root := projectRoot(t)

	// Negative control: verify usurping storage.topology or database.connection fails.
	badManifests := []spi.Manifest{
		{
			Format: 2,
			ID:     "system.docstore",
			Units: []spi.Declaration{{
				ID:       "system.docstore.pool",
				Provides: []spi.Capability{{Name: "storage.topology"}, {Name: "database.connection"}},
				Accepts:  []spi.Contribution{{Slot: "database.setup"}, {Slot: "storage.probes"}},
			}},
		},
		{Format: 2, ID: "system.database"},
	}
	if issues := storageNamespaceViolations(badManifests); len(issues) != 5 {
		t.Fatalf("negative control failed: expected 5 namespace violations, got %d (%v)", len(issues), issues)
	}

	for _, retired := range []string{"extensions/system/database", "extensions/internal/dbconn"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(retired))); !os.IsNotExist(err) {
			t.Errorf("retired path %s still exists on disk", retired)
		}
	}

	var manifests []spi.Manifest
	tree := os.DirFS(root)
	for _, pattern := range []string{"extensions/*/*/extension.json", "extensions/domains/*/*/extension.json"} {
		files, err := fs.Glob(tree, pattern)
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			var m spi.Manifest
			if err := manifestfile.Read(filepath.Join(root, filepath.FromSlash(file)), &m); err != nil {
				t.Fatalf("read %s: %v", file, err)
			}
			manifests = append(manifests, m)
		}
	}
	for _, issue := range storageNamespaceViolations(manifests) {
		t.Error(issue)
	}
}

// TestCrossLeafTransactionDecouplingGuard verifies that previously coupled cross-domain
// store entrypoints do not assert caller-owned database transactions.
func TestCrossLeafTransactionDecouplingGuard(t *testing.T) {
	root := projectRoot(t)

	// Negative control: verify synthetic cross-leaf SessionFromContext check is caught.
	sample := []byte("package store\nimport \"go.mongodb.org/mongo-driver/v2/mongo\"\nfunc f(ctx any) { _ = mongo.SessionFromContext(nil) }\n")
	if v := crossLeafSessionCheckViolation("sample.go", sample); v == "" {
		t.Fatal("negative control failed: crossLeafSessionCheckViolation missed SessionFromContext")
	}

	// Files that receive calls from sibling domains MUST remain decoupled from caller transactions.
	decoupledFiles := []string{
		"extensions/domains/identity/invitations/internal/store/claim.go",
		"extensions/domains/identity/profiles/internal/store/bootstrap_write.go",
		"extensions/domains/identity/accounts/internal/store/issuer.go",
		"extensions/domains/identity/accounts/internal/store/roles.go",
		"extensions/domains/identity/accounts/internal/store/session_lock.go",
	}
	for _, rel := range decoupledFiles {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		if v := crossLeafSessionCheckViolation(rel, raw); v != "" {
			t.Error(v)
		}
	}
}

// TestPureSQLCoreControlPlaneResolvesWithoutDocstore proves that system.storage,
// system.sqlstore, system.controlconfig, system.jobs, and system.auditstore assemble
// cleanly as a complete zero-MongoDB profile.
func TestPureSQLCoreControlPlaneResolvesWithoutDocstore(t *testing.T) {
	root := projectRoot(t)
	dirs := []string{
		"extensions/system/config",
		"extensions/system/primitives",
		"extensions/system/telemetry",
		"extensions/system/storage",
		"extensions/system/sqlstore",
		"extensions/system/controlconfig",
		"extensions/system/jobs",
		"extensions/system/auditstore",
	}
	var manifests []spi.Manifest
	for _, dir := range dirs {
		var m spi.Manifest
		if err := manifestfile.Read(filepath.Join(root, filepath.FromSlash(dir), "extension.json"), &m); err != nil {
			t.Fatalf("read %s: %v", dir, err)
		}
		m.Group = path.Base(path.Dir(dir))
		manifests = append(manifests, m)
	}
	profile := spi.Profile{
		Format: spi.Format,
		ID:     "pure-sql-control-plane",
		Selected: []string{
			"system.config.source",
			"system.primitives.clock",
			"system.telemetry.logger",
			"system.storage.router",
			"system.storage.readiness",
			"system.sqlstore.pool",
			"system.controlconfig.store",
			"system.jobs.sql-setup",
			"system.jobs.enqueuer",
			"system.jobs.general-worker",
			"system.auditstore.sink",
		},
	}
	res, err := assemble.Resolve(profile, manifests)
	if err != nil {
		t.Fatalf("pure-SQL core control plane failed to resolve without docstore: %v", err)
	}
	for _, id := range res.Order {
		if strings.HasPrefix(id, "system.docstore.") || strings.HasPrefix(id, "system.database.") {
			t.Fatalf("pure-SQL profile unexpectedly selected document store unit %q", id)
		}
	}
	if got := res.Hosts["storage.probes@1"]; got != "system.storage.readiness" {
		t.Fatalf("storage.probes@1 host = %q, want system.storage.readiness", got)
	}
	if !slices.Contains(res.Order, "system.controlconfig.store") || !slices.Contains(res.Order, "system.sqlstore.pool") {
		t.Fatalf("unexpected resolution order: %v", res.Order)
	}
}
