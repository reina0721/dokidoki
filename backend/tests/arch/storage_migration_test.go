package arch_test

import (
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/tools/edition/selection"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
)

// At the final boundary there are no historical symbol or test-fixture exemptions.
// Only reviewed, deployable workload and operation selections authorize bindings.
func TestStorageMigrationInventory(t *testing.T) {
	root := projectRoot(t)
	check := func(kind, file, symbol string) { t.Errorf("%s: forbidden %s %s", file, kind, symbol) }
	inventory := readGateInventory(t, root)
	selected := map[string]bool{}
	for _, profile := range inventory.profiles {
		for _, id := range profile.Selected {
			selected[id] = true
		}
	}
	// Production editions and supported provider switches contribute actual selections.
	paths, err := filepath.Glob(filepath.Join(root, "extensions/catalog/*/relational.profile.json"))
	if err != nil || len(paths) != 5 {
		t.Fatalf("incomplete relational release: %v", err)
	}
	for _, file := range paths {
		var p spi.Profile
		if err := manifestfile.Read(file, &p); err != nil {
			t.Fatal(err)
		}
		for _, id := range p.Selected {
			selected[id] = true
		}
	}
	replacements, err := selection.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	for name, r := range replacements {
		var p spi.Profile
		if err := manifestfile.Read(filepath.Join(root, "extensions/catalog/serverfull/profile.json"), &p); err != nil {
			t.Fatal(err)
		}
		if changed, err := r.Apply(&p); err != nil || !changed {
			t.Fatalf("%s replacement never selected: %v", name, err)
		}
		for _, id := range p.Selected {
			selected[id] = true
		}
	}
	for _, edition := range []string{"mongo", "sqlite"} {
		file, err := selection.OperationProfile(root, edition, "verify-upload")
		if err != nil {
			t.Fatal(err)
		}
		var p spi.Profile
		if err = manifestfile.Read(file, &p); err != nil {
			t.Fatal(err)
		}
		for _, id := range p.Selected {
			selected[id] = true
		}
	}
	rootBindings := map[string]map[string]bool{}
	for _, u := range inventory.declarations() {
		if rootBindings[u.owner] == nil {
			rootBindings[u.owner] = map[string]bool{}
		}
		if !selected[u.ID] {
			t.Errorf("%s: unit %s has no deployed selection", u.file, u.ID)
		} else {
			rootBindings[u.owner][u.Register] = true
		}
		edge := func(role, key string) {
			engine, _, _ := strings.Cut(key, ".")
			if (engine == "mongo" || engine == "sqlite") && u.owner != "extensions/system/"+engine && !(adapterRegistration(u.owner) && path.Base(u.owner) == engine) {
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

	platforms := map[string]bool{"unix": true, "gc": true, "gccgo": true, "cgo": true, "race": true}
	for record := range strings.FieldsSeq(string(goOutput(t, root, "tool", "dist", "list"))) {
		os, arch, _ := strings.Cut(record, "/")
		platforms[os], platforms[arch] = true, true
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
					if constraint.IsGoBuild(c.Text) || constraint.IsPlusBuild(c.Text) {
						for _, tag := range unsupportedProductTags(t, c.Text, platforms) {
							check("build selection", file, tag)
						}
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
				pkg := product + "/" + path.Dir(file)
				if vendorSDK(name) && (!nativeAdapter(pkg) || !ownsNativeSource(pkg, name)) {
					check("native import", file, name)
				}
			}
			if bindings := rootBindings[path.Dir(file)]; bindings != nil {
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

func unsupportedProductTags(t *testing.T, line string, platforms map[string]bool) []string {
	t.Helper()
	expr, err := constraint.Parse(line)
	if err != nil {
		t.Fatal(err)
	}
	var bad []string
	expr.Eval(func(tag string) bool {
		if !platforms[tag] {
			version := strings.TrimPrefix(tag, "go1.")
			number, err := strconv.Atoi(version)
			if version == tag || err != nil || number < 1 {
				bad = append(bad, tag)
			}
		}
		return false
	})
	slices.Sort(bad)
	return slices.Compact(bad)
}

func TestBuildSelectionRejectsHiddenStorageAlternatives(t *testing.T) {
	platforms := map[string]bool{"linux": true, "unix": true, "amd64": true}
	for _, decl := range []string{"//go:build unix && (linux || !storage_replacement)", "// +build amd64,go1.24,!storage_replacement"} {
		if got := unsupportedProductTags(t, decl, platforms); !slices.Equal(got, []string{"storage_replacement"}) {
			t.Fatal(decl, got)
		}
	}
}
