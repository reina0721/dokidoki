// Command testgate runs each module's uncached tests and rejects skipped or incomplete runs.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

type event struct {
	Action  string
	Package string
	Test    string  `json:",omitempty"`
	Elapsed float64 `json:",omitempty"`
}

type testID struct{ pkg, test string }

func verify(input io.Reader, output io.Writer) error {
	decoder, encoder := json.NewDecoder(input), json.NewEncoder(output)
	active := map[testID]int{}
	packages, tests := 0, 0
	var failures []error
	for {
		var ev event
		if err := decoder.Decode(&ev); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return fmt.Errorf("invalid Go test event: %w", err)
		}
		key := testID{ev.Package, ev.Test}
		switch ev.Action {
		case "start", "run":
			active[key]++
		case "pass", "fail", "skip":
			active[key]--
			if active[key] == 0 {
				delete(active, key)
			}
			if ev.Test == "" {
				packages++
			} else {
				tests++
			}
			if err := encoder.Encode(ev); err != nil {
				return err
			}
			if ev.Action != "pass" {
				failures = append(failures, fmt.Errorf("%s %s %s", ev.Action, ev.Package, ev.Test))
			}
		}
	}
	if len(active) > 0 || packages == 0 || tests == 0 {
		failures = append(failures, fmt.Errorf("incomplete test run: %d open items, %d package and %d test results", len(active), packages, tests))
	}
	return errors.Join(failures...)
}

func runModule(root, evidence, module, name string, race bool) error {
	events, err := os.Create(filepath.Join(evidence, name+".jsonl"))
	if err != nil {
		return err
	}
	defer events.Close()
	goCmd := os.Getenv("GO")
	if goCmd == "" {
		goCmd = "go"
	}
	args := []string{"test", "-count=1", "-json"}
	if race {
		args = append(args, "-race")
	}
	if race && module == "." {
		args = append(args, "./extensions/...", "./tests/compat/...")
	} else {
		// tests/arch includes sequential cold builds of physically independent
		// checkouts. Give the package time to finish all gates on a shared host.
		if module == "." {
			args = append(args, "-timeout=30m")
		}
		args = append(args, "./...")
	}
	cmd := exec.Command(goCmd, args...)
	cmd.Dir = filepath.Join(root, module)
	cmd.Stderr = os.Stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	gate := verify(stdout, events)
	if gate != nil {
		_, _ = io.Copy(io.Discard, stdout)
	}
	return errors.Join(gate, cmd.Wait())
}

func run(race bool) error {
	if os.Getenv("DOKIDOKI_TEST_MONGODB_URI") == "" {
		return errors.New("set DOKIDOKI_TEST_MONGODB_URI to a dedicated writable replica set before verifying the product")
	}
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	dir := filepath.Join(root, ".cache", "architecture-evidence", "ci")
	if err = os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	evidence, err := os.MkdirTemp(dir, "run-")
	if err != nil {
		return err
	}
	fmt.Println("Test result files:", evidence)
	var failures []error
	for _, m := range []struct{ dir, name string }{{"kernel", "kernel"}, {"contracts", "contracts"}, {".", "product"}} {
		if err = runModule(root, evidence, m.dir, m.name, race); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", m.name, err))
		}
	}
	return errors.Join(failures...)
}

func main() {
	race := flag.Bool("race", false, "run kernel, contracts, extensions and compatibility tests with the race detector")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*race); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
