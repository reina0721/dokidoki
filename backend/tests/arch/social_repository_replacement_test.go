package arch_test

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

func TestSocialRepositoriesAfterNativeRemoval(t *testing.T) {
	f := platformCheckout(t, "six-social-repositories")
	const tag = "dokidoki_independent_store"
	const profile = "socialreplacement"
	owners := []string{"video/comments", "video/danmaku", "video/votes", "video/tags", "library/favorites", "community/feedgroups"}
	paths := []string{"./extensions/domains/video/comments", "./extensions/domains/video/danmaku", "./extensions/domains/video/votes", "./extensions/domains/video/tags", "./extensions/domains/library/favorites", "./extensions/domains/community/feedgroups", "./extensions/system/mongo"}
	native := string(f.command("default native closure", "go", append([]string{"list", "-mod=readonly", "-deps"}, paths...), 0))
	forbidden := []string{"go.mongodb.org/mongo-driver/", product + "/extensions/system/mongo"}
	for _, owner := range owners {
		dir := "extensions/domains/" + owner + "/internal/"
		if strings.HasPrefix(owner, "video/") {
			dir += "persistence"
		} else {
			dir += "store"
		}
		forbidden = append(forbidden, product+"/"+dir)
		f.remove(dir)
	}
	for _, item := range forbidden {
		if !strings.Contains(native, item) {
			t.Fatal("missing positive default dependency control", item)
		}
	}
	// This release uses an ordinary persistence binding. Remove it along with its
	// separately registered preparation and maintenance hooks in the isolated checkout.
	for _, file := range []string{"persistence.go", "setup.go", "index_maintenance.go"} {
		f.remove("extensions/domains/library/favorites/" + file)
	}
	f.remove("extensions/system/mongo")
	if err := testcheckout.Copy(f.dir, filepath.Join(f.root, "tests/arch/testdata/social-repositories")); err != nil {
		t.Fatal(err)
	}
	selected := []string{"system.config.source", "system.telemetry.logger", "system.http.accept", "platform.webpolicy.json", "platform.sessionguard.cookies", "platform.patterncheck.classify", "platform.validation.dto", "platform.socialfixture.providers"}
	for _, owner := range owners {
		selected = append(selected, "domains."+filepath.Base(owner)+".http")
	}
	missing := slices.DeleteFunc(slices.Clone(selected), func(unit string) bool { return unit == "platform.socialfixture.providers" })
	writeRemovalProfile(f, profile, missing)
	f.command("generate rejected target", f.tool, []string{"generate", "-root", f.dir, "-profile", profile, "-tags", tag}, 0)
	f.command("check missing replacement", f.tool, []string{"check", "-root", f.dir, "-profile", profile, "-tags", tag}, 1)
	f.command("missing stores fail before configuration or I/O", "go", []string{"test", "-mod=readonly", "-tags", tag, "-count=1", "-run", "^TestMissingStoresRunNoFactories$", "./tests/socialreplacement"}, 0)
	writeRemovalProfile(f, profile, selected)
	for _, mode := range []string{"generate", "check"} {
		f.command(mode+" independent profile", f.tool, []string{mode, "-root", f.dir, "-profile", profile, "-tags", tag}, 0)
	}
	deps := string(f.command("replacement command closure", "go", []string{"list", "-mod=readonly", "-deps", "-test", "-tags", tag, "./tests/socialreplacement"}, 0))
	f.startCold()
	exe := filepath.Join(f.binDir, exeName("socialreplacement.test"))
	f.command("cold build selected HTTP product", "go", []string{"test", "-c", "-mod=readonly", "-p=3", "-tags", tag, "-o", exe, "./tests/socialreplacement"}, 0)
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
