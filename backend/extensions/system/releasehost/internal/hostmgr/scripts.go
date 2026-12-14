package hostmgr

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/release"
)

const (
	defaultScriptTimeout = 120 * time.Second
	maxScriptTimeout     = 30 * time.Minute
	maxScriptSummaryLen  = 512
	phaseStdoutPrefix    = "::dokidoki-phase::"
)

type scriptReportLine struct {
	Status          string `json:"status,omitempty"`
	Percent         int    `json:"percent,omitempty"`
	StepCurrent     int    `json:"stepCurrent,omitempty"`
	StepTotal       int    `json:"stepTotal,omitempty"`
	ObservedVersion string `json:"observedVersion,omitempty"`
	ReasonCode      string `json:"reasonCode,omitempty"`
	Summary         string `json:"summary,omitempty"`
}

func discoverScriptsInDir(scriptsDir string) ([]release.ScriptDescriptor, map[string]string, error) {
	if strings.TrimSpace(scriptsDir) == "" {
		return []release.ScriptDescriptor{}, map[string]string{}, nil
	}
	entries, err := os.ReadDir(scriptsDir)
	if errors.Is(err, os.ErrNotExist) {
		return []release.ScriptDescriptor{}, map[string]string{}, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var out []release.ScriptDescriptor
	paths := make(map[string]string, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") || entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		fullPath := filepath.Join(scriptsDir, name)
		info, statErr := os.Lstat(fullPath)
		if statErr != nil || !info.Mode().IsRegular() {
			continue
		}
		if runtime.GOOS != "windows" && info.Mode().Perm()&0002 != 0 {
			// Reject world-writable scripts to preserve host privilege boundary.
			continue
		}
		id := deriveScriptID(name)
		if !release.ValidComponentIdentifier(id) {
			continue
		}
		if _, dup := paths[id]; dup {
			continue
		}
		paths[id] = fullPath
		out = append(out, release.ScriptDescriptor{
			ID:        id,
			Filename:  name,
			SizeBytes: info.Size(),
			UpdatedAt: info.ModTime().UTC(),
		})
	}
	slices.SortFunc(out, func(a, b release.ScriptDescriptor) int {
		return strings.Compare(a.ID, b.ID)
	})
	if out == nil {
		out = []release.ScriptDescriptor{}
	}
	return out, paths, nil
}

func deriveScriptID(filename string) string {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".sh", ".ps1", ".bat", ".cmd", ".exe", ".py":
		return strings.ToLower(strings.TrimSuffix(filename, filepath.Ext(filename)))
	default:
		return strings.ToLower(filename)
	}
}

func runAllowlistedScript(ctx context.Context, scriptsDir string, nowFn func() time.Time, req release.ScriptExecRequest) (release.ScriptExecResult, error) {
	if err := ctx.Err(); err != nil {
		return release.ScriptExecResult{}, err
	}
	scriptID := strings.ToLower(strings.TrimSpace(req.Binding.ScriptID))
	if !release.ValidComponentIdentifier(scriptID) {
		return release.ScriptExecResult{}, release.NewError(release.ErrScriptNotAllowed, "invalid script identifier")
	}
	_, allowMap, err := discoverScriptsInDir(scriptsDir)
	if err != nil {
		return release.ScriptExecResult{}, err
	}
	scriptPath, ok := allowMap[scriptID]
	if !ok {
		return release.ScriptExecResult{}, release.NewError(release.ErrScriptNotAllowed, "script is not registered in UPDATE_SCRIPTS_DIR")
	}

	timeout := defaultScriptTimeout
	if req.Binding.TimeoutSeconds > 0 {
		timeout = time.Duration(req.Binding.TimeoutSeconds) * time.Second
		if timeout > maxScriptTimeout {
			timeout = maxScriptTimeout
		}
	}
	execCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	reportDir, err := os.MkdirTemp("", "dd-script-report-*")
	if err != nil {
		return release.ScriptExecResult{}, err
	}
	defer os.RemoveAll(reportDir)
	reportPath := filepath.Join(reportDir, "report.ndjson")
	if err := os.WriteFile(reportPath, nil, 0600); err != nil {
		return release.ScriptExecResult{}, err
	}

	cmd := buildScriptCommand(execCtx, scriptPath, string(req.Phase))
	cmd.Dir = filepath.Dir(scriptPath)
	cmd.Env = buildSanitizedScriptEnv(cmd.Environ(), req, reportPath)

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return release.ScriptExecResult{}, err
	}
	var stderrBuf boundedTailBuffer
	cmd.Stderr = &stderrBuf

	start := nowFn()
	if err := cmd.Start(); err != nil {
		return release.ScriptExecResult{ExitCode: -1}, release.NewError(release.ErrScriptExecutionFailed, "failed starting lifecycle script")
	}

	var observedMu sync.Mutex
	var latestObservedVer string
	var latestSummary string

	handleReport := func(rep scriptReportLine) {
		observedMu.Lock()
		if v := strings.TrimSpace(rep.ObservedVersion); v != "" {
			latestObservedVer = v
		}
		if s := sanitizeSummary(rep.Summary); s != "" {
			latestSummary = s
		}
		obsVer := latestObservedVer
		sum := latestSummary
		observedMu.Unlock()

		if req.OnPhaseReceipt == nil {
			return
		}
		st := release.PhaseStatusRunning
		switch release.PhaseStatus(strings.ToLower(strings.TrimSpace(rep.Status))) {
		case release.PhaseStatusWarning:
			st = release.PhaseStatusWarning
		case release.PhaseStatusRunning:
			st = release.PhaseStatusRunning
		}
		req.OnPhaseReceipt(release.PhaseReceipt{
			OperationID:     req.OperationID,
			TargetID:        req.TargetID,
			Component:       req.Component,
			Driver:          release.DriverCustomScript,
			Phase:           req.Phase,
			Status:          st,
			Percent:         rep.Percent,
			StepCurrent:     rep.StepCurrent,
			StepTotal:       rep.StepTotal,
			ObservedVersion: obsVer,
			ReasonCode:      sanitizeSummary(rep.ReasonCode),
			Summary:         sum,
			Timestamp:       nowFn(),
		})
	}

	stopTail := make(chan struct{})
	tailDone := make(chan struct{})
	go func() {
		defer close(tailDone)
		tailReportFile(reportPath, stopTail, handleReport)
	}()

	var stdoutTail boundedTailBuffer
	scanStdoutCommands(stdoutPipe, &stdoutTail, handleReport)

	waitErr := cmd.Wait()
	close(stopTail)
	<-tailDone

	durationMs := nowFn().Sub(start).Milliseconds()
	if durationMs < 0 {
		durationMs = 0
	}
	exitCode := 0
	if waitErr != nil {
		exitCode = 1
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			exitCode = exitErr.ExitCode()
		}
	}

	observedMu.Lock()
	finalObserved := latestObservedVer
	finalSummary := latestSummary
	observedMu.Unlock()

	if finalSummary == "" {
		if errText := sanitizeSummary(stderrBuf.String()); errText != "" {
			finalSummary = errText
		} else {
			finalSummary = sanitizeSummary(stdoutTail.String())
		}
	}

	res := release.ScriptExecResult{
		ExitCode:        exitCode,
		DurationMs:      durationMs,
		ObservedVersion: finalObserved,
		Summary:         finalSummary,
	}
	if errors.Is(execCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
		if res.Summary == "" {
			res.Summary = "lifecycle script timed out"
		}
		return res, release.NewError(release.ErrScriptExecutionFailed, "lifecycle script timed out")
	}
	if waitErr != nil {
		return res, release.NewError(release.ErrScriptExecutionFailed, "lifecycle script exited with non-zero status")
	}
	return res, nil
}

func buildScriptCommand(ctx context.Context, scriptPath string, phaseArg string) *exec.Cmd {
	ext := strings.ToLower(filepath.Ext(scriptPath))
	switch ext {
	case ".ps1":
		shell := "powershell.exe"
		if runtime.GOOS != "windows" {
			shell = "pwsh"
		}
		return exec.CommandContext(ctx, shell, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", scriptPath, phaseArg)
	case ".bat", ".cmd":
		return exec.CommandContext(ctx, "cmd.exe", "/d", "/c", scriptPath, phaseArg)
	case ".sh":
		return exec.CommandContext(ctx, "sh", scriptPath, phaseArg)
	default:
		return exec.CommandContext(ctx, scriptPath, phaseArg)
	}
}

func buildSanitizedScriptEnv(baseEnv []string, req release.ScriptExecRequest, reportPath string) []string {
	var env []string
	// Preserve minimal safe OS system paths without forwarding database or application secrets.
	for _, entry := range baseEnv {
		key, _, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		switch strings.ToUpper(key) {
		case "PATH", "PATHEXT", "SYSTEMROOT", "WINDIR", "COMSPEC", "HOME", "TMP", "TEMP", "TMPDIR", "USER":
			env = append(env, entry)
		}
	}
	env = append(env,
		"DD_OP_ID="+req.OperationID,
		"DD_TARGET_ID="+req.TargetID,
		"DD_COMPONENT="+req.Component,
		"DD_ACTION="+string(req.Action),
		"DD_PHASE="+string(req.Phase),
		"DD_FROM_VERSION="+req.FromVersion,
		"DD_TARGET_VERSION="+req.TargetVersion,
		"DD_ARTIFACT_PATH="+req.ArtifactPath,
		"DD_EXTRACTED_DIR="+req.ExtractedDir,
		"DD_ACTIVE_DIR="+req.ActiveDir,
		"DD_REPORT_FILE="+reportPath,
	)
	if len(req.Binding.Env) > 0 {
		keys := make([]string, 0, len(req.Binding.Env))
		for k := range req.Binding.Env {
			if validScriptParamKey(k) {
				keys = append(keys, k)
			}
		}
		slices.Sort(keys)
		for _, k := range keys {
			val := strings.ReplaceAll(strings.ReplaceAll(req.Binding.Env[k], "\x00", ""), "\n", " ")
			env = append(env, "DD_PARAM_"+strings.ToUpper(k)+"="+val)
		}
	}
	return env
}

func validScriptParamKey(k string) bool {
	if len(k) == 0 || len(k) > 48 {
		return false
	}
	for i := 0; i < len(k); i++ {
		c := k[i]
		isAlpha := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		isDigit := c >= '0' && c <= '9'
		if i == 0 && !isAlpha {
			return false
		}
		if !isAlpha && !isDigit && c != '_' {
			return false
		}
	}
	return true
}

func scanStdoutCommands(r io.Reader, tail *boundedTailBuffer, onReport func(scriptReportLine)) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 16<<10), 128<<10)
	for scanner.Scan() {
		line := scanner.Text()
		if trimmed, ok := strings.CutPrefix(strings.TrimSpace(line), phaseStdoutPrefix); ok {
			var rep scriptReportLine
			if json.Unmarshal([]byte(strings.TrimSpace(trimmed)), &rep) == nil {
				onReport(rep)
				continue
			}
		}
		_, _ = tail.Write([]byte(line + "\n")) // Tail buffer Write never fails and bounds memory to 2 KiB.
	}
}

func tailReportFile(reportPath string, stop <-chan struct{}, onReport func(scriptReportLine)) {
	var offset int64
	drainOnce := func() {
		f, err := os.Open(reportPath)
		if err != nil {
			return
		}
		defer f.Close()
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return
		}
		data, err := io.ReadAll(io.LimitReader(f, 256<<10))
		if err != nil || len(data) == 0 {
			return
		}
		for {
			nl := bytes.IndexByte(data, '\n')
			if nl < 0 {
				break
			}
			rawLine := bytes.TrimSpace(data[:nl])
			offset += int64(nl + 1)
			data = data[nl+1:]
			if len(rawLine) == 0 {
				continue
			}
			var rep scriptReportLine
			if json.Unmarshal(rawLine, &rep) == nil {
				onReport(rep)
			}
		}
	}

	ticker := time.NewTicker(40 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			drainOnce()
			return
		case <-ticker.C:
			drainOnce()
		}
	}
}

type boundedTailBuffer struct {
	mu  sync.Mutex
	buf []byte
}

func (b *boundedTailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	const capBytes = 2048
	b.buf = append(b.buf, p...)
	if len(b.buf) > capBytes {
		b.buf = slices.Clone(b.buf[len(b.buf)-capBytes:])
	}
	return len(p), nil
}

func (b *boundedTailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.buf)
}

func sanitizeSummary(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	lines := strings.Split(s, "\n")
	last := strings.TrimSpace(lines[len(lines)-1])
	if len(last) > maxScriptSummaryLen {
		last = last[:maxScriptSummaryLen]
	}
	return last
}
