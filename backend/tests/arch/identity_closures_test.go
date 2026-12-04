package arch_test

import (
	"path"
	"slices"
	"strings"
	"testing"
)

// Check test binaries as well as production packages. An HTTP test that needs
// a native seed belongs with the adapter or in the cross-release suite.
func TestIdentityPackagesHaveNoNativeStorageClosure(t *testing.T) {
	root := projectRoot(t)
	input := strings.Fields(string(goOutput(t, root, "list", "-mod=readonly", "-f", "{{.ImportPath}}", "./extensions/domains/identity/...")))
	var pure []string
	for _, pkg := range input {
		owner := leaf(strings.TrimPrefix(pkg, product+"/"))
		rel := strings.TrimPrefix(pkg, product+"/"+owner)
		if !under(strings.TrimPrefix(rel, "/"), "adapters") && !under(strings.TrimPrefix(rel, "/"), "internal/store/mongo") && !under(strings.TrimPrefix(rel, "/"), "internal/store/sqlite") {
			pure = append(pure, pkg)
		}
	}
	for _, name := range []string{"accounts", "profiles", "invitations", "rbac", "verification", "avatars"} {
		if !slices.Contains(pure, path.Join(product, "extensions/domains/identity", name)) {
			t.Fatal("missing business root", name)
		}
	}
	args := append([]string{"list", "-mod=readonly", "-deps", "-test", "-f", "{{.ImportPath}}"}, pure...)
	for _, p := range strings.Fields(string(goOutput(t, root, args...))) {
		switch {
		case under(p, "go.mongodb.org/mongo-driver"), under(p, "modernc.org/sqlite"), under(p, "database/sql"), under(p, product+"/extensions/system/mongo"), under(p, product+"/extensions/system/sqlite"), strings.Contains(p, "/internal/store/mongo"), strings.Contains(p, "/internal/store/sqlite"), adapterRegistration(strings.TrimPrefix(p, product+"/")):
			t.Errorf("identity core or its tests import %s", p)
		}
	}
	t.Logf("checked %d identity packages with their tests", len(pure))
}
