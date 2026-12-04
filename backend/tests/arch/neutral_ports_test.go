package arch_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type portIssue struct{ Owner, File, Symbol, Rule, Evidence string }

func (v portIssue) String() string {
	return fmt.Sprintf("%s: owner=%s symbol=%s rule=%s dependency=%s; bind a neutral operation here and keep native details in the owning driver/adapter", v.File, v.Owner, v.Symbol, v.Rule, v.Evidence)
}

type portIssues map[portIssue]bool

func (s portIssues) add(owner, file, symbol, rule, detail string) {
	s[portIssue{owner, file, symbol, rule, detail}] = true
}

func vendorSDK(p string) bool {
	for _, prefix := range []string{"go.mongodb.org/mongo-driver", "database/sql", "modernc.org/sqlite", "github.com/jackc/pgx", "github.com/go-sql-driver/mysql", "github.com/aws/aws-sdk-go", "github.com/aws/aws-sdk-go-v2", "github.com/cloudflare/cloudflare-go", "github.com/elastic/elastic-transport-go", "github.com/elastic/go-elasticsearch", "github.com/wneessen/go-mail", "github.com/aws/smithy-go", "net/smtp"} {
		if under(p, prefix) {
			return true
		}
	}
	return false
}

// Follow local aliases, embedded interfaces, fields, signatures, tuples and generic
// arguments. Standard containers are transparent, while unrelated SDK internals
// do not become part of a public method merely through their implementation.
func nativeTypes(t types.Type) []string {
	seen := map[types.Type]bool{}
	native := map[string]bool{}
	var walk func(types.Type)
	walk = func(t types.Type) {
		if t == nil || seen[t] {
			return
		}
		seen[t] = true
		switch v := t.(type) {
		case *types.Alias:
			walk(types.Unalias(v))
		case *types.Named:
			obj := v.Obj()
			if pkg := obj.Pkg(); pkg != nil {
				if vendorSDK(pkg.Path()) {
					native[pkg.Path()+"."+obj.Name()] = true
					return
				}
				for arg := range v.TypeArgs().Types() {
					walk(arg)
				}
				if !under(pkg.Path(), product) {
					return
				}
			}
			walk(v.Underlying())
			for i := range v.NumMethods() {
				method := v.Method(i)
				if method.Exported() {
					walk(method.Type())
				}
			}
		case *types.Pointer:
			walk(v.Elem())
		case *types.Array:
			walk(v.Elem())
		case *types.Slice:
			walk(v.Elem())
		case *types.Chan:
			walk(v.Elem())
		case *types.Map:
			walk(v.Key())
			walk(v.Elem())
		case *types.Signature:
			walk(v.Params())
			walk(v.Results())
			for p := range v.TypeParams().TypeParams() {
				walk(p.Constraint())
			}
		case *types.Struct:
			for i := range v.NumFields() {
				walk(v.Field(i).Type())
			}
		case *types.Tuple:
			for i := range v.Len() {
				walk(v.At(i).Type())
			}
		case *types.Interface:
			for m := range v.Methods() {
				walk(m.Type())
			}
			for i := range v.NumEmbeddeds() {
				walk(v.EmbeddedType(i))
			}
		case *types.TypeParam:
			walk(v.Constraint())
		case *types.Union:
			for i := range v.Len() {
				walk(v.Term(i).Type())
			}
		}
	}
	walk(t)
	return slices.Sorted(maps.Keys(native))
}

func supplier(name string) string {
	s := strings.ToLower(name)
	if strings.HasPrefix(name, "AWS") || strings.HasPrefix(s, "aws.") || strings.HasPrefix(s, "aws-") {
		return "aws"
	}
	for _, token := range []string{"cfstream", "cfimages", "elasticvideo", "awssecrets", "cloudflare", "elasticsearch", "secretsmanager", "amazonaws", "mongoregex", "mongo_regex"} {
		if strings.Contains(s, token) {
			return token
		}
	}
	return ""
}

func mongoOperator(s string) bool {
	// Operators are syntax, not arbitrary dollar-prefixed user input or a currency.
	switch s {
	case "$lookup", "$match", "$unwind", "$group", "$project", "$set", "$unset", "$addFields", "$sort", "$limit", "$skip", "$facet", "$count", "$expr", "$in", "$nin", "$not", "$and", "$or", "$eq", "$ne", "$gt", "$gte", "$lt", "$lte", "$push", "$pull", "$inc", "$setOnInsert", "$exists", "$type", "$cond", "$ifNull", "$sum", "$map", "$filter", "$regex", "$regexMatch", "$literal", "$arrayElemAt", "$getField", "$replaceRoot", "$first", "$max", "$min":
		return true
	}
	return false
}

func sqlStatement(s string) bool {
	words := strings.Fields(strings.ToUpper(s))
	if len(words) < 3 {
		return false
	}
	switch words[0] {
	case "SELECT":
		return slices.Contains(words, "FROM")
	case "INSERT":
		return words[1] == "INTO"
	case "DELETE":
		return words[1] == "FROM"
	case "UPDATE":
		return slices.Contains(words, "SET")
	case "ALTER", "CREATE", "DROP":
		return words[1] == "TABLE" || words[1] == "INDEX"
	}
	return false
}
func stringConstant(info *types.Info, x ast.Expr) string {
	v := info.Types[x].Value
	if v == nil || v.Kind() != constant.String {
		return ""
	}
	return constant.StringVal(v)
}

// Only the backend's designated registration and private implementation packages
// own native storage syntax. Each external protocol has an exact private path.
func nativeAdapter(pkg string) bool {
	local := strings.TrimPrefix(pkg, product+"/")
	if adapterRegistration(local) {
		return path.Base(local) == "mongo" || path.Base(local) == "sqlite"
	}
	owner := leaf(local)
	if owner == "extensions/system/mongo" || owner == "extensions/system/sqlite" {
		return true
	}
	for _, e := range []string{"mongo", "sqlite"} {
		if owner != "" && under(local, owner+"/internal/store/"+e) {
			return true
		}
	}
	switch local {
	case "extensions/integrations/imageupload/internal/cloudflare", "extensions/integrations/videoupload/internal/cloudflare", "extensions/integrations/secretreader/internal/client", "extensions/integrations/videosearch/internal/index", "extensions/integrations/videosearch/internal/transport", "extensions/integrations/maildelivery/internal/client", "extensions/integrations/maildelivery/internal/delivery", "extensions/integrations/maildelivery/internal/message":
		return true
	}
	return false
}

// A native implementation may use only its own engine or vendor SDK.
func ownsNativeSource(pkg, dep string) bool {
	local := strings.TrimPrefix(pkg, product+"/")
	owner := leaf(local)
	if strings.HasPrefix(owner, "extensions/integrations/") {
		return rootDependency(product+"/"+owner, dep) == ""
	}
	for _, engine := range []string{"mongo", "sqlite"} {
		if owner == "extensions/system/"+engine || local == owner+"/adapters/"+engine || under(local, owner+"/internal/store/"+engine) {
			if engine == "mongo" {
				return under(dep, "go.mongodb.org/mongo-driver")
			}
			return under(dep, "database/sql") || under(dep, "modernc.org/sqlite")
		}
	}
	return false
}

func neutralScope(pkg string) (string, bool) {
	local := strings.TrimPrefix(pkg, product+"/")
	if under(local, "contracts") || under(local, "kernel") {
		return local, true
	}
	if owner := leaf(local); owner != "" {
		return owner, true
	}
	return "", false
}

func portSymbol(fn *types.Func) string {
	if receiver := fn.Signature().Recv(); receiver != nil {
		if n, ok := semanticType(receiver.Type()).(*types.Named); ok {
			return n.Obj().Name() + "." + fn.Name()
		}
	}
	return fn.Name()
}

func portDeclaration(issues portIssues, owner, pkg, file, symbol string, typ types.Type, node ast.Node, info *types.Info, flow operatorFlow, native bool) {
	for _, d := range nativeTypes(typ) {
		prefix := d[:strings.LastIndexByte(d, '.')]
		if !native || !ownsNativeSource(pkg, prefix) {
			issues.add(owner, file, symbol, "native signature", d)
		}
	}
	_, sub := domainOwner(pkg)
	integrationRoot := strings.HasPrefix(owner, "extensions/integrations/") && pkg == product+"/"+owner
	if pkg == product+"/contracts/infra/maintenance" {
		if s, ok := semanticType(typ).Underlying().(*types.Struct); ok {
			for i := range s.NumFields() {
				field := s.Field(i)
				switch field.Name() {
				case "Collection", "Sources", "Keys", "BSONType":
					issues.add(owner, file, symbol, "public storage layout", field.Name())
				}
			}
		}
	}
	if pkg == product+"/contracts/infra/naturalkey" && (symbol == "Provider" || symbol == "Resolve") {
		ast.Inspect(node, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == "StableDocumentID" {
				issues.add(owner, file, symbol, "driver-shaped identity", "StableDocumentID")
			}
			return true
		})
	}
	key := func(e ast.Expr) {
		if native {
			return
		}
		observe := func(s string) {
			if mongoOperator(s) {
				issues.add(owner, file, symbol, "query operator", s)
			}
		}
		for s := range flow.values(e) {
			observe(s)
		}
	}
	if (strings.HasPrefix(owner, "contracts/") || sub == "api" || integrationRoot) && !native {
		if branded := supplier(symbol); branded != "" {
			issues.add(owner, file, symbol, "vendor public symbol", branded)
		}
	}
	ast.Inspect(node, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.Ident:
			if obj := info.Uses[x]; obj != nil && obj.Pkg() != nil && vendorSDK(obj.Pkg().Path()) && (!native || !ownsNativeSource(pkg, obj.Pkg().Path())) {
				issues.add(owner, file, symbol, "native use", obj.Pkg().Path()+"."+obj.Name())
			}
		case *ast.KeyValueExpr:
			key(x.Key)
		case *ast.IndexExpr:
			key(x.Index)
		case *ast.BinaryExpr:
			if !native && x.Op == token.ADD && stringConstant(info, x.X) == "$" {
				issues.add(owner, file, symbol, "database field expression", "$ + field")
			}
		case *ast.BasicLit:
			if native || x.Kind != token.STRING {
				return true
			}
			v := stringConstant(info, x)
			if sqlStatement(v) {
				issues.add(owner, file, symbol, "SQL statement", strings.Fields(strings.ToUpper(v))[0])
			}
			// Exact historical dependency-policy aliases used by their selected
			// loaders. Other code and any new vendor-valued literal are rejected.
			if symbol == "Load" && (file == "extensions/integrations/imageupload/extension.go" && v == "DEPENDENCY_CFIMAGES_POLICY" || file == "extensions/integrations/videoupload/extension.go" && v == "DEPENDENCY_CFSTREAM_POLICY") || symbol == "LoadAccess" && file == "extensions/integrations/videosearch/extension.go" && v == "DEPENDENCY_ELASTICVIDEO_POLICY" {
				return true
			}
			tag := supplier(v)
			// The historic scraper protocol has a bounded, private vocabulary.
			if file == "extensions/system/observability/internal/metrics/compatibility.go" {
				if symbol == "v1DependencyLabels" && slices.Contains([]string{"cfimages", "cfstream", "elasticvideo", "awssecrets", "smtp"}, v) ||
					symbol == "Registry.previousSample" && v == "mongo_regex" {
					return true
				}
			}
			// Historical HTTP/BSON field tags and operator configuration are
			// retained by their actual adapter, never treated as capability keys.
			if tag != "" && !strings.Contains(v, `:"`) && len(v) < 80 {
				issues.add(owner, file, symbol, "vendor term", tag)
			}
		}
		return true
	})
}

func scanNeutralPorts(t *testing.T, root string, g gateInventory) portIssues {
	t.Helper()
	data := goOutput(t, root, "list", "-mod=readonly", "-export", "-deps", "-json=ImportPath,Dir,GoFiles,Export", "./extensions/...", product+"/contracts/...", product+"/kernel/...")
	decoder := json.NewDecoder(bytes.NewReader(data))
	var pkgs []listedPackage
	for decoder.More() {
		var p listedPackage
		if err := decoder.Decode(&p); err != nil {
			t.Fatal(err)
		}
		pkgs = append(pkgs, p)
	}
	files := token.NewFileSet()
	imp := archiveImports(pkgs, files)
	issues := portIssues{}
	for _, p := range pkgs {
		owner, ok := neutralScope(p.ImportPath)
		if !ok || !under(p.ImportPath, product) {
			continue
		}
		info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{}}
		var input []*ast.File
		for _, name := range p.GoFiles {
			f, err := parser.ParseFile(files, filepath.Join(p.Dir, name), nil, parser.ParseComments)
			if err != nil {
				t.Fatal(err)
			}
			input = append(input, f)
		}
		cfg := types.Config{Importer: imp}
		if _, err := cfg.Check(p.ImportPath, files, input, info); err != nil {
			t.Fatal(err)
		}
		flow := packageOperatorFlow(input, info)
		for _, f := range input {
			rel := path.Join(strings.TrimPrefix(p.ImportPath, product+"/"), filepath.Base(files.Position(f.Pos()).Filename))
			for _, d := range f.Decls {
				switch decl := d.(type) {
				case *ast.FuncDecl:
					fn := directCall(info, decl.Name)
					portDeclaration(issues, owner, p.ImportPath, rel, portSymbol(fn), fn.Type(), decl, info, flow, nativeAdapter(p.ImportPath))
				case *ast.GenDecl:
					if decl.Tok == token.IMPORT {
						continue
					}
					for _, sp := range decl.Specs {
						switch x := sp.(type) {
						case *ast.TypeSpec:
							obj := info.Defs[x.Name]
							portDeclaration(issues, owner, p.ImportPath, rel, x.Name.Name, obj.Type(), x.Type, info, flow, nativeAdapter(p.ImportPath))
						case *ast.ValueSpec:
							for _, id := range x.Names {
								if id.Name != "_" {
									portDeclaration(issues, owner, p.ImportPath, rel, id.Name, info.Defs[id].Type(), x, info, flow, nativeAdapter(p.ImportPath))
								}
							}
						}
					}
				}
			}
		}
	}
	return issues
}
