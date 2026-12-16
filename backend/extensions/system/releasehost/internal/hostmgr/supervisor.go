package hostmgr

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/release"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

const (
	consecutiveReadyProbes = 3
	maxCrashRestarts       = 5
	crashRestartWindow     = 2 * time.Minute
	defaultStopTimeout     = 30 * time.Second
	defaultSidecarBackoff  = 5 * time.Second
	maxSidecarBackoff      = 5 * time.Minute
)

type managedProc struct {
	name         string
	exePath      string
	cmd          *exec.Cmd
	doneCh       chan error
	restartTimes []time.Time
	degraded     bool
	backoffStep  int
	nextRetryAt  time.Time
}

type Supervisor struct {
	settings           SupervisorSettings
	clock              clock.Source
	probeClient        *http.Client
	logger             *slog.Logger
	sidecarBackoffBase time.Duration

	mu       sync.Mutex
	state    PersistedState
	children []*managedProc
}

func NewSupervisorUnit(s SupervisorSettings, clk clock.Source) (host.Unit, error) {
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{
			MinVersion:         tls.VersionTLS12,
			InsecureSkipVerify: s.TLSInsecureLoopback, // Loopback-only, validated in LoadSupervisor.
		},
	}
	sup := &Supervisor{
		settings: s,
		clock:    clk,
		probeClient: &http.Client{
			Transport: tr,
			Timeout:   2 * time.Second,
		},
	}
	return host.Unit{
		ID:      "system.releasehost.supervisor",
		Init:    sup.prepare,
		Start:   sup.start,
		Quiesce: sup.quiesce,
	}, nil
}

func (s *Supervisor) now() time.Time {
	if s.clock != nil {
		return s.clock.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Supervisor) log() *slog.Logger {
	if s.logger != nil {
		return s.logger
	}
	return slog.New(slog.NewJSONHandler(os.Stderr, nil))
}

func (s *Supervisor) effectiveStopTimeout() time.Duration {
	if s.settings.DrainTimeout > 0 {
		return s.settings.DrainTimeout
	}
	return defaultStopTimeout
}

func (s *Supervisor) sidecarBackoffDuration(step int) time.Duration {
	base := s.sidecarBackoffBase
	if base <= 0 {
		base = defaultSidecarBackoff
	}
	shift := min(max(step, 0), 10)
	d := base * time.Duration(1<<shift)
	if d > maxSidecarBackoff {
		return maxSidecarBackoff
	}
	return d
}

func isWorkerSidecarDaemon(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "server", "realtime-gateway":
		return false
	default:
		return true
	}
}

func (s *Supervisor) prepare(ctx context.Context, res host.ResourceScope, _ host.TaskScope) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if res != nil {
		if err := res.Defer("probe-client", func(context.Context) error {
			s.probeClient.CloseIdleConnections()
			return nil
		}); err != nil {
			return err
		}
	}
	for _, sub := range []string{"releases", "intents", "staging", "operations"} {
		if err := os.MkdirAll(filepath.Join(s.settings.RootDir, sub), 0755); err != nil {
			return err
		}
	}
	if entries, err := os.ReadDir(filepath.Join(s.settings.RootDir, "staging")); err == nil {
		for _, e := range entries {
			if err := os.RemoveAll(filepath.Join(s.settings.RootDir, "staging", e.Name())); err != nil {
				return err
			}
		}
	}

	st, err := readState(s.settings.RootDir)
	if err != nil {
		cached := listCachedGenerations(s.settings.RootDir, s.settings.TrustedKeys)
		if len(cached) == 0 {
			return errors.New("no verified release generation installed under UPDATE_ROOT_DIR/releases")
		}
		st = PersistedState{
			Format:         stateFormat,
			ActiveVersion:  cached[0],
			ManagedDaemons: normalizeDaemonList(s.settings.ManagedDaemons, nil),
			Phase:          release.PhaseIdle,
		}
	}
	rec, err := verifyInstalledGeneration(
		filepath.Join(s.settings.RootDir, "releases", st.ActiveVersion),
		st.ActiveVersion,
		s.settings.TrustedKeys,
		true,
	)
	if err != nil {
		return err
	}
	st.Format = stateFormat
	st.ActiveMinRollback = rec.MinRollbackVersion
	st.ManagedDaemons = normalizeDaemonList(st.ManagedDaemons, s.settings.ManagedDaemons)
	if st.Phase == "" || st.Phase == release.PhaseVerifyingHealth || st.Phase == release.PhasePendingSwitch {
		st.Phase = release.PhaseIdle
	}
	st.SupervisorHeartbeat = s.now()
	s.state = st
	return writeAtomicJSON(filepath.Join(s.settings.RootDir, "state.json"), st)
}

func (s *Supervisor) start(_ context.Context, _ host.ResourceScope, tasks host.TaskScope) error {
	return tasks.Go("supervisor-loop", true, s.loop)
}

func (s *Supervisor) quiesce(ctx context.Context) error {
	stopCtx, cancel := withBoundedStopTimeout(ctx, s.effectiveStopTimeout())
	defer cancel()
	s.stopCurrentChildren(stopCtx)
	return nil
}

func (s *Supervisor) loop(ctx context.Context) error {
	if _, err := s.bootGeneration(s.state.ActiveVersion, s.state.ManagedDaemons); err != nil {
		return err
	}
	if _, err := s.waitUntilHealthy(ctx, s.settings.HealthTimeout, nil); err != nil {
		stopCtx, cancel := context.WithTimeout(context.Background(), s.effectiveStopTimeout())
		s.stopCurrentChildren(stopCtx)
		cancel()
		return err
	}
	_ = s.persistState(func(st *PersistedState) {
		st.SupervisorHeartbeat = s.now()
	})

	ticker := time.NewTicker(s.settings.PollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			_ = s.persistState(func(st *PersistedState) {
				st.SupervisorHeartbeat = s.now()
			})
			intent, ok := s.readPendingIntent()
			if ok {
				s.executeSwitch(ctx, intent)
				continue
			}
			if exited := s.healExitedChildren(ctx); exited != nil {
				stopCtx, cancel := context.WithTimeout(context.Background(), s.effectiveStopTimeout())
				s.stopCurrentChildren(stopCtx)
				cancel()
				return exited
			}
		}
	}
}

func (s *Supervisor) readPendingIntent() (release.SwitchIntent, bool) {
	p := filepath.Join(s.settings.RootDir, "intents", "pending.json")
	data, err := os.ReadFile(p)
	if err != nil {
		return release.SwitchIntent{}, false
	}
	var intent release.SwitchIntent
	if err := json.Unmarshal(data, &intent); err != nil || intent.TargetVersion == "" {
		// Unlinking malformed pending.json prevents endlessly re-evaluating a corrupt file on subsequent ticks.
		_ = os.Remove(p)
		_ = s.persistState(func(st *PersistedState) {
			st.Phase = release.PhaseFailed
			st.LastFailureReason = "malformed_switch_intent"
		})
		return release.SwitchIntent{}, false
	}
	return intent, true
}

func (s *Supervisor) executeSwitch(ctx context.Context, intent release.SwitchIntent) {
	pendingPath := filepath.Join(s.settings.RootDir, "intents", "pending.json")
	previousActive := s.state.ActiveVersion
	previousMinRollback := s.state.ActiveMinRollback
	previousDaemons := normalizeDaemonList(s.state.ManagedDaemons, s.settings.ManagedDaemons)
	targetDaemons := normalizeDaemonList(intent.ManagedDaemons, previousDaemons)

	targetID := intent.TargetID
	if targetID == "" {
		targetID = "server"
	}
	component := intent.Component
	if component == "" {
		component = "server"
	}

	var seq uint64 = 100
	emitReceipt := func(phase release.ExecutionPhase, status release.PhaseStatus, mutate func(*release.PhaseReceipt)) {
		seq++
		rec := release.PhaseReceipt{
			OperationID: intent.OperationID,
			TargetID:    targetID,
			Component:   component,
			Driver:      release.DriverManagedDaemon,
			Seq:         seq,
			Phase:       phase,
			Status:      status,
			Timestamp:   s.now(),
		}
		if mutate != nil {
			mutate(&rec)
		}
		// Receipt journaling is best-effort observability and must never block self-healing rollback.
		_ = appendOperationReceipt(s.settings.RootDir, rec)
	}

	_ = s.persistState(func(st *PersistedState) {
		st.Phase = release.PhasePendingSwitch
		st.PendingVersion = intent.TargetVersion
		st.PendingOperationID = intent.OperationID
	})

	verifyStart := s.now()
	targetDir := filepath.Join(s.settings.RootDir, "releases", intent.TargetVersion)
	candRec, err := verifyInstalledGeneration(targetDir, intent.TargetVersion, s.settings.TrustedKeys, true)
	if err != nil {
		emitReceipt(release.ExecPhaseVerifyingArtifact, release.PhaseStatusFailed, func(r *release.PhaseReceipt) {
			r.ReasonCode = "signature_or_checksum_verification_failed"
			r.Summary = "staged generation failed cryptographic verification"
			r.DurationMs = s.now().Sub(verifyStart).Milliseconds()
		})
		// Removing pending.json settles the rejected intent before stopping running children.
		_ = os.Remove(pendingPath)
		_ = s.persistState(func(st *PersistedState) {
			st.Phase = release.PhaseFailed
			st.PendingVersion = ""
			st.PendingOperationID = ""
			st.LastFailureReason = "signature_or_checksum_verification_failed"
		})
		return
	}
	emitReceipt(release.ExecPhaseVerifyingArtifact, release.PhaseStatusSucceeded, func(r *release.PhaseReceipt) {
		r.Percent = 100
		r.Summary = fmt.Sprintf("verified generation %s (%d binaries)", intent.TargetVersion, len(candRec.Binaries))
		r.DurationMs = s.now().Sub(verifyStart).Milliseconds()
	})

	// Optional beforeSwitch lifecycle script hook runs BEFORE draining the active generation!
	if intent.Hooks != nil && intent.Hooks.BeforeSwitch != nil && intent.Hooks.BeforeSwitch.ScriptID != "" {
		hookRes, hookErr := s.runLifecycleHook(ctx, intent, targetID, component, previousActive, targetDir, release.ExecPhaseStaging, *intent.Hooks.BeforeSwitch, &seq)
		if hookErr != nil && intent.Hooks.BeforeSwitch.OnFailure != release.HookFailWarnContinue {
			emitReceipt(release.ExecPhaseStaging, release.PhaseStatusFailed, func(r *release.PhaseReceipt) {
				r.ExitCode = &hookRes.ExitCode
				r.ReasonCode = "before_switch_hook_failed"
				r.Summary = hookRes.Summary
				r.DurationMs = hookRes.DurationMs
			})
			// Old generation is still alive; abort switch cleanly without downtime.
			_ = os.Remove(pendingPath)
			_ = s.persistState(func(st *PersistedState) {
				st.Phase = release.PhaseFailed
				st.PendingVersion = ""
				st.PendingOperationID = ""
				st.LastFailureReason = "before_switch_hook_failed"
			})
			return
		}
	}

	// 1. Drain current active generation to quiescence.
	drainStart := s.now()
	emitReceipt(release.ExecPhaseDraining, release.PhaseStatusRunning, func(r *release.PhaseReceipt) {
		r.Summary = fmt.Sprintf("draining generation %s", previousActive)
	})
	drainCtx, cancelDrain := context.WithTimeout(ctx, s.settings.DrainTimeout)
	s.stopCurrentChildren(drainCtx)
	cancelDrain()
	if ctx.Err() != nil {
		return
	}
	emitReceipt(release.ExecPhaseDraining, release.PhaseStatusSucceeded, func(r *release.PhaseReceipt) {
		r.Percent = 100
		r.Summary = fmt.Sprintf("quiesced generation %s", previousActive)
		r.DurationMs = s.now().Sub(drainStart).Milliseconds()
	})

	// 2. Boot candidate generation and run health-gated readiness checks.
	_ = s.persistState(func(st *PersistedState) {
		st.Phase = release.PhaseVerifyingHealth
	})

	switchStart := s.now()
	_, bootErr := s.bootGeneration(intent.TargetVersion, targetDaemons)
	var healthErr error
	var reason string

	if bootErr != nil {
		healthErr = bootErr
		reason = "candidate_spawn_failed"
		emitReceipt(release.ExecPhaseSwitching, release.PhaseStatusFailed, func(r *release.PhaseReceipt) {
			r.ReasonCode = reason
			r.Summary = "failed spawning candidate daemon processes"
			r.DurationMs = s.now().Sub(switchStart).Milliseconds()
		})
	} else {
		emitReceipt(release.ExecPhaseSwitching, release.PhaseStatusSucceeded, func(r *release.PhaseReceipt) {
			r.Percent = 100
			r.Summary = fmt.Sprintf("spawned %d managed daemon(s) for %s", len(targetDaemons), intent.TargetVersion)
			r.DurationMs = s.now().Sub(switchStart).Milliseconds()
		})

		healthStart := s.now()
		lastReportedStreak := 0
		_, healthErr = s.waitUntilHealthy(ctx, s.settings.HealthTimeout, func(streak int) {
			if streak > lastReportedStreak {
				lastReportedStreak = streak
				emitReceipt(release.ExecPhaseVerifyingHealth, release.PhaseStatusRunning, func(r *release.PhaseReceipt) {
					r.ProbeStreak = fmt.Sprintf("%d/%d", streak, consecutiveReadyProbes)
					r.Percent = (streak * 100) / consecutiveReadyProbes
					r.Summary = fmt.Sprintf("readiness probe streak %d/%d", streak, consecutiveReadyProbes)
				})
			}
		})
		if healthErr != nil {
			reason = "readiness_probe_timeout"
			if errors.Is(healthErr, errChildExitedEarly) {
				reason = "candidate_exited_early"
			}
			emitReceipt(release.ExecPhaseVerifyingHealth, release.PhaseStatusFailed, func(r *release.PhaseReceipt) {
				r.ReasonCode = reason
				r.Summary = fmt.Sprintf("candidate %s failed health gate (%s)", intent.TargetVersion, reason)
				r.DurationMs = s.now().Sub(healthStart).Milliseconds()
			})
		} else if intent.Hooks != nil && intent.Hooks.ValidateService != nil && intent.Hooks.ValidateService.ScriptID != "" {
			vRes, vErr := s.runLifecycleHook(ctx, intent, targetID, component, previousActive, targetDir, release.ExecPhaseVerifyingHealth, *intent.Hooks.ValidateService, &seq)
			if vErr != nil && intent.Hooks.ValidateService.OnFailure != release.HookFailWarnContinue {
				healthErr = vErr
				reason = "validate_service_hook_failed"
				emitReceipt(release.ExecPhaseVerifyingHealth, release.PhaseStatusFailed, func(r *release.PhaseReceipt) {
					r.ExitCode = &vRes.ExitCode
					r.ReasonCode = reason
					r.Summary = vRes.Summary
					r.DurationMs = vRes.DurationMs
				})
			} else {
				emitReceipt(release.ExecPhaseVerifyingHealth, release.PhaseStatusSucceeded, func(r *release.PhaseReceipt) {
					r.Percent = 100
					r.ProbeStreak = fmt.Sprintf("%d/%d", consecutiveReadyProbes, consecutiveReadyProbes)
					r.ObservedVersion = intent.TargetVersion
					r.Summary = "readiness probes and custom service validation succeeded"
					r.DurationMs = s.now().Sub(healthStart).Milliseconds()
				})
			}
		} else {
			emitReceipt(release.ExecPhaseVerifyingHealth, release.PhaseStatusSucceeded, func(r *release.PhaseReceipt) {
				r.Percent = 100
				r.ProbeStreak = fmt.Sprintf("%d/%d", consecutiveReadyProbes, consecutiveReadyProbes)
				r.ObservedVersion = intent.TargetVersion
				r.Summary = "candidate passed consecutive readiness probes"
				r.DurationMs = s.now().Sub(healthStart).Milliseconds()
			})
		}
	}

	now := s.now()
	if healthErr == nil {
		postStart := s.now()
		if intent.Hooks != nil && intent.Hooks.AfterSwitch != nil && intent.Hooks.AfterSwitch.ScriptID != "" {
			_, _ = s.runLifecycleHook(ctx, intent, targetID, component, previousActive, targetDir, release.ExecPhasePostSwitch, *intent.Hooks.AfterSwitch, &seq)
		}
		// Settling pending.json commits the active generation after readiness verification passes.
		_ = os.Remove(pendingPath)
		_ = s.persistState(func(st *PersistedState) {
			if previousActive != intent.TargetVersion {
				st.PreviousVersion = previousActive
			}
			st.ActiveVersion = intent.TargetVersion
			st.ActiveMinRollback = candRec.MinRollbackVersion
			st.ManagedDaemons = targetDaemons
			st.Phase = release.PhaseSucceeded
			st.PendingVersion = ""
			st.PendingOperationID = ""
			st.LastTransitionAt = &now
			st.LastRolledBackFrom = ""
			st.LastFailureReason = ""
		})
		pruneGenerations(s.settings.RootDir, s.settings.RetainGenerations, intent.TargetVersion, previousActive)
		emitReceipt(release.ExecPhasePostSwitch, release.PhaseStatusSucceeded, func(r *release.PhaseReceipt) {
			r.Percent = 100
			r.ObservedVersion = intent.TargetVersion
			r.Summary = fmt.Sprintf("committed active generation %s", intent.TargetVersion)
			r.DurationMs = s.now().Sub(postStart).Milliseconds()
		})
		return
	}

	// 3. Automatic Self-Healing Rollback: stop broken candidate, run rollback hook if configured, and restore previous generation!
	rbStart := s.now()
	emitReceipt(release.ExecPhaseRollingBack, release.PhaseStatusRunning, func(r *release.PhaseReceipt) {
		r.ReasonCode = reason
		r.Summary = fmt.Sprintf("stopping failed candidate %s and restoring %s", intent.TargetVersion, previousActive)
	})
	rollbackDrainCtx, cancelRbDrain := context.WithTimeout(context.Background(), 5*time.Second)
	s.stopCurrentChildren(rollbackDrainCtx)
	cancelRbDrain()

	if intent.Hooks != nil && intent.Hooks.Rollback != nil && intent.Hooks.Rollback.ScriptID != "" {
		prevDir := filepath.Join(s.settings.RootDir, "releases", previousActive)
		_, _ = s.runLifecycleHook(ctx, intent, targetID, component, intent.TargetVersion, prevDir, release.ExecPhaseRollingBack, *intent.Hooks.Rollback, &seq)
	}

	// Clearing pending.json prevents re-triggering the failed candidate after rollback completes.
	_ = os.Remove(pendingPath)
	_, rbBootErr := s.bootGeneration(previousActive, previousDaemons)
	emitReceipt(release.ExecPhaseRollingBack, release.PhaseStatusSucceeded, func(r *release.PhaseReceipt) {
		r.Percent = 100
		r.Summary = fmt.Sprintf("re-spawned previous generation %s", previousActive)
		r.DurationMs = s.now().Sub(rbStart).Milliseconds()
	})

	rbVerifyStart := s.now()
	var rbHealthErr error
	if rbBootErr != nil {
		rbHealthErr = rbBootErr
	} else {
		_, rbHealthErr = s.waitUntilHealthy(ctx, s.settings.HealthTimeout, nil)
	}
	if rbHealthErr == nil {
		emitReceipt(release.ExecPhaseVerifyingRollback, release.PhaseStatusSucceeded, func(r *release.PhaseReceipt) {
			r.Percent = 100
			r.ObservedVersion = previousActive
			r.ReasonCode = reason
			r.Summary = fmt.Sprintf("rollback generation %s verified healthy", previousActive)
			r.DurationMs = s.now().Sub(rbVerifyStart).Milliseconds()
		})
	} else {
		emitReceipt(release.ExecPhaseVerifyingRollback, release.PhaseStatusFailed, func(r *release.PhaseReceipt) {
			r.ReasonCode = "rollback_readiness_failed"
			r.Summary = fmt.Sprintf("rollback generation %s failed readiness probe", previousActive)
			r.DurationMs = s.now().Sub(rbVerifyStart).Milliseconds()
		})
	}

	_ = s.persistState(func(st *PersistedState) {
		st.ActiveVersion = previousActive
		st.ActiveMinRollback = previousMinRollback
		st.ManagedDaemons = previousDaemons
		if rbHealthErr == nil {
			st.Phase = release.PhaseRolledBack
		} else {
			st.Phase = release.PhaseFailed
		}
		st.PendingVersion = ""
		st.PendingOperationID = ""
		st.LastTransitionAt = &now
		st.LastRolledBackFrom = intent.TargetVersion
		st.LastFailureReason = reason
	})
}

func (s *Supervisor) runLifecycleHook(
	ctx context.Context,
	intent release.SwitchIntent,
	targetID, component, fromVer, activeDir string,
	phase release.ExecutionPhase,
	binding release.HookBinding,
	seq *uint64,
) (release.ScriptExecResult, error) {
	return runAllowlistedScript(ctx, s.settings.ScriptsDir, s.now, release.ScriptExecRequest{
		OperationID:   intent.OperationID,
		TargetID:      targetID,
		Component:     component,
		Action:        intent.Action,
		Phase:         phase,
		FromVersion:   fromVer,
		TargetVersion: intent.TargetVersion,
		ActiveDir:     activeDir,
		ExtractedDir:  activeDir,
		Binding:       binding,
		OnPhaseReceipt: func(r release.PhaseReceipt) {
			*seq++
			r.Seq = *seq
			r.Driver = release.DriverManagedDaemon
			// Best-effort hook sub-progress persistence into the operation's NDJSON journal.
			_ = appendOperationReceipt(s.settings.RootDir, r)
		},
	})
}

var errChildExitedEarly = errors.New("candidate process exited during health gate")

func (s *Supervisor) bootGeneration(version string, managedDaemons []string) (release.GenerationRecord, error) {
	genDir := filepath.Join(s.settings.RootDir, "releases", version)
	rec, err := verifyInstalledGeneration(genDir, version, s.settings.TrustedKeys, false)
	if err != nil {
		return release.GenerationRecord{}, err
	}
	daemons := normalizeDaemonList(managedDaemons, s.settings.ManagedDaemons)
	byCommand := make(map[string]string, len(rec.Binaries))
	for _, b := range rec.Binaries {
		byCommand[b.Command] = b.File
	}

	var spawned []*managedProc
	stopSpawned := func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), s.effectiveStopTimeout())
		defer cancel()
		stopProcs(stopCtx, spawned)
	}
	for _, cmdName := range daemons {
		binFile, ok := byCommand[cmdName]
		if !ok {
			if cmdName == "server" {
				stopSpawned()
				return release.GenerationRecord{}, errors.New("server binary missing in generation")
			}
			continue
		}
		proc, err := spawnChild(cmdName, filepath.Join(genDir, binFile))
		if err != nil {
			stopSpawned()
			return release.GenerationRecord{}, err
		}
		spawned = append(spawned, proc)
	}
	if len(spawned) == 0 {
		return release.GenerationRecord{}, errors.New("no managed daemon binary matched in generation")
	}

	s.mu.Lock()
	s.children = spawned
	s.mu.Unlock()
	return rec, nil
}

func spawnChild(name, exePath string) (*managedProc, error) {
	cmd := exec.Command(exePath)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
		close(done)
	}()
	return &managedProc{name: name, exePath: exePath, cmd: cmd, doneCh: done}, nil
}

func (s *Supervisor) waitUntilHealthy(ctx context.Context, timeout time.Duration, onStreak func(int)) (int, error) {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	streaks := 0
	for {
		if exited := s.anyChildExited(); exited != nil {
			return streaks, errChildExitedEarly
		}
		if s.probeReady(ctx) {
			streaks++
			if onStreak != nil {
				onStreak(streaks)
			}
			if streaks >= consecutiveReadyProbes {
				return streaks, nil
			}
		} else {
			streaks = 0
		}
		select {
		case <-ctx.Done():
			return streaks, ctx.Err()
		case <-deadline.C:
			return streaks, errors.New("readiness probe timed out")
		case <-ticker.C:
		}
	}
}

func (s *Supervisor) probeReady(ctx context.Context) bool {
	reqCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, s.settings.ReadyURL, nil)
	if err != nil {
		return false
	}
	resp, err := s.probeClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	var payload struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&payload); err != nil {
		return false
	}
	return payload.Status == "ready"
}

func (s *Supervisor) anyChildExited() error {
	s.mu.Lock()
	children := s.children
	s.mu.Unlock()
	for _, ch := range children {
		if ch == nil || ch.doneCh == nil {
			continue
		}
		select {
		case err := <-ch.doneCh:
			if err != nil {
				return err
			}
			return errors.New("managed daemon exited prematurely with code 0")
		default:
		}
	}
	return nil
}

// healExitedChildren respawns individual crashed managed daemons in place without
// killing healthy sibling processes. Non-critical worker sidecars (media-worker, async-worker)
// that exceed maxCrashRestarts within crashRestartWindow enter isolated exponential backoff
// and log a high-priority error instead of taking down healthy server or realtime-gateway daemons.
func (s *Supervisor) healExitedChildren(ctx context.Context) error {
	s.mu.Lock()
	snapshot := make([]*managedProc, len(s.children))
	copy(snapshot, s.children)
	s.mu.Unlock()

	now := s.now()
	serverRespawned := false
	for idx, ch := range snapshot {
		if ch == nil {
			continue
		}
		// 1. Handle degraded sidecars waiting on exponential backoff before retry.
		if ch.doneCh == nil {
			if !ch.degraded || now.Before(ch.nextRetryAt) {
				continue
			}
			var recent []time.Time
			for _, ts := range ch.restartTimes {
				if now.Sub(ts) <= crashRestartWindow {
					recent = append(recent, ts)
				}
			}
			replacement, err := spawnChild(ch.name, ch.exePath)
			if err != nil {
				backoff := s.sidecarBackoffDuration(ch.backoffStep)
				nextProc := &managedProc{
					name:         ch.name,
					exePath:      ch.exePath,
					restartTimes: recent,
					degraded:     true,
					backoffStep:  ch.backoffStep + 1,
					nextRetryAt:  now.Add(backoff),
				}
				s.replaceChildAt(idx, ch, nextProc)
				s.log().ErrorContext(ctx, "degraded worker sidecar respawn failed; extending backoff",
					slog.String("daemon", ch.name),
					slog.String("backoff", backoff.String()),
					slog.Time("next_retry_at", nextProc.nextRetryAt),
				)
				continue
			}
			replacement.restartTimes = append(recent, now)
			replacement.degraded = true
			replacement.backoffStep = ch.backoffStep
			if !s.replaceChildAt(idx, ch, replacement) {
				stopCtx, cancel := context.WithTimeout(context.Background(), s.effectiveStopTimeout())
				stopProcs(stopCtx, []*managedProc{replacement})
				cancel()
			}
			continue
		}

		select {
		case exitErr := <-ch.doneCh:
			var recent []time.Time
			for _, ts := range ch.restartTimes {
				if now.Sub(ts) <= crashRestartWindow {
					recent = append(recent, ts)
				}
			}
			if len(recent) >= maxCrashRestarts {
				if isWorkerSidecarDaemon(ch.name) {
					backoff := s.sidecarBackoffDuration(ch.backoffStep)
					degradedProc := &managedProc{
						name:         ch.name,
						exePath:      ch.exePath,
						restartTimes: recent,
						degraded:     true,
						backoffStep:  ch.backoffStep + 1,
						nextRetryAt:  now.Add(backoff),
					}
					s.replaceChildAt(idx, ch, degradedProc)
					attrs := []any{
						slog.String("daemon", ch.name),
						slog.Int("crashes_in_window", len(recent)),
						slog.Int("max_crashes", maxCrashRestarts),
						slog.String("backoff", backoff.String()),
						slog.Time("next_retry_at", degradedProc.nextRetryAt),
					}
					if exitErr != nil {
						attrs = append(attrs, slog.String("exit_error", exitErr.Error()))
					}
					s.log().ErrorContext(ctx, "worker sidecar exceeded crash budget; entering isolated exponential backoff without stopping primary daemons", attrs...)
					continue
				}
				if exitErr != nil {
					return fmt.Errorf("managed daemon %q exceeded crash loop budget (%d/%d): %w", ch.name, len(recent), maxCrashRestarts, exitErr)
				}
				return fmt.Errorf("managed daemon %q exceeded crash loop budget (%d/%d)", ch.name, len(recent), maxCrashRestarts)
			}
			replacement, err := spawnChild(ch.name, ch.exePath)
			if err != nil {
				if isWorkerSidecarDaemon(ch.name) {
					backoff := s.sidecarBackoffDuration(ch.backoffStep)
					degradedProc := &managedProc{
						name:         ch.name,
						exePath:      ch.exePath,
						restartTimes: recent,
						degraded:     true,
						backoffStep:  ch.backoffStep + 1,
						nextRetryAt:  now.Add(backoff),
					}
					s.replaceChildAt(idx, ch, degradedProc)
					s.log().ErrorContext(ctx, "worker sidecar respawn failed; entering isolated exponential backoff",
						slog.String("daemon", ch.name),
						slog.String("backoff", backoff.String()),
						slog.String("error", err.Error()),
					)
					continue
				}
				return fmt.Errorf("respawn managed daemon %q: %w", ch.name, err)
			}
			replacement.restartTimes = append(recent, now)
			if !s.replaceChildAt(idx, ch, replacement) {
				stopCtx, cancel := context.WithTimeout(context.Background(), s.effectiveStopTimeout())
				stopProcs(stopCtx, []*managedProc{replacement})
				cancel()
				continue
			}
			if ch.name == "server" {
				serverRespawned = true
			}
		default:
			if ch.degraded && len(ch.restartTimes) > 0 && now.Sub(ch.restartTimes[len(ch.restartTimes)-1]) > crashRestartWindow {
				s.mu.Lock()
				if idx < len(s.children) && s.children[idx] == ch {
					ch.degraded = false
					ch.backoffStep = 0
					ch.restartTimes = nil
				}
				s.mu.Unlock()
			}
		}
	}
	if serverRespawned {
		if _, err := s.waitUntilHealthy(ctx, s.settings.HealthTimeout, nil); err != nil {
			return fmt.Errorf("respawned server failed readiness recovery: %w", err)
		}
	}
	return nil
}

func (s *Supervisor) replaceChildAt(idx int, expected, replacement *managedProc) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if idx < len(s.children) && s.children[idx] == expected {
		s.children[idx] = replacement
		return true
	}
	return false
}

func withBoundedStopTimeout(ctx context.Context, fallback time.Duration) (context.Context, context.CancelFunc) {
	if fallback <= 0 {
		fallback = defaultStopTimeout
	}
	if ctx == nil {
		return context.WithTimeout(context.Background(), fallback)
	}
	if _, hasDeadline := ctx.Deadline(); hasDeadline {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, fallback)
}

func (s *Supervisor) stopCurrentChildren(ctx context.Context) {
	s.mu.Lock()
	children := s.children
	s.children = nil
	s.mu.Unlock()
	stopCtx, cancel := withBoundedStopTimeout(ctx, s.effectiveStopTimeout())
	defer cancel()
	stopProcs(stopCtx, children)
}

func stopProcs(ctx context.Context, children []*managedProc) {
	if len(children) == 0 {
		return
	}
	stopCtx, cancel := withBoundedStopTimeout(ctx, defaultStopTimeout)
	defer cancel()

	for _, ch := range children {
		if ch != nil && ch.cmd != nil && ch.cmd.Process != nil {
			// Best-effort graceful signal before waiting or escalating to Kill on drain deadline.
			_ = sendGracefulStop(ch.cmd.Process)
		}
	}
	for _, ch := range children {
		if ch == nil || ch.doneCh == nil {
			continue
		}
		select {
		case <-ch.doneCh:
		case <-stopCtx.Done():
			if ch.cmd != nil && ch.cmd.Process != nil {
				// Drain deadline expired; force-kill remaining child process before awaiting Wait() reap.
				_ = ch.cmd.Process.Kill()
			}
			<-ch.doneCh
		}
	}
}

func (s *Supervisor) persistState(mutate func(*PersistedState)) error {
	s.mu.Lock()
	mutate(&s.state)
	snapshot := s.state
	s.mu.Unlock()
	return writeAtomicJSON(filepath.Join(s.settings.RootDir, "state.json"), snapshot)
}
