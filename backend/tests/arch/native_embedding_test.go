package arch_test

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
)

const independentStoreTag = "dokidoki_independent_store"

func nativeEmbeddingFile(f *ast.File) bool {
	for _, group := range f.Comments {
		if group.Pos() > f.Package {
			break
		}
		for _, comment := range group.List {
			if !constraint.IsGoBuild(comment.Text) {
				continue
			}
			expr, err := constraint.Parse(comment.Text)
			return err == nil && expr.String() == "!"+independentStoreTag
		}
	}
	return false
}

// The public ABI checks assign a named function to its complete historical
// function type. References in arbitrary test bodies do not certify new native APIs.
func embeddedSignatures(t *testing.T, root string) map[string]map[string]bool {
	t.Helper()
	used := map[string]map[string]bool{}
	err := filepath.WalkDir(filepath.Join(root, "tests/compat/testdata"), func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(name, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			return err
		}
		imports := map[string]string{}
		for _, spec := range f.Imports {
			p, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			if !strings.HasPrefix(p, product+"/extensions/domains/") {
				continue
			}
			local := path.Base(p)
			if spec.Name != nil {
				local = spec.Name.Name
			}
			imports[local] = p
		}
		for _, d := range f.Decls {
			group, ok := d.(*ast.GenDecl)
			if !ok || group.Tok != token.VAR {
				continue
			}
			for _, item := range group.Specs {
				v := item.(*ast.ValueSpec)
				if _, ok := v.Type.(*ast.FuncType); !ok || len(v.Names) != 1 || v.Names[0].Name != "_" || len(v.Values) != 1 {
					continue
				}
				s, ok := v.Values[0].(*ast.SelectorExpr)
				if !ok {
					continue
				}
				q, ok := s.X.(*ast.Ident)
				if !ok || imports[q.Name] == "" {
					continue
				}
				p := imports[q.Name]
				if used[p] == nil {
					used[p] = map[string]bool{}
				}
				used[p][s.Sel.Name] = true
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return used
}

// Native registration inputs and externally exercised Go wrappers can retain
// the types needed to call them. Only type syntax is followed, never calls in
// bodies. An HTTP unit cannot acquire this status by adding a build tag.
func embeddingTypes(g gateInventory, pkg string, info *types.Info, files []*ast.File, actual, abi map[string]bool) map[string]bool {
	result := map[string]bool{}
	eligible := map[string]ast.Node{}
	routes := map[string]bool{}
	for _, u := range g.declarations() {
		if product+"/"+u.owner != pkg {
			continue
		}
		for _, slot := range u.Contributes {
			if slot.Slot == "transport.http.routes" {
				routes[u.Register] = true
			}
		}
	}
	for _, f := range files {
		if !nativeEmbeddingFile(f) {
			continue
		}
		for _, d := range f.Decls {
			switch x := d.(type) {
			case *ast.FuncDecl:
				if x.Recv != nil || routes[x.Name.Name] || !actual[x.Name.Name] && !abi[x.Name.Name] {
					continue
				}
				result[x.Name.Name] = true
				eligible[x.Name.Name] = x.Type
			case *ast.GenDecl:
				for _, s := range x.Specs {
					if typ, ok := s.(*ast.TypeSpec); ok {
						eligible[typ.Name.Name] = typ.Type
					}
				}
			}
		}
	}
	var visit func(string)
	seen := map[string]bool{}
	visit = func(name string) {
		if seen[name] || eligible[name] == nil {
			return
		}
		seen[name] = true
		ast.Inspect(eligible[name], func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			obj, ok := info.Uses[id].(*types.TypeName)
			if !ok || obj.Pkg() == nil || obj.Pkg().Path() != pkg || eligible[obj.Name()] == nil {
				return true
			}
			result[obj.Name()] = true
			visit(obj.Name())
			return true
		})
	}
	for name := range result {
		visit(name)
	}
	return result
}

func checkEmbeddingClosures(t *testing.T, root string, owners []string) {
	t.Helper()
	if len(owners) == 0 {
		return
	}
	slices.Sort(owners)
	args := append([]string{"list", "-mod=readonly", "-tags", independentStoreTag, "-json=ImportPath,Deps"}, owners...)
	decoder := json.NewDecoder(bytes.NewReader(goOutput(t, root, args...)))
	count := 0
	for decoder.More() {
		var p struct {
			ImportPath string
			Deps       []string
		}
		if err := decoder.Decode(&p); err != nil {
			t.Fatal(err)
		}
		for _, dep := range p.Deps {
			if vendorSDK(dep) {
				t.Errorf("independent store target for %s still links %s", p.ImportPath, dep)
			}
		}
		count++
	}
	if count != len(owners) {
		t.Fatalf("independent package closures %d, want %d", count, len(owners))
	}
}

func TestNativeEmbeddingKeepsOnlyTheHistoricalSignature(t *testing.T) {
	const owner = "extensions/domains/site/example"
	const pkg = product + "/" + owner
	fset := token.NewFileSet()
	source := `//go:build !dokidoki_independent_store

package example
import ("database/sql"; "go.mongodb.org/mongo-driver/v2/mongo")
type Connection = *mongo.Database
type OldPorts struct{ Conn Connection }
func Historical(p OldPorts){ _ = p.Conn.Name() }
func Unused(p OldPorts){}
func Route(p OldPorts){}
func SQL(p *sql.DB){}
`
	parse := func(name, contents string) *ast.File {
		f, err := parser.ParseFile(fset, name, contents, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	tagged := parse("embedding.go", source)
	plain := parse("plain.go", "package example\nfunc Ungated(p OldPorts){}\n")
	wrongTag := parse("wrong.go", "//go:build !dokidoki_independent_store || linux\n\npackage example\nfunc OtherTag(p OldPorts){}\n")
	files := []*ast.File{tagged, plain, wrongTag}
	raw := goOutput(t, projectRoot(t), "list", "-deps", "-export", "-json=ImportPath,Export", "database/sql", "go.mongodb.org/mongo-driver/v2/mongo")
	dec := json.NewDecoder(bytes.NewReader(raw))
	var archives []listedPackage
	for dec.More() {
		var p listedPackage
		if err := dec.Decode(&p); err != nil {
			t.Fatal(err)
		}
		archives = append(archives, p)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{}, Defs: map[*ast.Ident]types.Object{}}
	cfg := types.Config{Importer: archiveImports(archives, fset)}
	if _, err := cfg.Check(pkg, fset, files, info); err != nil {
		t.Fatal(err)
	}
	u := gateUnit{owner: owner, Declaration: spi.Declaration{ID: "domains.example.http", Register: "Route", Contributes: []spi.Contribution{{Slot: "transport.http.routes"}}}}
	g := gateInventory{units: map[string]gateUnit{u.ID: u}}
	abi := map[string]bool{"Historical": true, "SQL": true, "Route": true, "OtherTag": true, "Ungated": true}
	embedded := embeddingTypes(g, pkg, info, files, nil, abi)
	for _, name := range []string{"Historical", "OldPorts", "Connection", "SQL"} {
		if !embedded[name] {
			t.Errorf("lost old signature %s", name)
		}
	}
	for _, name := range []string{"Unused", "Route", "OtherTag", "Ungated"} {
		if embedded[name] {
			t.Errorf("unverified signature %s", name)
		}
	}
	issues := portIssues{}
	flow := packageOperatorFlow(files, info)
	for _, f := range files {
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			name := fn.Name.Name
			portDeclaration(issues, owner, pkg, "fixture", name, info.Defs[fn.Name].Type(), fn, info, flow, false, embedded[name])
		}
	}
	check := func(name, rule, detail string, want bool) {
		t.Helper()
		if issues[portIssue{owner, "fixture", name, rule, detail}] != want {
			t.Errorf("%s %s %s: want %v, issues %v", name, rule, detail, want, issues)
		}
	}
	const mongo = "go.mongodb.org/mongo-driver/v2/mongo."
	check("Historical", "native signature", mongo+"Database", false)
	check("Historical", "native use", mongo+"Name", true)
	check("SQL", "native signature", "database/sql.DB", true)
	for _, name := range []string{"Unused", "Route", "OtherTag", "Ungated"} {
		check(name, "native signature", mongo+"Database", true)
	}
}
