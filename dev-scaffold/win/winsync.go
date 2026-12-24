// Command winsync bridges Windows NTFS + WSL2 9P (drvfs) mounts into a
// container's native Linux filesystem so inotify-driven tools (Vite HMR,
// Nuxt/Nitro, Air) trigger in real time without shadowing Linux node_modules
// or compiling across the 9P hypervisor bus.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

var tmpSeq atomic.Uint64

type ignoreRules struct {
	anyDepthDirs   map[string]bool
	anchoredDirs   map[string]bool
	ignoreSuffixes []string
}

func parseIgnoreRules(dirSpec, suffixSpec string) ignoreRules {
	r := ignoreRules{
		anyDepthDirs: make(map[string]bool),
		anchoredDirs: make(map[string]bool),
	}
	for _, raw := range strings.Split(dirSpec, ",") {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			continue
		}
		if strings.HasPrefix(tok, "/") {
			clean := strings.Trim(filepath.ToSlash(tok), "/")
			if clean != "" {
				r.anchoredDirs[clean] = true
			}
		} else {
			r.anyDepthDirs[strings.Trim(tok, "/")] = true
		}
	}
	for _, raw := range strings.Split(suffixSpec, ",") {
		tok := strings.TrimSpace(raw)
		if tok != "" {
			r.ignoreSuffixes = append(r.ignoreSuffixes, tok)
		}
	}
	return r
}

func (r ignoreRules) skipDir(relSlash, baseName string) bool {
	if r.anyDepthDirs[baseName] {
		return true
	}
	return r.anchoredDirs[relSlash]
}

func (r ignoreRules) skipFile(baseName string) bool {
	if baseName == ".DS_Store" || baseName == "Thumbs.db" || baseName == "Desktop.ini" {
		return true
	}
	if strings.HasPrefix(baseName, ".winsync-") && strings.HasSuffix(baseName, ".tmp") {
		return true
	}
	for _, suf := range r.ignoreSuffixes {
		if strings.HasSuffix(baseName, suf) {
			return true
		}
	}
	return false
}

type fileSnap struct {
	size    int64
	modNano int64
	hash    [32]byte
}

type scannedEntry struct {
	size    int64
	modNano int64
}

type extraFileSpec struct {
	src     string
	dst     string
	restart bool
}

type hookSpec struct {
	triggers map[string]bool
	command  string
}

type multiFlag []string

func (m *multiFlag) String() string { return strings.Join(*m, ";") }
func (m *multiFlag) Set(v string) error {
	*m = append(*m, v)
	return nil
}

func parseExtraFiles(specs []string) ([]extraFileSpec, error) {
	var out []extraFileSpec
	for _, s := range specs {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		parts := strings.Split(s, ":")
		if len(parts) < 2 || len(parts) > 3 {
			return nil, fmt.Errorf("invalid -extra-file %q (want src:dst[:restart])", s)
		}
		ef := extraFileSpec{src: parts[0], dst: parts[1]}
		if len(parts) == 3 && parts[2] == "restart" {
			ef.restart = true
		}
		out = append(out, ef)
	}
	return out, nil
}

func parseHooks(specs []string) ([]hookSpec, error) {
	var out []hookSpec
	for _, s := range specs {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		idx := strings.Index(s, "=>")
		if idx <= 0 || idx+2 >= len(s) {
			return nil, fmt.Errorf("invalid -hook %q (want file1,file2=>command)", s)
		}
		trigs := make(map[string]bool)
		for _, f := range strings.Split(s[:idx], ",") {
			clean := strings.Trim(filepath.ToSlash(strings.TrimSpace(f)), "/")
			if clean != "" {
				trigs[clean] = true
			}
		}
		cmd := strings.TrimSpace(s[idx+2:])
		if len(trigs) == 0 || cmd == "" {
			return nil, fmt.Errorf("invalid -hook %q", s)
		}
		out = append(out, hookSpec{triggers: trigs, command: cmd})
	}
	return out, nil
}

func scanTree(root string, rules ignoreRules, workers int) (map[string]scannedEntry, error) {
	if workers < 1 {
		workers = 4
	}
	out := make(map[string]scannedEntry, 512)
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, workers)

	var walkDir func(relSlash string)
	walkDir = func(relSlash string) {
		defer wg.Done()
		fullDir := root
		if relSlash != "" {
			fullDir = filepath.Join(root, filepath.FromSlash(relSlash))
		}

		sem <- struct{}{}
		entries, err := os.ReadDir(fullDir)
		<-sem
		if err != nil {
			return
		}

		var localFiles []struct {
			rel   string
			entry scannedEntry
		}

		for _, d := range entries {
			name := d.Name()
			childRel := name
			if relSlash != "" {
				childRel = relSlash + "/" + name
			}
			if d.Type()&fs.ModeSymlink != 0 {
				continue
			}
			if d.IsDir() {
				if rules.skipDir(childRel, name) {
					continue
				}
				wg.Add(1)
				go walkDir(childRel)
				continue
			}
			if rules.skipFile(name) {
				continue
			}
			info, infoErr := d.Info()
			if infoErr != nil || !info.Mode().IsRegular() {
				continue
			}
			localFiles = append(localFiles, struct {
				rel   string
				entry scannedEntry
			}{
				rel: childRel,
				entry: scannedEntry{
					size:    info.Size(),
					modNano: info.ModTime().UnixNano(),
				},
			})
		}

		if len(localFiles) > 0 {
			mu.Lock()
			for _, lf := range localFiles {
				out[lf.rel] = lf.entry
			}
			mu.Unlock()
		}
	}

	if _, err := os.Stat(root); err != nil {
		return nil, err
	}
	wg.Add(1)
	go walkDir("")
	wg.Wait()
	return out, nil
}

func normalizeContent(data []byte) []byte {
	if bytes.HasPrefix(data, []byte("#!")) && bytes.Contains(data, []byte("\r\n")) {
		return bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	}
	return data
}

func readStableHostFile(fullPath string, wasNonEmpty bool) ([]byte, scannedEntry, [32]byte, error) {
	var zeroHash [32]byte
	info, err := os.Stat(fullPath)
	if err != nil {
		return nil, scannedEntry{}, zeroHash, err
	}
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return nil, scannedEntry{}, zeroHash, err
	}
	// Guard against non-atomic Windows editor saves that briefly truncate to 0 bytes before flushing.
	if wasNonEmpty && len(data) == 0 {
		time.Sleep(45 * time.Millisecond)
		if info2, err2 := os.Stat(fullPath); err2 == nil {
			if data2, err3 := os.ReadFile(fullPath); err3 == nil {
				info = info2
				data = data2
			}
		}
	}
	data = normalizeContent(data)
	sum := sha256.Sum256(data)
	return data, scannedEntry{size: info.Size(), modNano: info.ModTime().UnixNano()}, sum, nil
}

func hashExistingFile(fullPath string) ([32]byte, bool) {
	var zero [32]byte
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return zero, false
	}
	return sha256.Sum256(data), true
}

func atomicWriteFile(dstPath string, data []byte) error {
	dir := filepath.Dir(dstPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	mode := fs.FileMode(0o644)
	if st, err := os.Stat(dstPath); err == nil {
		mode = st.Mode().Perm()
	} else if bytes.HasPrefix(data, []byte("#!")) {
		mode = 0o755
	}
	if bytes.HasPrefix(data, []byte("#!")) && mode&0o111 == 0 {
		mode |= 0o755
	}

	tmpPath := filepath.Join(dir, fmt.Sprintf(".winsync-%d-%d.tmp", os.Getpid(), tmpSeq.Add(1)))
	f, err := os.OpenFile(tmpPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, wErr := f.Write(data)
	cErr := f.Close()
	if wErr != nil {
		_ = os.Remove(tmpPath)
		return wErr
	}
	if cErr != nil {
		_ = os.Remove(tmpPath)
		return cErr
	}
	if err := os.Chmod(tmpPath, mode); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, dstPath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

func pruneEmptyParents(dstRoot, relSlash string) {
	dir := filepath.Dir(filepath.Join(dstRoot, filepath.FromSlash(relSlash)))
	cleanRoot := filepath.Clean(dstRoot)
	for dir != cleanRoot && strings.HasPrefix(dir, cleanRoot+string(os.PathSeparator)) {
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) > 0 {
			return
		}
		if os.Remove(dir) != nil {
			return
		}
		dir = filepath.Dir(dir)
	}
}

type mirrorEngine struct {
	name       string
	srcRoot    string
	dstRoot    string
	rules      ignoreRules
	restartSet map[string]bool
	hooks      []hookSpec
	extraFiles []extraFileSpec
	workers    int
	snapshots  map[string]fileSnap
	extraSnaps map[string]fileSnap
}

func newMirrorEngine(name, srcRoot, dstRoot string, rules ignoreRules, restartOn string, hooks []hookSpec, extras []extraFileSpec) *mirrorEngine {
	rset := make(map[string]bool)
	for _, raw := range strings.Split(restartOn, ",") {
		clean := strings.Trim(filepath.ToSlash(strings.TrimSpace(raw)), "/")
		if clean != "" {
			rset[clean] = true
		}
	}
	return &mirrorEngine{
		name:       name,
		srcRoot:    srcRoot,
		dstRoot:    dstRoot,
		rules:      rules,
		restartSet: rset,
		hooks:      hooks,
		extraFiles: extras,
		workers:    8,
		snapshots:  make(map[string]fileSnap, 512),
		extraSnaps: make(map[string]fileSnap, len(extras)),
	}
}

func (m *mirrorEngine) logf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "[winsync:%s] "+format+"\n", append([]any{m.name}, args...)...)
}

func (m *mirrorEngine) syncExtras(initial bool) (changed bool, needRestart bool) {
	for _, ef := range m.extraFiles {
		data, entry, sum, err := readStableHostFile(ef.src, !initial)
		if err != nil {
			continue
		}
		prev, hadPrev := m.extraSnaps[ef.src]
		if !initial && hadPrev && prev.hash == sum {
			m.extraSnaps[ef.src] = fileSnap{size: entry.size, modNano: entry.modNano, hash: sum}
			continue
		}
		dstHash, dstOK := hashExistingFile(ef.dst)
		if !dstOK || dstHash != sum {
			if err := atomicWriteFile(ef.dst, data); err != nil {
				m.logf("failed to sync extra file %s -> %s: %v", ef.src, ef.dst, err)
				continue
			}
			changed = true
			if !initial && ef.restart {
				needRestart = true
			}
		}
		m.extraSnaps[ef.src] = fileSnap{size: entry.size, modNano: entry.modNano, hash: sum}
	}
	return changed, needRestart
}

func (m *mirrorEngine) initialSync(ctx context.Context) error {
	start := time.Now()
	m.syncExtras(true)

	srcTree, err := scanTree(m.srcRoot, m.rules, m.workers)
	if err != nil {
		return err
	}
	dstTree, _ := scanTree(m.dstRoot, m.rules, m.workers)

	type jobResult struct {
		rel     string
		snap    fileSnap
		written bool
		err     error
	}

	rels := make([]string, 0, len(srcTree))
	for rel := range srcTree {
		rels = append(rels, rel)
	}

	results := make(chan jobResult, len(rels))
	sem := make(chan struct{}, m.workers)
	var wg sync.WaitGroup

	for _, rel := range rels {
		wg.Add(1)
		go func(rel string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			srcPath := filepath.Join(m.srcRoot, filepath.FromSlash(rel))
			dstPath := filepath.Join(m.dstRoot, filepath.FromSlash(rel))

			data, entry, srcHash, rErr := readStableHostFile(srcPath, false)
			if rErr != nil {
				results <- jobResult{rel: rel, err: rErr}
				return
			}
			snap := fileSnap{size: entry.size, modNano: entry.modNano, hash: srcHash}
			if dstHash, ok := hashExistingFile(dstPath); ok && dstHash == srcHash {
				results <- jobResult{rel: rel, snap: snap, written: false}
				return
			}
			if wErr := atomicWriteFile(dstPath, data); wErr != nil {
				results <- jobResult{rel: rel, err: wErr}
				return
			}
			results <- jobResult{rel: rel, snap: snap, written: true}
		}(rel)
	}
	wg.Wait()
	close(results)

	var updated []string
	updatedSet := make(map[string]bool)
	for res := range results {
		if res.err != nil {
			if !errors.Is(res.err, fs.ErrNotExist) {
				m.logf("initial sync warning on %s: %v", res.rel, res.err)
			}
			continue
		}
		m.snapshots[res.rel] = res.snap
		if res.written {
			updated = append(updated, res.rel)
			updatedSet[res.rel] = true
		}
	}

	var deleted int
	for dstRel := range dstTree {
		if _, existsInSrc := srcTree[dstRel]; !existsInSrc {
			if strings.HasSuffix(dstRel, ".gen.ts") || strings.HasSuffix(dstRel, ".gen.tsx") {
				continue
			}
			dstPath := filepath.Join(m.dstRoot, filepath.FromSlash(dstRel))
			if os.Remove(dstPath) == nil {
				pruneEmptyParents(m.dstRoot, dstRel)
				deleted++
			}
		}
	}

	m.logf("initial workspace sync ready in %dms (%d tracked, %d updated, %d stale removed)",
		time.Since(start).Milliseconds(), len(m.snapshots), len(updated), deleted)

	m.runMatchingHooks(ctx, updatedSet, true)
	return nil
}

func (m *mirrorEngine) runMatchingHooks(ctx context.Context, changedFiles map[string]bool, initial bool) (ran bool, allOK bool) {
	allOK = true
	for _, h := range m.hooks {
		matched := false
		for f := range changedFiles {
			if h.triggers[f] {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		ran = true
		m.logf("running dependency hook: %s", h.command)
		cmd := exec.CommandContext(ctx, "sh", "-c", h.command)
		cmd.Dir = m.dstRoot
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			allOK = false
			if initial {
				m.logf("startup hook warning: %v", err)
			} else {
				m.logf("hook failed (keeping current dev process alive until next save): %v", err)
			}
		}
	}
	return ran, allOK
}

type pollOutcome struct {
	changedFiles []string
	needRestart  bool
}

func (m *mirrorEngine) pollOnce(ctx context.Context) pollOutcome {
	extraChanged, extraRestart := m.syncExtras(false)

	current, err := scanTree(m.srcRoot, m.rules, m.workers)
	if err != nil {
		return pollOutcome{needRestart: extraRestart}
	}

	hasDiff := false
	for rel, cur := range current {
		prev, ok := m.snapshots[rel]
		if !ok || prev.size != cur.size || prev.modNano != cur.modNano {
			hasDiff = true
			break
		}
	}
	if !hasDiff {
		for rel := range m.snapshots {
			if _, ok := current[rel]; !ok {
				hasDiff = true
				break
			}
		}
	}

	if !hasDiff && !extraChanged {
		return pollOutcome{}
	}

	// Micro-debounce so multi-file saves (Save All, codegen, git checkout) coalesce into one HMR batch.
	if hasDiff {
		select {
		case <-ctx.Done():
			return pollOutcome{}
		case <-time.After(45 * time.Millisecond):
		}
		if refreshed, rErr := scanTree(m.srcRoot, m.rules, m.workers); rErr == nil {
			current = refreshed
		}
	}

	changedSet := make(map[string]bool)
	var changedList []string

	for rel, cur := range current {
		prev, hadPrev := m.snapshots[rel]
		if hadPrev && prev.size == cur.size && prev.modNano == cur.modNano {
			continue
		}
		srcPath := filepath.Join(m.srcRoot, filepath.FromSlash(rel))
		wasNonEmpty := hadPrev && prev.size > 0
		data, stableEntry, sum, rErr := readStableHostFile(srcPath, wasNonEmpty)
		if rErr != nil {
			continue
		}
		m.snapshots[rel] = fileSnap{size: stableEntry.size, modNano: stableEntry.modNano, hash: sum}
		if hadPrev && prev.hash == sum {
			continue
		}
		dstPath := filepath.Join(m.dstRoot, filepath.FromSlash(rel))
		if wErr := atomicWriteFile(dstPath, data); wErr != nil {
			m.logf("sync write error on %s: %v", rel, wErr)
			continue
		}
		changedSet[rel] = true
		changedList = append(changedList, rel)
	}

	for rel := range m.snapshots {
		if _, stillThere := current[rel]; !stillThere {
			delete(m.snapshots, rel)
			dstPath := filepath.Join(m.dstRoot, filepath.FromSlash(rel))
			if err := os.Remove(dstPath); err == nil || errors.Is(err, fs.ErrNotExist) {
				pruneEmptyParents(m.dstRoot, rel)
				changedSet[rel] = true
				changedList = append(changedList, "-"+rel)
			}
		}
	}

	if extraChanged {
		changedList = append(changedList, "(extra-config)")
	}
	if len(changedList) == 0 {
		return pollOutcome{}
	}

	sort.Strings(changedList)
	if len(changedList) <= 5 {
		m.logf("synced %d change(s): %s", len(changedList), strings.Join(changedList, ", "))
	} else {
		m.logf("synced %d change(s): %s ... (+%d more)", len(changedList), strings.Join(changedList[:5], ", "), len(changedList)-5)
	}

	needRestart := extraRestart
	for f := range changedSet {
		if m.restartSet[f] {
			needRestart = true
		}
	}

	hookRan, hookOK := m.runMatchingHooks(ctx, changedSet, false)
	if hookRan {
		if hookOK {
			needRestart = true
		} else {
			// Keep the running dev server online if dependency installation failed mid-edit.
			needRestart = false
		}
	}

	return pollOutcome{
		changedFiles: changedList,
		needRestart:  needRestart,
	}
}

type childSupervisor struct {
	name    string
	dir     string
	argv    []string
	mu      sync.Mutex
	cmd     *exec.Cmd
	doneCh  chan error
	running bool
}

func newChildSupervisor(name, dir string, argv []string) *childSupervisor {
	return &childSupervisor{name: name, dir: dir, argv: argv}
}

func (s *childSupervisor) logf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "[winsync:%s] "+format+"\n", append([]any{s.name}, args...)...)
}

func (s *childSupervisor) start() (<-chan error, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		return s.doneCh, nil
	}
	cmd := exec.Command(s.argv[0], s.argv[1:]...)
	cmd.Dir = s.dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	done := make(chan error, 1)
	s.cmd = cmd
	s.doneCh = done
	s.running = true
	go func() {
		err := cmd.Wait()
		s.mu.Lock()
		if s.cmd == cmd {
			s.running = false
		}
		s.mu.Unlock()
		done <- err
		close(done)
	}()
	return done, nil
}

func (s *childSupervisor) stop(grace time.Duration) {
	s.mu.Lock()
	if !s.running || s.cmd == nil || s.cmd.Process == nil {
		s.mu.Unlock()
		return
	}
	pid := s.cmd.Process.Pid
	done := s.doneCh
	s.mu.Unlock()

	_ = syscall.Kill(-pid, syscall.SIGTERM)
	select {
	case <-done:
		return
	case <-time.After(grace):
		s.logf("grace period elapsed, sending SIGKILL to process group %d", pid)
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		<-done
	}
}

func (s *childSupervisor) restart(grace time.Duration) (<-chan error, error) {
	s.stop(grace)
	return s.start()
}

func main() {
	var (
		name         = flag.String("name", "app", "logical service name for logs")
		srcRoot      = flag.String("src", "/mnt/host-src", "read-only host bind mount directory")
		dstRoot      = flag.String("dst", ".", "container native workspace directory")
		interval     = flag.Duration("interval", 250*time.Millisecond, "9P stat polling interval")
		ignoreDir    = flag.String("ignore-dir", ".git,node_modules", "comma-separated ignored dirs (prefix / for root-anchored)")
		ignoreSuffix = flag.String("ignore-suffix", ".swp,.swo,.tmp,~", "comma-separated ignored file suffixes")
		restartOn    = flag.String("restart-on", "", "comma-separated relative paths triggering graceful dev process restart")
		extraSpecs   multiFlag
		hookSpecs    multiFlag
	)
	flag.Var(&extraSpecs, "extra-file", "extra file sync spec src:dst[:restart] (repeatable)")
	flag.Var(&hookSpecs, "hook", "dependency hook file1,file2=>shell_command (repeatable)")
	flag.Parse()

	if envInt := strings.TrimSpace(os.Getenv("DOKIDOKI_WIN_POLL_INTERVAL")); envInt != "" {
		if d, err := time.ParseDuration(envInt); err == nil && d >= 50*time.Millisecond {
			*interval = d
		}
	}

	argv := flag.Args()
	if len(argv) > 0 && argv[0] == "--" {
		argv = argv[1:]
	}
	if len(argv) == 0 {
		fmt.Fprintln(os.Stderr, "[winsync] missing child command after flags")
		os.Exit(2)
	}

	extras, err := parseExtraFiles(extraSpecs)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[winsync:%s] %v\n", *name, err)
		os.Exit(2)
	}
	hooks, err := parseHooks(hookSpecs)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[winsync:%s] %v\n", *name, err)
		os.Exit(2)
	}

	ctx, stopSignals := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stopSignals()

	absDst, err := filepath.Abs(*dstRoot)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[winsync:%s] resolve dst %q: %v\n", *name, *dstRoot, err)
		os.Exit(1)
	}

	rules := parseIgnoreRules(*ignoreDir, *ignoreSuffix)
	engine := newMirrorEngine(*name, *srcRoot, absDst, rules, *restartOn, hooks, extras)

	hostMounted := false
	if st, statErr := os.Stat(*srcRoot); statErr == nil && st.IsDir() {
		hostMounted = true
		if syncErr := engine.initialSync(ctx); syncErr != nil {
			engine.logf("initial sync warning: %v", syncErr)
		}
	} else {
		engine.logf("host mount %s not present; running child command directly without live mirror", *srcRoot)
	}

	sup := newChildSupervisor(*name, absDst, argv)
	childDone, err := sup.start()
	if err != nil {
		engine.logf("failed to start %v: %v", argv, err)
		os.Exit(1)
	}
	lastStart := time.Now()
	standbyForFix := false

	if !hostMounted {
		select {
		case <-ctx.Done():
			sup.stop(6 * time.Second)
			os.Exit(0)
		case waitErr := <-childDone:
			if waitErr != nil {
				os.Exit(1)
			}
			os.Exit(0)
		}
	}

	ticker := time.NewTicker(*interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			engine.logf("shutting down dev process...")
			sup.stop(6 * time.Second)
			return

		case waitErr, ok := <-childDone:
			if !ok {
				childDone = nil
				continue
			}
			childDone = nil
			if ctx.Err() != nil {
				return
			}
			uptime := time.Since(lastStart)
			if uptime < 5*time.Second {
				standbyForFix = true
				engine.logf("dev process exited quickly (%v); keeping container alive — save a fix on Windows to auto-resume", waitErr)
				continue
			}
			engine.logf("dev process exited (%v); respawning in 1s...", waitErr)
			select {
			case <-ctx.Done():
				return
			case <-time.After(1 * time.Second):
			}
			lastStart = time.Now()
			if nextDone, sErr := sup.start(); sErr != nil {
				standbyForFix = true
				engine.logf("respawn failed (%v); waiting for next file save", sErr)
			} else {
				childDone = nextDone
			}

		case <-ticker.C:
			outcome := engine.pollOnce(ctx)
			if len(outcome.changedFiles) == 0 {
				continue
			}
			if standbyForFix {
				engine.logf("change detected while in standby; starting dev process...")
				lastStart = time.Now()
				if nextDone, sErr := sup.start(); sErr != nil {
					engine.logf("start failed (%v); still waiting for next save", sErr)
				} else {
					standbyForFix = false
					childDone = nextDone
				}
				continue
			}
			if outcome.needRestart {
				engine.logf("config/dependency change requires dev server restart; reloading...")
				lastStart = time.Now()
				if nextDone, rErr := sup.restart(5 * time.Second); rErr != nil {
					standbyForFix = true
					childDone = nil
					engine.logf("restart failed (%v); waiting for next file save", rErr)
				} else {
					childDone = nextDone
				}
			}
		}
	}
}
