package arch_test

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func projectionString(expr ast.Expr) (string, bool) {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	v, err := strconv.Unquote(lit.Value)
	return v, err == nil
}

func TestPATScopeParity(t *testing.T) {
	root := filepath.Join(projectRoot(t), "extensions", "domains")
	routes, spec := map[string]string{}, map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || d.Name() != "openapi.yaml" && (!strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go")) {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if d.Name() == "openapi.yaml" {
			if !bytes.Contains(data, []byte("x-pat-scope")) {
				return nil
			}
			var doc struct {
				Paths map[string]map[string]yaml.Node
			}
			if err := yaml.Unmarshal(data, &doc); err != nil {
				return err
			}
			for endpoint, ops := range doc.Paths {
				for method, node := range ops {
					if node.Kind != yaml.MappingNode {
						continue
					}
					var op struct {
						Scope string `yaml:"x-pat-scope"`
					}
					if err := node.Decode(&op); err != nil {
						return err
					}
					if op.Scope != "" {
						spec[strings.ToUpper(method)+" "+endpoint] = op.Scope
					}
				}
			}
			return nil
		}
		if !bytes.Contains(data, []byte("PATScope")) {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, data, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			lit, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			fields := map[string]ast.Expr{}
			for _, e := range lit.Elts {
				if kv, ok := e.(*ast.KeyValueExpr); ok {
					if key, ok := kv.Key.(*ast.Ident); ok {
						fields[key.Name] = kv.Value
					}
				}
			}
			if fields["PATScope"] == nil {
				return true
			}
			scope, _ := projectionString(fields["PATScope"])
			endpoint, _ := projectionString(fields["Path"])
			m, ok := fields["Method"].(*ast.SelectorExpr)
			if !ok || endpoint == "" || scope == "" || strings.ContainsAny(scope, " *") || fields["Permission"] != nil || strings.HasPrefix(endpoint, "/api/v1/admin/") {
				t.Errorf("invalid personal access token policy in %s for %s", path, endpoint)
				return false
			}
			routes[strings.ToUpper(strings.TrimPrefix(m.Sel.Name, "Method"))+" "+endpoint] = scope
			return false
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(routes, spec) {
		for k, v := range routes {
			if spec[k] != v {
				t.Errorf("%s route scope %q, OpenAPI %q", k, v, spec[k])
			}
		}
		for k := range spec {
			if _, ok := routes[k]; !ok {
				t.Errorf("%s OpenAPI scope has no matching route", k)
			}
		}
	}
}
