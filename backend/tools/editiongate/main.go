// Command editiongate runs the destructive source-removal acceptance cases in disposable copies.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func run() error {
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	base := filepath.Join(root, "tests", "editions")
	// Overlay only test entry files. The checkout helpers build the five ordinary cmd
	// packages from materialized sources using separate go commands without an overlay.
	replace := map[string]string{}
	for _, name := range []string{"provider_matrix", "storage_matrix"} {
		source := filepath.Join(base, "testdata", "cold", name+".go.txt")
		if _, err = os.Stat(source); err != nil {
			return err
		}
		replace[filepath.Join(base, "cold_"+name+"_test.go")] = source
	}
	out := filepath.Join(root, ".cache", "architecture-evidence", "cold")
	if err = os.MkdirAll(out, 0700); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(out, "run-")
	if err != nil {
		return err
	}
	fmt.Println(dir)
	overlay := filepath.Join(dir, "overlay.json")
	b, err := json.Marshal(struct{ Replace map[string]string }{replace})
	if err != nil {
		return err
	}
	if err = os.WriteFile(overlay, b, 0600); err != nil {
		return err
	}
	log, err := os.OpenFile(filepath.Join(dir, "events.jsonl"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer log.Close()
	goExe := os.Getenv("GO")
	if goExe == "" {
		goExe = "go"
	}
	cmd := exec.Command(goExe, "test", "-overlay", overlay, "-mod=readonly", "-count=1", "-timeout=2h", "-json", "./tests/editions", "-run", "^(TestColdStorageDeletionMatrix|TestColdProviderReplacementMatrix|TestColdMissingProviders)$")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "DOKIDOKI_COLD_EVIDENCE="+dir)
	cmd.Stderr = os.Stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	want := map[string]bool{}
	for _, branch := range []string{"image", "video", "search", "secret", "mail"} {
		want["TestColdProviderReplacementMatrix/"+branch] = false
	}
	for _, branch := range []string{"A", "B"} {
		want["TestColdStorageDeletionMatrix/"+branch] = false
	}
	want["TestColdMissingProviders/D"] = false
	var failures []error
	d := json.NewDecoder(io.TeeReader(stdout, log))
	for {
		var e struct{ Action, Test, Output string }
		err = d.Decode(&e)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			failures = append(failures, err)
			_, _ = io.Copy(io.Discard, stdout)
			break
		}
		switch e.Action {
		case "pass":
			if _, required := want[e.Test]; required {
				want[e.Test] = true
				fmt.Println(e.Test, "passed")
			}
		case "skip", "fail", "build-fail":
			failures = append(failures, fmt.Errorf("%s %s", e.Action, e.Test))
		case "output":
			if strings.HasPrefix(e.Output, "    ") {
				fmt.Print(e.Output)
			}
		}
	}
	failures = append(failures, cmd.Wait())
	for name, passed := range want {
		if !passed {
			failures = append(failures, fmt.Errorf("no passing evidence for %s", name))
		}
	}
	if err = errors.Join(failures...); err != nil {
		return fmt.Errorf("cold checkout acceptance (%s): %w", dir, err)
	}
	return nil
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
