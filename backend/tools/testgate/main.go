// Command testgate runs layered, SPI-graph-driven auto, engine-neutral full,
// cold-build, or build-tagged external-adapter tests with orthogonal
// timeout/signal/exit accounting and zero-skip enforcement.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/reina0721/dokidoki/backend/tools/internal/spigraph"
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
	sourceOnly := map[string]bool{}
	packages, tests, passed := 0, 0, 0
	var failures []error
	for {
		var ev struct {
			event
			Output string
		}
		if err := decoder.Decode(&ev); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return fmt.Errorf("invalid Go test event: %w", err)
		}
		key := testID{ev.Package, ev.Test}
		switch ev.Action {
		case "output":
			// go test -json reports packages with no test files as a package
			// skip. A skipped test or an unexplained package skip still fails.
			if ev.Test == "" && ev.Output == "?   \t"+ev.Package+"\t[no test files]\n" {
				sourceOnly[ev.Package] = true
			}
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
			if err := encoder.Encode(ev.event); err != nil {
				return err
			}
			emptyPackage := ev.Test == "" && sourceOnly[ev.Package]
			if ev.Test == "" {
				delete(sourceOnly, ev.Package)
			}
			if ev.Action == "fail" || (ev.Action == "skip" && !allowShortSkips && !emptyPackage) {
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
	tier          string
	adapter       string
	race          bool
	skipCold      bool
	pkgs          []string
	runRegex      string
	tags          string
	extraEnv      []string
	leaves        []string
	changed       []string
	gitBase       string
	planOnly      bool
	moduleTimeout time.Duration
}

func goExecutable() string {
	if goCmd := os.Getenv("GO"); goCmd != "" {
		return goCmd
	}
	return "go"
}

func runModule(ctx context.Context, root, evidence, module, name string, opts runOptions, short bool, pkgs []string) error {
	events, err := os.Create(filepath.Join(evidence, name+".jsonl"))
	if err != nil {
		return err
	}
	defer events.Close()
	goCmd := goExecutable()
	args := []string{"test", "-count=1", "-json"}
	if opts.tags != "" {
		args = append(args, "-tags", opts.tags)
	}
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
		timeout := "20m"
		if runtime.GOOS == "windows" {
			timeout = "30m"
		}
		args = append(args, "-timeout="+timeout, "./cmd/...", "./extensions/...", "./tests/compat/...")
	} else if opts.skipCold && module == "." {
		args = append(args, "./cmd/...", "./extensions/...", "./tools/...", "./tests/arch", "./tests/compat/...", "./tests/support/...")
	} else {
		if module == "." {
			timeout := "20m"
			if runtime.GOOS == "windows" {
				timeout = "30m"
			}
			args = append(args, "-timeout="+timeout)
		}
		args = append(args, "./...")
	}

	var timedOut, interrupted atomic.Bool
	runCtx := ctx
	var cancel context.CancelFunc = func() {}
	if opts.moduleTimeout > 0 {
		runCtx, cancel = context.WithTimeout(ctx, opts.moduleTimeout)
	}
	defer cancel()

	cmd := exec.Command(goCmd, args...)
	cmd.Dir = filepath.Join(root, module)
	if len(opts.extraEnv) > 0 {
		cmd.Env = append(os.Environ(), opts.extraEnv...)
	}
	cmd.Stderr = os.Stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}

	doneWatch := make(chan struct{})
	go func() {
		select {
		case <-runCtx.Done():
			if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
				timedOut.Store(true)
			} else if ctx.Err() != nil {
				interrupted.Store(true)
			}
			terminateProcessTree(cmd.Process)
		case <-doneWatch:
		}
	}()

	gate := verifyMode(stdout, events, short)
	if gate != nil {
		_, _ = io.Copy(io.Discard, stdout) // Drain remaining pipe output so child can exit cleanly.
	}
	waitErr := cmd.Wait()
	close(doneWatch)

	exitCode := 0
	if cmd.ProcessState != nil {
		exitCode = cmd.ProcessState.ExitCode()
	}
	outcome := SubprocessOutcome{
		TimedOut:    timedOut.Load(),
		Interrupted: interrupted.Load(),
		ExitCode:    exitCode,
		WaitErr:     waitErr,
	}
	var procErr error
	if outcome.Failed() {
		procErr = fmt.Errorf("subprocess %s failed (%s)", name, outcome.FormatFacts())
	}
	return errors.Join(gate, procErr)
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

// runVerify runs the zero-external-database core verification gate across all
// three Go modules (kernel, contracts, product).
func runVerify(ctx context.Context, root, evidence string, opts runOptions) error {
	var failures []error
	for _, m := range []struct{ dir, name string }{{"kernel", "kernel"}, {"contracts", "contracts"}, {".", "product"}} {
		if err := runModule(ctx, root, evidence, m.dir, m.name, opts, false, nil); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", m.name, err))
		}
	}
	return errors.Join(failures...)
}

func runCold(ctx context.Context, root, evidence string, opts runOptions) error {
	coldOpts := opts
	coldOpts.race = false
	coldOpts.skipCold = false
	return runModule(ctx, root, evidence, ".", "arch-cold", coldOpts, false, []string{"./tests/archcold"})
}

func runAdapter(ctx context.Context, root, evidence string, opts runOptions) error {
	var failures []error
	switch strings.ToLower(strings.TrimSpace(opts.adapter)) {
	case "postgres", "postgresql":
		if strings.TrimSpace(os.Getenv("DOKIDOKI_TEST_POSTGRES_URI")) == "" {
			return errors.New("adapter=postgres requires DOKIDOKI_TEST_POSTGRES_URI to point at a writable PostgreSQL instance")
		}
		pgOpts := opts
		pgOpts.tags = "postgres"
		pgOpts.runRegex = ""
		if err := runModule(ctx, root, evidence, ".", "adapter-postgres-drivers", pgOpts, false, []string{
			"./extensions/integrations/datastore_postgres/...",
			"./extensions/system/controlconfig/...",
		}); err != nil {
			failures = append(failures, fmt.Errorf("adapter-postgres-drivers: %w", err))
		}
		compatOpts := pgOpts
		compatOpts.runRegex = "^(TestDynamicMigrationSQLitePostgresRoundtrip|TestStatelessHAPostgresRejectsEmbeddedLocalViaConsole)$"
		if err := runModule(ctx, root, evidence, ".", "adapter-postgres-compat", compatOpts, false, []string{"./tests/compat"}); err != nil {
			failures = append(failures, fmt.Errorf("adapter-postgres-compat: %w", err))
		}
		confOpts := pgOpts
		confOpts.extraEnv = append(slices.Clone(opts.extraEnv), "DOKIDOKI_TEST_DATASTORE_DRIVER=postgresql")
		if err := runModule(ctx, root, evidence, ".", "adapter-postgres-conformance", confOpts, false, []string{
			"./extensions/domains/identity/rbac/internal/store",
			"./extensions/domains/community/blocking/internal/store",
		}); err != nil {
			failures = append(failures, fmt.Errorf("adapter-postgres-conformance: %w", err))
		}
		return errors.Join(failures...)

	case "mongo", "mongodb":
		if strings.TrimSpace(os.Getenv("DOKIDOKI_TEST_MONGODB_URI")) == "" {
			return errors.New("adapter=mongodb requires DOKIDOKI_TEST_MONGODB_URI to point at a dedicated writable MongoDB replica set")
		}
		mongoOpts := opts
		mongoOpts.tags = "mongodb"
		mongoOpts.runRegex = ""
		if err := runModule(ctx, root, evidence, ".", "adapter-mongodb-drivers", mongoOpts, false, []string{
			"./extensions/integrations/datastore_mongo/...",
			"./tests/support/mongotest",
			"./tools/retentionviews",
		}); err != nil {
			failures = append(failures, fmt.Errorf("adapter-mongodb-drivers: %w", err))
		}
		compatOpts := mongoOpts
		compatOpts.runRegex = "^(TestQAEscrowLiveTwoMongoServers|TestDataMaintenanceCommandUsesOnlySelectedDatabaseWork|TestMailDeliveryReviewCommandHasOnlyReceiptAccess|TestVideoIndexOperatorAndWorkerRecoverLegacyInventory|TestDynamicMigrationSQLiteMongoRoundtrip|TestStatelessHAMongoRejectsEmbeddedLocalViaConsole)$"
		if err := runModule(ctx, root, evidence, ".", "adapter-mongodb-compat", compatOpts, false, []string{"./tests/compat"}); err != nil {
			failures = append(failures, fmt.Errorf("adapter-mongodb-compat: %w", err))
		}
		confOpts := mongoOpts
		confOpts.extraEnv = append(slices.Clone(opts.extraEnv), "DOKIDOKI_TEST_DATASTORE_DRIVER=mongodb")
		if err := runModule(ctx, root, evidence, ".", "adapter-mongodb-conformance", confOpts, false, []string{
			"./extensions/domains/identity/rbac/internal/store",
			"./extensions/domains/community/blocking/internal/store",
		}); err != nil {
			failures = append(failures, fmt.Errorf("adapter-mongodb-conformance: %w", err))
		}
		return errors.Join(failures...)

	default:
		return fmt.Errorf("unknown adapter %q (want postgres or mongodb)", opts.adapter)
	}
}

func collectAutoInputs(root string, opts runOptions) ([]string, error) {
	var paths []string
	for _, leaf := range opts.leaves {
		if normalized := spigraph.NormalizeLeafFlag(leaf); normalized != "" {
			paths = append(paths, normalized+"/extension.json")
		}
	}
	paths = append(paths, opts.changed...)
	if len(paths) > 0 {
		return paths, nil
	}
	return spigraph.GitChangedFiles(root, opts.gitBase)
}

func writePlanJSON(w io.Writer, plan spigraph.ImpactPlan) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(plan)
}

func newEvidenceDir(root, tier string) (string, error) {
	dir := filepath.Join(root, ".cache", "architecture-evidence", "ci")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	return os.MkdirTemp(dir, "run-"+tier+"-")
}

func runAuto(ctx context.Context, root string, opts runOptions) error {
	inputs, err := collectAutoInputs(root, opts)
	if err != nil {
		return err
	}
	top, err := spigraph.LoadTopology(root)
	if err != nil {
		return err
	}
	plan := top.Analyze(inputs)

	if opts.planOnly {
		return writePlanJSON(os.Stdout, plan)
	}
	if plan.Class == spigraph.ImpactNone {
		fmt.Println("Impact class: none (no backend code/manifest inputs changed)")
		return nil
	}

	evidence, err := newEvidenceDir(root, "auto")
	if err != nil {
		return err
	}
	if planFile, openErr := os.Create(filepath.Join(evidence, "impact-plan.json")); openErr == nil {
		_ = writePlanJSON(planFile, plan) // Best-effort diagnostic artifact write.
		_ = planFile.Close()              // File holds only non-authoritative diagnostic JSON.
	}
	fmt.Printf("Impact class: %s (leaves=%v downstream=%v profiles=%v)\n",
		plan.Class, plan.ChangedLeaves, plan.DownstreamLeaves, plan.AffectedProfiles)
	fmt.Println("Test result files:", evidence)

	if plan.Class == spigraph.ImpactBaseL3 {
		fmt.Printf("Escalating to full zero-DB core verify gate: %s\n", strings.Join(plan.Reasons, "; "))
		return runVerify(ctx, root, evidence, opts)
	}

	var failures []error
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

	archOpts := opts
	archOpts.runRegex = ""
	archOpts.race = false
	if err := runModule(ctx, root, evidence, ".", "auto-arch-l1", archOpts, false, []string{"./tests/arch"}); err != nil {
		failures = append(failures, fmt.Errorf("auto-arch-l1: %w", err))
	}

	if len(plan.UnitTestPkgs) > 0 {
		unitOpts := opts
		unitOpts.runRegex = ""
		if err := runModule(ctx, root, evidence, ".", "auto-units", unitOpts, false, plan.UnitTestPkgs); err != nil {
			failures = append(failures, fmt.Errorf("auto-units: %w", err))
		}
	}

	if plan.CompatStaticRun != "" {
		compatOpts := opts
		compatOpts.runRegex = plan.CompatStaticRun
		if err := runModule(ctx, root, evidence, ".", "auto-compat-static", compatOpts, false, []string{"./tests/compat"}); err != nil {
			failures = append(failures, fmt.Errorf("auto-compat-static: %w", err))
		}
	}

	if plan.CompatLiveRun != "" {
		liveOpts := opts
		liveOpts.runRegex = plan.CompatLiveRun
		if err := runModule(ctx, root, evidence, ".", "auto-compat-live", liveOpts, false, []string{"./tests/compat"}); err != nil {
			failures = append(failures, fmt.Errorf("auto-compat-live: %w", err))
		}
	}

	return errors.Join(failures...)
}

func run(ctx context.Context, opts runOptions) error {
	switch opts.tier {
	case "l1", "l2", "l3", "verify", "cold", "adapter", "auto":
	default:
		return fmt.Errorf("unknown testgate tier %q (want l1, l2, verify, cold, adapter, or auto)", opts.tier)
	}
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	if opts.tier == "auto" {
		return runAuto(ctx, root, opts)
	}
	evidence, err := newEvidenceDir(root, opts.tier)
	if err != nil {
		return err
	}
	fmt.Println("Test result files:", evidence)
	switch opts.tier {
	case "l1":
		targets := opts.pkgs
		if len(targets) == 0 {
			targets = []string{"./tests/arch"}
		}
		return runModule(ctx, root, evidence, ".", "product-l1", opts, false, targets)
	case "l2":
		if len(opts.pkgs) == 0 {
			return errors.New("l2 tier requires -pkgs")
		}
		return runModule(ctx, root, evidence, ".", "product-l2", opts, false, opts.pkgs)
	case "cold":
		return runCold(ctx, root, evidence, opts)
	case "adapter":
		return runAdapter(ctx, root, evidence, opts)
	case "verify", "l3":
		return runVerify(ctx, root, evidence, opts)
	}
	return nil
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
	tier := flag.String("tier", "verify", "verification tier: l1 (pure static arch), l2 (targeted batch), verify (zero-DB full core), cold (O(1) archcold proofs), adapter (external engine suite), auto (SPI/DAG incremental gate)")
	adapter := flag.String("adapter", "", "external storage adapter for -tier=adapter (postgres or mongodb)")
	skipCold := flag.Bool("skip-cold", false, "exclude ./tests/archcold from -tier=verify when CI runs arch-cold in parallel")
	pkgs := flag.String("pkgs", "", "comma-separated package patterns for l1 or l2 tiers")
	runRegex := flag.String("run", "", "optional Go test -run filter for l1 or l2 tiers")
	leaves := flag.String("leaf", "", "comma-separated extension leaf dirs for auto tier")
	changed := flag.String("changed", "", "comma-separated changed file paths for auto tier")
	gitBase := flag.String("git-base", "HEAD", "git base ref used by auto tier when neither -leaf nor -changed is provided")
	planOnly := flag.Bool("plan-only", false, "print computed auto-tier impact plan as JSON without running tests")
	moduleTimeout := flag.Duration("module-timeout", 0, "optional hard wall-clock deadline per go test invocation")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	opts := runOptions{
		tier:          strings.ToLower(strings.TrimSpace(*tier)),
		adapter:       strings.ToLower(strings.TrimSpace(*adapter)),
		race:          *race,
		skipCold:      *skipCold,
		pkgs:          splitPackages(*pkgs),
		runRegex:      strings.TrimSpace(*runRegex),
		leaves:        splitPackages(*leaves),
		changed:       splitPackages(*changed),
		gitBase:       strings.TrimSpace(*gitBase),
		planOnly:      *planOnly,
		moduleTimeout: *moduleTimeout,
	}
	if err := run(ctx, opts); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
