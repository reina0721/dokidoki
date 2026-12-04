// Command testgate runs layered, graph-driven auto, or full uncached tests and rejects failures or unexpected skips.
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
	tier        string
	race        bool
	pkgs        []string
	runRegex    string
	leaves      []string
	changed     []string
	gitBase     string
	planOnly    bool
	withRemoval bool
	withMongo   bool
}

func goExecutable() string {
	if goCmd := os.Getenv("GO"); goCmd != "" {
		return goCmd
	}
	return "go"
}

func runModule(root, evidence, module, name string, opts runOptions, short bool, pkgs []string) error {
	events, err := os.Create(filepath.Join(evidence, name+".jsonl"))
	if err != nil {
		return err
	}
	defer events.Close()
	goCmd := goExecutable()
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

func runExtcatalog(root string, args ...string) error {
	cmdArgs := append([]string{"run", "./tools/extcatalog"}, args...)
	cmd := exec.Command(goExecutable(), cmdArgs...)
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Stdout = io.Discard
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail != "" {
			return fmt.Errorf("extcatalog %s: %w\n%s", strings.Join(args, " "), err, detail)
		}
		return fmt.Errorf("extcatalog %s: %w", strings.Join(args, " "), err)
	}
	return nil
}

func runL3(root, evidence string, opts runOptions) error {
	if os.Getenv("DOKIDOKI_TEST_MONGODB_URI") == "" {
		return errors.New("set DOKIDOKI_TEST_MONGODB_URI to a dedicated writable replica set before verifying the product")
	}
	var failures []error
	for _, m := range []struct{ dir, name string }{{"kernel", "kernel"}, {"contracts", "contracts"}, {".", "product"}} {
		if err := runModule(root, evidence, m.dir, m.name, opts, false, nil); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", m.name, err))
		}
	}
	return errors.Join(failures...)
}

func collectAutoInputs(root string, opts runOptions) ([]string, error) {
	var paths []string
	for _, leaf := range opts.leaves {
		if normalized := normalizeLeafFlag(leaf); normalized != "" {
			paths = append(paths, normalized+"/extension.json")
		}
	}
	paths = append(paths, opts.changed...)
	if len(paths) > 0 {
		return paths, nil
	}
	return gitChangedFiles(root, opts.gitBase)
}

func writePlanJSON(w io.Writer, plan ImpactPlan) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(plan)
}

func runAuto(root string, opts runOptions) error {
	inputs, err := collectAutoInputs(root, opts)
	if err != nil {
		return err
	}
	top, err := LoadTopology(root)
	if err != nil {
		return err
	}
	plan := top.Analyze(inputs)

	if opts.planOnly {
		return writePlanJSON(os.Stdout, plan)
	}
	if plan.Class == ImpactNone {
		fmt.Println("Impact class: none (no backend code/manifest inputs changed)")
		return nil
	}

	evidence, err := newEvidenceDir(root, "auto")
	if err != nil {
		return err
	}
	if planFile, err := os.Create(filepath.Join(evidence, "impact-plan.json")); err == nil {
		_ = writePlanJSON(planFile, plan)
		_ = planFile.Close()
	}
	fmt.Printf("Impact class: %s (leaves=%v downstream=%v profiles=%v)\n",
		plan.Class, plan.ChangedLeaves, plan.DownstreamLeaves, plan.AffectedProfiles)
	fmt.Println("Test result files:", evidence)

	if plan.Class == ImpactBaseL3 {
		fmt.Printf("Escalating to full L3 release gate: %s\n", strings.Join(plan.Reasons, "; "))
		return runL3(root, evidence, opts)
	}
	if opts.withMongo && os.Getenv("DOKIDOKI_TEST_MONGODB_URI") == "" {
		return errors.New("auto tier with -with-mongo requires DOKIDOKI_TEST_MONGODB_URI to be set (silent skips are forbidden)")
	}

	var failures []error
	// 1. Validate affected release catalogs (and OpenAPI 1:1 parity when HTTP routes are touched).
	for _, profile := range plan.AffectedProfiles {
		if err := runExtcatalog(root, "check", "-profile", profile); err != nil {
			failures = append(failures, err)
		}
	}
	if plan.NeedOpenAPICheck && slices.Contains(plan.AffectedProfiles, "serverfull") {
		if err := runExtcatalog(root, "openapi", "-profile", "serverfull"); err != nil {
			failures = append(failures, err)
		}
	}

	// 2. Always execute full-repo millisecond L1 static architecture guards.
	archOpts := opts
	archOpts.runRegex = ""
	archOpts.race = false
	if err := runModule(root, evidence, ".", "auto-arch-l1", archOpts, true, []string{"./tests/arch"}); err != nil {
		failures = append(failures, fmt.Errorf("auto-arch-l1: %w", err))
	}

	// 3. Run targeted unit/store test closure for S ∪ D ∪ affected catalogs.
	if len(plan.UnitTestPkgs) > 0 {
		unitOpts := opts
		unitOpts.runRegex = ""
		if err := runModule(root, evidence, ".", "auto-units", unitOpts, !opts.withMongo, plan.UnitTestPkgs); err != nil {
			failures = append(failures, fmt.Errorf("auto-units: %w", err))
		}
	}

	// 4. Run Mongo-free host assembly invariants for affected profiles.
	if plan.CompatStaticRun != "" {
		compatOpts := opts
		compatOpts.runRegex = plan.CompatStaticRun
		if err := runModule(root, evidence, ".", "auto-compat-static", compatOpts, false, []string{"./tests/compat"}); err != nil {
			failures = append(failures, fmt.Errorf("auto-compat-static: %w", err))
		}
	}

	// 5. Optional live MongoDB host contract tests.
	if opts.withMongo && plan.CompatMongoRun != "" {
		mongoOpts := opts
		mongoOpts.runRegex = plan.CompatMongoRun
		if err := runModule(root, evidence, ".", "auto-compat-mongo", mongoOpts, false, []string{"./tests/compat"}); err != nil {
			failures = append(failures, fmt.Errorf("auto-compat-mongo: %w", err))
		}
	}

	// 6. Optional O(|S|) single-leaf physical removal cold build verification.
	if opts.withRemoval && len(plan.RemovalLeafNames) > 0 {
		removalOpts := opts
		removalOpts.race = false
		removalOpts.runRegex = "^TestDomainExpressionPhysicalRemoval/(" + strings.Join(plan.RemovalLeafNames, "|") + ")$"
		if err := runModule(root, evidence, ".", "auto-removal", removalOpts, false, []string{"./tests/arch"}); err != nil {
			failures = append(failures, fmt.Errorf("auto-removal: %w", err))
		}
	}

	return errors.Join(failures...)
}

func newEvidenceDir(root, tier string) (string, error) {
	dir := filepath.Join(root, ".cache", "architecture-evidence", "ci")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	return os.MkdirTemp(dir, "run-"+tier+"-")
}

func run(opts runOptions) error {
	switch opts.tier {
	case "l1", "l2", "l3", "auto":
	default:
		return fmt.Errorf("unknown testgate tier %q (want l1, l2, l3, or auto)", opts.tier)
	}
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	if opts.tier == "auto" {
		return runAuto(root, opts)
	}
	if opts.tier == "l3" && os.Getenv("DOKIDOKI_TEST_MONGODB_URI") == "" {
		return errors.New("set DOKIDOKI_TEST_MONGODB_URI to a dedicated writable replica set before verifying the product")
	}
	evidence, err := newEvidenceDir(root, opts.tier)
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
		return runL3(root, evidence, opts)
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
	tier := flag.String("tier", "l3", "verification tier: l1 (fast Mongo-free static/leaf), l2 (targeted batch), l3 (full release gate), auto (SPI/DAG graph-driven incremental gate)")
	pkgs := flag.String("pkgs", "", "comma-separated package patterns for l1 or l2 tiers")
	runRegex := flag.String("run", "", "optional Go test -run filter for l1 or l2 tiers")
	leaves := flag.String("leaf", "", "comma-separated extension leaf dirs for auto tier (e.g. domains/site/secrets)")
	changed := flag.String("changed", "", "comma-separated changed file paths for auto tier")
	gitBase := flag.String("git-base", "HEAD", "git base ref used by auto tier when neither -leaf nor -changed is provided")
	planOnly := flag.Bool("plan-only", false, "print the computed auto-tier impact plan as JSON without running tests")
	withRemoval := flag.Bool("with-removal", false, "include O(|S|) single-leaf physical removal cold build checks in auto tier")
	withMongo := flag.Bool("with-mongo", false, "include MongoDB-backed unit and targeted host compat tests in auto tier")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	opts := runOptions{
		tier:        strings.ToLower(strings.TrimSpace(*tier)),
		race:        *race,
		pkgs:        splitPackages(*pkgs),
		runRegex:    strings.TrimSpace(*runRegex),
		leaves:      splitPackages(*leaves),
		changed:     splitPackages(*changed),
		gitBase:     strings.TrimSpace(*gitBase),
		planOnly:    *planOnly,
		withRemoval: *withRemoval,
		withMongo:   *withMongo,
	}
	if err := run(opts); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
