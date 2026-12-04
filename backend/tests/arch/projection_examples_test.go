package arch_test

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectionCollectionOwnershipExamples(t *testing.T) {
	const profiles = "extensions/domains/identity/profiles"
	const feed = "extensions/domains/community/feed"
	collections := map[string]ownershipUse{}
	for _, c := range []struct {
		owner, file string
		accepted    bool
	}{
		{profiles + "/adapters/mongo", "read.go", true},
		{profiles + "/adapters/mongo", "write.go", true},
		// A read-only consumer, including one with a solitary native
		// dependency and no other units, cannot claim the physical collection.
		{feed, "lookup.go", false},
		{feed + "/adapters/mongo", "lookup.go", false},
		{feed + "/adapters/mongo", "write.go", false},
	} {
		file := filepath.ToSlash(filepath.Join(c.owner, c.file))
		problem := claimPhysicalCollection(collections, "user-infos", c.owner, file)
		if (problem == "") != c.accepted || !c.accepted && !strings.Contains(problem, profiles+"/adapters/mongo/write.go") {
			t.Fatalf("direct collection access from %s: %q", file, problem)
		}
	}
}
