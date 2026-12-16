package archcold_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

const product = "github.com/reina0721/dokidoki/backend"

var emittedFixtureFile = regexp.MustCompile(`^catalog(_[0-9a-f]{16})?_gen\.go$`)

var (
	sharedOnce     sync.Once
	sharedRootDir  string
	sharedToolPath string
	sharedCacheDir string
	sharedInitErr  error
)

func TestMain(m *testing.M) {
	code := m.Run()
	if sharedRootDir != "" {
		_ = os.RemoveAll(sharedRootDir) // Best-effort cleanup of temp archcold workspace.
	}
	os.Exit(code)
}

func initSharedAssets(backendRoot string) error {
	sharedOnce.Do(func() {
		dir, err := os.MkdirTemp("", "dokidoki-archcold-*")
		if err != nil {
			sharedInitErr = err
			return
		}
		sharedRootDir = dir
		sharedCacheDir = filepath.Join(dir, "gocache")
		if err := os.MkdirAll(sharedCacheDir, 0755); err != nil {
			sharedInitErr = err
			return
		}
		toolPath := filepath.Join(dir, exeName("extcatalog"))
		cmd := exec.Command("go", "build", "-mod=readonly", "-o", toolPath, "./tools/extcatalog")
		cmd.Dir = backendRoot
		cmd.Env = testcheckout.BuildEnv()
		if out, err := cmd.CombinedOutput(); err != nil {
			sharedInitErr = fmt.Errorf("build shared extcatalog: %w\n%s", err, out)
			return
		}
		sharedToolPath = toolPath
	})
	return sharedInitErr
}

func sharedExtcatalog(t *testing.T, backendRoot string) string {
	t.Helper()
	if err := initSharedAssets(backendRoot); err != nil {
		t.Fatal(err)
	}
	return sharedToolPath
}

func sharedColdCache(t *testing.T, backendRoot string) string {
	t.Helper()
	if err := initSharedAssets(backendRoot); err != nil {
		t.Fatal(err)
	}
	return sharedCacheDir
}

func projectRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func exeName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func under(name, dir string) bool {
	return name == dir || strings.HasPrefix(name, dir+"/")
}

func inCatalogPackage(rel string) bool {
	return strings.HasPrefix(rel, "extensions/catalog/")
}

func retiredDependency(name string) bool {
	return under(name, "go.uber.org/fx") || under(name, "go.uber.org/dig") ||
		under(name, product+"/internal") || under(name, product+"/extensions/system/legacy") ||
		under(name, product+"/extensions/internal/deployment") ||
		under(name, product+"/extensions/internal/docconn") ||
		under(name, product+"/extensions/internal/sqlconn") ||
		under(name, product+"/extensions/system/docstore") ||
		under(name, product+"/extensions/system/sqlstore")
}

func goOutput(t *testing.T, root string, args ...string) []byte {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "go", args...)
	cmd.Dir = root
	cmd.Env = testcheckout.BuildEnv()
	output, err := cmd.Output()
	if err != nil {
		if failed, ok := err.(*exec.ExitError); ok {
			t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, failed.Stderr)
		}
		t.Fatalf("go %s: %v", strings.Join(args, " "), err)
	}
	return output
}

func isolatedCommand(t *testing.T, dir string, name string, args ...string) *exec.Cmd {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), name, args...)
	cmd.Dir = dir
	cmd.Env = testcheckout.RuntimeEnv()
	if name == "go" {
		cmd.Env = append(testcheckout.BuildEnv(), "GOWORK=off", "GOPROXY=off", "GOSUMDB=off")
	}
	return cmd
}

type archiveModule struct{ Path, Version string }

func standaloneModules(t *testing.T, dir, root string, modules ...string) {
	t.Helper()
	var productMod struct{ Require []archiveModule }
	if err := json.Unmarshal(goOutput(t, projectRoot(t), "mod", "edit", "-json"), &productMod); err != nil {
		t.Fatal(err)
	}
	var file strings.Builder
	fmt.Fprintf(&file, "module example.test/independent\n\ngo 1.27.4\n")
	for _, module := range modules {
		name := product + "/" + module
		var version string
		for _, dep := range productMod.Require {
			if dep.Path == name {
				version = dep.Version
				break
			}
		}
		if version == "" {
			t.Fatalf("backend/go.mod has no explicit version for %s", name)
		}
		fmt.Fprintf(&file, "\nrequire %s %s\nreplace %s => %q\n", name, version, name, filepath.ToSlash(filepath.Join(root, module)))
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(file.String()), 0644); err != nil {
		t.Fatal(err)
	}
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func writeProfile(f *archiveFixture, id string, selected []string) {
	f.t.Helper()
	sorted := slices.Clone(selected)
	slices.Sort(sorted)
	b, err := json.MarshalIndent(spi.Profile{Format: 1, ID: id, Selected: sorted}, "", "  ")
	if err != nil {
		f.t.Fatal(err)
	}
	writeFile(f.t, filepath.Join(f.dir, "extensions/catalog", id, "profile.json"), append(b, '\n'))
}

type archiveEvent struct {
	Kind, Owner, Detail string
	Valid               bool
}

type archiveRun struct {
	Profile          string
	ExecutableSHA256 string
	ObservedEffects  map[string]int
	Exit             int
	Events           []archiveEvent
	HTTPStatus       int `json:",omitempty"`
}

type archivePackage struct {
	ImportPath string
	Standard   bool
	ForTest    string   `json:",omitempty"`
	Imports    []string `json:",omitempty"`
}

type archiveAudit struct {
	Case                                       string
	Kernel, Contracts, Adapter                 map[string]string
	SourceBefore, SourceAfter                  map[string]string
	CatalogBefore, CatalogAfter                map[string]string
	Selected                                   map[string][]string
	Processes                                  []archiveRun
	Dependencies                               map[string][]archivePackage
}

type archiveFixture struct {
	observeListeners                    bool
	t                                   *testing.T
	root, sdk, dir, binDir, tool, cache string
	data                                archiveAudit
}

func productCheckout(t *testing.T, scenario string, withoutDomains bool) *archiveFixture {
	t.Helper()
	root, dir := projectRoot(t), t.TempDir()
	parts := []string{"kernel", "contracts", "extensions", "cmd/server"}
	for _, rel := range parts {
		source := filepath.Join(root, rel)
		if !withoutDomains {
			if err := testcheckout.Copy(filepath.Join(dir, rel), source); err != nil {
				t.Fatal(err)
			}
			continue
		}
		err := testcheckout.Walk(source, func(name string, entry fs.DirEntry) error {
			if entry.IsDir() && (entry.Name() == "testdata" || rel == "extensions" && name == "domains") {
				return filepath.SkipDir
			}
			if entry.IsDir() || strings.HasSuffix(name, "_test.go") || emittedFixtureFile.MatchString(entry.Name()) {
				return nil
			}
			data, err := os.ReadFile(filepath.Join(source, filepath.FromSlash(name)))
			if err != nil {
				return err
			}
			writeFile(t, filepath.Join(dir, rel, filepath.FromSlash(name)), data)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, rel := range []string{"go.mod", "go.sum"} {
		b, err := testcheckout.ReadFile(filepath.Join(root, rel))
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
	return &archiveFixture{
		t:      t,
		root:   root,
		sdk:    dir,
		dir:    dir,
		binDir: t.TempDir(),
		tool:   sharedExtcatalog(t, root),
		cache:  sharedColdCache(t, root),
		data:   archiveAudit{Case: scenario, Selected: map[string][]string{}, Dependencies: map[string][]archivePackage{}},
	}
}

func archiveHashes(t *testing.T, root string, selectFile func(string) bool) map[string]string {
	t.Helper()
	sums := map[string]string{}
	err := filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if !selectFile(rel) {
			return nil
		}
		b, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		s := sha256.Sum256(b)
		sums[rel] = hex.EncodeToString(s[:])
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return sums
}

func archiveInputHashes(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]bool{}
	if err := testcheckout.Walk(root, func(name string, d fs.DirEntry) error {
		if !d.IsDir() {
			files[name] = true
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return archiveHashes(t, root, func(name string) bool { return files[name] })
}

func (f *archiveFixture) command(step, name string, args []string, want int, env ...string) []byte {
	f.t.Helper()
	cmd := isolatedCommand(f.t, f.dir, name, args...)
	if name == f.tool {
		cmd.Env = append(testcheckout.BuildEnv(), "GOWORK=off", "GOPROXY=off", "GOSUMDB=off")
	}
	cmd.Env = append(cmd.Env, env...)
	if name == "go" && f.cache != "" {
		cmd.Env = append(cmd.Env, "GOCACHE="+f.cache)
	}
	out, err := cmd.CombinedOutput()
	n := 0
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		n = exit.ExitCode()
	} else if err != nil {
		f.t.Fatal(step, err)
	}
	if n != want {
		f.t.Fatalf("%s: exit %d, want %d\n%s", step, n, want, out)
	}
	return out
}

func (f *archiveFixture) catalog(mode, profile string, want int) string {
	f.t.Helper()
	return string(f.command(mode+" "+profile, f.tool, []string{mode, "-root", f.dir, "-profile", profile}, want))
}

func (f *archiveFixture) binary(profile string) string {
	f.t.Helper()
	exe := filepath.Join(f.binDir, exeName(profile))
	f.command("build "+profile, "go", []string{"build", "-p=3", "-mod=readonly", "-o", exe, "./cmd/" + profile}, 0)
	data := f.command("go version -m "+profile, "go", []string{"version", "-m", "-json", exe}, 0)
	var linked struct {
		Path string
		Main archiveModule
		Deps []archiveModule
	}
	if err := json.Unmarshal(data, &linked); err != nil {
		f.t.Fatal(err)
	}
	if linked.Path != linked.Main.Path+"/cmd/"+profile {
		f.t.Fatalf("unexpected executable %s for %s", linked.Path, profile)
	}
	for _, dep := range linked.Deps {
		if retiredDependency(dep.Path) || (profile == "minimal" || profile == "archive") && dep.Path != product+"/kernel" && dep.Path != product+"/contracts" {
			f.t.Fatalf("%s executable unexpectedly links module %s", profile, dep.Path)
		}
	}
	return exe
}

func (f *archiveFixture) run(profile string, valid bool, wantExit int) archiveRun {
	f.t.Helper()
	file := filepath.Join(f.dir, "input.archive")
	payload := "archive fixture"
	expected := sha256.Sum256([]byte(payload))
	if !valid {
		payload = "damaged"
	}
	if err := os.WriteFile(file, []byte(hex.EncodeToString(expected[:])+"\n"+payload), 0600); err != nil {
		f.t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(f.t.Context(), 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(f.binDir, exeName(profile)))
	cmd.Dir = f.dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "SystemRoot=" + os.Getenv("SystemRoot"), "TMP=" + f.binDir, "TEMP=" + f.binDir, "TMPDIR=" + f.binDir}
	if profile != "minimal" {
		cmd.Env = append(cmd.Env, "ARCHIVE_FILE="+file)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		f.t.Fatal(err)
	}
	defer stdin.Close()
	out, err := cmd.StdoutPipe()
	if err != nil {
		f.t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err = cmd.Start(); err != nil {
		f.t.Fatal(err)
	}
	r := archiveRun{Profile: profile}
	r.ObservedEffects = map[string]int{"load": 0, "construct": 0, "open": 0, "listen-attempt": 0, "pool-attempt": 0, "smtp-attempt": 0}
	scanner := bufio.NewScanner(out)
	var ready, result, stop bool
	var listener string
	for scanner.Scan() {
		var e archiveEvent
		if err := json.Unmarshal(scanner.Bytes(), &e); err != nil {
			f.t.Fatal(err, string(scanner.Bytes()))
		}
		r.Events = append(r.Events, e)
		if _, counted := r.ObservedEffects[e.Kind]; counted {
			r.ObservedEffects[e.Kind]++
		}
		switch e.Kind {
		case "ready":
			ready = true
		case "result":
			result = true
		case "listen":
			listener = e.Detail
		}
		if ready && result && wantExit == 0 && !stop {
			if f.observeListeners {
				r.ObservedEffects["process-listeners"] = processListeners(f.t, cmd.Process.Pid)
				if r.ObservedEffects["process-listeners"] != 0 {
					f.t.Fatal("unexpected listening socket", r)
				}
			}
			if listener != "" {
				if !strings.HasPrefix(listener, "127.0.0.1:") {
					f.t.Fatal("unexpected fixture listener", listener)
				}
				client := http.Client{Timeout: 3 * time.Second}
				resp, err := client.Get("http://" + listener + "/")
				if err != nil {
					f.t.Fatal(err)
				}
				r.HTTPStatus = resp.StatusCode
				resp.Body.Close()
			}
			if _, err = io.WriteString(stdin, "stop\n"); err != nil {
				f.t.Fatal(err)
			}
			stop = true
		}
	}
	if err = scanner.Err(); err != nil {
		f.t.Fatal(err)
	}
	err = cmd.Wait()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		r.Exit = exit.ExitCode()
	} else if err != nil {
		f.t.Fatal(err)
	}
	f.data.Processes = append(f.data.Processes, r)
	if r.Exit != wantExit {
		f.t.Fatalf("%s exit=%d want=%d events=%+v stderr=%s", profile, r.Exit, wantExit, r.Events, stderr.String())
	}
	if wantExit == 2 {
		for effect, count := range r.ObservedEffects {
			if count != 0 {
				f.t.Fatalf("preflight %s effects: %d", effect, count)
			}
		}
		if len(r.Events) != 1 || r.Events[0].Kind != "preflight" {
			f.t.Fatalf("application effects before diagnostic: %+v", r)
		}
		return r
	}
	counts := map[string]int{}
	for _, e := range r.Events {
		counts[e.Kind+"/"+e.Owner]++
		if e.Kind == "result" {
			if e.Valid != valid || e.Owner != "archive-task" {
				f.t.Fatal("incorrect result", e)
			}
			if profile == "minimal" {
				if e.Detail != "PORTABLE TASK" {
					f.t.Fatal("bad memory data", e)
				}
			} else {
				actual := sha256.Sum256([]byte(payload))
				if e.Detail != hex.EncodeToString(actual[:]) {
					f.t.Fatal("bad calculated checksum", e)
				}
			}
		}
	}
	if !result || counts["read/archive-task"] != 1 || counts["acquire/platform.driver"] != 1 || counts["release/platform.driver"] != 1 {
		f.t.Fatalf("task observation: %+v", r)
	}
	if profile == "minimal" {
		if counts["open/system.files"] != 0 || counts["load/system.files"] != 0 {
			f.t.Fatal("minimal required disk input", r)
		}
	} else if counts["open/system.files"] != 1 || counts["release/system.files"] != 1 {
		f.t.Fatal("file handle ledger", r)
	}
	if profile == "serverfull" {
		if r.ObservedEffects["pool-attempt"] != 1 || r.ObservedEffects["smtp-attempt"] != 1 {
			f.t.Fatal("uninstrumented outbound boundaries", r)
		}
		if r.HTTPStatus != 204 || counts["listen-attempt/system.http"] != 1 || counts["release/system.http"] != 1 {
			f.t.Fatal("transport not actually run", r)
		}
	} else if counts["listen-attempt/system.http"] != 0 {
		f.t.Fatal("unexpected HTTP listener", r)
	} else if r.ObservedEffects["pool-attempt"] != 0 || r.ObservedEffects["smtp-attempt"] != 0 {
		f.t.Fatal("task profile selected outbound doubles", r)
	}
	if valid && (!ready || counts["stopped/"+profile] != 1) {
		f.t.Fatal("missing ready or clean stop", r)
	}
	if !valid && !slices.ContainsFunc(r.Events, func(e archiveEvent) bool {
		return e.Kind == "failure" && strings.Contains(e.Detail, "archive checksum mismatch")
	}) {
		f.t.Fatal("lost task failure", r)
	}
	return r
}

func (f *archiveFixture) dependencies(profile string, removed ...string) {
	f.t.Helper()
	data := f.command("go list -deps -test -json "+profile, "go", []string{"list", "-mod=readonly", "-deps", "-test", "-json", "./cmd/" + profile}, 0)
	decoder := json.NewDecoder(bytes.NewReader(data))
	var deps []archivePackage
	for {
		var pkg archivePackage
		if err := decoder.Decode(&pkg); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			f.t.Fatal(err)
		}
		deps = append(deps, pkg)
		if !pkg.Standard && !under(pkg.ImportPath, "example.test/independent") && !under(pkg.ImportPath, product+"/kernel") && !under(pkg.ImportPath, product+"/contracts") {
			f.t.Fatalf("external product imports %s", pkg.ImportPath)
		}
		for _, target := range removed {
			if under(pkg.ImportPath, "example.test/independent/extensions/"+target) {
				f.t.Fatalf("%s still imports %s", profile, pkg.ImportPath)
			}
		}
	}
	f.data.Dependencies[profile] = deps
}

func (f *archiveFixture) platformDependencies(command string, forbidden ...string) {
	f.t.Helper()
	b := f.command("go list -deps -test "+command, "go", []string{"list", "-mod=readonly", "-deps", "-test", "-f", "{{.ImportPath}}", "./cmd/" + command}, 0)
	for _, name := range strings.Fields(string(b)) {
		for _, bad := range forbidden {
			if under(name, product+"/"+bad) || under(name, bad) {
				f.t.Fatalf("%s imports forbidden package %s", command, name)
			}
		}
	}
}

func (f *archiveFixture) remove(rel string) {
	f.t.Helper()
	target := filepath.Join(f.dir, filepath.FromSlash(rel))
	physical, err := filepath.EvalSymlinks(target)
	if err != nil {
		f.t.Fatal(err)
	}
	r, err := filepath.Rel(f.dir, physical)
	if err != nil || !filepath.IsLocal(r) || r == "." || filepath.ToSlash(r) != rel {
		f.t.Fatal("refused to remove", target)
	}
	if err = os.RemoveAll(physical); err != nil {
		f.t.Fatal(err)
	}
}

func (f *archiveFixture) sources() map[string]string {
	return archiveHashes(f.t, filepath.Join(f.dir, "extensions"), func(p string) bool {
		return !inCatalogPackage("extensions/"+p) && !strings.HasPrefix(p, "assemble/")
	})
}

func (f *archiveFixture) catalogs() map[string]string {
	return archiveHashes(f.t, filepath.Join(f.dir, "extensions/catalog"), func(p string) bool { return strings.HasSuffix(p, "_gen.go") })
}

func (f *archiveFixture) finish() {
	f.t.Helper()
	f.data.SourceAfter = f.sources()
	f.data.CatalogAfter = f.catalogs()
	for _, m := range []string{"kernel", "contracts"} {
		sum := archiveHashes(f.t, filepath.Join(f.sdk, m), func(string) bool { return true })
		want := f.data.Kernel
		if m == "contracts" {
			want = f.data.Contracts
		}
		if !reflect.DeepEqual(sum, want) {
			f.t.Fatalf("%s source changed during experiment", m)
		}
	}
	var modules []archiveModule
	mods := f.command("go list -m -json all", "go", []string{"list", "-m", "-json", "all"}, 0)
	dec := json.NewDecoder(bytes.NewReader(mods))
	for {
		var m archiveModule
		if err := dec.Decode(&m); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			f.t.Fatal(err)
		}
		modules = append(modules, m)
	}
	if len(modules) != 3 || modules[0].Path != "example.test/independent" || modules[1].Path != product+"/contracts" || modules[2].Path != product+"/kernel" {
		f.t.Fatal("unexpected module graph", modules)
	}
}

func (f *archiveFixture) checkFullPreflight(step string, missingUnits []string, missing ...string) {
	f.t.Helper()
	strict := f.catalog("check", "serverfull", 1)
	for _, detail := range append([]string{`profile "serverfull"`}, missing...) {
		if !strings.Contains(strict, detail) {
			f.t.Fatalf("static preflight missed %q", detail)
		}
	}
	raw := f.command(step, f.binary("server"), nil, 1)
	assertSafeAssemblyFailure(f.t, raw, missingUnits)
}

func (f *archiveFixture) removedSelectedUnits(directory string) []string {
	f.t.Helper()
	if _, err := os.Stat(filepath.Join(f.dir, directory)); !os.IsNotExist(err) {
		f.t.Fatal("expected a physically removed extension directory", directory)
	}
	profileData, err := testcheckout.ReadFile(filepath.Join(f.dir, "extensions/catalog/serverfull/profile.json"))
	if err != nil {
		f.t.Fatal(err)
	}
	var profile spi.Profile
	if err := json.Unmarshal(profileData, &profile); err != nil {
		f.t.Fatal(err)
	}
	declared := make(map[string]bool)
	dir := filepath.Join(f.root, directory)
	err = testcheckout.Walk(dir, func(name string, entry fs.DirEntry) error {
		if entry.IsDir() || entry.Name() != "extension.json" {
			return nil
		}
		data, err := testcheckout.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			return err
		}
		var manifest struct {
			Units []struct{ ID string }
		}
		if err := json.Unmarshal(data, &manifest); err != nil {
			return err
		}
		for _, unit := range manifest.Units {
			declared[unit.ID] = true
		}
		return nil
	})
	if err != nil {
		f.t.Fatal(err)
	}
	var missing []string
	for _, id := range profile.Selected {
		if declared[id] {
			missing = append(missing, id)
		}
	}
	if len(missing) == 0 {
		f.t.Fatal("fixture did not remove any selected declarations")
	}
	return missing
}

func assertSafeAssemblyFailure(t *testing.T, raw []byte, missingUnits []string) {
	t.Helper()
	var record struct {
		Time                       time.Time
		Level, Msg, Profile, Phase string
		MissingUnits               json.RawMessage `json:"missing_units"`
		// Error is the credential-sanitized cause appended by assemble.DiagnosticSink.
		Error string `json:"error"`
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&record); err != nil || record.Time.IsZero() || record.Level != "ERROR" ||
		record.Msg != "server stopped" || record.Profile != "serverfull" || record.Phase != "assemble" {
		t.Fatal("server must report a single safe assembly failure")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		t.Fatal("unexpected output after the terminal event")
	}
	if len(record.Error) > 512 || strings.ContainsAny(record.Error, "\r\n") {
		t.Fatal("terminal diagnostic error must stay a bounded single-line sanitized summary")
	}
	if len(missingUnits) == 0 {
		if record.MissingUnits != nil {
			t.Fatal("provider resolution incorrectly reported a physically missing declaration")
		}
		return
	}
	if !strings.Contains(record.Error, missingUnits[0]) {
		t.Fatal("terminal diagnostic error must name the removed selected declaration")
	}
	var observed []string
	if err := json.Unmarshal(record.MissingUnits, &observed); err != nil || !slices.Equal(observed, missingUnits) {
		t.Fatal("terminal diagnostic does not match the removed selected declarations")
	}
}

func stageArchiveTask(t *testing.T, root, dir string) {
	t.Helper()
	fixture := filepath.Join(root, "tests/compat/testdata/archive")
	for _, rel := range []string{"extensions/system/memory", "extensions/platform/memorycheck", "extensions/platform/driver", "extensions/integrations/report", "trace", "runner", "cmd/minimal"} {
		err := testcheckout.Walk(filepath.Join(fixture, rel), func(file string, entry fs.DirEntry) error {
			name := filepath.Join(rel, filepath.FromSlash(file))
			target := filepath.Join(dir, name)
			if entry.IsDir() {
				return os.MkdirAll(target, 0755)
			}
			b, err := os.ReadFile(filepath.Join(fixture, name))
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

func processListeners(t *testing.T, pid int) int {
	t.Helper()
	p := strconv.Itoa(pid)
	switch runtime.GOOS {
	case "windows":
		cmd := exec.CommandContext(t.Context(), "netstat", "-ano", "-p", "tcp")
		cmd.Env = testcheckout.RuntimeEnv()
		b, err := cmd.Output()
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
		cmd := exec.CommandContext(t.Context(), "lsof", "-nP", "-a", "-p", p, "-iTCP", "-sTCP:LISTEN")
		cmd.Env = testcheckout.RuntimeEnv()
		b, err := cmd.CombinedOutput()
		if e, ok := err.(*exec.ExitError); ok && e.ExitCode() == 1 && len(b) == 0 {
			return 0
		}
		if err != nil {
			t.Fatal(err)
		}
		return strings.Count(strings.TrimSpace(string(b)), "\n")
	}
}
