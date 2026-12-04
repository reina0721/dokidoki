// Command testgate runs layered or full uncached tests and rejects failures or unexpected skips.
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
	"strings"
)

type event struct {
	Action  string
	Package string
	Test    string  `json:",omitempty"`
	Elapsed float64 `json:",omitempty"`
}

type testID struct{ pkg, test string }

func verify(input io.Reader, output io.Writer) error {
	return verifyMode(input, output, false)
}

func verifyMode(input io.Reader, output io.Writer, allowShortSkips bool) error {
	decoder, encoder := json.NewDecoder(input), json.NewEncoder(output)
	active := map[testID]int{}
	packages, tests, passed := 0, 0, 0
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
				if ev.Action == "pass" {
					passed++
				}
			}
			if err := encoder.Encode(ev); err != nil {
				return err
			}
			if ev.Action == "fail" || (ev.Action == "skip" && !allowShortSkips) {
				failures = append(failures, fmt.Errorf("%s %s %s", ev.Action, ev.Package, ev.Test))
			}
		}
	}
	if len(active) > 0 || packages == 0 || tests == 0 || (allowShortSkips && passed == 0) {
		failures = append(failures, fmt.Errorf("incomplete test run: %d open items, %d package and %d test results", len(active), packages, tests))
	}
	return errors.Join(failures...)
}

type runOptions struct {
	tier     string
	race     bool
	pkgs     []string
	runRegex string
}

func runModule(root, evidence, module, name string, opts runOptions, short bool, pkgs []string) error {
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
	if opts.race {
		args = append(args, "-race")
	}
	if short {
		args = append(args, "-short")
	}
	if opts.runRegex != "" {
		args = append(args, "-run", opts.runRegex)
	}
	if len(pkgs) > 0 {
		args = append(args, pkgs...)
	} else if opts.race && module == "." {
		args = append(args, "./extensions/...", "./tests/compat/...")
	} else {
		// tests/arch includes sequential cold builds of physically independent
		// checkouts. Give the package time to finish all gates on a shared host.
		if module == "." && !short {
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
	gate := verifyMode(stdout, events, short)
	if gate != nil {
		_, _ = io.Copy(io.Discard, stdout)
	}
	return errors.Join(gate, cmd.Wait())
}

func run(opts runOptions) error {
	switch opts.tier {
	case "l1", "l2", "l3":
	default:
		return fmt.Errorf("unknown testgate tier %q (want l1, l2, or l3)", opts.tier)
	}
	if opts.tier == "l3" && os.Getenv("DOKIDOKI_TEST_MONGODB_URI") == "" {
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
	evidence, err := os.MkdirTemp(dir, "run-"+opts.tier+"-")
	if err != nil {
		return err
	}
	fmt.Println("Test result files:", evidence)
	var failures []error
	switch opts.tier {
	case "l1":
		targets := opts.pkgs
		if len(targets) == 0 {
			targets = []string{"./tests/arch"}
		}
		if err = runModule(root, evidence, ".", "product-l1", opts, true, targets); err != nil {
			failures = append(failures, fmt.Errorf("product-l1: %w", err))
		}
	case "l2":
		if len(opts.pkgs) == 0 {
			return errors.New("l2 tier requires -pkgs")
		}
		if err = runModule(root, evidence, ".", "product-l2", opts, false, opts.pkgs); err != nil {
			failures = append(failures, fmt.Errorf("product-l2: %w", err))
		}
	case "l3":
		for _, m := range []struct{ dir, name string }{{"kernel", "kernel"}, {"contracts", "contracts"}, {".", "product"}} {
			if err = runModule(root, evidence, m.dir, m.name, opts, false, nil); err != nil {
				failures = append(failures, fmt.Errorf("%s: %w", m.name, err))
			}
		}
	}
	return errors.Join(failures...)
}

func splitPackages(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []string
	for part := range strings.SplitSeq(raw, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func main() {
	race := flag.Bool("race", false, "run tests with the race detector")
	tier := flag.String("tier", "l3", "verification tier: l1 (fast Mongo-free static/leaf), l2 (targeted batch), l3 (full release gate)")
	pkgs := flag.String("pkgs", "", "comma-separated package patterns for l1 or l2 tiers")
	runRegex := flag.String("run", "", "optional Go test -run filter for l1 or l2 tiers")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	opts := runOptions{
		tier:     strings.ToLower(strings.TrimSpace(*tier)),
		race:     *race,
		pkgs:     splitPackages(*pkgs),
		runRegex: strings.TrimSpace(*runRegex),
	}
	if err := run(opts); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
