package arch_test

import (
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

func TestSocialRepositoriesAfterNativeRemoval(t *testing.T) {
	f := platformCheckout(t, "six-social-repositories")
	const profile = "socialreplacement"
	owners := []string{"video/comments", "video/danmaku", "video/votes", "video/tags", "library/favorites", "community/feedgroups"}
	paths := []string{"./extensions/domains/video/comments", "./extensions/domains/video/danmaku", "./extensions/domains/video/votes", "./extensions/domains/video/tags", "./extensions/domains/library/favorites", "./extensions/domains/community/feedgroups", "./extensions/system/datastore", "./extensions/integrations/datastore_mongo"}
	sources := map[string]map[string]string{}
	for _, owner := range owners {
		reader := readerShape{unit: filepath.Base(owner)}
		sources[owner] = reader.httpSources(t, f)
	}
	native := string(f.command("default native closure", "go", append([]string{"list", "-mod=readonly", "-deps"}, paths...), 0))
	forbidden := []string{"go.mongodb.org/mongo-driver/", product + "/extensions/system/datastore"}
	for _, owner := range owners {
		dir := "extensions/domains/" + owner + "/internal/store"
		forbidden = append(forbidden, product+"/"+dir)
		f.remove(dir)
	}
	for _, item := range forbidden {
		if !strings.Contains(native, item) {
			t.Fatal("missing positive default dependency control", item)
		}
	}
	// Remove each provider's ordinary registrations along with its private
	// implementation. The original HTTP registrations must still compile.
	for _, owner := range []struct {
		path  string
		files []string
	}{
		{"video/comments", []string{"store.go", "assets.go", "export.go", "index_maintenance.go", "repair_maintenance.go", "retention.go", "setup.go", "internal/maintenance"}},
		{"video/danmaku", []string{"store.go"}},
		{"video/votes", []string{"store.go", "index_maintenance.go", "setup.go", "internal/maintenance"}},
		{"video/tags", []string{"persistence.go", "index_maintenance.go", "setup.go", "internal/maintenance"}},
		{"library/favorites", []string{"persistence.go", "assets.go", "export.go", "setup.go", "index_maintenance.go", "internal/maintenance"}},
		{"community/feedgroups", []string{"persistence.go", "asset_uses.go"}},
	} {
		for _, file := range owner.files {
			f.remove("extensions/domains/" + owner.path + "/" + file)
		}
	}
	f.remove("extensions/system/datastore")
	f.remove("extensions/integrations/datastore_mongo")
	data := filepath.Join(f.root, "tests/arch/testdata/social-repositories")
	for _, sub := range []string{"extensions", "tests"} {
		if err := testcheckout.Copy(filepath.Join(f.dir, sub), filepath.Join(data, sub)); err != nil {
			t.Fatal(err)
		}
	}
	if err := testcheckout.Copy(filepath.Join(f.dir, "extensions/platform/readproof"), filepath.Join(f.root, "tests/arch/testdata/independent-reader/readproof")); err != nil {
		t.Fatal(err)
	}
	missing := []string{"system.config.source", "system.telemetry.logger", "system.http.accept", "platform.webpolicy.json", "platform.sessionguard", "platform.readproof", "platform.socialfixture.providers"}
	for _, owner := range owners {
		missing = append(missing, "domains."+filepath.Base(owner)+".http")
	}
	selected := slices.Clone(missing)
	for _, owner := range owners {
		reader := readerShape{unit: filepath.Base(owner), leaf: owner}
		selected = append(selected, reader.installSnapshot(t, f, filepath.Join(data, "providers")))
		if !maps.Equal(sources[owner], reader.httpSources(t, f)) {
			t.Fatalf("%s HTTP sources changed", owner)
		}
	}
	writeRemovalProfile(f, profile, missing)
	f.command("generate rejected target", f.tool, []string{"generate", "-root", f.dir, "-profile", profile}, 0)
	f.command("check missing replacement", f.tool, []string{"check", "-root", f.dir, "-profile", profile}, 1)
	f.command("missing stores fail before configuration or I/O", "go", []string{"test", "-mod=readonly", "-count=1", "-run", "^TestMissingStoresRunNoFactories$", "./tests/socialreplacement"}, 0)
	writeRemovalProfile(f, profile, selected)
	for _, mode := range []string{"generate", "check"} {
		f.command(mode+" independent profile", f.tool, []string{mode, "-root", f.dir, "-profile", profile}, 0)
	}
	deps := string(f.command("replacement command closure", "go", []string{"list", "-mod=readonly", "-deps", "-test", "./tests/socialreplacement"}, 0))
	f.startCold()
	exe := filepath.Join(f.binDir, exeName("socialreplacement.test"))
	f.command("cold build selected HTTP product", "go", []string{"test", "-c", "-mod=readonly", "-p=3", "-o", exe, "./tests/socialreplacement"}, 0)
	binary, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range forbidden {
		if strings.Contains(deps, item) || bytes.Contains(binary, []byte(item)) {
			t.Fatal("removed source remains in replacement closure", item)
		}
	}
	output := string(f.command("six loopback HTTP consumers", exe, []string{"-test.v", "-test.run", "^TestSixRegisteredRoutes$"}, 0))
	for _, owner := range owners {
		name := filepath.Base(owner)
		if !strings.Contains(output, "PASS: TestSixRegisteredRoutes/"+name) {
			t.Fatal("missing real request proof", owner, output)
		}
		t.Log("removed", owner, "native implementation; independent route passed")
	}
}
