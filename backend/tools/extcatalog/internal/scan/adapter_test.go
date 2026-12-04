package scan

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestAdapterManifestOwnsItsRegistrationPackage(t *testing.T) {
	root := t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		file := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const parent = "extensions/domains/library/folders"
	const child = parent + "/adapters/sqlite"
	spec := func(id string, format int) string {
		return fmt.Sprintf(`{"format":%d,"id":"%s","version":"1.0.0","spi":{"major":1,"minMinor":0,"maxMinor":0},"units":[{"id":"%s.read","register":"Read"}]}`, format, id, id)
	}
	write("go.mod", "module example.org/demo\n")
	write("extensions/catalog/site/profile.json", `{"format":1,"id":"site","selected":["domains.folders.adapter.sqlite.read"]}`)
	write(parent+"/extension.json", spec("domains.folders", 2))
	write(parent+"/extension.go", "package folders\nfunc Read()error{return nil}\n")
	write(child+"/extension.json", spec("domains.folders.adapter.sqlite", 2))
	write(child+"/extension.go", "package sqlite\nfunc Read()error{return nil}\n")
	for _, reverse := range []bool{false, true} {
		in, err := Discover(root, "extensions", "site", Platforms{}, reverse)
		if err != nil {
			t.Fatal(err)
		}
		idx := slices.IndexFunc(in.Leaves, func(l Leaf) bool { return l.Manifest.ID == "domains.folders.adapter.sqlite" })
		if len(in.Leaves) != 2 || idx < 0 {
			t.Fatalf("missing adapter: %+v", in.Leaves)
		}
		l := in.Leaves[idx]
		if l.Import != "example.org/demo/"+child || len(l.Sources) != 1 || l.Sources[0].Functions["Read"].Location != child+"/extension.go:2" {
			t.Fatalf("registration uses wrong source: %+v", l)
		}
	}
	for _, bad := range []string{spec("domains.other.adapter.sqlite", 2), spec("domains.folders.adapter.sqlite", 1)} {
		write(child+"/extension.json", bad)
		if _, err := Discover(root, "extensions", "site", Platforms{}, false); err == nil || !strings.Contains(err.Error(), "adapter must declare owner domains.folders.adapter.sqlite") {
			t.Fatalf("ambiguous adapter accepted: %v", err)
		}
	}
}
