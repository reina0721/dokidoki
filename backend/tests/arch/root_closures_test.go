package arch_test

import (
	"bytes"
	"encoding/json"
	"path"
	"slices"
	"strings"
	"testing"
)

// Check the compiled production roots and their own test binaries. A packaged
// outbound provider links its corresponding native SDK through its private
// implementation. Another provider, or any ordinary root, cannot import it.
func TestRootPackagesAndTestsOwnTheirDependencies(t *testing.T) {
	root := projectRoot(t)
	inventory := readGateInventory(t, root)
	owners := map[string]bool{}
	for _, u := range inventory.declarations() {
		if !adapterRegistration(u.owner) {
			owners[product+"/"+u.owner] = true
		}
	}
	var names []string
	for name := range owners {
		names = append(names, name)
	}
	slices.Sort(names)
	args := append([]string{"list", "-mod=readonly", "-deps", "-test", "-json=ImportPath,ForTest,Deps"}, names...)
	decoder := json.NewDecoder(bytes.NewReader(goOutput(t, root, args...)))
	seen := map[string]bool{}
	for decoder.More() {
		var p struct {
			ImportPath, ForTest string
			Deps                []string
		}
		if err := decoder.Decode(&p); err != nil {
			t.Fatal(err)
		}
		name := p.ForTest
		if name == "" {
			name = strings.TrimSuffix(p.ImportPath, ".test")
		}
		if !owners[name] {
			continue
		}
		if name == p.ImportPath {
			seen[name] = true
		}
		for _, dep := range p.Deps {
			actual, _, _ := strings.Cut(dep, " [")
			if issue := rootDependency(name, actual); issue != "" {
				t.Errorf("%s -> %s: %s", p.ImportPath, actual, issue)
			}
		}
	}
	if len(seen) != len(owners) {
		t.Fatalf("compiled %d of %d roots", len(seen), len(owners))
	}
}

func rootDependency(root, dep string) string {
	local := strings.TrimPrefix(root, product+"/")
	source := strings.TrimPrefix(dep, product+"/")
	owner := leaf(source)
	if strings.Contains(source, "/adapters/") || owner != "" && (under(source, owner+"/internal/store/sqlite") || under(source, owner+"/internal/store/mongo")) {
		return "ordinary root imported a storage adapter"
	}
	for _, engine := range []string{"mongo", "sqlite"} {
		host := "extensions/system/" + engine
		if under(source, host) && local != host {
			return "ordinary root imported an engine host"
		}
	}
	if !vendorSDK(dep) {
		return ""
	}
	native := ""
	switch {
	case under(dep, "go.mongodb.org/mongo-driver"):
		native = "extensions/system/mongo"
	case under(dep, "modernc.org/sqlite"), under(dep, "database/sql"):
		native = "extensions/system/sqlite"
	case under(dep, "github.com/aws/aws-sdk-go-v2"), under(dep, "github.com/aws/smithy-go"):
		native = "extensions/integrations/secretreader"
	case under(dep, "github.com/elastic/elastic-transport-go"):
		native = "extensions/integrations/videosearch"
	case dep == "net/smtp", under(dep, "github.com/wneessen/go-mail"):
		native = "extensions/integrations/maildelivery"
	}
	if native == local {
		return ""
	}
	return "unowned native dependency"
}

func TestRootDependencyRejectsNativeWitnesses(t *testing.T) {
	for _, tc := range []struct {
		owner, dep string
		allowed    bool
	}{
		{"extensions/domains/identity/accounts", "go.mongodb.org/mongo-driver/v2/bson", false},
		{"extensions/integrations/httpmail", "net/smtp", false},
		{"extensions/integrations/vaultreader", "github.com/aws/aws-sdk-go-v2/aws", false},
		{"extensions/integrations/secretreader", "github.com/aws/aws-sdk-go-v2/aws", true},
		{"extensions/integrations/secretreader", "go.mongodb.org/mongo-driver/v2/mongo", false},
		{"extensions/system/maintenance", path.Join(product, "extensions/system/sqlite"), false},
		{"extensions/domains/video/videos", path.Join(product, "extensions/domains/video/videos/internal/store/mongo/publication"), false},
		{"extensions/system/sqlite", "database/sql", true},
		{"extensions/domains/video/videos", "encoding/json", true},
	} {
		if got := rootDependency(product+"/"+tc.owner, tc.dep); (got == "") != tc.allowed {
			t.Errorf("%s -> %s: %q", tc.owner, tc.dep, got)
		}
	}
}
