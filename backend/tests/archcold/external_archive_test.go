package archcold_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

func TestExternalArchiveModule(t *testing.T) {
	root := projectRoot(t)
	snapshot := t.TempDir()
	for _, rel := range []string{"kernel", "contracts", "extensions/assemble"} {
		source := filepath.Join(root, rel)
		target := filepath.Join(snapshot, rel)
		if err := testcheckout.Copy(target, source); err != nil {
			t.Fatal(err)
		}
		all := func(string) bool { return true }
		if !reflect.DeepEqual(archiveInputHashes(t, source), archiveHashes(t, target, all)) {
			t.Fatalf("source changed while pinning %s", rel)
		}
	}
	tool := sharedExtcatalog(t, root)
	cache := sharedColdCache(t, root)
	fixture := filepath.Join(root, "tests/compat/testdata/archive")

	for _, name := range []string{"matrix1-delete-domains", "matrix2-delete-http", "matrix4-remove-provider", "matrix4-version", "matrix6-archive", "external-named-readers"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := testcheckout.Copy(dir, fixture); err != nil {
				t.Fatal(err)
			}
			sdk := t.TempDir()
			for _, rel := range []string{"contracts", "kernel"} {
				if err := testcheckout.Copy(filepath.Join(sdk, rel), filepath.Join(snapshot, rel)); err != nil {
					t.Fatal(err)
				}
			}
			standaloneModules(t, dir, sdk, "contracts", "kernel")
			f := &archiveFixture{
				t:      t,
				root:   root,
				sdk:    sdk,
				dir:    dir,
				binDir: t.TempDir(),
				tool:   tool,
				cache:  cache,
				data:   archiveAudit{Case: name, Selected: map[string][]string{}, Dependencies: map[string][]archivePackage{}},
			}
			all := func(string) bool { return true }
			f.data.Kernel = archiveHashes(t, filepath.Join(snapshot, "kernel"), all)
			f.data.Contracts = archiveHashes(t, filepath.Join(snapshot, "contracts"), all)
			f.command("install local assemble template", tool, []string{"template", "-root", dir}, 0)
			f.data.Adapter = archiveHashes(t, filepath.Join(dir, "extensions/assemble"), all)
			for k, v := range f.data.Adapter {
				orig, err := os.ReadFile(filepath.Join(snapshot, "extensions/assemble", k))
				if err != nil {
					t.Fatal(err)
				}
				sum := sha256.Sum256(orig)
				if hex.EncodeToString(sum[:]) != v {
					t.Fatalf("adapter mismatch %s", k)
				}
			}
			for _, p := range []string{"archive", "minimal", "serverfull"} {
				f.catalog("generate", p, 0)
				f.catalog("check", p, 0)
				var profile struct{ Selected []string }
				b, err := os.ReadFile(filepath.Join(dir, "extensions/catalog", p, "profile.json"))
				if err != nil {
					t.Fatal(err)
				}
				if err = json.Unmarshal(b, &profile); err != nil {
					t.Fatal(err)
				}
				f.data.Selected[p] = profile.Selected
			}
			f.data.SourceBefore = f.sources()
			f.data.CatalogBefore = f.catalogs()
			if name == "external-named-readers" {
				verifyExternalArchiveReaders(f)
				f.finish()
				return
			}
			if name == "matrix6-archive" {
				f.binary("archive")
				f.run("archive", true, 0)
				f.run("archive", false, 1)
				f.dependencies("archive", "system/http", "platform/memorycheck", "system/memory")
				f.finish()
				return
			}
			f.binary("serverfull")
			f.run("serverfull", true, 0)
			var diag []string
			var removed []string
			switch name {
			case "matrix1-delete-domains":
				f.remove("extensions/domains")
				diag = []string{"domains.digest", "serverfull"}
				removed = []string{"domains"}
			case "matrix2-delete-http":
				f.remove("extensions/system/http")
				diag = []string{"system.http", "serverfull"}
				removed = []string{"system/http"}
			case "matrix4-remove-provider":
				f.remove("extensions/system/files")
				diag = []string{"domains.digest", "archive.input@1", "system.files", "serverfull"}
				removed = []string{"system/files"}
			case "matrix4-version":
				file := filepath.Join(dir, "extensions/system/files/extension.json")
				b, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				var doc map[string]any
				if err = json.Unmarshal(b, &doc); err != nil {
					t.Fatal(err)
				}
				unit := doc["units"].([]any)[0].(map[string]any)
				unit["provides"].([]any)[0].(map[string]any)["version"] = "2.0.0"
				changed, err := json.MarshalIndent(doc, "", "  ")
				if err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(file, changed, 0644); err != nil {
					t.Fatal(err)
				}
				diag = []string{"domains.digest", "archive.input@1", "archive.input@2", "serverfull"}
				removed = []string{"system/files"}
			}
			for file := range f.data.CatalogBefore {
				f.remove("extensions/catalog/" + file)
			}
			f.catalog("generate", "minimal", 0)
			f.catalog("check", "minimal", 0)
			f.binary("minimal")
			f.run("minimal", true, 0)
			f.dependencies("minimal", append(removed, "domains", "system/http")...)
			f.catalog("generate", "serverfull", 0)
			diagnostic := f.catalog("check", "serverfull", 1)
			f.binary("serverfull")
			negative := f.run("serverfull", true, 2)
			for _, word := range diag {
				if !strings.Contains(diagnostic, word) || !strings.Contains(negative.Events[0].Detail, word) {
					t.Fatal("missing matching preflight diagnostic", word, diagnostic, negative)
				}
			}
			f.dependencies("serverfull", removed...)
			f.finish()
		})
	}
}
