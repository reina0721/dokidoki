package arch_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"testing"
)

func TestSQLiteContextCarriesOnlyItsPrivateTransaction(t *testing.T) {
	const pkg = product + "/extensions/system/sqlite/internal/pool"
	const source = `package pool
import ("context"; "database/sql")
type sqlTxKey struct{}
type otherKey struct{}
func bind(c context.Context, tx *sql.Tx) context.Context { return context.WithValue(c,sqlTxKey{},tx) }
func wrongKey(c context.Context, tx *sql.Tx) context.Context { return context.WithValue(c,otherKey{},tx) }
func service(c context.Context, db *sql.DB) context.Context { return context.WithValue(c,sqlTxKey{},db) }
func read(c context.Context) *sql.Tx {return c.Value(sqlTxKey{}).(*sql.Tx)}
func readService(c context.Context) *sql.DB {return c.Value(sqlTxKey{}).(*sql.DB)}
func untyped(c context.Context) any {return c.Value(sqlTxKey{})}
`
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "scope.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{}}
	cfg := types.Config{Importer: archiveImports(packages(t, projectRoot(t), "-export", "context", "database/sql"), files)}
	if _, err := cfg.Check(pkg, files, []*ast.File{file}, info); err != nil {
		t.Fatal(err)
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		permitted := false
		ast.PreorderStack(fn, nil, func(node ast.Node, stack []ast.Node) bool {
			if call, ok := node.(*ast.CallExpr); ok && len(stack) > 0 {
				parent := stack[len(stack)-1]
				if sqlTransactionContextCall(pkg, info, call, parent) != nil {
					permitted = true
				}
				if sqlTransactionContextCall(product+"/extensions/domains/identity/accounts", info, call, parent) != nil {
					t.Fatal("domain acquired a native session slot")
				}
			}
			return true
		})
		if allowed := fn.Name.Name == "bind" || fn.Name.Name == "read"; permitted != allowed {
			t.Errorf("%s permitted %v, want %v", fn.Name.Name, permitted, allowed)
		}
	}
}
