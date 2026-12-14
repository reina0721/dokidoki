package hostmgr

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/release"
)

type persistedBundleState struct {
	Format          int        `json:"format"`
	TargetID        string     `json:"targetId"`
	ActiveVersion   string     `json:"activeVersion,omitempty"`
	PreviousVersion string     `json:"previousVersion,omitempty"`
	LastSwitchedAt  *time.Time `json:"lastSwitchedAt,omitempty"`
}

type activeBundlePointer struct {
	dir     string
	version string
}

type bundlePointerCache struct {
	ptr atomic.Pointer[activeBundlePointer]
}

func (a *Agent) bundleDir(targetID string) (string, error) {
	if a.settings.BundleRootDir == "" {
		return "", release.NewError(release.ErrHostNotManaged, "bundle root directory is not configured")
	}
	if !release.ValidComponentIdentifier(targetID) {
		return "", release.NewError(release.ErrInvalidContract, "invalid bundle target identifier")
	}
	return filepath.Join(a.settings.BundleRootDir, targetID), nil
}

func readBundleState(targetDir string) (persistedBundleState, error) {
	var st persistedBundleState
	raw, err := os.ReadFile(filepath.Join(targetDir, "state.json"))
	if err != nil {
		return st, err
	}
	if err := json.Unmarshal(raw, &st); err != nil {
		return persistedBundleState{}, err
	}
	return st, nil
}

func listBundleGenerations(targetDir string) []string {
	genRoot := filepath.Join(targetDir, "generations")
	entries, err := os.ReadDir(genRoot)
	if err != nil {
		return []string{}
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && e.Type()&os.ModeSymlink == 0 {
			if _, err := release.ParseSemVer(e.Name()); err == nil {
				out = append(out, e.Name())
			}
		}
	}
	slices.SortFunc(out, func(a, b string) int {
		av, _ := release.ParseSemVer(a)
		bv, _ := release.ParseSemVer(b)
		return -release.CompareSemVer(av, bv)
	})
	if out == nil {
		return []string{}
	}
	return out
}

func (a *Agent) BundleStatus(ctx context.Context, targetID string) (release.HostedBundleStatus, error) {
	if err := ctx.Err(); err != nil {
		return release.HostedBundleStatus{}, err
	}
	tDir, err := a.bundleDir(targetID)
	if err != nil {
		return release.HostedBundleStatus{}, err
	}
	status := release.HostedBundleStatus{
		TargetID:       targetID,
		CachedVersions: listBundleGenerations(tDir),
	}
	if st, err := readBundleState(tDir); err == nil {
		status.ActiveVersion = st.ActiveVersion
		status.PreviousVersion = st.PreviousVersion
		status.LastSwitchedAt = st.LastSwitchedAt
		if st.ActiveVersion != "" {
			candDir := filepath.Join(tDir, "generations", st.ActiveVersion)
			if info, statErr := os.Stat(candDir); statErr == nil && info.IsDir() {
				status.ActiveDir = candDir
				a.storeActiveBundlePointer(targetID, candDir, st.ActiveVersion)
			}
		}
	}
	return status, nil
}

func (a *Agent) StageHostedBundle(ctx context.Context, targetID, version string, res release.ResourceSpec, stream func(dst io.Writer) error) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	tDir, err := a.bundleDir(targetID)
	if err != nil {
		return "", err
	}
	sv, err := release.ParseSemVer(version)
	if err != nil {
		return "", release.NewError(release.ErrInvalidContract, "invalid bundle semantic version")
	}
	canonVer := sv.CoreString()
	wantSHA, ok := res.SHA256Hex()
	if !ok || res.Size <= 0 {
		return "", release.NewError(release.ErrInvalidContract, "invalid bundle digest or size")
	}

	finalDir := filepath.Join(tDir, "generations", canonVer)
	sealFile := filepath.Join(finalDir, ".dokidoki-bundle-seal")
	if sealedBytes, readErr := os.ReadFile(sealFile); readErr == nil && string(sealedBytes) == wantSHA {
		return finalDir, nil
	}

	stageBase := filepath.Join(tDir, "staging")
	genBase := filepath.Join(tDir, "generations")
	if err := os.MkdirAll(stageBase, 0700); err != nil {
		return "", err
	}
	if err := os.MkdirAll(genBase, 0755); err != nil {
		return "", err
	}

	workDir, err := os.MkdirTemp(stageBase, "bundle-"+canonVer+"-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(workDir)

	archivePath := filepath.Join(workDir, "payload.archive")
	f, err := os.OpenFile(archivePath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	hasher := sha256.New()
	streamErr := stream(io.MultiWriter(f, hasher))
	syncErr := f.Sync()
	closeErr := f.Close()
	if streamErr != nil {
		return "", streamErr
	}
	if syncErr != nil || closeErr != nil {
		return "", release.NewError(release.ErrInvalidContract, "failed syncing staged directory bundle")
	}
	st, err := os.Stat(archivePath)
	if err != nil || st.Size() != res.Size || hex.EncodeToString(hasher.Sum(nil)) != wantSHA {
		return "", release.NewError(release.ErrInvalidContract, "staged directory bundle size or SHA-256 mismatch")
	}

	unpackDir := filepath.Join(workDir, "unpacked")
	if err := os.MkdirAll(unpackDir, 0755); err != nil {
		return "", err
	}
	if res.Format == "raw" {
		entry := defaultExecutableFilename(targetID, res.Extract.Entry)
		rawData, readErr := os.ReadFile(archivePath)
		if readErr != nil {
			return "", readErr
		}
		if err := os.WriteFile(filepath.Join(unpackDir, entry), rawData, 0644); err != nil {
			return "", err
		}
	} else {
		if err := unpackDirectoryBundle(archivePath, res.Format, res.Extract.StripComponents, unpackDir); err != nil {
			return "", err
		}
	}
	if err := os.WriteFile(filepath.Join(unpackDir, ".dokidoki-bundle-seal"), []byte(wantSHA), 0644); err != nil {
		return "", err
	}
	if err := os.RemoveAll(finalDir); err != nil {
		return "", err
	}
	if err := os.Rename(unpackDir, finalDir); err != nil {
		return "", err
	}
	return finalDir, nil
}

func (a *Agent) ActivateHostedBundle(ctx context.Context, targetID, version string, retain int) (string, string, error) {
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	tDir, err := a.bundleDir(targetID)
	if err != nil {
		return "", "", err
	}
	sv, err := release.ParseSemVer(version)
	if err != nil {
		return "", "", release.NewError(release.ErrInvalidContract, "invalid bundle semantic version")
	}
	canonVer := sv.CoreString()
	genDir := filepath.Join(tDir, "generations", canonVer)
	if info, statErr := os.Stat(genDir); statErr != nil || !info.IsDir() {
		return "", "", release.NewError(release.ErrReleaseNotStaged, "target hosted bundle generation is not staged on disk")
	}

	prevState, _ := readBundleState(tDir)
	prevVer := prevState.ActiveVersion
	now := a.now()
	nextState := persistedBundleState{
		Format:          1,
		TargetID:        targetID,
		ActiveVersion:   canonVer,
		PreviousVersion: prevState.PreviousVersion,
		LastSwitchedAt:  &now,
	}
	if prevVer != "" && prevVer != canonVer {
		nextState.PreviousVersion = prevVer
	}
	if err := writeAtomicJSON(filepath.Join(tDir, "state.json"), nextState); err != nil {
		return "", "", err
	}
	a.storeActiveBundlePointer(targetID, genDir, canonVer)
	if retain <= 0 {
		retain = 2
	}
	pruneVersionedSubdirs(filepath.Join(tDir, "generations"), retain, canonVer, nextState.PreviousVersion)
	return prevVer, genDir, nil
}

func (a *Agent) RollbackHostedBundle(ctx context.Context, targetID, targetVersion string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	tDir, err := a.bundleDir(targetID)
	if err != nil {
		return "", err
	}
	ver := targetVersion
	if ver == "" {
		st, readErr := readBundleState(tDir)
		if readErr != nil || st.PreviousVersion == "" {
			return "", release.NewError(release.ErrReleaseNotStaged, "no previous hosted bundle generation available for rollback")
		}
		ver = st.PreviousVersion
	}
	_, activeDir, err := a.ActivateHostedBundle(ctx, targetID, ver, a.settings.RetainGenerations)
	return activeDir, err
}

func (a *Agent) ResolveHostedBundleDir(targetID string) (string, string, bool) {
	a.mu.Lock()
	slot := a.bundles[targetID]
	a.mu.Unlock()
	if slot != nil {
		if p := slot.ptr.Load(); p != nil && p.dir != "" {
			return p.dir, p.version, true
		}
	}
	tDir, err := a.bundleDir(targetID)
	if err != nil {
		return "", "", false
	}
	st, err := readBundleState(tDir)
	if err != nil || st.ActiveVersion == "" {
		return "", "", false
	}
	candDir := filepath.Join(tDir, "generations", st.ActiveVersion)
	if info, statErr := os.Stat(candDir); statErr != nil || !info.IsDir() {
		return "", "", false
	}
	a.storeActiveBundlePointer(targetID, candDir, st.ActiveVersion)
	return candDir, st.ActiveVersion, true
}

func (a *Agent) storeActiveBundlePointer(targetID, dir, version string) {
	a.mu.Lock()
	slot := a.bundles[targetID]
	if slot == nil {
		slot = &bundlePointerCache{}
		a.bundles[targetID] = slot
	}
	a.mu.Unlock()
	slot.ptr.Store(&activeBundlePointer{dir: dir, version: version})
}
