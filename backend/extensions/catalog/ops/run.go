package ops

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

// CatalogWithOverrides overlays CLI-parsed configuration keys onto the profile's
// underlying configuration source without mutating process environment variables.
func CatalogWithOverrides(overrides map[string]string) assemble.Catalog {
	cat := Catalog()
	if len(overrides) == 0 {
		return cat
	}
	orig := cat.NewBindings
	cat.NewBindings = func(c *assemble.Catalog) {
		if orig != nil {
			orig(c)
		}
		base := c.Source
		c.Source = func(ctx context.Context, keys []string) (map[string]string, error) {
			var out map[string]string
			if base != nil {
				var err error
				out, err = base(ctx, keys)
				if err != nil {
					return nil, err
				}
			}
			if out == nil {
				out = make(map[string]string, len(overrides))
			}
			for _, k := range keys {
				if v, ok := overrides[k]; ok {
					out[k] = v
				}
			}
			return out, nil
		}
	}
	return cat
}

// Run executes the selected offline operations using environment configuration.
func Run(ctx context.Context, diagnostics io.Writer) error {
	return RunWithOverrides(ctx, nil, diagnostics)
}

// RunWithOverrides executes one-shot offline operations with explicit setting overrides.
func RunWithOverrides(ctx context.Context, overrides map[string]string, diagnostics io.Writer) (err error) {
	cat := CatalogWithOverrides(overrides)
	phase := "assemble"
	defer func() {
		if err == nil || diagnostics == nil {
			return
		}
		fields := []slog.Attr{slog.String("profile", cat.Profile.ID), slog.String("phase", phase)}
		if ids := assemble.MissingSelectedUnits(err); len(ids) > 0 {
			fields = append(fields, slog.Any("missing_units", ids))
		}
		if owner, field, ok := assemble.ConfigurationLocation(err); ok {
			fields = append(fields, slog.String("owner", owner))
			if field != "" {
				fields = append(fields, slog.String("field", field))
			}
		}
		slog.New(slog.NewJSONHandler(diagnostics, nil)).LogAttrs(context.Background(), slog.LevelError, "ops failed", fields...)
	}()
	plan, err := assemble.Build(ctx, cat, nil)
	if err != nil {
		return err
	}
	phase = "host"
	app, err := host.New(plan, host.Options{OneShot: true})
	if err != nil {
		return err
	}
	phase = "run"
	if err = app.Start(ctx); err != nil {
		return err
	}
	cause := ctx.Err()
	if cause == nil {
		phase = "stop"
	}
	drain, cancel := context.WithTimeout(context.WithoutCancel(ctx), 25*time.Second)
	defer cancel()
	return errors.Join(cause, app.Stop(drain))
}

// RunCLI parses dokidoki-ops subcommands and flags, printing usage without touching
// storage on --help and safely reading secrets from stdin or file when requested.
func RunCLI(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if stdout == nil {
		stdout = io.Discard
	}
	if stderr == nil {
		stderr = io.Discard
	}
	isGoTestHarness := len(args) > 0
	for _, a := range args {
		if !strings.HasPrefix(a, "-test.") {
			isGoTestHarness = false
			break
		}
	}
	if isGoTestHarness {
		return Run(ctx, stderr)
	}
	if len(args) == 0 {
		writeRootUsage(stderr)
		return errors.New("subcommand required")
	}
	switch args[0] {
	case "-h", "--help", "help":
		writeRootUsage(stdout)
		return nil
	case "account":
		overrides, help, err := parseAccountArgs(args[1:], stdin, stdout, stderr)
		if err != nil || help {
			return err
		}
		return RunWithOverrides(ctx, overrides, stderr)
	case "maintenance":
		overrides, help, err := parseMaintenanceArgs(args[1:], stdout, stderr)
		if err != nil || help {
			return err
		}
		return RunWithOverrides(ctx, overrides, stderr)
	case "mail-delivery":
		overrides, help, err := parseMailDeliveryArgs(args[1:], stdout, stderr)
		if err != nil || help {
			return err
		}
		return RunWithOverrides(ctx, overrides, stderr)
	case "search-index":
		overrides, help, err := parseSearchIndexArgs(args[1:], stdout, stderr)
		if err != nil || help {
			return err
		}
		return RunWithOverrides(ctx, overrides, stderr)
	default:
		fmt.Fprintf(stderr, "unknown subcommand %q\n\n", args[0])
		writeRootUsage(stderr)
		return fmt.Errorf("unknown subcommand %q", args[0])
	}
}

func writeRootUsage(w io.Writer) {
	fmt.Fprint(w, `Usage: dokidoki-ops <subcommand> [flags]

Unified offline operations and break-glass maintenance CLI (dynamically controlconfig-aware).

Subcommands:
  account        Inspect super_admin quorum or execute break-glass account recovery
  maintenance    Run index drift inspection, sequence/counter reconciliation, or retention/asset inventory
  mail-delivery  Inspect or acknowledge unresolved verification mail delivery receipts
  search-index   Inspect backlog, advance inventory, or replay manual video search index intents

Run "dokidoki-ops <subcommand> --help" for subcommand flags.
`)
}

func parseAccountArgs(args []string, stdin io.Reader, stdout, stderr io.Writer) (map[string]string, bool, error) {
	fs := flag.NewFlagSet("dokidoki-ops account", flag.ContinueOnError)
	fs.SetOutput(stderr)
	action := fs.String("action", "", "operation action: inspect (default) or recover")
	uid := fs.Int64("uid", 0, "target public UID")
	email := fs.String("email", "", "target account email")
	grantSuperAdmin := fs.Bool("grant-super-admin", false, "grant super_admin role during recover")
	passwordStdin := fs.Bool("password-stdin", false, "read new recovery password from stdin")
	passwordFile := fs.String("password-file", "", "read new recovery password from file path")
	reset2FA := fs.Bool("reset-2fa", false, "disable broken 2FA factor and revoke sessions/PATs during recover")
	note := fs.String("note", "", "audit log note (max 300 runes)")
	if hasHelpArg(args) {
		fs.SetOutput(stdout)
		fs.Usage()
		return nil, true, nil
	}
	if err := fs.Parse(args); err != nil {
		return nil, false, err
	}
	if fs.NArg() > 0 {
		return nil, false, fmt.Errorf("unexpected positional arguments: %v", fs.Args())
	}
	if *passwordStdin && *passwordFile != "" {
		return nil, false, errors.New("specify at most one of --password-stdin or --password-file")
	}
	overrides := map[string]string{"OPS_TARGET": "account"}
	setFlags := visitedFlags(fs)
	if setFlags["action"] {
		overrides["ACCOUNTS_OPS_ACTION"] = *action
	}
	if setFlags["uid"] {
		overrides["ACCOUNTS_OPS_UID"] = strconv.FormatInt(*uid, 10)
	}
	if setFlags["email"] {
		overrides["ACCOUNTS_OPS_EMAIL"] = *email
	}
	if setFlags["grant-super-admin"] {
		overrides["ACCOUNTS_OPS_GRANT_SUPER_ADMIN"] = strconv.FormatBool(*grantSuperAdmin)
	}
	if setFlags["reset-2fa"] {
		overrides["ACCOUNTS_OPS_RESET_2FA"] = strconv.FormatBool(*reset2FA)
	}
	if setFlags["note"] {
		overrides["ACCOUNTS_OPS_NOTE"] = *note
	}
	if *passwordStdin {
		if stdin == nil {
			return nil, false, errors.New("stdin unavailable for --password-stdin")
		}
		raw, err := io.ReadAll(io.LimitReader(stdin, 4096))
		if err != nil {
			return nil, false, err
		}
		pw := strings.TrimRight(string(raw), "\r\n")
		if pw == "" {
			return nil, false, errors.New("empty password read from stdin")
		}
		overrides["ACCOUNTS_OPS_NEW_PASSWORD"] = pw
	} else if *passwordFile != "" {
		raw, err := os.ReadFile(*passwordFile)
		if err != nil {
			return nil, false, err
		}
		pw := strings.TrimRight(string(raw), "\r\n")
		if pw == "" {
			return nil, false, errors.New("empty password read from file")
		}
		overrides["ACCOUNTS_OPS_NEW_PASSWORD"] = pw
	}
	return overrides, false, nil
}

func parseMaintenanceArgs(args []string, stdout, stderr io.Writer) (map[string]string, bool, error) {
	fs := flag.NewFlagSet("dokidoki-ops maintenance", flag.ContinueOnError)
	fs.SetOutput(stderr)
	mode := fs.String("mode", "", "maintenance mode: inspect (default), plan, apply, verify, or retention")
	repair := fs.String("repair", "", "optional specific repair ID (e.g. relationships.counters, votes.counters, favorites.subscribers)")
	report := fs.String("report", "", "optional retention report ID (e.g. assets)")
	if hasHelpArg(args) {
		fs.SetOutput(stdout)
		fs.Usage()
		return nil, true, nil
	}
	if err := fs.Parse(args); err != nil {
		return nil, false, err
	}
	if fs.NArg() > 0 {
		return nil, false, fmt.Errorf("unexpected positional arguments: %v", fs.Args())
	}
	overrides := map[string]string{"OPS_TARGET": "maintenance"}
	setFlags := visitedFlags(fs)
	if setFlags["mode"] {
		overrides["MAINTENANCE_MODE"] = *mode
	}
	if setFlags["repair"] {
		overrides["MAINTENANCE_REPAIR"] = *repair
	}
	if setFlags["report"] {
		overrides["MAINTENANCE_REPORT"] = *report
	}
	return overrides, false, nil
}

func parseMailDeliveryArgs(args []string, stdout, stderr io.Writer) (map[string]string, bool, error) {
	fs := flag.NewFlagSet("dokidoki-ops mail-delivery", flag.ContinueOnError)
	fs.SetOutput(stderr)
	action := fs.String("action", "", "delivery action: list (default) or acknowledge")
	before := fs.String("before", "", "RFC3339/RFC3339Nano UTC cutoff timestamp")
	id := fs.String("id", "", "receipt ID (cursor for list, target ID for acknowledge; 24-hex or UUID)")
	revision := fs.Int64("revision", 0, "expected receipt revision for acknowledge")
	if hasHelpArg(args) {
		fs.SetOutput(stdout)
		fs.Usage()
		return nil, true, nil
	}
	if err := fs.Parse(args); err != nil {
		return nil, false, err
	}
	if fs.NArg() > 0 {
		return nil, false, fmt.Errorf("unexpected positional arguments: %v", fs.Args())
	}
	overrides := map[string]string{"OPS_TARGET": "mail-delivery"}
	setFlags := visitedFlags(fs)
	if setFlags["action"] {
		overrides["VERIFICATION_DELIVERY_ACTION"] = *action
	}
	if setFlags["before"] {
		overrides["VERIFICATION_DELIVERY_BEFORE"] = *before
	}
	if setFlags["id"] {
		overrides["VERIFICATION_DELIVERY_ID"] = *id
	}
	if setFlags["revision"] {
		overrides["VERIFICATION_DELIVERY_REVISION"] = strconv.FormatInt(*revision, 10)
	}
	return overrides, false, nil
}

func parseSearchIndexArgs(args []string, stdout, stderr io.Writer) (map[string]string, bool, error) {
	fs := flag.NewFlagSet("dokidoki-ops search-index", flag.ContinueOnError)
	fs.SetOutput(stderr)
	action := fs.String("action", "", "index action: status (default), manual, inventory, or replay")
	id := fs.Int64("id", 0, "video ID cursor for manual or target ID for replay")
	if hasHelpArg(args) {
		fs.SetOutput(stdout)
		fs.Usage()
		return nil, true, nil
	}
	if err := fs.Parse(args); err != nil {
		return nil, false, err
	}
	if fs.NArg() > 0 {
		return nil, false, fmt.Errorf("unexpected positional arguments: %v", fs.Args())
	}
	overrides := map[string]string{"OPS_TARGET": "search-index"}
	setFlags := visitedFlags(fs)
	if setFlags["action"] {
		overrides["VIDEO_INDEX_REPAIR_ACTION"] = *action
	}
	if setFlags["id"] {
		overrides["VIDEO_INDEX_REPAIR_ID"] = strconv.FormatInt(*id, 10)
	}
	return overrides, false, nil
}

func hasHelpArg(args []string) bool {
	for _, a := range args {
		if a == "-h" || a == "--help" || a == "help" {
			return true
		}
	}
	return false
}

func visitedFlags(fs *flag.FlagSet) map[string]bool {
	out := map[string]bool{}
	fs.Visit(func(f *flag.Flag) {
		out[f.Name] = true
	})
	return out
}
