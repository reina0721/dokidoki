package arch_test

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func resolveConstOrString(expr ast.Expr, consts map[string]string) (string, bool) {
	if s, ok := projectionString(expr); ok {
		return s, true
	}
	if id, ok := expr.(*ast.Ident); ok {
		v, exists := consts[id.Name]
		return v, exists
	}
	return "", false
}

func TestRBACSeedCatalogParity(t *testing.T) {
	root := projectRoot(t)
	seedPath := filepath.Join(root, "extensions", "domains", "identity", "rbac", "internal", "store", "seed_catalog.json")
	rawSeed, err := os.ReadFile(seedPath)
	if err != nil {
		t.Fatalf("read RBAC seed catalog: %v", err)
	}

	var catalog struct {
		Permissions []struct {
			Code        string `json:"code"`
			Category    string `json:"category"`
			Description string `json:"description"`
		} `json:"permissions"`
		Roles []struct {
			Name           string   `json:"name"`
			Category       string   `json:"category"`
			AllPermissions bool     `json:"allPermissions"`
			Permissions    []string `json:"permissions"`
		} `json:"roles"`
	}
	if err := json.Unmarshal(rawSeed, &catalog); err != nil {
		t.Fatalf("parse RBAC seed catalog: %v", err)
	}

	seededPerms := map[string]bool{}
	for _, p := range catalog.Permissions {
		code := strings.TrimSpace(p.Code)
		if code == "" {
			t.Errorf("seed_catalog.json contains empty permission code")
			continue
		}
		if seededPerms[code] {
			t.Errorf("seed_catalog.json contains duplicate permission code %q", code)
		}
		seededPerms[code] = true
	}

	hasSuperAdmin := false
	for _, r := range catalog.Roles {
		if r.Name == "super_admin" {
			hasSuperAdmin = true
			if r.Category != "system" || !r.AllPermissions {
				t.Errorf("seed_catalog.json super_admin role must have category=system and allPermissions=true")
			}
		}
		for _, p := range r.Permissions {
			if !seededPerms[p] {
				t.Errorf("seed_catalog.json role %q references unknown permission %q", r.Name, p)
			}
		}
	}
	if !hasSuperAdmin {
		t.Errorf("seed_catalog.json must declare system role super_admin")
	}

	// Collect package-scoped string constants and declared admin.* route permissions across extensions/.
	pkgFiles := map[string][]*ast.File{}
	pkgConsts := map[string]map[string]string{}
	extRoot := filepath.Join(root, "extensions")
	err = filepath.WalkDir(extRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !bytes.Contains(data, []byte("Permission")) && !bytes.Contains(data, []byte("admin.")) {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, data, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		dir := filepath.Dir(path)
		pkgFiles[dir] = append(pkgFiles[dir], file)
		if pkgConsts[dir] == nil {
			pkgConsts[dir] = map[string]string{}
		}
		for _, decl := range file.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || (gd.Tok != token.CONST && gd.Tok != token.VAR) {
				continue
			}
			for _, spec := range gd.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for i, name := range vs.Names {
					if i < len(vs.Values) {
						if val, ok := projectionString(vs.Values[i]); ok {
							pkgConsts[dir][name.Name] = val
						}
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	declaredPerms := map[string]bool{}
	for dir, files := range pkgFiles {
		consts := pkgConsts[dir]
		for _, file := range files {
			ast.Inspect(file, func(n ast.Node) bool {
				switch node := n.(type) {
				case *ast.CompositeLit:
					for _, elt := range node.Elts {
						kv, ok := elt.(*ast.KeyValueExpr)
						if !ok {
							continue
						}
						key, ok := kv.Key.(*ast.Ident)
						if !ok || key.Name != "Permission" {
							continue
						}
						if perm, ok := resolveConstOrString(kv.Value, consts); ok && strings.HasPrefix(perm, "admin.") {
							declaredPerms[perm] = true
						}
					}
				case *ast.CallExpr:
					sel, ok := node.Fun.(*ast.SelectorExpr)
					if !ok || len(node.Args) == 0 {
						return true
					}
					if sel.Sel.Name == "RequirePermission" || sel.Sel.Name == "RequirePermissionBearerOnly" {
						if perm, ok := resolveConstOrString(node.Args[0], consts); ok && strings.HasPrefix(perm, "admin.") {
							declaredPerms[perm] = true
						}
					} else if sel.Sel.Name == "AllowedPermission" && len(node.Args) >= 3 {
						if perm, ok := resolveConstOrString(node.Args[2], consts); ok && strings.HasPrefix(perm, "admin.") {
							declaredPerms[perm] = true
						}
					}
				}
				return true
			})
		}
	}

	if len(declaredPerms) < 50 {
		t.Fatalf("expected at least 50 declared admin.* route permissions, found %d", len(declaredPerms))
	}

	var missing []string
	for perm := range declaredPerms {
		if !seededPerms[perm] {
			missing = append(missing, perm)
		}
	}
	slices.Sort(missing)
	if len(missing) > 0 {
		t.Errorf("backend routes declare admin.* permissions missing from domains/identity/rbac/internal/store/seed_catalog.json: %v", missing)
	}

	var stale []string
	for perm := range seededPerms {
		if !declaredPerms[perm] {
			stale = append(stale, perm)
		}
	}
	slices.Sort(stale)
	if len(stale) > 0 {
		t.Errorf("domains/identity/rbac/internal/store/seed_catalog.json contains stale permissions not declared by any backend route: %v", stale)
	}
}
