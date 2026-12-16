package control

import (
	"context"
	"encoding/binary"
	"io"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	semver "github.com/Masterminds/semver/v3"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/release"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	secretport "github.com/reina0721/dokidoki/backend/contracts/infra/secrets"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/systemupdate/internal/config"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

var (
	auditSaveSource      = audit.Define("systemupdate.source_save")
	auditVerifySource    = audit.Define("systemupdate.source_verify")
	auditUpsertTarget    = audit.Define("systemupdate.target_upsert")
	auditDeleteTarget    = audit.Define("systemupdate.target_delete")
	auditStageRelease    = audit.Define("systemupdate.stage")
	auditApplyRelease    = audit.Define("systemupdate.apply")
	auditCancelOperation = audit.Define("systemupdate.operation_cancel")
)

type PreUpdateBackuper interface {
	GetBackupPolicy(ctx context.Context) (storageport.BackupPolicy, error)
	CreateBackup(ctx context.Context, req storageport.BackupRequest, actor string) (storageport.BackupRecord, error)
}

type Service struct {
	Store             Store
	Feed              release.FeedClient
	Host              release.HostAgent
	Secrets           secretport.Reader
	RuntimeCfg        runtimecfg.Reader
	StorageGov        PreUpdateBackuper
	OutboundPost      HTTPPoster
	OutboundGet       HTTPGetter
	CloseOutboundHTTP func()
	Audit             audit.Recorder
	Clock             clock.Source
	Random            io.Reader

	mu            sync.Mutex
	opMu          sync.Mutex
	progress      *progressBus
	remoteWaiters map[string]*remoteWaitState
	bgCtx         context.Context
	bgCancel      context.CancelFunc
	asyncWG       sync.WaitGroup
}

func (s *Service) bus() *progressBus {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.progress == nil {
		s.progress = newProgressBus()
	}
	return s.progress
}

func (s *Service) loadSettings(ctx context.Context) config.Settings {
	return config.Load(ctx, s.RuntimeCfg)
}

func (s *Service) now() time.Time {
	if s.Clock != nil {
		return s.Clock.Now().UTC()
	}
	return time.Now().UTC()
}

func currentPlatform() release.TargetPlatform {
	return release.TargetPlatform{OS: runtime.GOOS, Arch: runtime.GOARCH}
}

// HostUnit returns the microkernel lifecycle unit for post-restart receipt reconciliation,
// multi-batch resumption, periodic background update checks, and quiescent SSE draining.
func (s *Service) HostUnit() host.Unit {
	return host.Unit{
		ID:         "domains.systemupdate.http",
		Init:       s.initLifecycle,
		Start:      s.startLifecycle,
		Background: s.runBackgroundLoop,
		Quiesce:    s.quiesceLifecycle,
	}
}

func (s *Service) initLifecycle(_ context.Context, res host.ResourceScope, _ host.TaskScope) error {
	if s.CloseOutboundHTTP != nil && res != nil {
		return res.Defer("operator-outbound-http", func(context.Context) error {
			s.CloseOutboundHTTP()
			return nil
		})
	}
	return nil
}

func (s *Service) startLifecycle(ctx context.Context, _ host.ResourceScope, _ host.TaskScope) error {
	s.mu.Lock()
	if s.bgCtx == nil {
		s.bgCtx, s.bgCancel = context.WithCancel(context.Background())
	}
	s.mu.Unlock()
	s.reconcileAndResumeOperations(ctx)
	return nil
}

func (s *Service) runBackgroundLoop(_ context.Context, _ host.ResourceScope, tasks host.TaskScope) error {
	if tasks == nil {
		return nil
	}
	return tasks.Go("auto-update-coordinator", false, func(ctx context.Context) error {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		var lastCheck time.Time

		for {
			select {
			case <-ctx.Done():
				return nil
			case <-ticker.C:
				cfg := s.loadSettings(ctx)
				if cfg.AutoCheckIntervalSeconds <= 0 || cfg.AutomationMode == config.AutomationManual {
					continue
				}
				interval := time.Duration(cfg.AutoCheckIntervalSeconds) * time.Second
				if cfg.AutoCheckJitterSeconds > 0 {
					interval += s.randomJitter(cfg.AutoCheckJitterSeconds)
				}
				now := s.now()
				if !lastCheck.IsZero() && now.Sub(lastCheck) < interval {
					continue
				}
				lastCheck = now
				if !cfg.WithinMaintenanceWindow(now) {
					continue
				}
				s.runAutomatedMaintenanceTick(ctx, cfg)
			}
		}
	})
}

func (s *Service) quiesceLifecycle(ctx context.Context) error {
	s.bus().closeAllForShutdown()
	s.mu.Lock()
	cancel := s.bgCancel
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	done := make(chan struct{})
	go func() {
		s.asyncWG.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Service) launchAsyncWork(fn func(context.Context)) {
	s.mu.Lock()
	baseCtx := s.bgCtx
	if baseCtx == nil {
		baseCtx, s.bgCancel = context.WithCancel(context.Background())
		s.bgCtx = baseCtx
	}
	s.asyncWG.Add(1)
	s.mu.Unlock()

	go func() {
		defer s.asyncWG.Done()
		fn(baseCtx)
	}()
}

func (s *Service) randomJitter(maxSeconds int) time.Duration {
	if maxSeconds <= 0 || s.Random == nil {
		return 0
	}
	var buf [4]byte
	if _, err := io.ReadFull(s.Random, buf[:]); err != nil {
		return 0
	}
	sec := int(binary.BigEndian.Uint32(buf[:]) % uint32(maxSeconds+1))
	return time.Duration(sec) * time.Second
}

func (s *Service) runAutomatedMaintenanceTick(ctx context.Context, cfg config.Settings) {
	if s.hasRunningOperation(ctx) {
		return
	}
	chk := s.CheckUpdates(ctx, []string{"en"})
	if chk.Outcome != OutcomeOK {
		return
	}
	curSV, errCur := semver.NewVersion(strings.TrimPrefix(chk.Value.ActiveVersion, "v"))
	for _, cand := range chk.Value.Releases {
		if cand.Version != chk.Value.LatestVersion || cand.Action != release.ActionUpgrade || !cand.Allowed {
			continue
		}
		if cand.RequiresManualApproval && cfg.AutomationMode != config.AutomationPrestageOnly {
			continue
		}
		candSV, errCand := semver.NewVersion(strings.TrimPrefix(cand.Version, "v"))
		switch cfg.AutomationMode {
		case config.AutomationPrestageOnly:
			if !cand.LocallyCached {
				_ = s.StageRelease(ctx, "00000000-0000-7000-8000-000000000000", cand.Version)
			}
		case config.AutomationAutoPatch:
			if errCur == nil && errCand == nil && curSV.Major() == candSV.Major() && curSV.Minor() == candSV.Minor() && !cand.Breaking {
				_ = s.ApplyRelease(ctx, "00000000-0000-7000-8000-000000000000", ApplyInput{
					Action:  string(release.ActionUpgrade),
					Version: cand.Version,
				})
			}
		case config.AutomationAutoCompatible:
			if errCur == nil && errCand == nil && curSV.Major() == candSV.Major() && !cand.Breaking {
				_ = s.ApplyRelease(ctx, "00000000-0000-7000-8000-000000000000", ApplyInput{
					Action:  string(release.ActionUpgrade),
					Version: cand.Version,
				})
			}
		}
		break
	}
}

func (s *Service) GetStatus(ctx context.Context) Result[release.HostStatus] {
	if s.Host == nil {
		return Result[release.HostStatus]{Outcome: OutcomeServiceUnavailable}
	}
	st, err := s.Host.Status(ctx)
	if err != nil {
		return Result[release.HostStatus]{Outcome: OutcomeServiceUnavailable, Err: err}
	}
	if s.Store != nil && (st.Phase == release.PhaseSucceeded || st.Phase == release.PhaseRolledBack) {
		var ts time.Time
		if st.LastTransitionAt != nil {
			ts = *st.LastTransitionAt
		}
		// Opportunistic single-batch reconciliation updates stale switching rows without failing status reads.
		_ = s.Store.ReconcilePendingOperations(ctx, st.ActiveVersion, st.LastRolledBackFrom, st.LastFailureReason, ts)
		s.reconcileAndResumeOperations(ctx)
	}
	return Result[release.HostStatus]{Value: st, Outcome: OutcomeOK}
}

func (s *Service) GetPublicLifecycle(ctx context.Context) Result[PublicLifecycleView] {
	if s.Host == nil || s.Store == nil {
		return Result[PublicLifecycleView]{Outcome: OutcomeServiceUnavailable}
	}
	hostSt, err := s.Host.Status(ctx)
	if err != nil {
		return Result[PublicLifecycleView]{Outcome: OutcomeServiceUnavailable, Err: err}
	}
	targets, err := s.effectiveTargets(ctx, hostSt)
	if err != nil {
		return Result[PublicLifecycleView]{Outcome: OutcomeServiceUnavailable, Err: err}
	}

	state := "idle"
	if pending, pErr := s.Store.ListPendingOperations(ctx); pErr == nil && len(pending) > 0 {
		state = "updating"
		for _, op := range pending {
			if op.Status == "handover_restarting" || op.Status == "switching" {
				state = "restarting"
				break
			}
		}
	} else if hostSt.Phase == release.PhaseRolledBack {
		state = "rolled_back"
	}

	pubTargets := make([]PublicTargetVersion, 0, len(targets))
	overallHint := "none"
	for _, tv := range targets {
		if tv.Driver == release.DriverDisabled {
			continue
		}
		hint := tv.ReloadHint
		if hint == "" {
			hint = "none"
		}
		if hintRank(hint) > hintRank(overallHint) {
			overallHint = hint
		}
		pubTargets = append(pubTargets, PublicTargetVersion{
			TargetID:   tv.TargetID,
			Component:  tv.Component,
			Version:    tv.CurrentVersion,
			ReloadHint: hint,
		})
	}
	updatedAt := s.now()
	if hostSt.LastTransitionAt != nil && !hostSt.LastTransitionAt.IsZero() {
		updatedAt = *hostSt.LastTransitionAt
	}
	return Result[PublicLifecycleView]{
		Outcome: OutcomeOK,
		Value: PublicLifecycleView{
			State:         state,
			ServerVersion: hostSt.ActiveVersion,
			ReloadHint:    overallHint,
			Targets:       pubTargets,
			UpdatedAt:     updatedAt,
		},
	}
}

func hintRank(h string) int {
	switch h {
	case "maintenance_curtain":
		return 3
	case "hard_reload":
		return 2
	case "soft_navigation":
		return 1
	default:
		return 0
	}
}

func (s *Service) GetSource(ctx context.Context) Result[SourceView] {
	if s.Store == nil || s.Feed == nil {
		return Result[SourceView]{Outcome: OutcomeServiceUnavailable}
	}
	rec, exists, err := s.Store.LoadConfig(ctx)
	if err != nil {
		return Result[SourceView]{Outcome: OutcomeServiceUnavailable, Err: err}
	}
	s.ensureNodeID(ctx, &rec, exists)
	return Result[SourceView]{Value: s.toSourceView(rec, exists), Outcome: OutcomeOK}
}

func (s *Service) SaveSource(ctx context.Context, actorAccountID string, in SaveSourceInput) Result[SourceView] {
	if s.Store == nil || s.Feed == nil || s.Audit == nil {
		return Result[SourceView]{Outcome: OutcomeServiceUnavailable}
	}
	mode := strings.ToLower(strings.TrimSpace(in.Mode))
	switch mode {
	case "default", "custom", "disabled":
	default:
		return Result[SourceView]{Outcome: OutcomeInvalidSource}
	}
	channel := strings.TrimSpace(in.Channel)
	if channel == "" {
		channel = "stable"
	}
	if !release.ValidChannelName(channel) {
		return Result[SourceView]{Outcome: OutcomeInvalidSource}
	}

	authMode := strings.ToLower(strings.TrimSpace(in.AuthMode))
	if authMode == "" {
		authMode = "none"
	}
	switch authMode {
	case "none", "bearer", "secret_ref":
	default:
		return Result[SourceView]{Outcome: OutcomeInvalidSource}
	}

	customURL := strings.TrimSpace(in.CustomFeedURL)
	if mode == "custom" {
		if _, err := release.ValidateEntryURL(customURL, true); err != nil {
			return Result[SourceView]{Outcome: OutcomeInvalidSource}
		}
	} else {
		customURL = ""
	}

	secretRes := strings.TrimSpace(in.SecretResource)
	if authMode == "secret_ref" {
		if !validSecretResourceName(secretRes) {
			return Result[SourceView]{Outcome: OutcomeInvalidSource}
		}
	} else {
		secretRes = ""
	}

	event := audit.Event{
		Action:  auditSaveSource,
		Actor:   audit.UUID(actorAccountID),
		Object:  audit.Ref("system_update_source", mode+":"+channel),
		Outcome: audit.Failed,
	}
	defer func() { audit.Emit(ctx, s.Audit, event) }()

	existing, hasExisting, err := s.Store.LoadConfig(ctx)
	if err != nil {
		return Result[SourceView]{Outcome: OutcomeServiceUnavailable, Err: err}
	}

	var bearer string
	if authMode == "bearer" {
		provided := strings.TrimSpace(in.BearerToken)
		switch {
		case provided != "":
			bearer = provided
		case hasExisting && existing.AuthMode == "bearer" && sameOriginStrings(existing.CustomFeedURL, customURL) && existing.Mode == mode:
			bearer = existing.BearerToken
		default:
			return Result[SourceView]{Outcome: OutcomeInvalidSource}
		}
	}

	var nextSeq uint64
	if hasExisting && existing.Mode == mode && existing.CustomFeedURL == customURL && existing.Channel == channel {
		nextSeq = existing.LastSequence
	}
	nodeID := existing.NodeID
	if nodeID == "" {
		nodeID, _ = entropy.UUIDv7At(s.Random, s.now())
	}

	now := s.now()
	nextRec := SourceRecord{
		NodeID:             nodeID,
		Mode:               mode,
		CustomFeedURL:      customURL,
		Channel:            channel,
		AuthMode:           authMode,
		BearerToken:        bearer,
		SecretResource:     secretRes,
		LastSequence:       nextSeq,
		UpdatedByAccountID: actorAccountID,
		UpdatedAt:          now,
	}
	if err := s.Store.SaveConfig(ctx, nextRec); err != nil {
		return Result[SourceView]{Outcome: OutcomeServiceUnavailable, Err: err}
	}
	event.Outcome = audit.Succeeded
	return Result[SourceView]{Value: s.toSourceView(nextRec, true), Outcome: OutcomeOK}
}

func (s *Service) VerifySource(ctx context.Context, actorAccountID string, in SaveSourceInput) Result[VerifySourceResult] {
	if s.Feed == nil || s.Audit == nil {
		return Result[VerifySourceResult]{Outcome: OutcomeServiceUnavailable}
	}
	channel := strings.TrimSpace(in.Channel)
	if channel == "" {
		channel = "stable"
	}
	if !release.ValidChannelName(channel) {
		return Result[VerifySourceResult]{Outcome: OutcomeInvalidSource}
	}
	event := audit.Event{
		Action:  auditVerifySource,
		Actor:   audit.UUID(actorAccountID),
		Object:  audit.Ref("system_update_source", channel),
		Outcome: audit.Failed,
	}
	defer func() { audit.Emit(ctx, s.Audit, event) }()

	rec := SourceRecord{
		Mode:           strings.ToLower(strings.TrimSpace(in.Mode)),
		CustomFeedURL:  strings.TrimSpace(in.CustomFeedURL),
		Channel:        channel,
		AuthMode:       strings.ToLower(strings.TrimSpace(in.AuthMode)),
		BearerToken:    strings.TrimSpace(in.BearerToken),
		SecretResource: strings.TrimSpace(in.SecretResource),
	}
	if rec.Mode == "" {
		if rec.CustomFeedURL != "" {
			rec.Mode = "custom"
		} else {
			rec.Mode = "default"
		}
	}
	if rec.AuthMode == "" {
		rec.AuthMode = "none"
	}
	if rec.AuthMode == "bearer" && rec.BearerToken == "" && s.Store != nil {
		if saved, ok, err := s.Store.LoadConfig(ctx); err == nil && ok && saved.AuthMode == "bearer" && sameOriginStrings(saved.CustomFeedURL, rec.CustomFeedURL) {
			rec.BearerToken = saved.BearerToken
		}
	}

	cfg := s.loadSettings(ctx)
	ep, out := s.resolveEndpoint(ctx, rec, cfg.RequireFeedExpiry)
	if out != OutcomeOK {
		return Result[VerifySourceResult]{Outcome: out}
	}

	verifiedIdx, err := s.Feed.FetchIndex(ctx, ep)
	if err != nil {
		return mapFeedOrHostError[VerifySourceResult](err)
	}

	tg := currentPlatform()
	var hostSt release.HostStatus
	if s.Host != nil {
		hostSt, _ = s.Host.Status(ctx)
	}
	var targets []TargetView
	if s.Store != nil {
		targets, _ = s.effectiveTargets(ctx, hostSt)
	}
	if len(targets) == 0 {
		targets = []TargetView{{TargetRecord: s.synthesizedDefaultTarget(hostSt)}}
	}

	activeExec := 0
	matchedExec := 0
	for _, r := range verifiedIdx.Releases {
		if r.Version != verifiedIdx.LatestVersion {
			continue
		}
		for _, tv := range targets {
			if !isExecutableDriver(tv.Driver) {
				continue
			}
			activeExec++
			res, matched, mErr := release.MatchResource(r.Resources, targetCoords(tv.TargetRecord, hostSt))
			if mErr != nil {
				return mapFeedOrHostError[VerifySourceResult](mErr)
			}
			if matched {
				if _, uErr := s.Feed.ResolveResourceURLs(ctx, verifiedIdx.EffectiveDocURL, verifiedIdx.EffectiveBase, res); uErr != nil {
					return mapFeedOrHostError[VerifySourceResult](uErr)
				}
				matchedExec++
			}
		}
		break
	}

	event.Outcome = audit.Succeeded
	return Result[VerifySourceResult]{
		Outcome: OutcomeOK,
		Value: VerifySourceResult{
			Channel:            verifiedIdx.Channel,
			Sequence:           verifiedIdx.Index.Sequence,
			LatestVersion:      verifiedIdx.LatestVersion,
			MatchedKeyID:       verifiedIdx.MatchedKeyID,
			EffectiveBaseURL:   verifiedIdx.EffectiveBase,
			TargetPlatform:     tg.Name(),
			TargetPresent:      activeExec > 0 && matchedExec == activeExec,
			MatchedTargetCount: matchedExec,
			ActiveTargetCount:  activeExec,
			ReleaseCount:       len(verifiedIdx.Releases),
		},
	}
}

func (s *Service) ListTargets(ctx context.Context) Result[[]TargetView] {
	if s.Store == nil || s.Host == nil {
		return Result[[]TargetView]{Outcome: OutcomeServiceUnavailable}
	}
	hostSt, err := s.Host.Status(ctx)
	if err != nil {
		return Result[[]TargetView]{Outcome: OutcomeServiceUnavailable, Err: err}
	}
	targets, err := s.effectiveTargets(ctx, hostSt)
	if err != nil {
		return Result[[]TargetView]{Outcome: OutcomeServiceUnavailable, Err: err}
	}
	return Result[[]TargetView]{Value: targets, Outcome: OutcomeOK}
}

func (s *Service) UpsertTarget(ctx context.Context, actorAccountID, targetID string, in SaveTargetInput) Result[TargetView] {
	if s.Store == nil || s.Host == nil || s.Audit == nil {
		return Result[TargetView]{Outcome: OutcomeServiceUnavailable}
	}
	tid := strings.TrimSpace(targetID)
	comp := strings.TrimSpace(in.Component)
	if !release.ValidComponentIdentifier(tid) || !release.ValidComponentIdentifier(comp) || !release.ValidTargetDriver(in.Driver) {
		return Result[TargetView]{Outcome: OutcomeInvalidTarget}
	}
	if in.BatchOrder < -100 || in.BatchOrder > 1000 || in.RetainGenerations < 0 || in.RetainGenerations > config.MaxBundleRetainGenerations {
		return Result[TargetView]{Outcome: OutcomeInvalidTarget}
	}
	dispName := strings.TrimSpace(in.DisplayName)
	if dispName == "" {
		dispName = tid
	}
	if len(dispName) > 128 {
		return Result[TargetView]{Outcome: OutcomeInvalidTarget}
	}
	curVer := strings.TrimSpace(in.CurrentVersion)
	if curVer != "" {
		sv, err := release.ParseSemVer(curVer)
		if err != nil {
			return Result[TargetView]{Outcome: OutcomeInvalidVersion}
		}
		curVer = sv.CoreString()
	}

	reloadHint := strings.ToLower(strings.TrimSpace(in.ReloadHint))
	switch reloadHint {
	case "", "none", "soft_navigation", "hard_reload", "maintenance_curtain":
		if reloadHint == "" {
			reloadHint = "none"
		}
	default:
		return Result[TargetView]{Outcome: OutcomeInvalidTarget}
	}

	for _, dm := range in.ManagedDaemons {
		if !release.ValidComponentIdentifier(dm) {
			return Result[TargetView]{Outcome: OutcomeInvalidTarget}
		}
	}
	for k, v := range in.MatchLabels {
		if !release.ValidComponentIdentifier(k) || len(v) > 64 {
			return Result[TargetView]{Outcome: OutcomeInvalidTarget}
		}
	}

	if in.Driver == release.DriverCustomScript && (in.Hooks == nil || in.Hooks.Apply == nil || strings.TrimSpace(in.Hooks.Apply.ScriptID) == "") {
		return Result[TargetView]{Outcome: OutcomeInvalidTarget}
	}
	if out := s.validateLifecycleHooks(ctx, in.Hooks); out != OutcomeOK {
		return Result[TargetView]{Outcome: out}
	}

	event := audit.Event{
		Action:  auditUpsertTarget,
		Actor:   audit.UUID(actorAccountID),
		Object:  audit.Ref("system_update_target", tid),
		Outcome: audit.Failed,
	}
	defer func() { audit.Emit(ctx, s.Audit, event) }()

	existing, hasExisting, err := s.Store.GetTarget(ctx, tid)
	if err != nil {
		return Result[TargetView]{Outcome: OutcomeServiceUnavailable, Err: err}
	}

	var remoteCfg *RemoteWebhookConfig
	if in.Driver == release.DriverRemoteWebhook {
		validatedRemote, rOut := validateAndMergeRemoteConfig(in.Remote, existing.Remote, hasExisting)
		if rOut != OutcomeOK {
			return Result[TargetView]{Outcome: rOut}
		}
		remoteCfg = validatedRemote
	}

	rec := TargetRecord{
		TargetID:           tid,
		DisplayName:        dispName,
		Component:          comp,
		Driver:             in.Driver,
		BatchOrder:         in.BatchOrder,
		CurrentVersion:     curVer,
		MatchProfile:       strings.TrimSpace(in.MatchProfile),
		MatchOS:            strings.TrimSpace(in.MatchOS),
		MatchArch:          strings.TrimSpace(in.MatchArch),
		MatchLabels:        in.MatchLabels,
		ManagedDaemons:     in.ManagedDaemons,
		ServeStatic:        in.ServeStatic,
		SpaFallback:        in.SpaFallback,
		ReloadHint:         reloadHint,
		RetainGenerations:  in.RetainGenerations,
		Remote:             remoteCfg,
		Hooks:              in.Hooks,
		UpdatedByAccountID: actorAccountID,
		UpdatedAt:          s.now(),
	}
	if err := s.Store.UpsertTarget(ctx, rec); err != nil {
		return Result[TargetView]{Outcome: OutcomeServiceUnavailable, Err: err}
	}
	event.Outcome = audit.Succeeded

	hostSt, _ := s.Host.Status(ctx)
	view := TargetView{
		TargetRecord:   sanitizeTargetForRead(rec),
		Persisted:      true,
		CachedVersions: []string{},
	}
	if rec.Driver == release.DriverManagedDaemon {
		if hostSt.ActiveVersion != "" {
			view.CurrentVersion = hostSt.ActiveVersion
		}
		view.CachedVersions = slices.Clone(hostSt.CachedVersions)
		view.PreviousVersion = hostSt.PreviousVersion
	} else if rec.Driver == release.DriverHostedDirectory {
		if bst, bErr := s.Host.BundleStatus(ctx, tid); bErr == nil {
			if bst.ActiveVersion != "" {
				view.CurrentVersion = bst.ActiveVersion
			}
			view.CachedVersions = slices.Clone(bst.CachedVersions)
			view.PreviousVersion = bst.PreviousVersion
		}
	}
	if view.CachedVersions == nil {
		view.CachedVersions = []string{}
	}
	return Result[TargetView]{Value: view, Outcome: OutcomeOK}
}

func (s *Service) DeleteTarget(ctx context.Context, actorAccountID, targetID string) Result[struct{}] {
	if s.Store == nil || s.Audit == nil {
		return Result[struct{}]{Outcome: OutcomeServiceUnavailable}
	}
	tid := strings.TrimSpace(targetID)
	if !release.ValidComponentIdentifier(tid) {
		return Result[struct{}]{Outcome: OutcomeInvalidTarget}
	}
	if s.hasRunningOperation(ctx) {
		return Result[struct{}]{Outcome: OutcomeOperationBusy}
	}

	event := audit.Event{
		Action:  auditDeleteTarget,
		Actor:   audit.UUID(actorAccountID),
		Object:  audit.Ref("system_update_target", tid),
		Outcome: audit.Failed,
	}
	defer func() { audit.Emit(ctx, s.Audit, event) }()

	deleted, err := s.Store.DeleteTarget(ctx, tid)
	if err != nil {
		return Result[struct{}]{Outcome: OutcomeServiceUnavailable, Err: err}
	}
	if !deleted {
		return Result[struct{}]{Outcome: OutcomeTargetNotFound}
	}
	event.Outcome = audit.Succeeded
	return Result[struct{}]{Outcome: OutcomeOK}
}

func (s *Service) ListScripts(ctx context.Context) Result[[]release.ScriptDescriptor] {
	if s.Host == nil {
		return Result[[]release.ScriptDescriptor]{Outcome: OutcomeServiceUnavailable}
	}
	list, err := s.Host.ListScripts(ctx)
	if err != nil {
		return Result[[]release.ScriptDescriptor]{Outcome: OutcomeServiceUnavailable, Err: err}
	}
	if list == nil {
		list = []release.ScriptDescriptor{}
	}
	return Result[[]release.ScriptDescriptor]{Value: list, Outcome: OutcomeOK}
}

func (s *Service) CheckUpdates(ctx context.Context, preferredLocales []string) Result[CheckResult] {
	if s.Store == nil || s.Feed == nil || s.Host == nil {
		return Result[CheckResult]{Outcome: OutcomeServiceUnavailable}
	}
	hostSt, err := s.Host.Status(ctx)
	if err != nil {
		return Result[CheckResult]{Outcome: OutcomeServiceUnavailable, Err: err}
	}
	rec, exists, err := s.Store.LoadConfig(ctx)
	if err != nil {
		return Result[CheckResult]{Outcome: OutcomeServiceUnavailable, Err: err}
	}
	if !exists {
		rec = s.defaultRecord()
	}
	nodeID := s.ensureNodeID(ctx, &rec, exists)
	cfg := s.loadSettings(ctx)

	ep, out := s.resolveEndpoint(ctx, rec, cfg.RequireFeedExpiry)
	if out != OutcomeOK {
		return Result[CheckResult]{Outcome: out}
	}
	verifiedIdx, err := s.Feed.FetchIndex(ctx, ep)
	if err != nil {
		return mapFeedOrHostError[CheckResult](err)
	}
	if exists && verifiedIdx.Index.Sequence > rec.LastSequence {
		// Monotonic sequence watermark update protects subsequent checks from feed replay.
		_ = s.Store.AdvanceSequenceWatermark(ctx, verifiedIdx.Index.Sequence)
	}

	targets, err := s.effectiveTargets(ctx, hostSt)
	if err != nil {
		return Result[CheckResult]{Outcome: OutcomeServiceUnavailable, Err: err}
	}

	candidates := make([]CandidateView, 0, len(verifiedIdx.Releases))
	for _, rel := range verifiedIdx.Releases {
		cand, _, _ := s.evaluateCandidateForTargets(nodeID, hostSt, targets, rel, cfg.RespectRolloutPolicy, false, preferredLocales)
		candidates = append(candidates, cand)
	}
	return Result[CheckResult]{
		Outcome: OutcomeOK,
		Value: CheckResult{
			Channel:        verifiedIdx.Channel,
			Sequence:       verifiedIdx.Index.Sequence,
			LatestVersion:  verifiedIdx.LatestVersion,
			ActiveVersion:  hostSt.ActiveVersion,
			TargetPlatform: currentPlatform().Name(),
			Releases:       candidates,
		},
	}
}

func (s *Service) StageRelease(ctx context.Context, actorAccountID, targetVersion string) Result[StageResult] {
	if s.Store == nil || s.Feed == nil || s.Host == nil || s.Audit == nil {
		return Result[StageResult]{Outcome: OutcomeServiceUnavailable}
	}
	sv, err := release.ParseSemVer(targetVersion)
	if err != nil {
		return Result[StageResult]{Outcome: OutcomeInvalidVersion}
	}
	canonVer := sv.CoreString()

	event := audit.Event{
		Action:  auditStageRelease,
		Actor:   audit.UUID(actorAccountID),
		Object:  audit.Ref("system_release", canonVer),
		Outcome: audit.Failed,
	}
	defer func() { audit.Emit(ctx, s.Audit, event) }()

	hostSt, err := s.Host.Status(ctx)
	if err != nil {
		return Result[StageResult]{Outcome: OutcomeServiceUnavailable, Err: err}
	}
	targets, err := s.effectiveTargets(ctx, hostSt)
	if err != nil {
		return Result[StageResult]{Outcome: OutcomeServiceUnavailable, Err: err}
	}

	rec, exists, err := s.Store.LoadConfig(ctx)
	if err != nil {
		return Result[StageResult]{Outcome: OutcomeServiceUnavailable, Err: err}
	}
	if !exists {
		rec = s.defaultRecord()
	}
	nodeID := s.ensureNodeID(ctx, &rec, exists)
	cfg := s.loadSettings(ctx)

	ep, out := s.resolveEndpoint(ctx, rec, cfg.RequireFeedExpiry)
	if out != OutcomeOK {
		return Result[StageResult]{Outcome: out}
	}
	verifiedIdx, err := s.Feed.FetchIndex(ctx, ep)
	if err != nil {
		return mapFeedOrHostError[StageResult](err)
	}
	if exists && verifiedIdx.Index.Sequence > rec.LastSequence {
		// Monotonic sequence watermark update protects subsequent operations from feed replay.
		_ = s.Store.AdvanceSequenceWatermark(ctx, verifiedIdx.Index.Sequence)
	}

	var matchedRel *release.ReleaseEntry
	for i := range verifiedIdx.Releases {
		if verifiedIdx.Releases[i].Version == canonVer {
			matchedRel = &verifiedIdx.Releases[i]
			break
		}
	}
	if matchedRel == nil {
		return Result[StageResult]{Outcome: OutcomeVersionNotFound, Version: canonVer}
	}

	_, plans, gateRes := s.evaluateCandidateForTargets(nodeID, hostSt, targets, *matchedRel, false, true, nil)
	if gateRes.Outcome != OutcomeOK {
		if gateRes.Outcome == OutcomeHostNotManaged {
			event.Outcome = audit.Denied
		}
		return copyGateResult[StageResult](gateRes)
	}

	summaries, stageRes := s.stageTargetPlans(ctx, ep, verifiedIdx, *matchedRel, plans, nil)
	if stageRes.Outcome != OutcomeOK {
		return stageRes
	}

	var primarySHA string
	var totalBytes int64
	var totalBins int
	for _, sm := range summaries {
		if primarySHA == "" {
			primarySHA = sm.SHA256
		}
		totalBytes += sm.SizeBytes
		totalBins += sm.BinaryCount
	}

	event.Outcome = audit.Succeeded
	return Result[StageResult]{
		Outcome: OutcomeOK,
		Value: StageResult{
			Version:        canonVer,
			Channel:        verifiedIdx.Channel,
			TargetPlatform: currentPlatform().Name(),
			ArchiveSHA256:  primarySHA,
			ArchiveBytes:   totalBytes,
			BinaryCount:    totalBins,
			Targets:        summaries,
		},
	}
}

func (s *Service) ApplyRelease(ctx context.Context, actorAccountID string, in ApplyInput) Result[OperationRecord] {
	if s.Store == nil || s.Feed == nil || s.Host == nil || s.Audit == nil {
		return Result[OperationRecord]{Outcome: OutcomeServiceUnavailable}
	}
	reqAct := release.ActionKind(strings.ToLower(strings.TrimSpace(in.Action)))
	if reqAct != release.ActionUpgrade && reqAct != release.ActionRollback {
		return Result[OperationRecord]{Outcome: OutcomeActionDirectionMismatch}
	}
	sv, err := release.ParseSemVer(in.Version)
	if err != nil {
		return Result[OperationRecord]{Outcome: OutcomeInvalidVersion}
	}
	canonVer := sv.CoreString()

	event := audit.Event{
		Action:  auditApplyRelease,
		Actor:   audit.UUID(actorAccountID),
		Object:  audit.Ref("system_release", string(reqAct)+":"+canonVer),
		Outcome: audit.Failed,
	}
	defer func() { audit.Emit(ctx, s.Audit, event) }()

	if s.hasRunningOperation(ctx) {
		return Result[OperationRecord]{Outcome: OutcomeOperationBusy}
	}

	hostSt, err := s.Host.Status(ctx)
	if err != nil {
		return Result[OperationRecord]{Outcome: OutcomeServiceUnavailable, Err: err}
	}
	allTargets, err := s.effectiveTargetsForExecution(ctx, hostSt)
	if err != nil {
		return Result[OperationRecord]{Outcome: OutcomeServiceUnavailable, Err: err}
	}
	targets, filterOut := filterSelectedTargets(allTargets, in.TargetIDs)
	if filterOut != OutcomeOK {
		return Result[OperationRecord]{Outcome: filterOut}
	}

	cfg := s.loadSettings(ctx)
	rec, exists, err := s.Store.LoadConfig(ctx)
	if err != nil {
		return Result[OperationRecord]{Outcome: OutcomeServiceUnavailable, Err: err}
	}
	if !exists {
		rec = s.defaultRecord()
	}
	nodeID := s.ensureNodeID(ctx, &rec, exists)

	// Determine whether all active targets can execute strictly from verified local caches (offline rollback support).
	allLocalCached := len(targets) > 0
	anyActive := false
	for _, tv := range targets {
		if !isExecutableDriver(tv.Driver) {
			continue
		}
		anyActive = true
		if tv.Driver == release.DriverRemoteWebhook || !slices.Contains(tv.CachedVersions, canonVer) {
			allLocalCached = false
			break
		}
	}
	if !anyActive {
		return Result[OperationRecord]{Outcome: OutcomeTargetMissing, TargetPlatform: currentPlatform().Name()}
	}

	var verifiedPtr *release.VerifiedIndex
	var matchedRel release.ReleaseEntry
	var ep release.Endpoint

	if reqAct == release.ActionRollback && allLocalCached {
		var policy release.ReleasePolicy
		for _, tv := range targets {
			if tv.Driver == release.DriverManagedDaemon {
				if gen, ok, gErr := s.Host.HasCachedGeneration(ctx, canonVer); gErr == nil && ok {
					policy.Constraints.MinUpgradeFrom = gen.MinUpgradeFrom
					policy.Constraints.MinRollbackVersion = gen.MinRollbackVersion
				}
			}
		}
		matchedRel = release.ReleaseEntry{
			Version: canonVer,
			Policy:  policy,
		}
	} else {
		var out Outcome
		ep, out = s.resolveEndpoint(ctx, rec, cfg.RequireFeedExpiry)
		if out != OutcomeOK {
			return Result[OperationRecord]{Outcome: out}
		}
		vIdx, fErr := s.Feed.FetchIndex(ctx, ep)
		if fErr != nil {
			return mapFeedOrHostError[OperationRecord](fErr)
		}
		if exists && vIdx.Index.Sequence > rec.LastSequence {
			// Monotonic sequence watermark update protects subsequent operations from feed replay.
			_ = s.Store.AdvanceSequenceWatermark(ctx, vIdx.Index.Sequence)
		}
		verifiedPtr = &vIdx
		found := false
		for i := range vIdx.Releases {
			if vIdx.Releases[i].Version == canonVer {
				matchedRel = vIdx.Releases[i]
				found = true
				break
			}
		}
		if !found {
			return Result[OperationRecord]{Outcome: OutcomeVersionNotFound, Version: canonVer}
		}
	}

	cand, plans, gateRes := s.evaluateCandidateForTargets(nodeID, hostSt, targets, matchedRel, cfg.RespectRolloutPolicy, in.BypassRollout, nil)
	if gateRes.Outcome != OutcomeOK {
		event.Outcome = audit.Denied
		return copyGateResult[OperationRecord](gateRes)
	}
	if cand.Action != reqAct {
		event.Outcome = audit.Denied
		return Result[OperationRecord]{Outcome: OutcomeActionDirectionMismatch}
	}

	if reqAct == release.ActionUpgrade && s.StorageGov != nil && !in.SkipPreUpdateBackup {
		pol, polErr := s.StorageGov.GetBackupPolicy(ctx)
		if polErr != nil {
			return Result[OperationRecord]{Outcome: OutcomePreUpdateBackupFailed, Err: polErr}
		}
		if pol.PreUpdateHook {
			if _, bkpErr := s.StorageGov.CreateBackup(ctx, storageport.BackupRequest{
				Label:             "pre-upgrade-" + canonVer,
				IncludeBlobs:      pol.IncludeBlobs,
				VerifyRestore:     pol.VerifyAfterBackup,
				TargetBlobStoreID: pol.TargetBlobStoreID,
				Trigger:           "pre_update",
			}, actorAccountID); bkpErr != nil {
				return Result[OperationRecord]{Outcome: OutcomePreUpdateBackupFailed, Err: bkpErr}
			}
		}
	}

	now := s.now()
	opID, err := entropy.UUIDv7At(s.Random, now)
	if err != nil {
		return Result[OperationRecord]{Outcome: OutcomeServiceUnavailable, Err: err}
	}

	snapshots := make([]TargetProgressSnapshot, 0, len(plans))
	for _, pl := range plans {
		snapshots = append(snapshots, TargetProgressSnapshot{
			TargetID:      pl.target.TargetID,
			Component:     pl.target.Component,
			Driver:        pl.target.Driver,
			BatchIndex:    pl.batchIndex,
			FromVersion:   pl.target.CurrentVersion,
			TargetVersion: pl.targetVer,
			ResourceID:    pl.resource.ID,
			Phase:         release.ExecPhasePreflight,
			Status:        "pending",
			Percent:       5,
			UpdatedAt:     now,
		})
	}

	channelName := rec.Channel
	if verifiedPtr != nil {
		channelName = verifiedPtr.Channel
	}
	op := OperationRecord{
		OperationID:    opID,
		Action:         string(reqAct),
		Channel:        channelName,
		FromVersion:    hostSt.ActiveVersion,
		TargetVersion:  canonVer,
		Status:         "running",
		CurrentBatch:   0,
		TotalBatches:   countDistinctBatches(plans),
		Percent:        5,
		ActorAccountID: actorAccountID,
		Targets:        snapshots,
		CreatedAt:      now,
	}
	for _, pl := range plans {
		s.buildOperationReceipt(&op, release.PhaseReceipt{
			OperationID: opID,
			TargetID:    pl.target.TargetID,
			Component:   pl.target.Component,
			Driver:      pl.target.Driver,
			Phase:       release.ExecPhasePreflight,
			Status:      release.PhaseStatusSucceeded,
			Percent:     8,
			Summary:     "preflight policy and peer compatibility passed",
			Timestamp:   now,
		}, nil, "")
	}

	// Phase A: Barrier staging before creating irreversible switch transitions when policy requires allStagedBeforeApply.
	if verifiedPtr != nil && matchedRel.Policy.Orchestration.RequireBarrierStaging() {
		if err := s.Store.CreateOperation(ctx, op); err != nil {
			return Result[OperationRecord]{Outcome: OutcomeServiceUnavailable, Err: err}
		}
		_, stageRes := s.stageTargetPlans(ctx, ep, *verifiedPtr, matchedRel, plans, &op)
		if stageRes.Outcome != OutcomeOK {
			s.finalizeOperation(ctx, cfg, &op, "failed", "staging_barrier_failed")
			return Result[OperationRecord]{
				Outcome:            stageRes.Outcome,
				MinUpgradeFrom:     stageRes.MinUpgradeFrom,
				MinRollbackVersion: stageRes.MinRollbackVersion,
				TargetPlatform:     stageRes.TargetPlatform,
				Version:            stageRes.Version,
				Err:                stageRes.Err,
			}
		}
	} else {
		if err := s.Store.CreateOperation(ctx, op); err != nil {
			return Result[OperationRecord]{Outcome: OutcomeServiceUnavailable, Err: err}
		}
	}

	s.emitNotifyWebhook(ctx, cfg, "started", op)

	batch0HasDaemon := false
	for _, pl := range plans {
		if pl.batchIndex == 0 && pl.target.Driver == release.DriverManagedDaemon {
			batch0HasDaemon = true
			break
		}
	}

	if batch0HasDaemon {
		execRes := s.executeBatchesFrom(ctx, cfg, &op, reqAct, plans, 0, verifiedPtr, matchedRel.Policy.Orchestration.FailureAction)
		if execRes.Outcome != OutcomeOK {
			return execRes
		}
		event.Outcome = audit.Succeeded
		return execRes
	}

	opSnapshot := cloneOperationRecord(op)
	plansCopy := slices.Clone(plans)
	failureAct := matchedRel.Policy.Orchestration.FailureAction
	s.launchAsyncWork(func(bgCtx context.Context) {
		if verifiedPtr != nil && !matchedRel.Policy.Orchestration.RequireBarrierStaging() {
			if _, stRes := s.stageTargetPlans(bgCtx, ep, *verifiedPtr, matchedRel, plansCopy, &op); stRes.Outcome != OutcomeOK {
				s.finalizeOperation(bgCtx, cfg, &op, "failed", "staging_failed")
				return
			}
		}
		_ = s.executeBatchesFrom(bgCtx, cfg, &op, reqAct, plansCopy, 0, verifiedPtr, failureAct)
	})

	event.Outcome = audit.Succeeded
	return Result[OperationRecord]{Value: opSnapshot, Outcome: OutcomeOK}
}

func (s *Service) GetOperation(ctx context.Context, operationID string) Result[OperationRecord] {
	if s.Store == nil {
		return Result[OperationRecord]{Outcome: OutcomeServiceUnavailable}
	}
	opID := strings.TrimSpace(operationID)
	if opID == "" {
		return Result[OperationRecord]{Outcome: OutcomeOperationNotFound}
	}
	if s.Host != nil {
		s.reconcileAndResumeOperations(ctx)
	}
	op, exists, err := s.Store.GetOperation(ctx, opID)
	if err != nil {
		return Result[OperationRecord]{Outcome: OutcomeServiceUnavailable, Err: err}
	}
	if !exists {
		return Result[OperationRecord]{Outcome: OutcomeOperationNotFound}
	}
	return Result[OperationRecord]{Value: op, Outcome: OutcomeOK}
}

func (s *Service) ListOperations(ctx context.Context, page, pageSize int) Result[struct {
	Items []OperationRecord
	Total int64
}] {
	type pageOut = struct {
		Items []OperationRecord
		Total int64
	}
	if s.Store == nil {
		return Result[pageOut]{Outcome: OutcomeServiceUnavailable}
	}
	if s.Host != nil {
		if st, err := s.Host.Status(ctx); err == nil && (st.Phase == release.PhaseSucceeded || st.Phase == release.PhaseRolledBack) {
			var ts time.Time
			if st.LastTransitionAt != nil {
				ts = *st.LastTransitionAt
			}
			// Reconcile single-batch switching rows before listing historical operation records.
			_ = s.Store.ReconcilePendingOperations(ctx, st.ActiveVersion, st.LastRolledBackFrom, st.LastFailureReason, ts)
			s.reconcileAndResumeOperations(ctx)
		}
	}
	items, total, err := s.Store.ListOperations(ctx, page, pageSize)
	if err != nil {
		return Result[pageOut]{Outcome: OutcomeServiceUnavailable, Err: err}
	}
	return Result[pageOut]{Value: pageOut{Items: items, Total: total}, Outcome: OutcomeOK}
}

func (s *Service) CancelOperation(ctx context.Context, actorAccountID, operationID string) Result[OperationRecord] {
	if s.Store == nil || s.Audit == nil {
		return Result[OperationRecord]{Outcome: OutcomeServiceUnavailable}
	}
	opID := strings.TrimSpace(operationID)
	if opID == "" {
		return Result[OperationRecord]{Outcome: OutcomeOperationNotFound}
	}
	event := audit.Event{
		Action:  auditCancelOperation,
		Actor:   audit.UUID(actorAccountID),
		Object:  audit.Ref("system_update_operation", opID),
		Outcome: audit.Failed,
	}
	defer func() { audit.Emit(ctx, s.Audit, event) }()

	op, exists, err := s.Store.GetOperation(ctx, opID)
	if err != nil {
		return Result[OperationRecord]{Outcome: OutcomeServiceUnavailable, Err: err}
	}
	if !exists {
		return Result[OperationRecord]{Outcome: OutcomeOperationNotFound}
	}
	switch op.Status {
	case "succeeded", "rolled_back", "failed", "manual_intervention_required", "cancelled", "handover_restarting", "switching":
		return Result[OperationRecord]{Outcome: OutcomeOperationNotCancellable}
	}
	op.CancelRequested = true
	if err := s.Store.UpdateOperation(ctx, op); err != nil {
		return Result[OperationRecord]{Outcome: OutcomeServiceUnavailable, Err: err}
	}
	s.mu.Lock()
	for k, w := range s.remoteWaiters {
		if strings.HasPrefix(k, opID+":") {
			select {
			case w.wakeCh <- struct{}{}:
			default:
			}
		}
	}
	s.mu.Unlock()

	event.Outcome = audit.Succeeded
	return Result[OperationRecord]{Value: op, Outcome: OutcomeOK}
}

func (s *Service) SubscribeOperationEvents(ctx context.Context, operationID string, afterSeq uint64) Result[struct {
	Operation   OperationRecord
	Replay      []OperationStreamEvent
	Stream      <-chan OperationStreamEvent
	Shutdown    <-chan struct{}
	Unsubscribe func()
}] {
	type subOut = struct {
		Operation   OperationRecord
		Replay      []OperationStreamEvent
		Stream      <-chan OperationStreamEvent
		Shutdown    <-chan struct{}
		Unsubscribe func()
	}
	opRes := s.GetOperation(ctx, operationID)
	if opRes.Outcome != OutcomeOK {
		return Result[subOut]{Outcome: opRes.Outcome, Err: opRes.Err}
	}
	replay, ch, shutdown, unsub := s.bus().subscribe(opRes.Value, afterSeq)
	return Result[subOut]{
		Outcome: OutcomeOK,
		Value: subOut{
			Operation:   opRes.Value,
			Replay:      replay,
			Stream:      ch,
			Shutdown:    shutdown,
			Unsubscribe: unsub,
		},
	}
}

func (s *Service) hasRunningOperation(ctx context.Context) bool {
	if s.Store == nil {
		return false
	}
	if s.Host != nil {
		s.reconcileAndResumeOperations(ctx)
	}
	pending, err := s.Store.ListPendingOperations(ctx)
	return err == nil && len(pending) > 0
}

func (s *Service) validateLifecycleHooks(ctx context.Context, hooks *release.LifecycleHooks) Outcome {
	if hooks == nil {
		return OutcomeOK
	}
	var allowedScripts map[string]bool
	if s.Host != nil {
		if list, err := s.Host.ListScripts(ctx); err == nil {
			allowedScripts = make(map[string]bool, len(list))
			for _, sc := range list {
				allowedScripts[sc.ID] = true
			}
		}
	}
	for _, b := range []*release.HookBinding{hooks.BeforeSwitch, hooks.Apply, hooks.AfterSwitch, hooks.ValidateService, hooks.Rollback} {
		if b == nil {
			continue
		}
		sid := strings.TrimSpace(b.ScriptID)
		if !release.SafeFlatFilename(sid) {
			return OutcomeScriptNotAllowed
		}
		if allowedScripts != nil && !allowedScripts[sid] {
			return OutcomeScriptNotAllowed
		}
		if b.TimeoutSeconds < 0 || b.TimeoutSeconds > config.MaxScriptTimeoutSeconds {
			return OutcomeInvalidTarget
		}
		switch b.OnFailure {
		case "", release.HookFailAbortRollback, release.HookFailWarnContinue:
		default:
			return OutcomeInvalidTarget
		}
		for k, v := range b.Env {
			if !validScriptEnvName(k) || len(v) > 512 {
				return OutcomeInvalidTarget
			}
		}
	}
	return OutcomeOK
}

func validScriptEnvName(k string) bool {
	if len(k) == 0 || len(k) > 64 {
		return false
	}
	switch k {
	case "PATH", "HOME", "USER", "SHELL", "LD_PRELOAD", "LD_LIBRARY_PATH", "DYLD_INSERT_LIBRARIES", "DD_REPORT_FILE":
		return false
	}
	if strings.HasPrefix(k, "DD_UPDATE_") {
		return false
	}
	for i := 0; i < len(k); i++ {
		c := k[i]
		isUpper := c >= 'A' && c <= 'Z'
		isDigit := c >= '0' && c <= '9'
		if i == 0 && !isUpper {
			return false
		}
		if !isUpper && !isDigit && c != '_' {
			return false
		}
	}
	return true
}

func validateAndMergeRemoteConfig(in *RemoteWebhookConfig, existing *RemoteWebhookConfig, hasExisting bool) (*RemoteWebhookConfig, Outcome) {
	if in == nil || strings.TrimSpace(in.ApplyWebhookURL) == "" {
		return nil, OutcomeInvalidTarget
	}
	applyURL := strings.TrimSpace(in.ApplyWebhookURL)
	if _, err := release.ValidateEntryURL(applyURL, true); err != nil {
		return nil, OutcomeInvalidTarget
	}
	for _, optionalURL := range []string{in.RollbackWebhookURL, in.StatusProbeURL, in.VersionProbeURL} {
		trimmed := strings.TrimSpace(optionalURL)
		if trimmed != "" {
			if _, err := release.ValidateEntryURL(trimmed, true); err != nil {
				return nil, OutcomeInvalidTarget
			}
		}
	}
	authMode := strings.ToLower(strings.TrimSpace(in.AuthMode))
	if authMode == "" {
		authMode = "none"
	}
	var hmacSecret string
	var secretRes string
	switch authMode {
	case "none":
	case "hmac_secret":
		provided := strings.TrimSpace(in.HMACSecret)
		switch {
		case provided != "":
			hmacSecret = provided
		case hasExisting && existing != nil && existing.AuthMode == "hmac_secret" && sameOriginStrings(existing.ApplyWebhookURL, applyURL):
			hmacSecret = existing.HMACSecret
		default:
			return nil, OutcomeInvalidTarget
		}
	case "secret_ref":
		secretRes = strings.TrimSpace(in.SecretResource)
		if !validSecretResourceName(secretRes) {
			return nil, OutcomeInvalidTarget
		}
	default:
		return nil, OutcomeInvalidTarget
	}
	return &RemoteWebhookConfig{
		ApplyWebhookURL:    applyURL,
		RollbackWebhookURL: strings.TrimSpace(in.RollbackWebhookURL),
		StatusProbeURL:     strings.TrimSpace(in.StatusProbeURL),
		VersionProbeURL:    strings.TrimSpace(in.VersionProbeURL),
		VersionJSONPath:    strings.TrimSpace(in.VersionJSONPath),
		AuthMode:           authMode,
		HMACSecret:         hmacSecret,
		SecretResource:     secretRes,
		HasHMACSecret:      (authMode == "hmac_secret" && hmacSecret != "") || (authMode == "secret_ref" && secretRes != ""),
	}, OutcomeOK
}

func filterSelectedTargets(all []TargetView, selectedIDs []string) ([]TargetView, Outcome) {
	if len(selectedIDs) == 0 {
		return all, OutcomeOK
	}
	want := make(map[string]bool, len(selectedIDs))
	for _, raw := range selectedIDs {
		tid := strings.TrimSpace(raw)
		if !release.ValidComponentIdentifier(tid) {
			return nil, OutcomeInvalidTarget
		}
		want[tid] = true
	}
	// Preserve disabled/observe_only peers in evaluation slice so compatiblePeers checks remain enforced!
	out := make([]TargetView, 0, len(all))
	foundSelected := 0
	for _, tv := range all {
		if want[tv.TargetID] {
			foundSelected++
			out = append(out, tv)
		} else {
			peer := tv
			peer.Driver = release.DriverObserveOnly
			out = append(out, peer)
		}
	}
	if foundSelected != len(want) {
		return nil, OutcomeTargetNotFound
	}
	return out, OutcomeOK
}

func (s *Service) defaultRecord() SourceRecord {
	mode := "disabled"
	if s.Feed != nil && s.Feed.DefaultFeedURL() != "" {
		mode = "default"
	}
	return SourceRecord{
		Mode:     mode,
		Channel:  "stable",
		AuthMode: "none",
	}
}

func (s *Service) toSourceView(rec SourceRecord, exists bool) SourceView {
	if !exists {
		nodeID := rec.NodeID
		rec = s.defaultRecord()
		rec.NodeID = nodeID
	}
	var effectiveURL string
	switch rec.Mode {
	case "default":
		effectiveURL = s.Feed.DefaultFeedURL()
	case "custom":
		effectiveURL = rec.CustomFeedURL
	}
	keyIDs := s.Feed.TrustedKeyIDs()
	if keyIDs == nil {
		keyIDs = []string{}
	}
	var updatedAt *time.Time
	if exists && !rec.UpdatedAt.IsZero() {
		ts := rec.UpdatedAt
		updatedAt = &ts
	}
	return SourceView{
		NodeID:         rec.NodeID,
		Mode:           rec.Mode,
		EffectiveURL:   effectiveURL,
		CustomFeedURL:  rec.CustomFeedURL,
		Channel:        rec.Channel,
		AuthMode:       rec.AuthMode,
		SecretResource: rec.SecretResource,
		HasCredentials: (rec.AuthMode == "bearer" && rec.BearerToken != "") || (rec.AuthMode == "secret_ref" && rec.SecretResource != ""),
		TrustedKeyIDs:  keyIDs,
		LastSequence:   rec.LastSequence,
		UpdatedAt:      updatedAt,
	}
}

func (s *Service) resolveEndpoint(ctx context.Context, rec SourceRecord, requireExpiry bool) (release.Endpoint, Outcome) {
	var feedURL string
	switch rec.Mode {
	case "disabled":
		return release.Endpoint{}, OutcomeSourceNotConfigured
	case "default":
		feedURL = s.Feed.DefaultFeedURL()
		if feedURL == "" {
			return release.Endpoint{}, OutcomeSourceNotConfigured
		}
	case "custom":
		feedURL = rec.CustomFeedURL
		if feedURL == "" {
			return release.Endpoint{}, OutcomeSourceNotConfigured
		}
	default:
		return release.Endpoint{}, OutcomeInvalidSource
	}

	ep := release.Endpoint{
		URL:           feedURL,
		Channel:       rec.Channel,
		Auth:          release.AuthNone,
		MinSequence:   rec.LastSequence,
		RequireExpiry: requireExpiry,
	}
	switch rec.AuthMode {
	case "", "none":
	case "bearer":
		if rec.BearerToken == "" {
			return release.Endpoint{}, OutcomeInvalidSource
		}
		ep.Auth = release.AuthBearer
		ep.BearerToken = rec.BearerToken
	case "secret_ref":
		if s.Secrets == nil || !s.Secrets.Configured() || rec.SecretResource == "" {
			return release.Endpoint{}, OutcomeInvalidSource
		}
		txt, err := s.Secrets.ReadResource(ctx, secretport.Resource(rec.SecretResource))
		if err != nil || txt.State != secretport.Present {
			return release.Endpoint{}, OutcomeInvalidSource
		}
		tok, err := extractSecretStringField(txt.Value)
		if err != nil {
			return release.Endpoint{}, OutcomeInvalidSource
		}
		ep.Auth = release.AuthBearer
		ep.BearerToken = tok
	default:
		return release.Endpoint{}, OutcomeInvalidSource
	}
	return ep, OutcomeOK
}

func copyGateResult[T any](in Result[struct{}]) Result[T] {
	return Result[T]{
		Outcome:            in.Outcome,
		MinUpgradeFrom:     in.MinUpgradeFrom,
		MinRollbackVersion: in.MinRollbackVersion,
		TargetPlatform:     in.TargetPlatform,
		Version:            in.Version,
		PeerComponent:      in.PeerComponent,
		PeerConstraint:     in.PeerConstraint,
		Err:                in.Err,
	}
}

func mapFeedOrHostError[T any](err error) Result[T] {
	kind, ok := release.ClassifyError(err)
	if !ok {
		return Result[T]{Outcome: OutcomeFeedUnavailable, Err: err}
	}
	switch kind {
	case release.ErrInvalidEndpoint:
		return Result[T]{Outcome: OutcomeInvalidSource, Err: err}
	case release.ErrBlockedAddress:
		return Result[T]{Outcome: OutcomeBlockedAddress, Err: err}
	case release.ErrUntrustedSignature:
		return Result[T]{Outcome: OutcomeUntrustedSignature, Err: err}
	case release.ErrExpiredFeed:
		return Result[T]{Outcome: OutcomeFeedExpired, Err: err}
	case release.ErrReplaySequence, release.ErrInvalidContract, release.ErrArtifactNotFound:
		return Result[T]{Outcome: OutcomeInvalidContract, Err: err}
	case release.ErrAmbiguousResource:
		return Result[T]{Outcome: OutcomeAmbiguousResource, Err: err}
	case release.ErrTargetPlatformMissing:
		return Result[T]{Outcome: OutcomeTargetMissing, TargetPlatform: currentPlatform().Name(), Err: err}
	case release.ErrHostNotManaged:
		return Result[T]{Outcome: OutcomeHostNotManaged, Err: err}
	case release.ErrOperationBusy:
		return Result[T]{Outcome: OutcomeOperationBusy, Err: err}
	case release.ErrScriptNotAllowed:
		return Result[T]{Outcome: OutcomeScriptNotAllowed, Err: err}
	case release.ErrScriptExecutionFailed:
		return Result[T]{Outcome: OutcomeScriptExecutionFailed, Err: err}
	default:
		return Result[T]{Outcome: OutcomeFeedUnavailable, Err: err}
	}
}

func mapHostError[T any](err error) Result[T] {
	kind, ok := release.ClassifyError(err)
	if !ok {
		return Result[T]{Outcome: OutcomeServiceUnavailable, Err: err}
	}
	switch kind {
	case release.ErrHostNotManaged:
		return Result[T]{Outcome: OutcomeHostNotManaged, Err: err}
	case release.ErrOperationBusy:
		return Result[T]{Outcome: OutcomeOperationBusy, Err: err}
	case release.ErrScriptNotAllowed:
		return Result[T]{Outcome: OutcomeScriptNotAllowed, Err: err}
	case release.ErrScriptExecutionFailed:
		return Result[T]{Outcome: OutcomeScriptExecutionFailed, Err: err}
	default:
		return Result[T]{Outcome: OutcomeServiceUnavailable, Err: err}
	}
}

func sameOriginStrings(a, b string) bool {
	return release.SameOrigin(strings.TrimSpace(a), strings.TrimSpace(b))
}

func validSecretResourceName(name string) bool {
	if len(name) == 0 || len(name) > 128 || strings.Contains(name, "..") {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		isLower := c >= 'a' && c <= 'z'
		isDigit := c >= '0' && c <= '9'
		if i == 0 && !isLower && !isDigit {
			return false
		}
		if !isLower && !isDigit && c != '.' && c != '_' && c != '-' {
			return false
		}
	}
	return true
}

func pickLocalizedNote(notes map[string]string, preferred []string) string {
	if len(notes) == 0 {
		return ""
	}
	for _, lang := range preferred {
		if v, ok := notes[lang]; ok && v != "" {
			return v
		}
		if strings.HasPrefix(strings.ToLower(lang), "zh") {
			if v, ok := notes["zh-Hans"]; ok && v != "" {
				return v
			}
		}
	}
	if v, ok := notes["en"]; ok && v != "" {
		return v
	}
	keys := make([]string, 0, len(notes))
	for k := range notes {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return notes[keys[0]]
}
