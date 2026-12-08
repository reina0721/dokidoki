package arch_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func orphanSupportPackages(supportPkgs []string, externalImporters map[string]int) []string {
	var bad []string
	for _, pkg := range supportPkgs {
		if externalImporters[pkg] == 0 {
			bad = append(bad, pkg+" has zero external importers across all build tags; delete dead test support package")
		}
	}
	slices.Sort(bad)
	return bad
}

func orphanTestdataDirs(dirs []string, corpus string) []string {
	var bad []string
	for _, rel := range dirs {
		base := path.Base(rel)
		if !strings.Contains(corpus, "testdata/"+base) && !strings.Contains(corpus, rel) {
			bad = append(bad, rel+" is unreferenced by any test file; delete orphaned testdata fixture")
		}
	}
	slices.Sort(bad)
	return bad
}

func archStaticPurityViolations(relFile string, src []byte) []string {
	var issues []string
	base := path.Base(relFile)
	if strings.HasSuffix(base, "_replacement_test.go") || strings.HasSuffix(base, "_removal_test.go") {
		issues = append(issues, relFile+": per-leaf *_replacement_test.go / *_removal_test.go pileup is forbidden in tests/arch; put O(1) proofs in tests/archcold or leaf tests")
	}
	if base == "test_hygiene_test.go" {
		return issues
	}
	text := string(src)
	if strings.Contains(text, "testing.Short()") {
		issues = append(issues, relFile+": testing.Short() skip is forbidden in pure static tests/arch")
	}
	if strings.Contains(text, "testcheckout.Copy(") {
		issues = append(issues, relFile+": testcheckout.Copy repo cloning belongs in tests/archcold, not static tests/arch")
	}
	if strings.Contains(text, `"build"`) && (strings.Contains(text, "exec.Command") || strings.Contains(text, "goOutput(")) {
		issues = append(issues, relFile+": compiling binaries belongs in tests/archcold, not static tests/arch")
	}
	return issues
}

func archColdBudgetViolations(topLevelTests []string, relFile string, imports []string, src []byte) []string {
	var issues []string
	if len(topLevelTests) > 6 {
		issues = append(issues, "tests/archcold exceeds O(1) budget (>6 top-level tests): "+strings.Join(topLevelTests, ", "))
	}
	for _, imp := range imports {
		if under(imp, "go.mongodb.org/mongo-driver") || under(imp, product+"/tests/support/mongotest") {
			issues = append(issues, relFile+": tests/archcold must not import MongoDB package "+imp)
		}
	}
	text := string(src)
	if strings.Contains(text, "testing.Short()") {
		issues = append(issues, relFile+": tests/archcold must not use testing.Short()")
	}
	if strings.Contains(text, "startCold(") {
		issues = append(issues, relFile+": per-case startCold() GOCACHE wipes are forbidden; use sharedColdCache")
	}
	return issues
}

func defaultBuildMongoLeaks(deps []string) []string {
	var bad []string
	for _, dep := range deps {
		if under(dep, "go.mongodb.org/mongo-driver") || under(dep, product+"/tests/support/mongotest") {
			bad = append(bad, dep)
		}
	}
	slices.Sort(bad)
	return slices.Compact(bad)
}

func coreGateMongoHardcodeViolations(relFile string, src []byte) []string {
	text := string(src)
	var issues []string
	for _, forbidden := range []string{
		"before verifying the product",
		"for the race suite",
		"CompatMongoRun",
		"-with-mongo",
	} {
		if strings.Contains(text, forbidden) {
			issues = append(issues, relFile+": core verification toolchain must not hardcode MongoDB gate "+strconv.Quote(forbidden))
		}
	}
	return issues
}

var vendorTestFileRe = regexp.MustCompile(`_(mongo|mongodb|bson|postgres|sqlite)_test\.go$`)

func vendorBrandedTestFileViolations(relFile string, src []byte) []string {
	if !vendorTestFileRe.MatchString(path.Base(relFile)) {
		return nil
	}
	// Explicitly build-tagged PostgreSQL live tests in controlconfig are allowed.
	if under(relFile, "extensions/system/controlconfig") && strings.HasPrefix(string(src), "//go:build postgres") {
		return nil
	}
	return []string{relFile + ": vendor-branded test filename is forbidden in engine-neutral layers"}
}

func staleMongoContextViolations(relFile string, src []byte) []string {
	text := string(src)
	var issues []string
	for _, forbidden := range []string{
		"system/docstore",
		"system/sqlstore",
		"BSON 字段",
		"变更 BSON/",
		"依赖副本集",
		"（需副本集）",
		"MongoDB replica-set",
		"MongoDB query costs",
		"-with-mongo",
		"无测试 MongoDB 副本集而未跑 L3",
	} {
		if strings.Contains(text, forbidden) {
			issues = append(issues, relFile+": contains stale Mongo-centric cognitive bias token "+strconv.Quote(forbidden))
		}
	}
	return issues
}

// Guard 1: Ban dead/unreferenced packages under tests/support/* and tests/compat/testsupport*.
func TestZeroOrphanTestSupportPackages(t *testing.T) {
	// Negative control.
	if bad := orphanSupportPackages([]string{"tests/support/deadhelper"}, map[string]int{}); len(bad) != 1 {
		t.Fatalf("negative control failed: expected 1 orphan support package, got %v", bad)
	}

	root := projectRoot(t)
	var supportPkgs []string
	for _, base := range []string{"tests/support", "tests/compat"} {
		entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(base)))
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			if base == "tests/compat" && !strings.HasPrefix(entry.Name(), "testsupport") {
				continue
			}
			rel := path.Join(base, entry.Name())
			supportPkgs = append(supportPkgs, rel)
		}
	}

	externalImporters := map[string]int{}
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".cache" || name == "dist" || name == "node_modules" || name == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		pkgDir := path.Dir(rel)
		f, parseErr := parser.ParseFile(fset, p, nil, parser.ImportsOnly)
		if parseErr != nil {
			return nil
		}
		for _, imp := range f.Imports {
			unq, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				continue
			}
			local, ok := strings.CutPrefix(unq, product+"/")
			if !ok {
				continue
			}
			if slices.Contains(supportPkgs, local) && !under(pkgDir, local) {
				externalImporters[local]++
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, issue := range orphanSupportPackages(supportPkgs, externalImporters) {
		t.Error(issue)
	}
}

// Guard 2: Ban orphaned testdata subdirectories under tests/{arch,archcold,compat}/testdata/*.
func TestZeroOrphanTestdataDirectories(t *testing.T) {
	// Negative control.
	if bad := orphanTestdataDirs([]string{"tests/arch/testdata/dead-rollback"}, "tests/arch/testdata/violations"); len(bad) != 1 {
		t.Fatalf("negative control failed: expected 1 orphan testdata dir, got %v", bad)
	}

	root := projectRoot(t)
	var dirs []string
	for _, parent := range []string{"tests/arch/testdata", "tests/archcold/testdata", "tests/compat/testdata"} {
		entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(parent)))
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if entry.IsDir() {
				dirs = append(dirs, path.Join(parent, entry.Name()))
			}
		}
	}

	var corpus strings.Builder
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if name == "testdata" || name == ".cache" || name == "dist" || name == "node_modules" || name == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		corpus.Write(raw)
		corpus.WriteByte('\n')
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, issue := range orphanTestdataDirs(dirs, corpus.String()) {
		t.Error(issue)
	}
}

// Guard 3: Enforce Tier 1 tests/arch static purity and Tier 2 tests/archcold O(1) budget.
func TestArchGuardPurityAndColdBudget(t *testing.T) {
	// Negative controls.
	negStatic := archStaticPurityViolations("tests/arch/foo_replacement_test.go", []byte(`package arch_test
func TestX(t *testing.T) { if testing.Short() { t.Skip() }; testcheckout.Copy("a","b"); exec.Command("go", "build") }`))
	if len(negStatic) != 4 {
		t.Fatalf("negative control failed: expected 4 static purity violations, got %v", negStatic)
	}
	negCold := archColdBudgetViolations(
		[]string{"T1", "T2", "T3", "T4", "T5", "T6", "T7"},
		"tests/archcold/bad_test.go",
		[]string{product + "/tests/support/mongotest"},
		[]byte(`package archcold_test
func TestBad(t *testing.T) { if testing.Short() {}; f.startCold() }`),
	)
	if len(negCold) != 4 {
		t.Fatalf("negative control failed: expected 4 cold budget violations, got %v", negCold)
	}

	root := projectRoot(t)
	archEntries, err := os.ReadDir(filepath.Join(root, "tests/arch"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range archEntries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, "tests/arch", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for _, issue := range archStaticPurityViolations("tests/arch/"+e.Name(), raw) {
			t.Error(issue)
		}
	}

	coldEntries, err := os.ReadDir(filepath.Join(root, "tests/archcold"))
	if err != nil {
		t.Fatal(err)
	}
	var coldTests []string
	fset := token.NewFileSet()
	for _, e := range coldEntries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		full := filepath.Join(root, "tests/archcold", e.Name())
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(fset, full, raw, 0)
		if err != nil {
			t.Fatal(err)
		}
		var fileImports []string
		for _, imp := range f.Imports {
			if unq, err := strconv.Unquote(imp.Path.Value); err == nil {
				fileImports = append(fileImports, unq)
			}
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if ok && fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "Test") && fn.Name.Name != "TestMain" {
				coldTests = append(coldTests, fn.Name.Name)
			}
		}
		for _, issue := range archColdBudgetViolations(nil, "tests/archcold/"+e.Name(), fileImports, raw) {
			t.Error(issue)
		}
	}
	for _, issue := range archColdBudgetViolations(coldTests, "tests/archcold", nil, nil) {
		t.Error(issue)
	}
}

// Guard 4: Enforce zero MongoDB driver/mongotest imports in default build closures and core gates.
func TestDefaultBuildZeroExternalDBCoupling(t *testing.T) {
	// Negative controls.
	if leaks := defaultBuildMongoLeaks([]string{"context", "go.mongodb.org/mongo-driver/v2/bson", product + "/tests/support/mongotest"}); len(leaks) != 2 {
		t.Fatalf("negative control failed: expected 2 mongo leaks, got %v", leaks)
	}
	if bad := coreGateMongoHardcodeViolations("tools/testgate/main.go", []byte(`set DOKIDOKI_TEST_MONGODB_URI before verifying the product`)); len(bad) != 1 {
		t.Fatalf("negative control failed: expected 1 gate hardcode, got %v", bad)
	}

	root := projectRoot(t)
	zeroTransitiveTargets := []string{
		product + "/kernel/...",
		product + "/contracts/...",
		"./extensions/system/...",
		"./extensions/platform/...",
		"./extensions/domains/...",
		"./cmd/server-lite",
		"./tests/archcold/...",
		"./tests/compat/fixtures",
		"./tests/support/datastoretest",
	}
	out := goOutput(t, root, append([]string{"list", "-mod=readonly", "-deps", "-test", "-f", "{{.ImportPath}}"}, zeroTransitiveTargets...)...)
	for _, leak := range defaultBuildMongoLeaks(strings.Fields(string(out))) {
		t.Errorf("default engine-neutral transitive closure unexpectedly links MongoDB package: %s", leak)
	}

	// Default-build test suites and command/tool entrypoints must never directly import mongo-driver or mongotest.
	directTargets := []string{
		"./tests/arch/...",
		"./tests/archcold/...",
		"./tests/compat/...",
		"./cmd/...",
		"./tools/...",
	}
	directOut := goOutput(t, root, append([]string{"list", "-mod=readonly", "-f", `{{join .Imports "\n"}}{{"\n"}}{{join .TestImports "\n"}}{{"\n"}}{{join .XTestImports "\n"}}`}, directTargets...)...)
	for _, leak := range defaultBuildMongoLeaks(strings.Fields(string(directOut))) {
		t.Errorf("default build directly imports MongoDB package (must use //go:build mongodb): %s", leak)
	}

	for _, toolDir := range []string{"tools/testgate", "tools/devgo", "tools/internal/spigraph"} {
		entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(toolDir)))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(toolDir), e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			for _, issue := range coreGateMongoHardcodeViolations(path.Join(toolDir, e.Name()), raw) {
				t.Error(issue)
			}
		}
	}
}

// Guard 5: Forbid vendor-branded test filenames inside engine-neutral layers.
func TestNoVendorBrandedTestFilenamesInNeutralLayers(t *testing.T) {
	// Negative control.
	if bad := vendorBrandedTestFileViolations("extensions/domains/identity/accounts/internal/store/wave1_mongo_test.go", []byte("package store")); len(bad) != 1 {
		t.Fatalf("negative control failed: expected 1 branded test filename violation, got %v", bad)
	}

	root := projectRoot(t)
	for _, layer := range []string{"extensions/domains", "extensions/platform", "extensions/system"} {
		err := filepath.WalkDir(filepath.Join(root, filepath.FromSlash(layer)), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), "_test.go") {
				return err
			}
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			raw, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			for _, issue := range vendorBrandedTestFileViolations(filepath.ToSlash(rel), raw) {
				t.Error(issue)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// Guard 6: Keep Agent templates, skills, and developer guides free of Mongo-centric cognitive bias.
func TestDocsAndAgentContextNeutrality(t *testing.T) {
	// Negative control.
	if bad := staleMongoContextViolations(".agents/templates/AGENTS.md", []byte("L3 收官终验（需副本集）与 BSON 字段")); len(bad) != 2 {
		t.Fatalf("negative control failed: expected 2 stale bias tokens, got %v", bad)
	}

	repoRoot := filepath.Dir(projectRoot(t))
	var scanFiles []string
	for _, fixed := range []string{
		".agents/templates/AGENTS.md",
	} {
		scanFiles = append(scanFiles, filepath.Join(repoRoot, filepath.FromSlash(fixed)))
	}
	for _, walkRoot := range []string{".agents/skills", "backend/docs/guides"} {
		err := filepath.WalkDir(filepath.Join(repoRoot, filepath.FromSlash(walkRoot)), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".md") {
				return err
			}
			scanFiles = append(scanFiles, p)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, full := range scanFiles {
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		rel, err := filepath.Rel(repoRoot, full)
		if err != nil {
			t.Fatal(err)
		}
		for _, issue := range staleMongoContextViolations(filepath.ToSlash(rel), raw) {
			t.Error(issue)
		}
	}
}
