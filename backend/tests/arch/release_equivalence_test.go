package arch_test

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
)

func TestCompleteEditionContracts(t *testing.T) {
	root := projectRoot(t)
	var manifests []spi.Manifest
	for _, pattern := range registrationManifests {
		paths, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range paths {
			var m manifestfile.ExtensionFile
			if err = manifestfile.Read(p, &m); err != nil {
				t.Fatal(err)
			}
			manifests = append(manifests, m.Manifest)
		}
	}
	content, err := os.ReadFile(filepath.Join(root, "tests", "compat", "testdata", "wire", "anonymous.json"))
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]json.RawMessage
	if err = json.Unmarshal(content, &wire); err != nil || len(wire) != 111 {
		t.Fatal(len(wire), err)
	}
	for _, id := range []string{"serverfull", "datamaintain", "maildeliveryops", "videoindexops", "videoindexworker", "minimal"} {
		t.Run(id, func(t *testing.T) {
			var reference map[string]bool
			for _, name := range []string{"profile.json", "relational.profile.json"} {
				if id == "minimal" && name == "relational.profile.json" {
					continue
				}
				var p spi.Profile
				if err := manifestfile.Read(filepath.Join(root, "extensions", "catalog", id, name), &p); err != nil {
					t.Fatal(err)
				}
				if p.ID != id {
					t.Fatal(name, p.ID)
				}
				graph, err := assemble.Resolve(p, manifests)
				if err != nil {
					t.Fatal(err)
				}
				external := map[string]bool{}
				routes := map[string]bool{}
				for owner, u := range graph.Units {
					if name == "relational.profile.json" && strings.Contains(owner, ".mongo.") {
						t.Fatal(name, owner)
					}
					for _, c := range u.Contributes {
						if c.Slot == "transport.http.routes" || strings.HasPrefix(c.Slot, "maintenance.") {
							for _, key := range c.IDs {
								external[c.Slot+"/"+key] = true
								if c.Slot == "transport.http.routes" {
									routes[key] = true
								}
							}
						}
					}
				}
				if id == "serverfull" && !slices.Equal(slices.Sorted(maps.Keys(routes)), slices.Sorted(maps.Keys(wire))) {
					t.Fatal("route inventory differs from frozen wire", name)
				}
				if reference == nil {
					reference = external
				} else if !maps.Equal(reference, external) {
					t.Errorf("%s/%s public contributions differ; native-only %v, relational-only %v", id, name, missingKeys(reference, external), missingKeys(external, reference))
				}
				if id == "minimal" && len(graph.Units) != 0 {
					t.Fatal("minimal is not empty")
				}
			}
		})
	}
}
func missingKeys(a, b map[string]bool) []string {
	var difference []string
	for k := range a {
		if !b[k] {
			difference = append(difference, k)
		}
	}
	slices.Sort(difference)
	return difference
}
