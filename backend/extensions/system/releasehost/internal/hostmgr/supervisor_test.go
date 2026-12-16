package hostmgr

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/reina0721/dokidoki/backend/contracts/infra/release"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

const (
	helperAddrEnv          = "DOKIDOKI_TEST_RELEASEHOST_ADDR"
	companionCountFileEnv  = "DOKIDOKI_TEST_COMPANION_COUNT_FILE"
	companionCrashOnceEnv  = "DOKIDOKI_TEST_COMPANION_CRASH_ONCE"
	companionCrashLoopEnv  = "DOKIDOKI_TEST_COMPANION_CRASH_LOOP_FILE"
	wedgedIgnoreSigtermEnv = "DOKIDOKI_TEST_WEDGED_IGNORE_SIGTERM"
)

func TestMain(m *testing.M) {
	if os.Getenv(wedgedIgnoreSigtermEnv) == "1" {
		sigCh := make(chan os.Signal, 4)
		signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
		for range sigCh {
			// Intentionally ignore SIGTERM/SIGINT to simulate a wedged child process.
		}
	}
	if addr := os.Getenv(helperAddrEnv); addr != "" {
		exe, err := os.Executable()
		if err != nil {
			panic(err)
		}
		dir := filepath.Dir(exe)
		if filepath.Base(filepath.Dir(dir)) == "releases" {
			base := filepath.Base(exe)
			if len(base) >= 10 && base[:10] == "companion-" {
				os.Exit(runCompanionHelper())
			}
			os.Exit(serveGeneration(addr, filepath.Base(dir)))
		}
	}
	os.Exit(m.Run())
}

func runCompanionHelper() int {
	if countFile := os.Getenv(companionCountFileEnv); countFile != "" {
		f, err := os.OpenFile(countFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err == nil {
			_, _ = f.WriteString("boot\n")
			_ = f.Close()
		}
	}
	crashLoopFile := os.Getenv(companionCrashLoopEnv)
	crashOnce := os.Getenv(companionCrashOnceEnv)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ticker := time.NewTicker(15 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return 0
		case <-ticker.C:
			if crashLoopFile != "" {
				if _, err := os.Stat(crashLoopFile); err == nil {
					return 1
				}
			}
			if crashOnce != "" {
				if err := os.Remove(crashOnce); err == nil {
					return 1
				}
			}
		}
	}
}

func serveGeneration(addr, ver string) int {
	if ver == "1.2.0" {
		return 1
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ready"}`))
	})
	mux.HandleFunc("/version", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(ver))
	})
	srv := &http.Server{Addr: addr, Handler: mux}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return 2
	}
	return 0
}

func makeZstdServerResource(t *testing.T) (release.ResourceSpec, []byte) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binContent, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	tg := hostTarget()
	binName := "dokidoki-" + tg.Name()
	if tg.OS == "windows" {
		binName += ".exe"
	}
	binSum := sha256.Sum256(binContent)
	binHash := hex.EncodeToString(binSum[:])

	var archiveBuf bytes.Buffer
	zw, err := zstd.NewWriter(&archiveBuf)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(zw)
	if err := tw.WriteHeader(&tar.Header{
		Name:   "bin/" + binName,
		Mode:   0755,
		Size:   int64(len(binContent)),
		Format: tar.FormatPAX,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(binContent); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	archiveBytes := archiveBuf.Bytes()
	arcSum := sha256.Sum256(archiveBytes)
	arcHash := hex.EncodeToString(arcSum[:])

	res := release.ResourceSpec{
		ID:        "server-" + tg.Name(),
		Component: "server",
		Kind:      "executable",
		Match:     release.ResourceSelector{Profile: "serverfull", OS: tg.OS, Arch: tg.Arch},
		URL:       "pkgs/server-" + tg.Name() + ".tar.zst",
		Size:      int64(len(archiveBytes)),
		Digest:    "sha256:" + arcHash,
		Format:    "tar.zst",
		Extract: release.ExtractSpec{
			Mode: "multi_binary",
			Binaries: []release.BinarySpec{
				{
					Command: "server",
					Profile: "serverfull",
					File:    binName,
					Entry:   "bin/" + binName,
					Role:    "daemon",
					SHA256:  binHash,
					Bytes:   int64(len(binContent)),
				},
			},
		},
	}
	return res, archiveBytes
}

func makeZstdDirectoryBundle(t *testing.T, indexContent string) (release.ResourceSpec, []byte) {
	t.Helper()
	var buf bytes.Buffer
	zw, err := zstd.NewWriter(&buf)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(zw)
	body := []byte(indexContent)
	if err := tw.WriteHeader(&tar.Header{
		Name:   "dist/index.html",
		Mode:   0644,
		Size:   int64(len(body)),
		Format: tar.FormatPAX,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	sum := sha256.Sum256(raw)
	return release.ResourceSpec{
		ID:        "console-bundle",
		Component: "console",
		Kind:      "bundle",
		Match:     release.ResourceSelector{OS: "*", Arch: "*"},
		URL:       "https://cdn.example/console.tar.zst",
		Size:      int64(len(raw)),
		Digest:    "sha256:" + hex.EncodeToString(sum[:]),
		Format:    "tar.zst",
		Extract:   release.ExtractSpec{Mode: "directory", StripComponents: 1},
	}, raw
}

func posixTempScriptsDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if runtime.GOOS == "windows" {
		return dir
	}
	probe := filepath.Join(dir, ".perm-probe")
	if err := os.WriteFile(probe, []byte("ok"), 0755); err == nil {
		info, statErr := os.Lstat(probe)
		_ = os.Remove(probe)
		if statErr == nil && info.Mode().Perm()&0002 == 0 {
			return dir
		}
	}
	nativeDir, err := os.MkdirTemp("/tmp", "dokidoki-scripts-test-*")
	if err != nil {
		return dir
	}
	t.Cleanup(func() { _ = os.RemoveAll(nativeDir) })
	return nativeDir
}

func TestAdvisoryHostedBundleHotSwapAndCustomScriptPhaseReporting(t *testing.T) {
	bundleRoot := t.TempDir()
	scriptsDir := posixTempScriptsDir(t)

	// Write a cross-platform allowlisted custom update script that streams NDJSON progress via DD_REPORT_FILE.
	var scriptFile, scriptContent string
	if runtime.GOOS == "windows" {
		scriptFile = "deploy-web.ps1"
		scriptContent = `param([string]$Phase)
Add-Content -Path $env:DD_REPORT_FILE -Value '{"status":"running","percent":55,"summary":"syncing web container"}'
Add-Content -Path $env:DD_REPORT_FILE -Value ('{"status":"running","percent":100,"observedVersion":"' + $env:DD_TARGET_VERSION + '","summary":"phase ' + $Phase + ' ready"}')
exit 0
`
	} else {
		scriptFile = "deploy-web.sh"
		scriptContent = `#!/bin/sh
printf '%s\n' '{"status":"running","percent":55,"summary":"syncing web container"}' >> "$DD_REPORT_FILE"
printf '{"status":"running","percent":100,"observedVersion":"%s","summary":"phase %s ready"}\n' "$DD_TARGET_VERSION" "$1" >> "$DD_REPORT_FILE"
exit 0
`
	}
	if err := os.WriteFile(filepath.Join(scriptsDir, scriptFile), []byte(scriptContent), 0755); err != nil {
		t.Fatal(err)
	}

	advisory := NewAgent(AgentSettings{
		Mode:          "auto",
		BundleRootDir: bundleRoot,
		ScriptsDir:    scriptsDir,
	}, nil)

	st, err := advisory.Status(t.Context())
	if err != nil || st.Mode != release.ModeAdvisory || !st.BundleHostingReady || st.ScriptsAvailable != 1 {
		t.Fatalf("unexpected advisory status: %+v (%v)", st, err)
	}
	if err := advisory.RequestSwitch(t.Context(), release.SwitchIntent{TargetVersion: "1.0.0"}); err == nil {
		t.Fatal("advisory agent allowed daemon RequestSwitch")
	}

	// Verify hosted_directory zero-restart generation hot-swap & instant rollback work even in ModeAdvisory!
	b1, raw1 := makeZstdDirectoryBundle(t, "<h1>Console v1.4.0</h1>")
	if _, err := advisory.StageHostedBundle(t.Context(), "console", "1.4.0", b1, func(dst io.Writer) error {
		_, wErr := dst.Write(raw1)
		return wErr
	}); err != nil {
		t.Fatalf("StageHostedBundle 1.4.0: %v", err)
	}
	if _, _, err := advisory.ActivateHostedBundle(t.Context(), "console", "1.4.0", 2); err != nil {
		t.Fatalf("ActivateHostedBundle 1.4.0: %v", err)
	}
	b2, raw2 := makeZstdDirectoryBundle(t, "<h1>Console v1.5.0</h1>")
	if _, err := advisory.StageHostedBundle(t.Context(), "console", "1.5.0", b2, func(dst io.Writer) error {
		_, wErr := dst.Write(raw2)
		return wErr
	}); err != nil {
		t.Fatalf("StageHostedBundle 1.5.0: %v", err)
	}
	prevVer, activeDir, err := advisory.ActivateHostedBundle(t.Context(), "console", "1.5.0", 2)
	if err != nil || prevVer != "1.4.0" {
		t.Fatalf("ActivateHostedBundle 1.5.0: prev=%q err=%v", prevVer, err)
	}
	htmlBytes, err := os.ReadFile(filepath.Join(activeDir, "index.html"))
	if err != nil || string(htmlBytes) != "<h1>Console v1.5.0</h1>" {
		t.Fatalf("unexpected active bundle content: %q (%v)", string(htmlBytes), err)
	}
	rbDir, err := advisory.RollbackHostedBundle(t.Context(), "console", "")
	if err != nil {
		t.Fatalf("RollbackHostedBundle: %v", err)
	}
	rbHTML, _ := os.ReadFile(filepath.Join(rbDir, "index.html"))
	if string(rbHTML) != "<h1>Console v1.4.0</h1>" {
		t.Fatalf("expected rollback to v1.4.0, got %q", string(rbHTML))
	}

	// Negative Control: unlisted or path-traversal script ID MUST be rejected with ErrScriptNotAllowed.
	if _, err := advisory.ExecuteScript(t.Context(), release.ScriptExecRequest{
		Binding: release.HookBinding{ScriptID: "../evil"},
		Phase:   release.ExecPhaseSwitching,
	}); err == nil {
		t.Fatal("unlisted script ID was allowed")
	} else if kind, _ := release.ClassifyError(err); kind != release.ErrScriptNotAllowed {
		t.Fatalf("expected ErrScriptNotAllowed, got %v", kind)
	}

	// Positive Verification: registered script executes and streams structured PhaseReceipts via DD_REPORT_FILE.
	var streamed []release.PhaseReceipt
	execRes, err := advisory.ExecuteScript(t.Context(), release.ScriptExecRequest{
		OperationID:   "op-script-001",
		TargetID:      "web",
		Component:     "web",
		Action:        release.ActionUpgrade,
		Phase:         release.ExecPhaseSwitching,
		FromVersion:   "1.4.0",
		TargetVersion: "1.5.0",
		Binding: release.HookBinding{
			ScriptID:       "deploy-web",
			TimeoutSeconds: 15,
			Env:            map[string]string{"compose_service": "web"},
		},
		OnPhaseReceipt: func(r release.PhaseReceipt) {
			streamed = append(streamed, r)
		},
	})
	if err != nil {
		t.Fatalf("ExecuteScript deploy-web: %v (summary=%s)", err, execRes.Summary)
	}
	if execRes.ExitCode != 0 || execRes.ObservedVersion != "1.5.0" || len(streamed) < 2 {
		t.Fatalf("unexpected script execution result: res=%+v streamed=%d", execRes, len(streamed))
	}
}

func TestSupervisorUpgradeAutoRollbackAndLifecycleReceipts(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	addr := "127.0.0.1:" + strconv.Itoa(port)
	t.Setenv(helperAddrEnv, addr)

	rootDir := t.TempDir()
	pub, priv, err := release.GenerateSigningKey()
	if err != nil {
		t.Fatal(err)
	}
	trusted := []release.PublicKey{pub}

	agent := NewAgent(AgentSettings{
		Mode:              "managed",
		RootDir:           rootDir,
		TrustedKeys:       trusted,
		RetainGenerations: 3,
	}, nil)

	resSpec, bundleBytes := makeZstdServerResource(t)
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)

	stage := func(version string) {
		t.Helper()
		idx := release.UpdateIndex{
			SchemaVersion: release.FeedSchemaVersion,
			Sequence:      1,
			GeneratedAt:   now,
			Channels: map[string]release.ChannelEntry{
				"stable": {
					LatestVersion: version,
					Releases: []release.ReleaseEntry{
						{
							Version:     version,
							PublishedAt: now,
							Policy: release.ReleasePolicy{
								Constraints: release.TransitionConstraints{MinRollbackVersion: "1.0.0"},
							},
							Resources: []release.ResourceSpec{resSpec},
						},
					},
				},
			},
		}
		if err := release.SignUpdateIndex([]ed25519.PrivateKey{priv}, &idx); err != nil {
			t.Fatal(err)
		}
		rawIdx, err := json.Marshal(idx)
		if err != nil {
			t.Fatal(err)
		}
		commit := release.StageGenerationCommit{
			Version:            version,
			Channel:            "stable",
			PublishedAt:        now,
			MinRollbackVersion: "1.0.0",
			Resource:           resSpec,
			SignedIndexRaw:     rawIdx,
		}
		if _, err := agent.StageGeneration(t.Context(), commit, func(dst io.Writer) error {
			_, wErr := dst.Write(bundleBytes)
			return wErr
		}); err != nil {
			t.Fatalf("stage %s: %v", version, err)
		}
	}
	stage("1.0.0")

	supUnit, err := NewSupervisorUnit(SupervisorSettings{
		RootDir:           rootDir,
		TrustedKeys:       trusted,
		ReadyURL:          "http://" + addr + "/readyz",
		HealthTimeout:     2 * time.Second,
		DrainTimeout:      3 * time.Second,
		PollInterval:      80 * time.Millisecond,
		RetainGenerations: 3,
		ManagedDaemons:    []string{"server"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}

	app, err := host.New(host.Plan{Units: []host.Unit{supUnit}}, host.Options{ShutdownTimeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	startCtx, cancelStart := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancelStart()
	if err := app.Start(startCtx); err != nil {
		t.Fatalf("supervisor Start: %v", err)
	}
	defer func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := app.Stop(stopCtx); err != nil {
			t.Errorf("supervisor stop: %v", err)
		}
	}()

	waitForVersion(t, addr, "1.0.0")

	// 1. Upgrade to healthy 1.1.0 and verify NDJSON PhaseReceipts across all handover stages!
	stage("1.1.0")
	if err := agent.RequestSwitch(t.Context(), release.SwitchIntent{
		OperationID:    "op-upgrade-110",
		TargetID:       "server",
		Component:      "server",
		Action:         release.ActionUpgrade,
		TargetVersion:  "1.1.0",
		ManagedDaemons: []string{"server"},
	}); err != nil {
		t.Fatalf("RequestSwitch 1.1.0: %v", err)
	}
	waitForPhase(t, agent, release.PhaseSucceeded, "1.1.0")
	waitForVersion(t, addr, "1.1.0")

	upReceipts, err := agent.ReadSwitchReceipts(t.Context(), "op-upgrade-110")
	if err != nil || len(upReceipts) < 5 {
		t.Fatalf("expected >=5 handover phase receipts for op-upgrade-110, got %d (%v)", len(upReceipts), err)
	}
	lastUp := upReceipts[len(upReceipts)-1]
	if lastUp.Phase != release.ExecPhasePostSwitch || lastUp.Status != release.PhaseStatusSucceeded || lastUp.ObservedVersion != "1.1.0" {
		t.Fatalf("unexpected final upgrade receipt: %+v", lastUp)
	}

	// 2. Negative Control: switch to crashing 1.2.0 -> Supervisor auto-rolls back to 1.1.0 and emits verifying_rollback succeeded!
	stage("1.2.0")
	if err := agent.RequestSwitch(t.Context(), release.SwitchIntent{
		OperationID:   "op-broken-120",
		TargetID:      "server",
		Component:     "server",
		Action:        release.ActionUpgrade,
		TargetVersion: "1.2.0",
	}); err != nil {
		t.Fatalf("RequestSwitch 1.2.0: %v", err)
	}
	st := waitForPhase(t, agent, release.PhaseRolledBack, "1.1.0")
	if st.LastRolledBackFrom != "1.2.0" || st.LastFailureReason != "candidate_exited_early" {
		t.Fatalf("unexpected auto-rollback metadata: %+v", st)
	}
	waitForVersion(t, addr, "1.1.0")

	rbReceipts, err := agent.ReadSwitchReceipts(t.Context(), "op-broken-120")
	if err != nil || len(rbReceipts) < 5 {
		t.Fatalf("expected >=5 rollback phase receipts, got %d (%v)", len(rbReceipts), err)
	}
	lastRb := rbReceipts[len(rbReceipts)-1]
	if lastRb.Phase != release.ExecPhaseVerifyingRollback || lastRb.Status != release.PhaseStatusSucceeded || lastRb.ObservedVersion != "1.1.0" {
		t.Fatalf("expected verifying_rollback succeeded on 1.1.0, got %+v", lastRb)
	}

	// 3. Offline rollback to cached 1.0.0.
	if err := agent.RequestSwitch(t.Context(), release.SwitchIntent{
		OperationID:   "op-rollback-100",
		Action:        release.ActionRollback,
		TargetVersion: "1.0.0",
	}); err != nil {
		t.Fatalf("RequestSwitch 1.0.0: %v", err)
	}
	waitForPhase(t, agent, release.PhaseSucceeded, "1.0.0")
	waitForVersion(t, addr, "1.0.0")
}

func TestSupervisorRespawnsCrashedCompanionWithoutKillingHealthyServer(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	addr := "127.0.0.1:" + strconv.Itoa(port)
	t.Setenv(helperAddrEnv, addr)

	rootDir := t.TempDir()
	countFile := filepath.Join(t.TempDir(), "companion-boots.log")
	crashFlag := filepath.Join(t.TempDir(), "crash-once.flag")
	t.Setenv(companionCountFileEnv, countFile)
	t.Setenv(companionCrashOnceEnv, crashFlag)

	pub, priv, err := release.GenerateSigningKey()
	if err != nil {
		t.Fatal(err)
	}
	trusted := []release.PublicKey{pub}

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binContent, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	tg := hostTarget()
	srvBin := "dokidoki-" + tg.Name()
	compBin := "companion-" + tg.Name()
	if tg.OS == "windows" {
		srvBin += ".exe"
		compBin += ".exe"
	}
	binSum := sha256.Sum256(binContent)
	binHash := hex.EncodeToString(binSum[:])

	var archiveBuf bytes.Buffer
	zw, err := zstd.NewWriter(&archiveBuf)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(zw)
	for _, name := range []string{srvBin, compBin} {
		if err := tw.WriteHeader(&tar.Header{
			Name:   "bin/" + name,
			Mode:   0755,
			Size:   int64(len(binContent)),
			Format: tar.FormatPAX,
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(binContent); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	archiveBytes := archiveBuf.Bytes()
	arcSum := sha256.Sum256(archiveBytes)

	resSpec := release.ResourceSpec{
		ID:        "server-" + tg.Name(),
		Component: "server",
		Kind:      "executable",
		Match:     release.ResourceSelector{Profile: "serverfull", OS: tg.OS, Arch: tg.Arch},
		URL:       "pkgs/server-" + tg.Name() + ".tar.zst",
		Size:      int64(len(archiveBytes)),
		Digest:    "sha256:" + hex.EncodeToString(arcSum[:]),
		Format:    "tar.zst",
		Extract: release.ExtractSpec{
			Mode: "multi_binary",
			Binaries: []release.BinarySpec{
				{Command: "server", Profile: "serverfull", File: srvBin, Entry: "bin/" + srvBin, Role: "daemon", SHA256: binHash, Bytes: int64(len(binContent))},
				{Command: "async-worker", Profile: "asyncworker", File: compBin, Entry: "bin/" + compBin, Role: "daemon", SHA256: binHash, Bytes: int64(len(binContent))},
			},
		},
	}

	agent := NewAgent(AgentSettings{
		Mode:              "managed",
		RootDir:           rootDir,
		TrustedKeys:       trusted,
		RetainGenerations: 2,
	}, nil)
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	idx := release.UpdateIndex{
		SchemaVersion: release.FeedSchemaVersion,
		Sequence:      1,
		GeneratedAt:   now,
		Channels: map[string]release.ChannelEntry{
			"stable": {
				LatestVersion: "1.0.0",
				Releases: []release.ReleaseEntry{{
					Version:     "1.0.0",
					PublishedAt: now,
					Resources:   []release.ResourceSpec{resSpec},
				}},
			},
		},
	}
	if err := release.SignUpdateIndex([]ed25519.PrivateKey{priv}, &idx); err != nil {
		t.Fatal(err)
	}
	rawIdx, _ := json.Marshal(idx)
	if _, err := agent.StageGeneration(t.Context(), release.StageGenerationCommit{
		Version:            "1.0.0",
		Channel:            "stable",
		PublishedAt:        now,
		MinRollbackVersion: "1.0.0",
		Resource:           resSpec,
		SignedIndexRaw:     rawIdx,
	}, func(dst io.Writer) error {
		_, wErr := dst.Write(archiveBytes)
		return wErr
	}); err != nil {
		t.Fatalf("StageGeneration: %v", err)
	}

	supUnit, err := NewSupervisorUnit(SupervisorSettings{
		RootDir:           rootDir,
		TrustedKeys:       trusted,
		ReadyURL:          "http://" + addr + "/readyz",
		HealthTimeout:     2 * time.Second,
		DrainTimeout:      3 * time.Second,
		PollInterval:      60 * time.Millisecond,
		RetainGenerations: 2,
		ManagedDaemons:    []string{"server", "async-worker"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	app, err := host.New(host.Plan{Units: []host.Unit{supUnit}}, host.Options{ShutdownTimeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatalf("supervisor Start: %v", err)
	}
	defer func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = app.Stop(stopCtx)
	}()

	waitForVersion(t, addr, "1.0.0")

	// Wait for initial 3-streak readiness gate (3 x 100ms) to finish and enter steady-state supervision.
	time.Sleep(450 * time.Millisecond)

	// Trigger a mid-flight exit of the companion daemon after healthy startup.
	if err := os.WriteFile(crashFlag, []byte("1"), 0644); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(5 * time.Second)
	respawned := false
	for time.Now().Before(deadline) {
		raw, err := os.ReadFile(countFile)
		if err == nil && bytes.Count(raw, []byte("boot\n")) >= 2 {
			respawned = true
			break
		}
		time.Sleep(40 * time.Millisecond)
	}
	if !respawned {
		t.Fatal("expected crashed async-worker companion to be respawned by supervisor")
	}
	// Primary server must remain reachable throughout companion crash & respawn.
	waitForVersion(t, addr, "1.0.0")
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestSupervisorIsolatesSidecarCrashLoopIntoExponentialBackoffWithoutKillingServer(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	addr := "127.0.0.1:" + strconv.Itoa(port)
	t.Setenv(helperAddrEnv, addr)

	rootDir := t.TempDir()
	countFile := filepath.Join(t.TempDir(), "media-worker-boots.log")
	crashLoopFlag := filepath.Join(t.TempDir(), "media-crash-loop.flag")
	t.Setenv(companionCountFileEnv, countFile)
	t.Setenv(companionCrashLoopEnv, crashLoopFlag)

	pub, priv, err := release.GenerateSigningKey()
	if err != nil {
		t.Fatal(err)
	}
	trusted := []release.PublicKey{pub}

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binContent, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	tg := hostTarget()
	srvBin := "dokidoki-" + tg.Name()
	compBin := "companion-media-" + tg.Name()
	if tg.OS == "windows" {
		srvBin += ".exe"
		compBin += ".exe"
	}
	binSum := sha256.Sum256(binContent)
	binHash := hex.EncodeToString(binSum[:])

	var archiveBuf bytes.Buffer
	zw, err := zstd.NewWriter(&archiveBuf)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(zw)
	for _, name := range []string{srvBin, compBin} {
		if err := tw.WriteHeader(&tar.Header{
			Name:   "bin/" + name,
			Mode:   0755,
			Size:   int64(len(binContent)),
			Format: tar.FormatPAX,
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(binContent); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	archiveBytes := archiveBuf.Bytes()
	arcSum := sha256.Sum256(archiveBytes)

	resSpec := release.ResourceSpec{
		ID:        "server-" + tg.Name(),
		Component: "server",
		Kind:      "executable",
		Match:     release.ResourceSelector{Profile: "serverfull", OS: tg.OS, Arch: tg.Arch},
		URL:       "pkgs/server-" + tg.Name() + ".tar.zst",
		Size:      int64(len(archiveBytes)),
		Digest:    "sha256:" + hex.EncodeToString(arcSum[:]),
		Format:    "tar.zst",
		Extract: release.ExtractSpec{
			Mode: "multi_binary",
			Binaries: []release.BinarySpec{
				{Command: "server", Profile: "serverfull", File: srvBin, Entry: "bin/" + srvBin, Role: "daemon", SHA256: binHash, Bytes: int64(len(binContent))},
				{Command: "media-worker", Profile: "mediaworker", File: compBin, Entry: "bin/" + compBin, Role: "daemon", SHA256: binHash, Bytes: int64(len(binContent))},
			},
		},
	}

	agent := NewAgent(AgentSettings{
		Mode:              "managed",
		RootDir:           rootDir,
		TrustedKeys:       trusted,
		RetainGenerations: 2,
	}, nil)
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	idx := release.UpdateIndex{
		SchemaVersion: release.FeedSchemaVersion,
		Sequence:      1,
		GeneratedAt:   now,
		Channels: map[string]release.ChannelEntry{
			"stable": {
				LatestVersion: "1.0.0",
				Releases: []release.ReleaseEntry{{
					Version:     "1.0.0",
					PublishedAt: now,
					Resources:   []release.ResourceSpec{resSpec},
				}},
			},
		},
	}
	if err := release.SignUpdateIndex([]ed25519.PrivateKey{priv}, &idx); err != nil {
		t.Fatal(err)
	}
	rawIdx, _ := json.Marshal(idx)
	if _, err := agent.StageGeneration(t.Context(), release.StageGenerationCommit{
		Version:            "1.0.0",
		Channel:            "stable",
		PublishedAt:        now,
		MinRollbackVersion: "1.0.0",
		Resource:           resSpec,
		SignedIndexRaw:     rawIdx,
	}, func(dst io.Writer) error {
		_, wErr := dst.Write(archiveBytes)
		return wErr
	}); err != nil {
		t.Fatalf("StageGeneration: %v", err)
	}

	var logBuf syncBuffer
	sup := &Supervisor{
		settings: SupervisorSettings{
			RootDir:           rootDir,
			TrustedKeys:       trusted,
			ReadyURL:          "http://" + addr + "/readyz",
			HealthTimeout:     2 * time.Second,
			DrainTimeout:      3 * time.Second,
			PollInterval:      30 * time.Millisecond,
			RetainGenerations: 2,
			ManagedDaemons:    []string{"server", "media-worker"},
		},
		probeClient:        &http.Client{Timeout: 2 * time.Second},
		logger:             slog.New(slog.NewJSONHandler(&logBuf, nil)),
		sidecarBackoffBase: 250 * time.Millisecond,
	}
	supUnit := host.Unit{
		ID:      "system.releasehost.supervisor",
		Init:    sup.prepare,
		Start:   sup.start,
		Quiesce: sup.quiesce,
	}

	app, err := host.New(host.Plan{Units: []host.Unit{supUnit}}, host.Options{ShutdownTimeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatalf("supervisor Start: %v", err)
	}
	defer func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = app.Stop(stopCtx)
	}()

	waitForVersion(t, addr, "1.0.0")
	time.Sleep(380 * time.Millisecond)

	// Activate persistent crash-loop on media-worker AFTER healthy startup!
	if err := os.WriteFile(crashLoopFlag, []byte("poison-ffmpeg"), 0644); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(6 * time.Second)
	enteredBackoff := false
	for time.Now().Before(deadline) {
		logs := logBuf.String()
		if strings.Contains(logs, `"daemon":"media-worker"`) && strings.Contains(logs, "exponential backoff") {
			enteredBackoff = true
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if !enteredBackoff {
		t.Fatalf("expected media-worker to enter isolated exponential backoff with ERROR log, got logs:\n%s", logBuf.String())
	}

	// Primary server MUST still be alive and serving 1.0.0!
	waitForVersion(t, addr, "1.0.0")

	// Clear poison flag and verify media-worker eventually recovers after backoff expires while server remains up!
	bootsBeforeClear := 0
	if raw, rErr := os.ReadFile(countFile); rErr == nil {
		bootsBeforeClear = bytes.Count(raw, []byte("boot\n"))
	}
	_ = os.Remove(crashLoopFlag)
	recovered := false
	deadline = time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if raw, rErr := os.ReadFile(countFile); rErr == nil && bytes.Count(raw, []byte("boot\n")) > bootsBeforeClear {
			recovered = true
			break
		}
		time.Sleep(40 * time.Millisecond)
	}
	if !recovered {
		t.Fatal("expected degraded media-worker sidecar to respawn once backoff timer elapsed")
	}
	waitForVersion(t, addr, "1.0.0")
}

func TestStopProcsForcesKillWhenWedgedChildIgnoresGracefulSignal(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(wedgedIgnoreSigtermEnv, "1")
	proc, err := spawnChild("async-worker", exe)
	if err != nil {
		t.Fatalf("spawn wedged child: %v", err)
	}
	// Give child TestMain a brief moment to install signal.Notify ignore handler.
	time.Sleep(60 * time.Millisecond)

	start := time.Now()
	stopCtx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancel()
	stopProcs(stopCtx, []*managedProc{proc})
	elapsed := time.Since(start)
	if elapsed > 3*time.Second {
		t.Fatalf("stopProcs took %v on wedged child; expected bounded SIGKILL fallback", elapsed)
	}
	select {
	case <-proc.doneCh:
	default:
		t.Fatal("expected wedged child doneCh to be closed after bounded stopProcs")
	}
}

func waitForVersion(t *testing.T, addr, want string) {
	t.Helper()
	hc := &http.Client{Timeout: 500 * time.Millisecond}
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := hc.Get("http://" + addr + "/version")
		if err == nil {
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close() // Test poll body consumed before closing socket.
			if resp.StatusCode == http.StatusOK && string(body) == want {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for active HTTP server version %s", want)
}

func waitForPhase(t *testing.T, agent *Agent, wantPhase release.LifecyclePhase, wantActive string) release.HostStatus {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	var last release.HostStatus
	for time.Now().Before(deadline) {
		st, err := agent.Status(t.Context())
		if err == nil {
			last = st
			if st.Phase == wantPhase && st.ActiveVersion == wantActive {
				return st
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for phase=%s active=%s; last=%+v", wantPhase, wantActive, last)
	return last
}
