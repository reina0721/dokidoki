package arch_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
)

// This ledger is the batch 0 inventory. Match owners and symbols individually:
// retiring one legacy binding cannot buy an unrelated leaf a new native edge.
func TestStorageMigrationInventory(t *testing.T) {
	root := projectRoot(t)
	data, err := os.ReadFile("testdata/storage-migration.tsv")
	if err != nil {
		t.Fatal(err)
	}
	permitted := make(map[string]bool)
	seen := make(map[string]bool)
	for _, row := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if strings.HasPrefix(row, "#") {
			continue
		}
		batch, key, ok := strings.Cut(row, "\t")
		if !ok || !strings.Contains("12345678", batch) || len(batch) != 1 || seen[key] {
			t.Fatalf("invalid migration inventory entry %q", row)
		}
		seen[key] = true
		// Keep the frozen record for evidence, but revoke allowances for
		// completed owners. Reintroducing the exact old path must fail too.
		_, tail, ok := strings.Cut(key, "\t")
		file, _, valid := strings.Cut(tail, "\t")
		if !ok || !valid {
			t.Fatalf("invalid migration inventory path %q", row)
		}
		if batch != "2" && batch != "3" && batch != "4" && batch != "5" && !under(file, "extensions/domains/library/favorites") {
			permitted[key] = true
		}
	}
	check := func(kind, file, symbol string) {
		if !permitted[kind+"\t"+file+"\t"+symbol] {
			t.Errorf("%s: undeclared %s %s", file, kind, symbol)
		}
	}

	inventory := readGateInventory(t, root)
	selected := map[string]bool{}
	for _, profile := range inventory.profiles {
		for _, id := range profile.Selected {
			selected[id] = true
		}
	}
	// The other testdata directories contain executable witnesses and extension
	// manifests. Only the two edition directories contain release profiles.
	for _, engine := range []string{"mongo", "sqlite"} {
		editions, err := filepath.Glob(filepath.Join(root, "tests/editions/testdata", engine, "*.json"))
		if err != nil || len(editions) == 0 {
			t.Fatalf("%s release profiles unavailable: %v", engine, err)
		}
		for _, file := range editions {
			var p spi.Profile
			if err := manifestfile.Read(file, &p); err != nil {
				t.Fatal(err)
			}
			for _, id := range p.Selected {
				selected[id] = true
			}
		}
	}
	rootBindings := map[string]map[string]bool{}
	for _, u := range inventory.declarations() {
		if rootBindings[u.owner] == nil {
			rootBindings[u.owner] = map[string]bool{}
		}
		if selected[u.ID] {
			rootBindings[u.owner][u.Register] = true
		}
		edge := func(role, key string) {
			if strings.HasPrefix(key, "mongo.") && !(adapterRegistration(u.owner) && path.Base(u.owner) == "mongo") {
				check(role, u.file, u.ID+" "+key)
			}
		}
		for _, need := range u.Requires {
			edge("requires", need.Name)
		}
		for _, c := range u.Provides {
			edge("provides", c.Name)
		}
		for _, c := range u.Contributes {
			edge("contributes", c.Slot)
		}
		for _, c := range u.Accepts {
			edge("accepts", c.Slot)
		}
	}

	tree := os.DirFS(root)
	for _, dir := range []string{"cmd", "contracts", "extensions", "kernel"} {
		err := fs.WalkDir(tree, dir, func(file string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && d.Name() == "testdata" {
				return fs.SkipDir
			}
			if !strings.HasSuffix(file, ".go") || d.IsDir() {
				return nil
			}
			source, err := fs.ReadFile(tree, file)
			if err != nil {
				return err
			}
			f, err := parser.ParseFile(token.NewFileSet(), file, source, parser.ParseComments|parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			for _, cg := range f.Comments {
				if cg.Pos() > f.Package {
					break
				}
				for _, c := range cg.List {
					if strings.HasPrefix(c.Text, "//go:build") && strings.Contains(c.Text, independentStoreTag) {
						check("tag", file, strings.TrimSpace(strings.TrimPrefix(c.Text, "//go:build")))
					}
				}
			}
			if strings.HasSuffix(file, "_test.go") {
				return nil
			}
			for _, imp := range f.Imports {
				name, err := strconv.Unquote(imp.Path.Value)
				if err != nil {
					return err
				}
				owner := leaf(path.Dir(file))
				if under(name, "go.mongodb.org/mongo-driver") && !under(file, "extensions/system/mongo") &&
					!under(file, owner+"/adapters/mongo") && !under(file, owner+"/internal/store/mongo") {
					check("import", file, name)
				}
			}
			if bindings := rootBindings[path.Dir(file)]; bindings != nil && !adapterRegistration(path.Dir(file)) {
				for _, decl := range f.Decls {
					fn, ok := decl.(*ast.FuncDecl)
					if !ok || fn.Recv != nil {
						continue
					}
					name := fn.Name.Name
					if (strings.HasPrefix(name, "Bind") || strings.HasPrefix(name, "Register")) && !bindings[name] {
						check("unselected-root", file, name)
					}
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
