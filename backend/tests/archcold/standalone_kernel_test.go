package archcold_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestStandaloneKernelModule(t *testing.T) {
	root, dir := projectRoot(t), t.TempDir()
	standaloneModules(t, dir, root, "kernel")
	source, err := os.ReadFile(filepath.Join(root, "tests/archcold/testdata/kernel-only/main.go"))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "main.go"), source, 0644); err != nil {
		t.Fatal(err)
	}
	cache := sharedColdCache(t, root)
	list := func(args ...string) string {
		t.Helper()
		cmd := isolatedCommand(t, dir, "go", args...)
		cmd.Env = append(cmd.Env, "GOCACHE="+cache)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	modules := list("list", "-m", "-f", "{{.Path}}", "all")
	if strings.TrimSpace(modules) != "example.test/independent\n"+product+"/kernel" {
		t.Fatalf("standalone module graph: %s", modules)
	}
	deps := strings.Fields(list("list", "-deps", "-test", "."))
	for _, dep := range deps {
		if dep == "net/http" || strings.HasPrefix(dep, product) && !under(dep, product+"/kernel") {
			t.Fatalf("kernel-only executable imports %s", dep)
		}
	}
	exe := filepath.Join(dir, exeName("checksum"))
	list("build", "-mod=readonly", "-o", exe, ".")
	const input = "archive fixture"
	want := sha256.Sum256([]byte(input))
	for _, tc := range []struct {
		value   string
		success bool
	}{{input, true}, {"damaged", false}} {
		cmd := isolatedCommand(t, dir, exe, tc.value, hex.EncodeToString(want[:]))
		out, err := cmd.Output()
		var exit *exec.ExitError
		if tc.success && err != nil || !tc.success && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
			t.Fatalf("success=%t exit=%v; report=%s", tc.success, err, out)
		}
		var report struct {
			Ready, Released        bool
			Owner, Digest, Failure string
		}
		if err = json.Unmarshal(out, &report); err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256([]byte(tc.value))
		if !report.Ready || !report.Released || report.Owner != "archive" || report.Digest != hex.EncodeToString(digest[:]) || (report.Failure == "") != tc.success {
			t.Fatalf("invalid task result: %+v", report)
		}
	}
}
