package editions_test

import (
	"embed"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

// The source staging helper follows real embed declarations, so a copied
// acceptance checkout carries the same selected units as the main workspace.
//
//go:embed testdata/mongo/*.json testdata/sqlite/*.json
var releaseProfiles embed.FS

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
	return buildEditionCommand(t, edition, "server", "serverfull", filepath.Join("testdata", edition, "profile.json"), []string{"extensions/domains/library/favorites", "extensions/domains/site/probes", "extensions/domains/library/favorites/adapters/" + edition, "extensions/system/" + edition})
}

func buildEditionCommand(t *testing.T, edition, command, profile, source string, need []string, stage ...func(*testing.T, string)) string {
	t.Helper()
	root := filepath.Join("..", "..")
	dir := t.TempDir()
	for _, part := range []string{"kernel", "contracts", "extensions", "cmd/" + command, "tools/extcatalog"} {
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
	cfg, err := releaseProfiles.ReadFile(filepath.ToSlash(source))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "extensions", "catalog", profile, "profile.json"), cfg, 0600); err != nil {
		t.Fatal(err)
	}
	for _, prepare := range stage {
		prepare(t, dir)
	}
	goCommand(t, dir, work, "run", "-mod=readonly", "./tools/extcatalog", "generate", "-profile", profile)
	goCommand(t, dir, work, "run", "-mod=readonly", "./tools/extcatalog", "check", "-profile", profile, "-reverse")
	deps := strings.Fields(goCommand(t, dir, work, "list", "-mod=readonly", "-deps", "./cmd/"+command))
	for _, pkg := range need {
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
	binary := executable(dir, command)
	goCommand(t, dir, work, "build", "-mod=readonly", "-buildvcs=false", "-trimpath", "-o", binary, "./cmd/"+command)
	return binary
}
