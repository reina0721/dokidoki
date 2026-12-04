package editions_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

const module = "github.com/reina0721/dokidoki/backend"

func executable(dir, name string) string {
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(dir, name)
}

func goCommand(t *testing.T, dir, workspace string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "go", args...)
	cmd.Dir = dir
	cmd.Env = testcheckout.BuildEnv()
	if workspace != "" {
		cmd.Env = append(cmd.Env, "GOWORK="+workspace)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func buildRelease(t *testing.T, edition string) string {
	t.Helper()
	root := filepath.Join("..", "..")
	dir := t.TempDir()
	for _, part := range []string{"kernel", "contracts", "extensions", "cmd/server", "tools/extcatalog"} {
		if err := testcheckout.Copy(filepath.Join(dir, part), filepath.Join(root, part)); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"go.mod", "go.sum"} {
		data, err := testcheckout.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	goCommand(t, dir, "off", "work", "init", ".", "./kernel", "./contracts")
	work := filepath.Join(dir, "go.work")
	for _, sub := range []string{"kernel", "contracts"} {
		goCommand(t, dir, work, "work", "edit", "-replace", module+"/"+sub+"@v0.0.0=./"+sub)
	}
	cfg, err := os.ReadFile(filepath.Join("testdata", edition, "profile.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "extensions", "catalog", "serverfull", "profile.json"), cfg, 0600); err != nil {
		t.Fatal(err)
	}
	goCommand(t, dir, work, "run", "-mod=readonly", "./tools/extcatalog", "generate", "-profile", "serverfull")
	goCommand(t, dir, work, "run", "-mod=readonly", "./tools/extcatalog", "check", "-profile", "serverfull", "-reverse")
	deps := strings.Fields(goCommand(t, dir, work, "list", "-mod=readonly", "-deps", "./cmd/server"))
	for _, pkg := range []string{"extensions/domains/library/favorites", "extensions/domains/site/probes", "extensions/domains/library/favorites/adapters/" + edition, "extensions/system/" + edition} {
		if !slices.Contains(deps, module+"/"+pkg) {
			t.Fatalf("%s missing from %s command", pkg, edition)
		}
	}
	banned := "go.mongodb.org/mongo-driver/"
	if edition == "mongo" {
		banned = "modernc.org/sqlite"
	}
	for _, dep := range deps {
		if strings.HasPrefix(dep, banned) {
			t.Fatalf("%s release links %s", edition, dep)
		}
	}
	binary := executable(dir, "server")
	goCommand(t, dir, work, "build", "-mod=readonly", "-buildvcs=false", "-trimpath", "-o", binary, "./cmd/server")
	return binary
}
