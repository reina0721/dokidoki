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
	checkNeutralOwners(t, "identity", "accounts", "profiles", "invitations", "rbac", "verification", "avatars")
}

func TestCommunityPackagesHaveNoNativeStorageClosure(t *testing.T) {
	checkNeutralOwners(t, "community", "blocking", "relationships", "feedgroups", "feed")
}
func TestLibraryPackagesHaveNoNativeStorageClosure(t *testing.T) {
	checkNeutralOwners(t, "library", "assets", "history", "favorites")
}
func TestInteractionPackagesHaveNoNativeStorageClosure(t *testing.T) {
	checkNeutralOwners(t, "video", "comments", "danmaku", "votes", "tags")
}
func TestVideoPackagesHaveNoNativeStorageClosure(t *testing.T) {
	checkNeutralOwners(t, "video", "videos")
}

func checkNeutralOwners(t *testing.T, group string, owners ...string) {
	t.Helper()
	root := projectRoot(t)
	prefix := path.Join("extensions/domains", group)
	input := strings.Fields(string(goOutput(t, root, "list", "-mod=readonly", "-f", "{{.ImportPath}}", "./"+prefix+"/...")))
	var pure []string
	for _, pkg := range input {
		owner := leaf(strings.TrimPrefix(pkg, product+"/"))
		if !slices.Contains(owners, path.Base(owner)) {
			continue
		}
		rel := strings.TrimPrefix(pkg, product+"/"+owner)
		if !under(strings.TrimPrefix(rel, "/"), "adapters") && !under(strings.TrimPrefix(rel, "/"), "internal/store/mongo") && !under(strings.TrimPrefix(rel, "/"), "internal/store/sqlite") {
			pure = append(pure, pkg)
		}
	}
	for _, name := range owners {
		if !slices.Contains(pure, path.Join(product, prefix, name)) {
			t.Fatal("missing business root", name)
		}
	}
	args := append([]string{"list", "-mod=readonly", "-deps", "-test", "-f", "{{.ImportPath}}"}, pure...)
	for _, p := range strings.Fields(string(goOutput(t, root, args...))) {
		switch {
		case under(p, "go.mongodb.org/mongo-driver"), under(p, "modernc.org/sqlite"), under(p, "database/sql"), under(p, product+"/extensions/system/mongo"), under(p, product+"/extensions/system/sqlite"), strings.Contains(p, "/internal/store/mongo"), strings.Contains(p, "/internal/store/sqlite"), adapterRegistration(strings.TrimPrefix(p, product+"/")):
			t.Errorf("%s core or its tests import %s", group, p)
		}
	}
	t.Logf("checked %d %s packages with their tests", len(pure), group)
}
