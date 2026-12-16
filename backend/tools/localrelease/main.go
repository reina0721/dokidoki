// Command localrelease builds, audits, and packages Universal Update Source Schema v2 feeds.
package main

import (
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

const modulePath = "github.com/reina0721/dokidoki/backend"
const stampPkg = modulePath + "/contracts/infra/release"

var buildFlags = []string{"-mod=readonly", "-trimpath", "-buildvcs=false", "-ldflags=-w"}

func buildFlagsWithStamp(version, channel, revision, component string) []string {
	if version == "" {
		return slices.Clone(buildFlags)
	}
	if component == "" {
		component = "dokidoki-server"
	}
	ldflags := "-w" +
		" -X " + stampPkg + ".stampedVersion=" + version +
		" -X " + stampPkg + ".stampedChannel=" + channel +
		" -X " + stampPkg + ".stampedRevision=" + revision +
		" -X " + stampPkg + ".stampedComponent=" + component
	return []string{"-mod=readonly", "-trimpath", "-buildvcs=false", "-ldflags=" + ldflags}
}

type target struct{ OS, Arch string }

func (t target) name() string { return t.OS + "-" + t.Arch }
func (t target) suffix() string {
	if t.OS == "windows" {
		return ".exe"
	}
	return ""
}

type module struct {
	Path    string
	Version string
	Sum     string
}
type artifact struct {
	Command, Profile, File, SHA256, GoVersion, SourceSHA256, ProfileSHA256, BindingSHA256 string
	Bytes                                                                                 int64
	Modules                                                                               []module
}
type source struct {
	Revision string
	Dirty    *bool
}
type manifest struct {
	Format     int
	Target     target
	Source     source
	CGOEnabled string
	BuildFlags []string
	Binaries   []artifact
}

type stringListFlag []string

func (f *stringListFlag) String() string { return strings.Join(*f, ",") }
func (f *stringListFlag) Set(v string) error {
	*f = append(*f, v)
	return nil
}

func digest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() {
		// Closing read-only input file after SHA-256 hashing requires no extra handling.
		_ = f.Close()
	}()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func writeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0644)
}

func versionControl() (source, error) {
	gitRoot := exec.Command("git", "rev-parse", "--show-toplevel")
	root, err := gitRoot.Output()
	if err != nil {
		if _, statErr := os.Stat("../.git"); statErr == nil {
			return source{}, errors.New("cannot identify Git checkout")
		}
		return source{Revision: "source-archive"}, nil
	}
	cmd := exec.Command("git", "-C", strings.TrimSpace(string(root)), "rev-parse", "--verify", "HEAD")
	head, err := cmd.Output()
	if err != nil {
		return source{}, err
	}
	status, err := exec.Command("git", "-C", strings.TrimSpace(string(root)), "status", "--porcelain=v1", "--untracked-files=normal").Output()
	if err != nil {
		return source{}, err
	}
	dirty := len(status) > 0
	return source{strings.TrimSpace(string(head)), &dirty}, nil
}

// A release always uses the target's documented baseline ISA. Extra build flags
// supplied to ad-hoc development commands must not alter this selection.
func (t target) env() []string {
	return []string{"GOOS=" + t.OS, "GOARCH=" + t.Arch, "CGO_ENABLED=0", "GOFLAGS=", "GOEXPERIMENT=", "GOAMD64=v1", "GOARM64=v8.0"}
}

func tool(name string, env []string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stderr = os.Stderr
	return cmd
}
func goTool(env []string, args ...string) *exec.Cmd {
	goCmd := os.Getenv("GO")
	if goCmd == "" {
		goCmd = "go"
	}
	return tool(goCmd, env, args...)
}
func run(cmd *exec.Cmd) error { cmd.Stdout = os.Stdout; return cmd.Run() }

func componentForCommand(primaryComponent, cmdName string) string {
	if cmdName == "server" {
		if primaryComponent != "" {
			return primaryComponent
		}
		return "dokidoki-server"
	}
	return "dokidoki-" + cmdName
}

func build(t target, version, channel, primaryComponent string) error {
	env := t.env()
	if err := run(goTool([]string{"GOOS=" + runtime.GOOS, "GOARCH=" + runtime.GOARCH, "GOWORK=off", "GOFLAGS=", "GOEXPERIMENT=", "GOAMD64=v1", "GOARM64=v8.0"}, "run", "./tools/devgo", "--workspace", "check", "-goos", t.OS, "-goarch", t.Arch)); err != nil {
		return err
	}
	if err := os.MkdirAll("dist", 0755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp("dist", ".release-")
	if err != nil {
		return err
	}
	defer func() {
		// Temporary build staging directory is removed on exit once artifacts move into dist/.
		_ = os.RemoveAll(stage)
	}()
	inputs, err := inventory(env)
	if err != nil {
		return err
	}
	origin, err := versionControl()
	if err != nil {
		return err
	}
	activeFlags := buildFlagsWithStamp(version, channel, origin.Revision, componentForCommand(primaryComponent, "server"))
	if version == "" {
		args := append([]string{"build"}, activeFlags...)
		args = append(args, "-o", stage+string(os.PathSeparator), "./cmd/...")
		if err = run(goTool(env, args...)); err != nil {
			return err
		}
	} else {
		for _, in := range inputs {
			cmdFlags := buildFlagsWithStamp(version, channel, origin.Revision, componentForCommand(primaryComponent, in.Command))
			outBin := filepath.Join(stage, in.Command+t.suffix())
			args := append([]string{"build"}, cmdFlags...)
			args = append(args, "-o", outBin, "./cmd/"+in.Command)
			if err = run(goTool(env, args...)); err != nil {
				return err
			}
		}
	}
	after, err := inventory(env)
	if err != nil {
		return err
	}
	if !slices.Equal(inputs, after) {
		return errors.New("command build inputs changed during release")
	}
	m := manifest{Format: 1, Target: t, Source: origin, CGOEnabled: "0", BuildFlags: activeFlags}
	for _, in := range inputs {
		filename := in.Command
		if in.Command == "server" {
			filename = "dokidoki"
		}
		filename += "-" + t.name() + t.suffix()
		path := filepath.Join(stage, filename)
		if err = os.Rename(filepath.Join(stage, in.Command+t.suffix()), path); err != nil {
			return err
		}
		info, err := buildinfo.ReadFile(path)
		if err != nil {
			return err
		}
		if info.Path != modulePath+"/cmd/"+in.Command {
			return errors.New("unexpected command in executable")
		}
		hash, err := digest(path)
		if err != nil {
			return err
		}
		st, err := os.Stat(path)
		if err != nil {
			return err
		}
		a := artifact{Command: in.Command, Profile: in.Profile, File: filename, SHA256: hash, Bytes: st.Size(), GoVersion: info.GoVersion, SourceSHA256: in.SourceSHA256, ProfileSHA256: in.ProfileSHA256, BindingSHA256: in.BindingSHA256}
		for _, dep := range info.Deps {
			if dep.Replace != nil && dep.Replace.Version != "" {
				return fmt.Errorf("unaccounted external replacement for %s", dep.Path)
			}
			a.Modules = append(a.Modules, module{dep.Path, dep.Version, dep.Sum})
		}
		m.Binaries = append(m.Binaries, a)
	}
	name := "release-" + t.name() + ".json"
	if err = writeJSON(filepath.Join(stage, name), m); err != nil {
		return err
	}
	for _, a := range m.Binaries {
		if err = os.Rename(filepath.Join(stage, a.File), filepath.Join("dist", a.File)); err != nil {
			return err
		}
	}
	if err = os.Rename(filepath.Join(stage, name), filepath.Join("dist", name)); err != nil {
		return err
	}
	fmt.Printf("%s: %d local command binaries, dist/%s\n", t.name(), len(m.Binaries), name)
	return nil
}

func targets(selector string) ([]target, error) {
	host := target{runtime.GOOS, runtime.GOARCH}
	linux := []target{{"linux", "amd64"}, {"linux", "arm64"}}
	switch selector {
	case "all":
		if !slices.Contains(linux, host) {
			linux = append(linux, host)
		}
		return linux, nil
	case "host":
		return []target{host}, nil
	case "amd64", "arm64":
		return []target{{"linux", selector}}, nil
	default:
		return nil, errors.New("select all, host, amd64 or arm64")
	}
}

func execute() error {
	for _, file := range []string{"go.mod", "contracts/go.mod", "kernel/go.mod", "tools/go.env"} {
		if _, err := os.Stat(file); err != nil {
			return errors.New("run localrelease from the backend root through the checkout wrapper")
		}
	}
	selector := flag.String("target", "all", "local binary target")
	check := flag.Bool("audit", false, "inspect existing local releases and run the vulnerability gate")
	keygen := flag.Bool("keygen", false, "generate an Ed25519 release signing keypair as JSON")
	publish := flag.Bool("publish-feed", false, "package signed Universal Update Schema v2 index and artifacts from dist")
	version := flag.String("version", "", "semantic release version (e.g. 1.5.0)")
	channel := flag.String("channel", "stable", "release channel name")
	component := flag.String("component", "dokidoki-server", "primary server component identifier in UpdateIndex resources")
	archiveFormat := flag.String("archive-format", "tar.zst", "archive format for server binaries (tar.zst, tar.gz, or zip)")
	baseURL := flag.String("base-url", "", "optional schema baseUrl override for relative resource paths")
	rolloutPct := flag.Int("rollout", 100, "rollout percentage [0..100] in release policy")
	splitManifests := flag.Bool("split-manifests", false, "emit delegated per-channel manifestUrl documents alongside index.json")
	minUpgrade := flag.String("min-upgrade-from", "", "minimum version allowed to upgrade directly")
	minRollback := flag.String("min-rollback-version", "", "minimum version safe to roll back to")
	feedDir := flag.String("feed-dir", filepath.Join("dist", "feed"), "output directory for Universal Update Schema v2 files")
	signingKeyEnv := flag.String("signing-key-env", "DOKIDOKI_RELEASE_SIGNING_KEY", "environment variable holding Ed25519 signing seed(s)")
	var extraResources stringListFlag
	flag.Var(&extraResources, "extra-resource", "additional resource spec <id>:<component>:<kind>:<format>:<fileOrUrl>[:<sha256>:<bytes>]")
	flag.Parse()
	if flag.NArg() != 0 {
		return errors.New("unexpected release arguments")
	}
	if *keygen {
		return generateSigningKeyPair()
	}
	ts, err := targets(*selector)
	if err != nil {
		return err
	}
	if *check {
		return audit(ts)
	}
	if *publish {
		keys, err := loadSigningKeys(os.Getenv(*signingKeyEnv))
		if err != nil {
			return err
		}
		return publishFeed("dist", ts, feedOptions{
			Dir:                *feedDir,
			Version:            *version,
			Channel:            *channel,
			Component:          *component,
			ArchiveFormat:      *archiveFormat,
			BaseURL:            *baseURL,
			RolloutPercentage:  *rolloutPct,
			SplitManifests:     *splitManifests,
			MinUpgradeFrom:     *minUpgrade,
			MinRollbackVersion: *minRollback,
			ExtraResources:     extraResources,
		}, keys)
	}
	for _, t := range ts {
		if err := build(t, *version, *channel, *component); err != nil {
			return err
		}
	}
	return nil
}
func main() {
	if err := execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
