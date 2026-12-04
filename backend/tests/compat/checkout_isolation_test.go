package compat_test

import (
	"bytes"
	"crypto/rand"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

func TestCheckoutIsolation(t *testing.T) {
	root, dir := t.TempDir(), t.TempDir()
	marker := rand.Text()
	write := func(path, content string) {
		t.Helper()
		target := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.test/isolated\n\ngo 1.27.4\n")
	write("go.sum", "")
	for _, folder := range []string{"kernel", "contracts", "extensions", "tools/workspace", "tools/extcatalog", "tests/compat", "tests/support"} {
		write(folder+"/.env", marker)
	}
	for _, private := range []string{".env", ".cache/private.go", "scratch/main.go", "tests/compat/testdata/nested/.env.local",
		"tests/compat/testdata/nested/aws.json", "extensions/private.key", "tools/extcatalog/.local/settings.go"} {
		write(private, marker)
	}
	link := filepath.Join(root, "tools", "workspace", "linked.go")
	if err := os.Symlink(filepath.Join(root, ".env"), link); err != nil && runtime.GOOS != "windows" {
		t.Fatal(err)
	}
	write("tools/workspace/main.go", `package main
import ("fmt"; "os"; _ "embed")
//go:embed assets/label.txt
var label string
func main() {
	for _, key := range []string{"AWS_SECRET_ACCESS_KEY", "SMTP_PASSWORD", "DOKIDOKI_TEST_MONGODB_URI", "E5_PRIVATE_SENTINEL"} {
		if _, exists := os.LookupEnv(key); exists { fmt.Println(key); os.Exit(1) }
	}
	if v := os.Getenv("GOPROXY"); v != "" && v != "off" { os.Exit(1) }
	fmt.Print(label)
}`)
	write("tools/workspace/assets/label.txt", "public fixture")
	targetOS := "linux"
	if runtime.GOOS == targetOS {
		targetOS = "windows"
	}
	crossSource := "tests/support/tagged_" + targetOS + ".go"
	write(crossSource, "//go:build synthetic && cgo\n\npackage support\nimport \"C\"\nimport _ \"embed\"\n//go:embed assets/target.txt\nvar label string\n")
	write("tests/support/assets/target.txt", "cross-target fixture")
	if err := stageCheckout(root, dir); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"go.mod": true, "go.sum": true, "tools/workspace/main.go": true, "tools/workspace/assets/label.txt": true,
		crossSource: true, "tests/support/assets/target.txt": true}
	if err := fs.WalkDir(os.DirFS(dir), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !want[name] {
			t.Fatalf("unexpected checkout input %s", name)
		}
		delete(want, name)
		data, err := os.ReadFile(filepath.Join(dir, name))
		if bytes.Contains(data, []byte(marker)) {
			t.Fatal("private marker in checkout")
		}
		return err
	}); err != nil || len(want) != 0 {
		t.Fatal("incomplete fixture copy", want, err)
	}

	for _, key := range []string{"AWS_SECRET_ACCESS_KEY", "SMTP_PASSWORD", "DOKIDOKI_TEST_MONGODB_URI", "E5_PRIVATE_SENTINEL"} {
		t.Setenv(key, marker)
	}
	t.Setenv("GOPROXY", "https://bootstrap:"+marker+"@proxy.example.invalid")
	buildEnv := testcheckout.BuildEnv()
	exe := filepath.Join(dir, "probe")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	build := exec.CommandContext(t.Context(), "go", "build", "-o", exe, "./tools/workspace")
	build.Dir, build.Env = dir, append(buildEnv, "GOWORK=off")
	out, err := build.CombinedOutput()
	if err != nil || bytes.Contains(out, []byte(marker)) {
		t.Fatal("fixture compilation failed or exposed private marker", err)
	}
	binary, err := os.ReadFile(exe)
	if err != nil || bytes.Contains(binary, []byte(marker)) {
		t.Fatal("fixture executable contains private marker or could not be read", err)
	}
	for _, env := range [][]string{buildEnv, testcheckout.RuntimeEnv()} {
		probe := exec.CommandContext(t.Context(), exe)
		probe.Dir, probe.Env = dir, env
		out, err = probe.CombinedOutput()
		if strings.Contains(strings.Join(env, "\n"), marker) || err != nil || string(out) != "public fixture" {
			t.Fatal("child environment or output violated fixture isolation", err)
		}
	}
}

func stageCheckout(root, dir string) error {
	for _, name := range []string{"go.mod", "go.sum"} {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			return err
		}
	}
	for _, name := range []string{"kernel", "contracts", "extensions", "tools/workspace", "tools/extcatalog", "tests/compat", "tests/support"} {
		if err := testcheckout.Copy(filepath.Join(dir, name), filepath.Join(root, name)); err != nil {
			return err
		}
	}
	return nil
}
