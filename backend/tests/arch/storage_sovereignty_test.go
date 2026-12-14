package arch_test

import (
	"bytes"
	"context"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverfull"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverlite"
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
		if m.ID == "system.database" || m.ID == "system.docstore" || m.ID == "system.sqlstore" {
			issues = append(issues, "manifest "+m.ID+" occupies retired storage namespace; use engine-agnostic system.datastore + pluggable integrations.datastore-* drivers")
		}
		for _, u := range m.Units {
			for _, p := range u.Provides {
				if p.Name == "database.connection" || p.Name == "transaction.within" ||
					strings.HasPrefix(p.Name, "docstore.") || strings.HasPrefix(p.Name, "sqlstore.") {
					issues = append(issues, u.ID+" provides retired capability "+p.Name+"; use engine-agnostic datastore.*")
				}
				if (p.Name == "storage.topology" || p.Name == "storage.write-readiness" || p.Name == "storage.manager") && m.ID != "system.storage" {
					issues = append(issues, u.ID+" in "+m.ID+" usurps universal capability "+p.Name+" owned exclusively by system.storage")
				}
				if p.Name == "datastore.store" && m.ID != "system.datastore" {
					issues = append(issues, u.ID+" in "+m.ID+" usurps datastore.store owned exclusively by system.datastore")
				}
			}
			for _, a := range u.Accepts {
				if a.Slot == "database.setup" || a.Slot == "docstore.setup" || a.Slot == "sqlstore.setup" {
					issues = append(issues, u.ID+" accepts retired slot "+a.Slot+"; use datastore.schemas")
				}
				if (a.Slot == "storage.probes" || a.Slot == "storage.probers" || a.Slot == "storage.slot-reporters") && m.ID != "system.storage" {
					issues = append(issues, u.ID+" in "+m.ID+" usurps universal slot "+a.Slot+" owned exclusively by system.storage")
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

func mongoDepsInClosure(deps []string) []string {
	var bad []string
	for _, dep := range deps {
		if under(dep, "go.mongodb.org/mongo-driver") {
			bad = append(bad, dep)
		}
	}
	return bad
}

func lockedInfraKeyViolations(patterns []string) []string {
	policy := config.LocalKeyPolicy{Patterns: patterns}
	var bad []string
	for _, probe := range []string{
		"store.main.uri",
		"storage.bindings.default",
		"integrations.maildelivery.host",
		"system.cache.policy",
		"platform.upload.policy",
		"system.async.policy",
		"system.backup.policy",
	} {
		if policy.IsLocked("", probe) {
			bad = append(bad, probe)
		}
	}
	return bad
}

func epochPoolConvergenceViolations(depsByHost map[string][]string, poolImport string) []string {
	var missing []string
	for _, host := range slices.Sorted(maps.Keys(depsByHost)) {
		if !slices.Contains(depsByHost[host], poolImport) {
			missing = append(missing, host+" does not converge on "+poolImport)
		}
	}
	return missing
}

// TestStorageOrchestratorIsEngineAgnostic enforces that storage/datastore/eventbus
// contracts and orchestrators, system jobs/auditstore, and all 64 business domains
// + platform leaves remain 100% engine-agnostic with zero database/middleware SDKs.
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

	data := goOutput(t, root, "list", "-mod=readonly", "-deps", "-json=ImportPath,Imports,Deps",
		product+"/contracts/infra/storage/...",
		product+"/contracts/infra/datastore/...",
		product+"/contracts/infra/eventbus/...",
		"./extensions/system/storage/...",
		"./extensions/system/datastore/...",
		"./extensions/system/eventbus/...",
		"./extensions/system/jobs/...",
		"./extensions/system/auditstore/...",
		"./extensions/system/controlconfig/...",
	)
	type pkgInfo struct {
		ImportPath string
		Imports    []string
		Deps       []string
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	var pkgs []pkgInfo
	importsByPkg := map[string][]string{}
	for dec.More() {
		var pkg pkgInfo
		if err := dec.Decode(&pkg); err != nil {
			t.Fatal(err)
		}
		importsByPkg[pkg.ImportPath] = pkg.Imports
		pkgs = append(pkgs, pkg)
	}
	for _, pkg := range pkgs {
		switch {
		case under(pkg.ImportPath, product+"/contracts/infra/storage"),
			under(pkg.ImportPath, product+"/contracts/infra/datastore"),
			under(pkg.ImportPath, product+"/contracts/infra/eventbus"),
			under(pkg.ImportPath, product+"/extensions/system/storage"),
			under(pkg.ImportPath, product+"/extensions/system/datastore"),
			under(pkg.ImportPath, product+"/extensions/system/eventbus"),
			under(pkg.ImportPath, product+"/extensions/system/jobs"),
			under(pkg.ImportPath, product+"/extensions/system/auditstore"):
			if leaked := closureVendorLeak(pkg.ImportPath, importsByPkg, pkg.Deps); leaked != "" {
				t.Errorf("%s must stay engine-agnostic but links vendor SDK: %s", pkg.ImportPath, leaked)
			}
		case under(pkg.ImportPath, product+"/extensions/system/controlconfig"):
			if mongoLeaks := mongoDepsInClosure(pkg.Deps); len(mongoLeaks) > 0 {
				t.Errorf("%s must not link MongoDB driver directly (use controlconfig.backends@1 slot): %v", pkg.ImportPath, mongoLeaks)
			}
		}
	}
}

// TestServerLiteZeroMongoBinaryClosure proves that the full-featured serverlite
// release catalog (all 64 business domains + Console + SQLite + PostgreSQL) compiles
// with literally zero bytes of go.mongodb.org/mongo-driver in its dependency closure.
func TestServerLiteZeroMongoBinaryClosure(t *testing.T) {
	root := projectRoot(t)
	// Negative control: verify mongoDepsInClosure catches mongo-driver leakage.
	if leaks := mongoDepsInClosure([]string{"context", "go.mongodb.org/mongo-driver/v2/bson"}); len(leaks) != 1 {
		t.Fatalf("negative control failed: expected 1 mongo leak, got %v", leaks)
	}

	out := goOutput(t, root, "list", "-mod=readonly", "-deps", "./extensions/catalog/serverlite")
	if leaks := mongoDepsInClosure(strings.Fields(string(out))); len(leaks) > 0 {
		t.Fatalf("serverlite binary closure unexpectedly links MongoDB driver: %v", leaks)
	}
}

// TestEngineHostsNeverClaimUniversalStorageNamespace ensures retired single-engine
// hosts (system/database, system/docstore, system/sqlstore, internal/dbconn, docconn,
// sqlconn) stay deleted and universal storage/datastore slots stay owned by their orchestrators.
func TestEngineHostsNeverClaimUniversalStorageNamespace(t *testing.T) {
	root := projectRoot(t)

	// Negative control: verify usurping storage.topology, datastore.store, or retired slots fails.
	badManifests := []spi.Manifest{
		{
			Format: 2,
			ID:     "system.docstore",
			Units: []spi.Declaration{{
				ID:       "system.docstore.pool",
				Provides: []spi.Capability{{Name: "storage.topology"}, {Name: "database.connection"}, {Name: "datastore.store"}},
				Accepts:  []spi.Contribution{{Slot: "database.setup"}, {Slot: "storage.probes"}},
			}},
		},
		{Format: 2, ID: "system.database"},
	}
	if issues := storageNamespaceViolations(badManifests); len(issues) != 7 {
		t.Fatalf("negative control failed: expected 7 namespace violations, got %d (%v)", len(issues), issues)
	}

	for _, retired := range []string{
		"extensions/system/database",
		"extensions/system/docstore",
		"extensions/system/sqlstore",
		"extensions/internal/dbconn",
		"extensions/internal/docconn",
		"extensions/internal/sqlconn",
	} {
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
// system.datastore, system.controlconfig, system.jobs, system.auditstore,
// system.eventbus, and integrations.datastore-sqlite assemble cleanly with zero MongoDB
// driver, and that both serverlite & serverfull assemble with completely empty config
// while DefaultLocalKeyPatterns keeps store.* and storage.* dynamically configurable.
func TestPureSQLCoreControlPlaneResolvesWithoutDocstore(t *testing.T) {
	root := projectRoot(t)

	// Negative control: verify lockedInfraKeyViolations catches locking store.*, storage.*, or dynamic quota policies.
	if bad := lockedInfraKeyViolations([]string{"store.*", "storage.*", "system.cache.*"}); len(bad) != 3 {
		t.Fatalf("negative control failed: expected 3 locked infra keys caught, got %v", bad)
	}
	if bad := lockedInfraKeyViolations(config.DefaultLocalKeyPatterns()); len(bad) != 0 {
		t.Fatalf("DefaultLocalKeyPatterns must NOT lock dynamic infrastructure keys, got locked: %v", bad)
	}
	defaultPolicy := config.NewLocalKeyPolicy(nil)
	for _, tier0 := range []string{"bootstrap.config_store.driver", "bootstrap.master_key", "bootstrap.cluster_mode"} {
		if !defaultPolicy.IsLocked("", tier0) {
			t.Errorf("DefaultLocalKeyPatterns must lock Tier-0 bootstrap key %q", tier0)
		}
	}

	// Empty-env assembly proof for both serverlite and serverfull.
	emptyCfg := func(_ context.Context, _ []string) (map[string]string, error) {
		return map[string]string{}, nil
	}
	if _, err := assemble.Build(t.Context(), serverlite.Catalog(), emptyCfg); err != nil {
		t.Fatalf("serverlite failed empty-env assembly: %v", err)
	}
	if _, err := assemble.Build(t.Context(), serverfull.Catalog(), emptyCfg); err != nil {
		t.Fatalf("serverfull failed empty-env assembly: %v", err)
	}

	dirs := []string{
		"extensions/system/config",
		"extensions/system/primitives",
		"extensions/system/telemetry",
		"extensions/system/storage",
		"extensions/system/datastore",
		"extensions/system/controlconfig",
		"extensions/system/jobs",
		"extensions/system/auditstore",
		"extensions/system/eventbus",
		"extensions/integrations/datastore_sqlite",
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
		ID:     "pure-sqlite-control-plane",
		Selected: []string{
			"system.config.source",
			"system.primitives.clock",
			"system.telemetry.logger",
			"system.storage.router",
			"system.storage.readiness",
			"system.controlconfig.store",
			"system.storage.sync",
			"system.datastore.coordinator",
			"system.storage.manager",
			"integrations.datastore-sqlite.driver",
			"system.jobs.schema",
			"system.jobs.enqueuer",
			"system.jobs.general-worker",
			"system.auditstore.schema",
			"system.auditstore.sink",
			"system.eventbus.schema",
			"system.eventbus.relay",
		},
	}
	res, err := assemble.Resolve(profile, manifests)
	if err != nil {
		t.Fatalf("pure-SQLite core control plane failed to resolve without Mongo driver: %v", err)
	}
	for _, id := range res.Order {
		if strings.HasPrefix(id, "system.docstore.") || strings.HasPrefix(id, "system.database.") || strings.Contains(id, "mongo") {
			t.Fatalf("pure-SQLite profile unexpectedly selected Mongo unit %q", id)
		}
	}
	if got := res.Hosts["storage.probes@1"]; got != "system.storage.readiness" {
		t.Fatalf("storage.probes@1 host = %q, want system.storage.readiness", got)
	}
	if got := res.Hosts["datastore.drivers@1"]; got != "system.datastore.coordinator" {
		t.Fatalf("datastore.drivers@1 host = %q, want system.datastore.coordinator", got)
	}
	if !slices.Contains(res.Order, "system.controlconfig.store") || !slices.Contains(res.Order, "system.datastore.coordinator") {
		t.Fatalf("unexpected resolution order: %v", res.Order)
	}
}

// TestAllSevenDynamicStorageHostsConvergeOnEpochPool enforces that all 7 hot-swappable
// storage and search hosts share contracts/infra/pool rather than maintaining bespoke generation locks.
func TestAllSevenDynamicStorageHostsConvergeOnEpochPool(t *testing.T) {
	root := projectRoot(t)
	poolPkg := product + "/contracts/infra/pool"

	// Negative control: verify a host omitting contracts/infra/pool is flagged.
	neg := epochPoolConvergenceViolations(map[string][]string{
		"extensions/system/datastore":        {poolPkg},
		"extensions/integrations/cachestore": {"context", "sync"},
	}, poolPkg)
	if len(neg) != 1 {
		t.Fatalf("negative control failed: expected 1 missing EpochPool host, got %v", neg)
	}

	hosts := []string{
		"extensions/system/datastore",
		"extensions/integrations/objectstorage",
		"extensions/integrations/cachestore",
		"extensions/integrations/ratestore",
		"extensions/integrations/pubsub",
		"extensions/integrations/searchindex",
		"extensions/integrations/videosearch",
	}
	depsByHost := make(map[string][]string, len(hosts))
	for _, host := range hosts {
		out := goOutput(t, root, "list", "-mod=readonly", "-deps", "./"+host+"/...")
		depsByHost[host] = strings.Fields(string(out))
	}
	for _, issue := range epochPoolConvergenceViolations(depsByHost, poolPkg) {
		t.Error(issue)
	}
}
