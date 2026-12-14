package hostmgr

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/release"
)

type Agent struct {
	settings AgentSettings
	clock    clock.Source
	mu       sync.Mutex
	staging  bool
	bundles  map[string]*bundlePointerCache
}

func NewAgent(s AgentSettings, clk clock.Source) *Agent {
	return &Agent{
		settings: s,
		clock:    clk,
		bundles:  make(map[string]*bundlePointerCache),
	}
}

func (a *Agent) now() time.Time {
	if a.clock != nil {
		return a.clock.Now().UTC()
	}
	return time.Now().UTC()
}

func (a *Agent) resolveMode() release.HostMode {
	switch a.settings.Mode {
	case "disabled":
		return release.ModeDisabled
	case "advisory":
		return release.ModeAdvisory
	case "managed":
		return release.ModeManaged
	default:
		if a.settings.RootDir == "" {
			return release.ModeAdvisory
		}
		if _, err := readState(a.settings.RootDir); err == nil {
			return release.ModeManaged
		}
		return release.ModeAdvisory
	}
}

func (a *Agent) Status(ctx context.Context) (release.HostStatus, error) {
	if err := ctx.Err(); err != nil {
		return release.HostStatus{}, err
	}
	stamp := release.CurrentStamp()
	mode := a.resolveMode()
	scripts, _, _ := discoverScriptsInDir(a.settings.ScriptsDir)
	status := release.HostStatus{
		Mode:               mode,
		Stamp:              stamp,
		ActiveVersion:      stamp.Version,
		ManagedDaemons:     []string{"server"},
		Phase:              release.PhaseIdle,
		CachedVersions:     []string{},
		BundleHostingReady: a.settings.BundleRootDir != "",
		ScriptsAvailable:   len(scripts),
	}
	if mode != release.ModeManaged || a.settings.RootDir == "" {
		return status, nil
	}
	st, err := readState(a.settings.RootDir)
	if err == nil {
		if st.ActiveVersion != "" {
			status.ActiveVersion = st.ActiveVersion
		}
		status.ActiveMinRollback = st.ActiveMinRollback
		status.PreviousVersion = st.PreviousVersion
		if len(st.ManagedDaemons) > 0 {
			status.ManagedDaemons = st.ManagedDaemons
		}
		if st.Phase != "" {
			status.Phase = st.Phase
		}
		status.PendingVersion = st.PendingVersion
		status.PendingOperationID = st.PendingOperationID
		status.LastTransitionAt = st.LastTransitionAt
		status.LastRolledBackFrom = st.LastRolledBackFrom
		status.LastFailureReason = st.LastFailureReason
	}
	a.mu.Lock()
	isStaging := a.staging
	a.mu.Unlock()
	if isStaging && status.Phase == release.PhaseIdle {
		status.Phase = release.PhaseStaging
	}
	if _, err := os.Stat(filepath.Join(a.settings.RootDir, "intents", "pending.json")); err == nil && status.Phase != release.PhaseVerifyingHealth {
		status.Phase = release.PhasePendingSwitch
	}
	status.CachedVersions = listCachedGenerations(a.settings.RootDir, a.settings.TrustedKeys)
	return status, nil
}

func (a *Agent) HasCachedGeneration(ctx context.Context, version string) (release.GenerationRecord, bool, error) {
	if err := ctx.Err(); err != nil {
		return release.GenerationRecord{}, false, err
	}
	sv, err := release.ParseSemVer(version)
	if err != nil {
		return release.GenerationRecord{}, false, release.NewError(release.ErrInvalidContract, "invalid target semantic version")
	}
	canon := sv.CoreString()
	if a.resolveMode() != release.ModeManaged || a.settings.RootDir == "" {
		return release.GenerationRecord{}, false, nil
	}
	genDir := filepath.Join(a.settings.RootDir, "releases", canon)
	rec, err := verifyInstalledGeneration(genDir, canon, a.settings.TrustedKeys, false)
	if err != nil {
		return release.GenerationRecord{}, false, nil
	}
	return rec, true, nil
}

func (a *Agent) StageGeneration(ctx context.Context, commit release.StageGenerationCommit, stream func(dst io.Writer) error) (release.GenerationRecord, error) {
	if err := ctx.Err(); err != nil {
		return release.GenerationRecord{}, err
	}
	if a.resolveMode() != release.ModeManaged || a.settings.RootDir == "" {
		return release.GenerationRecord{}, release.NewError(release.ErrHostNotManaged, "host does not operate in managed generation mode")
	}
	sv, err := release.ParseSemVer(commit.Version)
	if err != nil {
		return release.GenerationRecord{}, release.NewError(release.ErrInvalidContract, "invalid generation version")
	}
	canonVer := sv.CoreString()
	if err := release.ValidateResourceSpec(commit.Resource); err != nil {
		return release.GenerationRecord{}, err
	}
	wantSHA, ok := commit.Resource.SHA256Hex()
	if !ok {
		return release.GenerationRecord{}, release.NewError(release.ErrInvalidContract, "invalid resource digest")
	}

	if len(a.settings.TrustedKeys) > 0 {
		if len(commit.SignedIndexRaw) == 0 {
			return release.GenerationRecord{}, release.NewError(release.ErrUntrustedSignature, "missing signed update index proof")
		}
		idx, parseErr := release.ParseAndValidateUpdateIndex(commit.SignedIndexRaw, commit.Channel, time.Time{}, 0, false)
		if parseErr != nil {
			return release.GenerationRecord{}, parseErr
		}
		if _, vErr := release.VerifyUpdateIndex(a.settings.TrustedKeys, idx, commit.SignedIndexRaw, commit.SignedDetachedSig); vErr != nil {
			return release.GenerationRecord{}, vErr
		}
	}

	a.mu.Lock()
	if a.staging {
		a.mu.Unlock()
		return release.GenerationRecord{}, release.NewError(release.ErrOperationBusy, "another generation staging operation is already running")
	}
	a.staging = true
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.staging = false
		a.mu.Unlock()
	}()

	finalDir := filepath.Join(a.settings.RootDir, "releases", canonVer)
	if existing, err := verifyInstalledGeneration(finalDir, canonVer, a.settings.TrustedKeys, true); err == nil {
		return existing, nil
	}

	stagingBase := filepath.Join(a.settings.RootDir, "staging")
	releasesBase := filepath.Join(a.settings.RootDir, "releases")
	if err := os.MkdirAll(stagingBase, 0700); err != nil {
		return release.GenerationRecord{}, err
	}
	if err := os.MkdirAll(releasesBase, 0755); err != nil {
		return release.GenerationRecord{}, err
	}

	workDir, err := os.MkdirTemp(stagingBase, "stage-"+canonVer+"-*")
	if err != nil {
		return release.GenerationRecord{}, err
	}
	defer os.RemoveAll(workDir)

	archivePath := filepath.Join(workDir, "bundle.archive")
	archiveFile, err := os.OpenFile(archivePath, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return release.GenerationRecord{}, err
	}
	streamErr := stream(archiveFile)
	syncErr := archiveFile.Sync()
	closeErr := archiveFile.Close()
	if streamErr != nil {
		return release.GenerationRecord{}, streamErr
	}
	if syncErr != nil || closeErr != nil {
		return release.GenerationRecord{}, release.NewError(release.ErrInvalidContract, "failed syncing staged archive")
	}
	st, err := os.Stat(archivePath)
	if err != nil || st.Size() != commit.Resource.Size {
		return release.GenerationRecord{}, release.NewError(release.ErrInvalidContract, "staged archive size mismatch")
	}
	gotArchiveSHA, err := fileSHA256(archivePath)
	if err != nil || gotArchiveSHA != wantSHA {
		return release.GenerationRecord{}, release.NewError(release.ErrInvalidContract, "staged archive SHA-256 mismatch")
	}

	unpackDir := filepath.Join(workDir, "unpacked")
	if err := os.Mkdir(unpackDir, 0755); err != nil {
		return release.GenerationRecord{}, err
	}
	bins, err := unpackGenerationResource(archivePath, commit.Resource, unpackDir)
	if err != nil {
		return release.GenerationRecord{}, err
	}

	tg := hostTarget()
	pubAt := commit.PublishedAt
	if pubAt.IsZero() {
		pubAt = a.now()
	}
	rec := release.GenerationRecord{
		Format:             release.GenerationRecordFormat,
		Version:            canonVer,
		Channel:            commit.Channel,
		PublishedAt:        pubAt,
		MinUpgradeFrom:     commit.MinUpgradeFrom,
		MinRollbackVersion: commit.MinRollbackVersion,
		Target:             tg,
		SourceRevision:     commit.SourceRevision,
		Binaries:           bins,
	}
	if err := release.ValidateGenerationRecord(rec, canonVer, tg); err != nil {
		return release.GenerationRecord{}, err
	}
	if err := writeAtomicJSON(filepath.Join(unpackDir, generationRecordFile), rec); err != nil {
		return release.GenerationRecord{}, err
	}
	if len(commit.SignedIndexRaw) > 0 {
		proof := indexProofEnvelope{
			Channel:        commit.Channel,
			ResourceID:     commit.Resource.ID,
			ResourceDigest: wantSHA,
			RawIndex:       commit.SignedIndexRaw,
			DetachedSig:    commit.SignedDetachedSig,
		}
		if err := writeAtomicJSON(filepath.Join(unpackDir, generationProofFile), proof); err != nil {
			return release.GenerationRecord{}, err
		}
	}

	if err := os.RemoveAll(finalDir); err != nil {
		return release.GenerationRecord{}, err
	}
	if err := os.Rename(unpackDir, finalDir); err != nil {
		return release.GenerationRecord{}, err
	}
	return rec, nil
}

func (a *Agent) RequestSwitch(ctx context.Context, intent release.SwitchIntent) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if a.resolveMode() != release.ModeManaged || a.settings.RootDir == "" {
		return release.NewError(release.ErrHostNotManaged, "host does not operate in managed generation mode")
	}
	sv, err := release.ParseSemVer(intent.TargetVersion)
	if err != nil {
		return release.NewError(release.ErrInvalidContract, "invalid switch target version")
	}
	canonVer := sv.CoreString()
	genDir := filepath.Join(a.settings.RootDir, "releases", canonVer)
	if _, err := verifyInstalledGeneration(genDir, canonVer, a.settings.TrustedKeys, true); err != nil {
		return release.NewError(release.ErrReleaseNotStaged, "target release generation is not verified on local disk")
	}

	intentsDir := filepath.Join(a.settings.RootDir, "intents")
	if err := os.MkdirAll(intentsDir, 0700); err != nil {
		return err
	}
	pendingPath := filepath.Join(intentsDir, "pending.json")
	if _, err := os.Stat(pendingPath); err == nil {
		return release.NewError(release.ErrOperationBusy, "a generation switch is already pending")
	}
	intent.TargetVersion = canonVer
	if intent.RequestedAt.IsZero() {
		intent.RequestedAt = a.now()
	}
	return writeAtomicJSON(pendingPath, intent)
}

func (a *Agent) ReadSwitchReceipts(ctx context.Context, operationID string) ([]release.PhaseReceipt, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return readOperationReceipts(a.settings.RootDir, operationID)
}

func (a *Agent) ListScripts(ctx context.Context) ([]release.ScriptDescriptor, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	list, _, err := discoverScriptsInDir(a.settings.ScriptsDir)
	return list, err
}

func (a *Agent) ExecuteScript(ctx context.Context, req release.ScriptExecRequest) (release.ScriptExecResult, error) {
	return runAllowlistedScript(ctx, a.settings.ScriptsDir, a.now, req)
}

func sha256String(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
