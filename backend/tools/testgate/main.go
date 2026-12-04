// Command testgate verifies the full workspace or the Mongo-independent SQLite release.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
)

type gate struct {
	root, evidence, edition, goCmd string
	race                           bool
}

func (g gate) command(dir string, args ...string) *exec.Cmd {
	cmd := exec.Command(g.goCmd, args...)
	cmd.Dir = filepath.Join(g.root, dir)
	cmd.Env = append(cmd.Environ(), "DOKIDOKI_EDITION_EVIDENCE="+g.evidence, "DOKIDOKI_SCENARIO_EDITION="+g.edition)
	if g.race {
		cmd.Env = append(cmd.Env, "CGO_ENABLED=1")
	}
	return cmd
}

func (g gate) flags(verb string) []string {
	args := []string{verb}
	if g.race {
		args = append(args, "-race")
	}
	return args
}

// Leave a private diagnostic file on failure. Compact terminal JSON never contains test output.
func (g gate) logged(name string, work func(*os.File) error) error {
	path := filepath.Join(g.evidence, name+".log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if err = errors.Join(work(f), f.Close()); err != nil {
		return fmt.Errorf("%s (diagnostics in %s): %w", name, path, err)
	}
	return os.Remove(path)
}

type pkg struct {
	ImportPath                string
	TestGoFiles, XTestGoFiles []string
}

func inventory(input io.Reader) ([]pkg, []string, error) {
	dec := json.NewDecoder(input)
	var all []pkg
	var tested []string
	seen := make(map[string]bool)
	for {
		var p pkg
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, nil, err
		}
		if p.ImportPath == "" || seen[p.ImportPath] {
			return nil, nil, fmt.Errorf("empty or duplicated package import path %q", p.ImportPath)
		}
		seen[p.ImportPath] = true
		all = append(all, p)
		if len(p.TestGoFiles)+len(p.XTestGoFiles) > 0 {
			tested = append(tested, p.ImportPath)
		}
	}
	if len(tested) == 0 {
		return nil, nil, errors.New("module contains no packages with test sources")
	}
	slices.Sort(tested)
	return all, tested, nil
}

func writeJSON(path string, data any) error {
	b, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0600)
}

type module struct{ dir, name string }

var modules = []module{{"kernel", "kernel"}, {"contracts", "contracts"}, {".", "product"}}

func (g gate) prepare(m module) ([]string, error) {
	if err := g.logged(m.name+"-build", func(log *os.File) error {
		cmd := g.command(m.dir, append(g.flags("build"), "./...")...)
		cmd.Stdout, cmd.Stderr = log, log
		return cmd.Run()
	}); err != nil {
		return nil, err
	}
	var tested []string
	err := g.logged(m.name+"-list", func(log *os.File) error {
		var out bytes.Buffer
		cmd := g.command(m.dir, append(g.flags("list"), "-json=ImportPath,TestGoFiles,XTestGoFiles", "./...")...)
		cmd.Stdout, cmd.Stderr = &out, log
		if err := cmd.Run(); err != nil {
			return err
		}
		all, pkgs, err := inventory(&out)
		if err != nil {
			return err
		}
		tested = pkgs
		return writeJSON(filepath.Join(g.evidence, m.name+"-packages.json"), all)
	})
	return tested, err
}

// Keep explicit import lists below Windows' command-line limit, including Go flags and paths.
func batches(packages []string) [][]string {
	const limit = 16000
	var result [][]string
	start, chars := 0, 0
	for i, pkg := range packages {
		if chars+len(pkg)+1 > limit && i != start {
			result = append(result, packages[start:i])
			start, chars = i, 0
		}
		chars += len(pkg) + 1
	}
	if start < len(packages) {
		result = append(result, packages[start:])
	}
	return result
}

func (g gate) test(m module, name string, packages []string, selector string, required []testID) error {
	f, err := os.OpenFile(filepath.Join(g.evidence, name+".jsonl"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	var a audit
	runErr := g.logged(name, func(log *os.File) error {
		var failures []error
		for _, batch := range batches(packages) {
			args := append(g.flags("test"), "-count=1", "-json")
			if m.dir == "." {
				args = append(args, "-timeout=30m")
			}
			if selector != "" {
				args = append(args, "-run", selector)
			}
			cmd := g.command(m.dir, append(args, batch...)...)
			cmd.Stderr = log
			out, err := cmd.StdoutPipe()
			if err != nil {
				return err
			}
			if err = cmd.Start(); err != nil {
				return err
			}
			checked := a.read(out, f, log)
			if checked != nil {
				// The decoder can stop before EOF on malformed JSON or a write error.
				_, _ = io.Copy(log, out)
			}
			failures = append(failures, checked, cmd.Wait())
		}
		ids := slices.Clone(required)
		for _, pkg := range packages {
			ids = append(ids, testID{pkg: pkg})
		}
		return errors.Join(append(failures, a.complete(), a.require(ids))...)
	})
	return errors.Join(runErr, f.Close())
}

func (g gate) verify() error {
	ids, err := wireIDs(g.root, g.edition)
	if err != nil {
		return err
	}
	product := module{".", "product"}
	if g.edition == "sqlite" {
		packages := []string{editionsPackage}
		scenarioErr := g.test(product, "sqlite-scenarios", packages, "^"+scenarios+"$/^sqlite$", scenarioIDs("sqlite"))
		wireErr := g.test(product, "sqlite-wire", packages, "^"+wire+"$", ids)
		return errors.Join(scenarioErr, wireErr, verifyRelease(g.evidence, "sqlite"))
	}
	list := make(map[module][]string)
	var failures []error
	for _, m := range modules {
		pkgs, err := g.prepare(m)
		if err != nil {
			failures = append(failures, err)
		} else {
			list[m] = pkgs
		}
	}
	for _, m := range modules {
		if len(list[m]) == 0 {
			continue // prepare has already recorded the failed build or inventory.
		}
		var required []testID
		if m == product {
			required = append(scenarioIDs("mongo"), ids...)
		}
		failures = append(failures, g.test(m, m.name, list[m], "", required))
	}
	return errors.Join(append(failures, verifyRelease(g.evidence, "mongo"))...)
}

func options(edition string, race bool, mongoURI string) error {
	switch edition {
	case "mongo":
		if mongoURI == "" {
			return errors.New("set DOKIDOKI_TEST_MONGODB_URI to a dedicated writable replica set before verifying the workspace")
		}
	case "sqlite":
		if race {
			return errors.New("-race covers all three modules, including Mongo tests; use -edition mongo -race with a dedicated writable replica set")
		}
	default:
		return fmt.Errorf("unknown edition %q; use mongo or sqlite", edition)
	}
	return nil
}

func run(edition string, race bool) error {
	if err := options(edition, race, os.Getenv("DOKIDOKI_TEST_MONGODB_URI")); err != nil {
		return err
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
	goCmd := os.Getenv("GO")
	if goCmd == "" {
		goCmd = "go"
	}
	fmt.Println("Test result files:", evidence)
	result := (gate{root: root, evidence: evidence, edition: edition, race: race, goCmd: goCmd}).verify()
	report := struct {
		Edition string `json:"edition"`
		Race    bool   `json:"race"`
		Passed  bool   `json:"passed"`
		Error   string `json:"error,omitempty"`
	}{Edition: edition, Race: race, Passed: result == nil}
	if result != nil {
		report.Error = result.Error()
	}
	return errors.Join(result, writeJSON(filepath.Join(evidence, "result.json"), report))
}

func main() {
	edition := flag.String("edition", "mongo", "verify the workspace (mongo) or the Mongo-independent SQLite release (sqlite)")
	race := flag.Bool("race", false, "build and verify every package of all three modules with the race detector")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*edition, *race); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
