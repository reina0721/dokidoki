package arch_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
)

// Both experiments use a private copy of the product and its generator. Only
// testdata is rewritten to point at the local module. Product files keep their bytes.
func platformCheckout(t *testing.T, scenario string) *archiveFixture {
	return productCheckout(t, scenario, false)
}

func productCheckout(t *testing.T, scenario string, withoutDomains bool) *archiveFixture {
	t.Helper()
	root, dir := projectRoot(t), t.TempDir()
	// The command's test closure imports the generated DTO fixture even in a
	// checkout without the HTTP owner. Keep that independent profile available
	// for the -deps -test query, alongside the code under test.
	parts := []string{"kernel", "contracts", "extensions", "cmd/server", "tools/extcatalog"}
	if !withoutDomains {
		parts = append(parts, "tests/compat", "tests/support")
	}
	for _, rel := range parts {
		tree := os.DirFS(filepath.Join(root, rel))
		if !withoutDomains {
			if err := os.CopyFS(filepath.Join(dir, rel), tree); err != nil {
				t.Fatal(err)
			}
			continue
		}
		err := fs.WalkDir(tree, ".", func(name string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() && (entry.Name() == "testdata" || rel == "extensions" && name == "domains") {
				return filepath.SkipDir
			}
			if entry.IsDir() || strings.HasSuffix(name, "_test.go") || emittedFixtureFile.MatchString(entry.Name()) {
				return nil
			}
			data, err := fs.ReadFile(tree, name)
			if err != nil {
				return err
			}
			writeRemovalFile(t, filepath.Join(dir, rel, filepath.FromSlash(name)), data)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, rel := range []string{"go.mod", "go.sum"} {
		b, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		if rel == "go.mod" {
			b = append(b, []byte("\nreplace "+product+"/kernel => ./kernel\nreplace "+product+"/contracts => ./contracts\n")...)
		}
		if err = os.WriteFile(filepath.Join(dir, rel), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	f := &archiveFixture{t: t, root: root, dir: dir, sdk: dir, binDir: t.TempDir(), data: archiveAudit{Case: scenario, Selected: map[string][]string{}, Dependencies: map[string][]archivePackage{}}}
	f.tool = filepath.Join(f.binDir, exeName("extcatalog"))
	f.command("build generator", "go", []string{"build", "-mod=readonly", "-o", f.tool, "./tools/extcatalog"}, 0)
	return f
}

func TestProductWithoutDomains(t *testing.T) {
	f := productCheckout(t, "matrix1-product-without-domains", true)
	stageArchiveTask(t, f.root, f.dir)
	for _, path := range []string{"extensions/domains", "tests/compat", ".env", "extensions/catalog/serverfull/catalog_gen.go", "extensions/catalog/minimal/catalog_gen.go"} {
		if _, err := os.Stat(filepath.Join(f.dir, path)); !os.IsNotExist(err) {
			t.Fatalf("unexpected checkout input %s: %v", path, err)
		}
	}
	f.data.SourceBefore = f.sources()
	f.startCold()
	f.catalog("generate", "minimal", 0)
	f.catalog("check", "minimal", 0)
	f.binary("minimal")
	f.observeListeners = true
	f.run("minimal", true, 0)
	f.platformDependencies("minimal", "extensions/domains", "extensions/system/http", "extensions/system/mongo", "extensions/catalog/serverfull")
	f.catalog("generate", "serverfull", 0)
	diagnostic := f.catalog("check", "serverfull", 1)
	server := f.binary("server")
	startup := string(f.command("full preflight without domains", server, nil, 1))
	for _, text := range []string{diagnostic, startup} {
		if !strings.Contains(text, "serverfull") || !strings.Contains(text, "domains.") {
			t.Fatal("incomplete missing domain diagnostic", text)
		}
	}
	f.data.SourceAfter = f.sources()
	f.data.CatalogAfter = f.catalogs()
	writeMatrixEvidence(t, f.data.Case, f.data)
}

func stageArchiveTask(t *testing.T, root, dir string) {
	t.Helper()
	fixture := filepath.Join(root, "tests/compat/testdata/archive")
	for _, rel := range []string{"extensions/system/memory", "extensions/platform/memorycheck", "extensions/platform/driver", "extensions/integrations/report", "trace", "runner", "cmd/minimal"} {
		err := filepath.WalkDir(filepath.Join(fixture, rel), func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			name, err := filepath.Rel(fixture, path)
			if err != nil {
				return err
			}
			target := filepath.Join(dir, name)
			if entry.IsDir() {
				return os.MkdirAll(target, 0755)
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			return os.WriteFile(target, bytes.ReplaceAll(b, []byte("example.test/independent"), []byte(product)), 0644)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	rel := "extensions/catalog/minimal/profile.json"
	b, err := os.ReadFile(filepath.Join(fixture, rel))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, rel), b, 0644); err != nil {
		t.Fatal(err)
	}
}

func (f *archiveFixture) platformDependencies(command string, forbidden ...string) {
	f.t.Helper()
	b := f.command("go list -deps -test "+command, "go", []string{"list", "-mod=readonly", "-deps", "-test", "-f", "{{.ImportPath}}", "./cmd/" + command}, 0)
	for _, name := range strings.Fields(string(b)) {
		f.data.Dependencies[command] = append(f.data.Dependencies[command], archivePackage{ImportPath: name})
		for _, bad := range forbidden {
			if under(name, product+"/"+bad) {
				f.t.Fatalf("%s imports removed owner %s", command, name)
			}
		}
	}
}

func writeMatrixEvidence(t *testing.T, name string, data any) {
	t.Helper()
	dir := os.Getenv("DOKI_P6_ARCH_EVIDENCE")
	if dir == "" {
		return
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(filepath.Join(projectRoot(t), ".cache", "architecture-evidence", "P6"), abs)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		t.Fatal("expected a run directory under backend/.cache/architecture-evidence/P6")
	}
	if err = os.MkdirAll(abs, 0755); err != nil {
		t.Fatal(err)
	}
	b, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(abs, name+".json")
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		t.Fatal(err)
	}
	_, err = out.Write(append(b, '\n'))
	if err != nil {
		out.Close()
		t.Fatal(err)
	}
	if err = out.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestPlatformRemoveNativeHTTP(t *testing.T) {
	f := platformCheckout(t, "matrix2-native-http")
	stageArchiveTask(t, f.root, f.dir)
	for _, profile := range []string{"minimal", "serverfull"} {
		b, err := os.ReadFile(filepath.Join(f.dir, "extensions/catalog", profile, "profile.json"))
		if err != nil {
			t.Fatal(err)
		}
		var p spi.Profile
		if err = json.Unmarshal(b, &p); err != nil {
			t.Fatal(err)
		}
		f.data.Selected[profile] = p.Selected
		f.catalog("generate", profile, 0)
		f.catalog("check", profile, 0)
	}
	httpSources := archiveHashes(t, filepath.Join(f.dir, "extensions/system/http"), func(string) bool { return true })
	if len(httpSources) < 2 || httpSources["extension.go"] == "" || !slices.Contains(f.data.Selected["serverfull"], "system.http.accept") {
		t.Fatal("expected native HTTP owner")
	}
	f.data.SourceBefore = f.sources()
	f.data.CatalogBefore = f.catalogs()
	f.remove("extensions/system/http")
	for file := range f.data.CatalogBefore {
		f.remove("extensions/catalog/" + file)
	}
	f.startCold()
	f.catalog("generate", "minimal", 0)
	f.catalog("check", "minimal", 0)
	f.binary("minimal")
	f.observeListeners = true
	task := f.run("minimal", true, 0)
	f.platformDependencies("minimal", "extensions/system/http", "extensions/platform/webpolicy", "extensions/system/mongo", "extensions/domains")
	var caps []string
	for _, rel := range []string{"system/memory", "platform/memorycheck", "platform/driver", "integrations/report"} {
		b, err := os.ReadFile(filepath.Join(f.dir, "extensions", rel, "extension.json"))
		if err != nil {
			t.Fatal(err)
		}
		var m spi.Manifest
		if err = json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		for _, u := range m.Units {
			if slices.Contains(f.data.Selected["minimal"], u.ID) {
				for _, c := range u.Provides {
					caps = append(caps, c.Name+"@1")
				}
			}
		}
	}
	slices.Sort(caps)
	f.catalog("generate", "serverfull", 0)
	strict := f.catalog("check", "serverfull", 1)
	site := f.binary("server")
	// The real site command executes its own preflight under an empty config.
	cmd := exec.CommandContext(t.Context(), site)
	cmd.Dir = f.dir
	cmd.Env = []string{"SystemRoot=" + os.Getenv("SystemRoot")}
	raw, err := cmd.CombinedOutput()
	exit, ok := err.(*exec.ExitError)
	if !ok || exit.ExitCode() != 1 || !strings.Contains(string(raw), "system.http.accept") || !strings.Contains(strict, "system.http.accept") {
		t.Fatalf("missing startup diagnostic: %v %s / %s", err, raw, strict)
	}
	f.data.Commands = append(f.data.Commands, archiveCommand{Step: "site startup without configuration", Exit: exit.ExitCode(), Diagnostic: strings.TrimSpace(string(raw))})
	f.platformDependencies("server", "extensions/system/http")
	f.data.SourceAfter = f.sources()
	f.data.CatalogAfter = f.catalogs()
	if len(f.data.SourceBefore)-len(f.data.SourceAfter) != len(httpSources) {
		t.Fatal("wrong number of physically removed files")
	}
	for rel, sum := range f.data.SourceAfter {
		if f.data.SourceBefore[rel] != sum {
			t.Fatal("changed consumer", rel)
		}
	}
	writeMatrixEvidence(t, f.data.Case, struct {
		Archive          archiveAudit
		Removed          map[string]string
		TaskCapabilities []string
		TaskInput        string
		TaskListeners    int
	}{f.data, httpSources, caps, "portable task", task.ObservedEffects["process-listeners"]})
}

func processListeners(t *testing.T, pid int) int {
	t.Helper()
	p := strconv.Itoa(pid)
	switch runtime.GOOS {
	case "windows":
		b, err := exec.CommandContext(t.Context(), "netstat", "-ano", "-p", "tcp").Output()
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, line := range strings.Split(string(b), "\n") {
			f := strings.Fields(line)
			if len(f) == 5 && strings.EqualFold(f[0], "TCP") && f[4] == p && (f[2] == "0.0.0.0:0" || f[2] == "[::]:0") {
				n++
			}
		}
		return n
	case "linux":
		base := filepath.Join("/proc", p)
		fd, err := os.ReadDir(filepath.Join(base, "fd"))
		if err != nil {
			t.Fatal(err)
		}
		owned := map[string]bool{}
		for _, e := range fd {
			to, err := os.Readlink(filepath.Join(base, "fd", e.Name()))
			if err == nil {
				owned[to] = true
			}
		}
		n := 0
		for _, proto := range []string{"tcp", "tcp6"} {
			b, err := os.ReadFile(filepath.Join(base, "net", proto))
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			s := bufio.NewScanner(bytes.NewReader(b))
			for s.Scan() {
				f := strings.Fields(s.Text())
				if len(f) > 9 && f[3] == "0A" && owned["socket:["+f[9]+"]"] {
					n++
				}
			}
			if err := s.Err(); err != nil {
				t.Fatal(err)
			}
		}
		return n
	default:
		b, err := exec.CommandContext(t.Context(), "lsof", "-nP", "-a", "-p", p, "-iTCP", "-sTCP:LISTEN").CombinedOutput()
		if e, ok := err.(*exec.ExitError); ok && e.ExitCode() == 1 && len(b) == 0 {
			return 0
		}
		if err != nil {
			t.Fatal(err)
		}
		return strings.Count(strings.TrimSpace(string(b)), "\n")
	}
}
