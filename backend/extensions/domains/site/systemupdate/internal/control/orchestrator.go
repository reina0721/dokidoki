package control

import (
	"cmp"
	"context"
	"errors"
	"io"
	"mime"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	semver "github.com/Masterminds/semver/v3"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/release"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/systemupdate/internal/config"
	"golang.org/x/sync/errgroup"
)

type resolvedTargetPlan struct {
	target      TargetRecord
	resource    release.ResourceSpec
	hasResource bool
	targetVer   string
	batchIndex  int
	cached      bool
	stagedDir   string
}

type appliedTargetUndo struct {
	target          TargetRecord
	previousVersion string
}

func defaultPrimaryComponent(hostSt release.HostStatus) string {
	if c := strings.TrimSpace(hostSt.Stamp.Component); release.ValidComponentIdentifier(c) {
		return c
	}
	return "dokidoki-server"
}

func defaultPrimaryProfile(hostSt release.HostStatus) string {
	if p := strings.TrimSpace(hostSt.Stamp.Profile); p != "" {
		return p
	}
	return "serverfull"
}

func (s *Service) synthesizedDefaultTarget(hostSt release.HostStatus) TargetRecord {
	drv := release.DriverObserveOnly
	if hostSt.Mode == release.ModeManaged {
		drv = release.DriverManagedDaemon
	}
	return TargetRecord{
		TargetID:       "primary-server",
		DisplayName:    "DokiDoki Server",
		Component:      defaultPrimaryComponent(hostSt),
		Driver:         drv,
		BatchOrder:     0,
		CurrentVersion: hostSt.ActiveVersion,
		MatchProfile:   defaultPrimaryProfile(hostSt),
		MatchOS:        runtime.GOOS,
		MatchArch:      runtime.GOARCH,
		ManagedDaemons: slices.Clone(hostSt.ManagedDaemons),
		ReloadHint:     "none",
	}
}

func (s *Service) effectiveTargets(ctx context.Context, hostSt release.HostStatus) ([]TargetView, error) {
	return s.loadEffectiveTargets(ctx, hostSt, true)
}

func (s *Service) effectiveTargetsForExecution(ctx context.Context, hostSt release.HostStatus) ([]TargetView, error) {
	return s.loadEffectiveTargets(ctx, hostSt, false)
}

func (s *Service) loadEffectiveTargets(ctx context.Context, hostSt release.HostStatus, sanitizeSecrets bool) ([]TargetView, error) {
	stored, err := s.Store.ListTargets(ctx)
	if err != nil {
		return nil, err
	}
	if len(stored) == 0 {
		def := s.synthesizedDefaultTarget(hostSt)
		return []TargetView{{
			TargetRecord:    def,
			Persisted:       false,
			CachedVersions:  slices.Clone(hostSt.CachedVersions),
			PreviousVersion: hostSt.PreviousVersion,
		}}, nil
	}

	out := make([]TargetView, 0, len(stored))
	for _, rec := range stored {
		tr := rec
		if sanitizeSecrets {
			tr = sanitizeTargetForRead(rec)
		}
		view := TargetView{
			TargetRecord: tr,
			Persisted:    true,
		}
		switch rec.Driver {
		case release.DriverManagedDaemon:
			if hostSt.ActiveVersion != "" {
				view.CurrentVersion = hostSt.ActiveVersion
			}
			view.CachedVersions = slices.Clone(hostSt.CachedVersions)
			view.PreviousVersion = hostSt.PreviousVersion
		case release.DriverHostedDirectory:
			if s.Host != nil {
				if bst, bErr := s.Host.BundleStatus(ctx, rec.TargetID); bErr == nil {
					if bst.ActiveVersion != "" {
						view.CurrentVersion = bst.ActiveVersion
					}
					view.CachedVersions = slices.Clone(bst.CachedVersions)
					view.PreviousVersion = bst.PreviousVersion
				}
			}
		default:
			view.CachedVersions = []string{}
		}
		if view.CachedVersions == nil {
			view.CachedVersions = []string{}
		}
		out = append(out, view)
	}
	return out, nil
}

func sanitizeTargetForRead(rec TargetRecord) TargetRecord {
	out := rec
	if rec.Remote != nil {
		rem := *rec.Remote
		rem.HasHMACSecret = (rem.AuthMode == "hmac_secret" && rem.HMACSecret != "") || (rem.AuthMode == "secret_ref" && rem.SecretResource != "")
		rem.HMACSecret = ""
		out.Remote = &rem
	}
	return out
}

func (s *Service) findEffectiveTargetByID(ctx context.Context, targetID string) (TargetRecord, bool, error) {
	stored, found, err := s.Store.GetTarget(ctx, targetID)
	if err != nil {
		return TargetRecord{}, false, err
	}
	if found {
		return stored, true, nil
	}
	if targetID == "primary-server" && s.Host != nil {
		all, lErr := s.Store.ListTargets(ctx)
		if lErr == nil && len(all) == 0 {
			if hostSt, hErr := s.Host.Status(ctx); hErr == nil {
				return s.synthesizedDefaultTarget(hostSt), true, nil
			}
		}
	}
	return TargetRecord{}, false, nil
}

func targetCoords(t TargetRecord, hostSt release.HostStatus) release.RuntimeCoordinates {
	osName := strings.TrimSpace(t.MatchOS)
	archName := strings.TrimSpace(t.MatchArch)
	profName := strings.TrimSpace(t.MatchProfile)
	if t.Driver == release.DriverManagedDaemon {
		if osName == "" {
			osName = runtime.GOOS
		}
		if archName == "" {
			archName = runtime.GOARCH
		}
		if profName == "" {
			profName = defaultPrimaryProfile(hostSt)
		}
	}
	return release.RuntimeCoordinates{
		Component: t.Component,
		Profile:   profName,
		OS:        osName,
		Arch:      archName,
		Labels:    t.MatchLabels,
	}
}

func isExecutableDriver(d release.TargetDriver) bool {
	return d != release.DriverDisabled && d != release.DriverObserveOnly
}

func (s *Service) evaluateCandidateForTargets(
	nodeID string,
	hostSt release.HostStatus,
	targets []TargetView,
	rel release.ReleaseEntry,
	respectRollout bool,
	manualBypass bool,
	preferredLocales []string,
) (CandidateView, []resolvedTargetPlan, Result[struct{}]) {
	act, issue := release.EvaluateTransition(hostSt.ActiveVersion, hostSt.ActiveMinRollback, rel.Version, rel.Policy)

	rolloutPct := 100
	allowBypass := true
	if rel.Policy.Rollout != nil {
		rolloutPct = rel.Policy.Rollout.Percentage
		allowBypass = rel.Policy.Rollout.AllowManualBypass
	}
	rolloutEligible, _ := release.EvaluateRollout(nodeID, rel.Version, rel.Policy.Rollout, manualBypass || !respectRollout)

	plans := make([]resolvedTargetPlan, 0, len(targets))
	matches := make([]TargetCandidateMatch, 0, len(targets))
	peerVersions := make(map[string]string, len(targets))

	activeExecCount := 0
	matchedExecCount := 0
	allCached := true
	anyManagedDaemon := false
	ambiguous := false

	for _, tv := range targets {
		t := tv.TargetRecord
		if t.CurrentVersion != "" {
			peerVersions[t.Component] = t.CurrentVersion
		}
		res, matched, matchErr := release.MatchResource(rel.Resources, targetCoords(t, hostSt))
		if matchErr != nil {
			ambiguous = true
		}
		effVer := rel.Version
		if matched {
			effVer = res.EffectiveVersion(rel.Version)
		}
		cached := slices.Contains(tv.CachedVersions, effVer)
		if isExecutableDriver(t.Driver) {
			activeExecCount++
			if t.Driver == release.DriverManagedDaemon {
				anyManagedDaemon = true
			}
			if matched {
				matchedExecCount++
				peerVersions[t.Component] = effVer
			} else if t.Driver == release.DriverCustomScript && t.Hooks != nil && t.Hooks.Apply != nil {
				// Custom script targets may execute pure hook-driven transitions without a feed artifact.
				matchedExecCount++
				peerVersions[t.Component] = rel.Version
			}
			if !cached {
				allCached = false
			}
			plans = append(plans, resolvedTargetPlan{
				target:      t,
				resource:    res,
				hasResource: matched,
				targetVer:   effVer,
				cached:      cached,
			})
		}
		matches = append(matches, TargetCandidateMatch{
			TargetID:        t.TargetID,
			Component:       t.Component,
			Driver:          t.Driver,
			Matched:         matched,
			ResourceID:      res.ID,
			ResourceVersion: effVer,
			Format:          res.Format,
			SizeBytes:       res.Size,
			LocallyCached:   cached,
		})
	}
	if activeExecCount == 0 {
		allCached = false
	}

	var peerFailureComp, peerFailureExpr string
	for _, pl := range plans {
		if !pl.hasResource {
			continue
		}
		for peerComp, expr := range pl.resource.CompatiblePeers {
			peerVerRaw, ok := peerVersions[peerComp]
			if !ok || peerVerRaw == "" || peerVerRaw == "0.0.0-dev" {
				continue
			}
			c, cErr := semver.NewConstraint(expr)
			pv, vErr := semver.NewVersion(strings.TrimPrefix(peerVerRaw, "v"))
			if cErr != nil || vErr != nil || !c.Check(pv) {
				peerFailureComp = peerComp
				peerFailureExpr = expr
				break
			}
		}
		if peerFailureComp != "" {
			break
		}
	}

	var blockReason string
	var gateRes = Result[struct{}]{Outcome: OutcomeOK}

	switch {
	case ambiguous:
		blockReason = "ambiguous_resource"
		gateRes = Result[struct{}]{Outcome: OutcomeAmbiguousResource}
	case issue == release.CompatSameVersion:
		blockReason = "already_active"
		gateRes = Result[struct{}]{Outcome: OutcomeAlreadyOnVersion}
	case issue == release.CompatReleaseRetracted:
		blockReason = "release_retracted"
		gateRes = Result[struct{}]{Outcome: OutcomeReleaseRetracted}
	case issue == release.CompatBlockedSourceVersion:
		blockReason = "blocked_source_version"
		gateRes = Result[struct{}]{Outcome: OutcomeUpgradeBlockedSource}
	case issue == release.CompatUpgradeBaseTooOld:
		blockReason = "upgrade_base_too_old"
		gateRes = Result[struct{}]{Outcome: OutcomeUpgradeBaseTooOld, MinUpgradeFrom: rel.Policy.Constraints.MinUpgradeFrom}
	case issue == release.CompatRollbackBlockedBySchema:
		blockReason = "rollback_blocked_by_schema"
		gateRes = Result[struct{}]{Outcome: OutcomeRollbackBlockedBySchema, MinRollbackVersion: hostSt.ActiveMinRollback}
	case activeExecCount == 0 || (matchedExecCount < activeExecCount && !allCached):
		blockReason = "target_missing"
		gateRes = Result[struct{}]{Outcome: OutcomeTargetMissing, TargetPlatform: currentPlatform().Name()}
	case peerFailureComp != "":
		blockReason = "incompatible_peer"
		gateRes = Result[struct{}]{Outcome: OutcomeIncompatiblePeer, PeerComponent: peerFailureComp, PeerConstraint: peerFailureExpr}
	case anyManagedDaemon && hostSt.Mode != release.ModeManaged:
		blockReason = "host_not_managed"
		gateRes = Result[struct{}]{Outcome: OutcomeHostNotManaged}
	case act == release.ActionUpgrade && !rolloutEligible:
		blockReason = "rollout_ineligible"
		gateRes = Result[struct{}]{Outcome: OutcomeRolloutHold}
	}

	retracted := rel.Policy.Retracted != nil && rel.Policy.Retracted.Active
	var retractReason, redirectVer string
	if rel.Policy.Retracted != nil {
		retractReason = rel.Policy.Retracted.Reason
		redirectVer = rel.Policy.Retracted.RedirectVersion
	}

	assignBatchIndices(plans, rel.Policy.Orchestration.ApplyOrder)

	cand := CandidateView{
		Version:                rel.Version,
		PublishedAt:            rel.PublishedAt,
		Action:                 act,
		Allowed:                blockReason == "",
		BlockReason:            blockReason,
		Urgency:                rel.Policy.Urgency,
		Breaking:               rel.Policy.Constraints.Breaking,
		RequiresManualApproval: rel.Policy.Constraints.RequiresManualApproval,
		RolloutPercentage:      rolloutPct,
		RolloutEligible:        rolloutEligible,
		AllowManualBypass:      allowBypass,
		Retracted:              retracted,
		RetractReason:          retractReason,
		RedirectVersion:        redirectVer,
		SteppingStone:          rel.Policy.Constraints.SteppingStone,
		MinUpgradeFrom:         rel.Policy.Constraints.MinUpgradeFrom,
		MinRollbackVersion:     rel.Policy.Constraints.MinRollbackVersion,
		MigrationNotice:        rel.MigrationNotice,
		ReleaseNote:            pickLocalizedNote(rel.Notes, preferredLocales),
		TargetAvailable:        activeExecCount > 0 && matchedExecCount == activeExecCount,
		LocallyCached:          allCached,
		MatchedTargets:         matches,
	}
	return cand, plans, gateRes
}

func assignBatchIndices(plans []resolvedTargetPlan, schemaOrder [][]string) {
	if len(plans) == 0 {
		return
	}
	if len(schemaOrder) > 0 {
		compBatch := make(map[string]int)
		nextBatch := 0
		for _, group := range schemaOrder {
			if len(group) == 0 {
				continue
			}
			for _, idOrComp := range group {
				compBatch[idOrComp] = nextBatch
			}
			nextBatch++
		}
		for i := range plans {
			if idx, ok := compBatch[plans[i].target.TargetID]; ok {
				plans[i].batchIndex = idx
			} else if idx, ok := compBatch[plans[i].target.Component]; ok {
				plans[i].batchIndex = idx
			} else {
				plans[i].batchIndex = nextBatch
			}
		}
		normalizeContiguousBatches(plans)
		return
	}
	for i := range plans {
		plans[i].batchIndex = plans[i].target.BatchOrder
	}
	normalizeContiguousBatches(plans)
}

func normalizeContiguousBatches(plans []resolvedTargetPlan) {
	slices.SortFunc(plans, func(a, b resolvedTargetPlan) int {
		return cmp.Or(cmp.Compare(a.batchIndex, b.batchIndex), cmp.Compare(a.target.TargetID, b.target.TargetID))
	})
	distinct := make([]int, 0, len(plans))
	for _, pl := range plans {
		if len(distinct) == 0 || distinct[len(distinct)-1] != pl.batchIndex {
			distinct = append(distinct, pl.batchIndex)
		}
	}
	for i := range plans {
		idx, _ := slices.BinarySearch(distinct, plans[i].batchIndex)
		plans[i].batchIndex = idx
	}
}

func countDistinctBatches(plans []resolvedTargetPlan) int {
	maxIdx := -1
	for _, pl := range plans {
		if pl.batchIndex > maxIdx {
			maxIdx = pl.batchIndex
		}
	}
	return maxIdx + 1
}

// stageTargetPlans downloads, verifies, and stages all storable targets in parallel under an errgroup barrier.
func (s *Service) stageTargetPlans(
	ctx context.Context,
	ep release.Endpoint,
	verified release.VerifiedIndex,
	rel release.ReleaseEntry,
	plans []resolvedTargetPlan,
	op *OperationRecord,
) ([]StagedTargetSummary, Result[StageResult]) {
	var summariesMu sync.Mutex
	summaries := make([]StagedTargetSummary, 0, len(plans))

	g, gCtx := errgroup.WithContext(ctx)
	for i := range plans {
		idx := i
		pl := plans[idx]
		if !pl.hasResource || pl.target.Driver == release.DriverRemoteWebhook {
			continue
		}
		g.Go(func() error {
			shaHex, _ := pl.resource.SHA256Hex()
			if pl.cached {
				if pl.target.Driver == release.DriverManagedDaemon {
					if gen, ok, err := s.Host.HasCachedGeneration(gCtx, pl.targetVer); err == nil && ok {
						summariesMu.Lock()
						summaries = append(summaries, StagedTargetSummary{
							TargetID:      pl.target.TargetID,
							Component:     pl.target.Component,
							Driver:        pl.target.Driver,
							ResourceID:    pl.resource.ID,
							Format:        pl.resource.Format,
							SHA256:        shaHex,
							SizeBytes:     pl.resource.Size,
							BinaryCount:   len(gen.Binaries),
							AlreadyCached: true,
						})
						summariesMu.Unlock()
						if op != nil {
							s.appendOperationReceipt(gCtx, op, release.PhaseReceipt{
								OperationID: op.OperationID,
								TargetID:    pl.target.TargetID,
								Component:   pl.target.Component,
								Driver:      pl.target.Driver,
								Phase:       release.ExecPhaseStaging,
								Status:      release.PhaseStatusSucceeded,
								Percent:     40,
								Summary:     "reused verified local generation cache",
								Timestamp:   s.now(),
							}, nil)
						}
						return nil
					}
				} else if pl.target.Driver == release.DriverHostedDirectory {
					summariesMu.Lock()
					summaries = append(summaries, StagedTargetSummary{
						TargetID:      pl.target.TargetID,
						Component:     pl.target.Component,
						Driver:        pl.target.Driver,
						ResourceID:    pl.resource.ID,
						Format:        pl.resource.Format,
						SHA256:        shaHex,
						SizeBytes:     pl.resource.Size,
						AlreadyCached: true,
					})
					summariesMu.Unlock()
					if op != nil {
						s.appendOperationReceipt(gCtx, op, release.PhaseReceipt{
							OperationID: op.OperationID,
							TargetID:    pl.target.TargetID,
							Component:   pl.target.Component,
							Driver:      pl.target.Driver,
							Phase:       release.ExecPhaseStaging,
							Status:      release.PhaseStatusSucceeded,
							Percent:     40,
							Summary:     "reused verified local bundle generation",
							Timestamp:   s.now(),
						}, nil)
					}
					return nil
				}
			}

			startFetch := s.now()
			var usedURL string
			progressFn := func(downloaded, total int64, activeURL string) {
				if op == nil {
					return
				}
				elapsedSec := max(s.now().Sub(startFetch).Seconds(), 0.05)
				speed := int64(float64(downloaded) / elapsedSec)
				pct := 10
				if total > 0 {
					pct = 10 + int((downloaded*25)/total)
				}
				s.appendOperationReceipt(gCtx, op, release.PhaseReceipt{
					OperationID:      op.OperationID,
					TargetID:         pl.target.TargetID,
					Component:        pl.target.Component,
					Driver:           pl.target.Driver,
					Phase:            release.ExecPhaseFetching,
					Status:           release.PhaseStatusRunning,
					Percent:          pct,
					DownloadedBytes:  downloaded,
					TotalBytes:       total,
					SpeedBytesPerSec: speed,
					ActiveURL:        activeURL,
					Timestamp:        s.now(),
				}, nil)
			}

			switch pl.target.Driver {
			case release.DriverManagedDaemon:
				gen, err := s.Host.StageGeneration(gCtx, release.StageGenerationCommit{
					Version:            pl.targetVer,
					Channel:            verified.Channel,
					PublishedAt:        rel.PublishedAt,
					SourceRevision:     rel.SourceRevision,
					MinUpgradeFrom:     rel.Policy.Constraints.MinUpgradeFrom,
					MinRollbackVersion: rel.Policy.Constraints.MinRollbackVersion,
					Resource:           pl.resource,
					SignedIndexRaw:     verified.RawJSON,
				}, func(dst io.Writer) error {
					u, dErr := s.Feed.DownloadResource(gCtx, ep, verified.EffectiveDocURL, verified.EffectiveBase, pl.resource, dst, progressFn)
					usedURL = u
					return dErr
				})
				if err != nil {
					return err
				}
				summariesMu.Lock()
				summaries = append(summaries, StagedTargetSummary{
					TargetID:    pl.target.TargetID,
					Component:   pl.target.Component,
					Driver:      pl.target.Driver,
					ResourceID:  pl.resource.ID,
					Format:      pl.resource.Format,
					SHA256:      shaHex,
					SizeBytes:   pl.resource.Size,
					BinaryCount: len(gen.Binaries),
					UsedURL:     usedURL,
				})
				summariesMu.Unlock()

			case release.DriverHostedDirectory, release.DriverCustomScript:
				stagedDir, err := s.Host.StageHostedBundle(gCtx, pl.target.TargetID, pl.targetVer, pl.resource, func(dst io.Writer) error {
					u, dErr := s.Feed.DownloadResource(gCtx, ep, verified.EffectiveDocURL, verified.EffectiveBase, pl.resource, dst, progressFn)
					usedURL = u
					return dErr
				})
				if err != nil {
					return err
				}
				summariesMu.Lock()
				plans[idx].stagedDir = stagedDir
				summaries = append(summaries, StagedTargetSummary{
					TargetID:   pl.target.TargetID,
					Component:  pl.target.Component,
					Driver:     pl.target.Driver,
					ResourceID: pl.resource.ID,
					Format:     pl.resource.Format,
					SHA256:     shaHex,
					SizeBytes:  pl.resource.Size,
					UsedURL:    usedURL,
				})
				summariesMu.Unlock()
			}

			if op != nil {
				s.appendOperationReceipt(gCtx, op, release.PhaseReceipt{
					OperationID:     op.OperationID,
					TargetID:        pl.target.TargetID,
					Component:       pl.target.Component,
					Driver:          pl.target.Driver,
					Phase:           release.ExecPhaseVerifyingArtifact,
					Status:          release.PhaseStatusSucceeded,
					Percent:         38,
					DownloadedBytes: pl.resource.Size,
					TotalBytes:      pl.resource.Size,
					ActiveURL:       usedURL,
					Timestamp:       s.now(),
				}, nil)
				s.appendOperationReceipt(gCtx, op, release.PhaseReceipt{
					OperationID: op.OperationID,
					TargetID:    pl.target.TargetID,
					Component:   pl.target.Component,
					Driver:      pl.target.Driver,
					Phase:       release.ExecPhaseStaging,
					Status:      release.PhaseStatusSucceeded,
					Percent:     45,
					Timestamp:   s.now(),
				}, nil)
			}
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		if _, ok := release.ClassifyError(err); ok {
			return nil, mapFeedOrHostError[StageResult](err)
		}
		return nil, Result[StageResult]{Outcome: OutcomeServiceUnavailable, Err: err}
	}
	slices.SortFunc(summaries, func(a, b StagedTargetSummary) int {
		return cmp.Compare(a.TargetID, b.TargetID)
	})
	return summaries, Result[StageResult]{Outcome: OutcomeOK}
}

func (s *Service) executeBatchesFrom(
	ctx context.Context,
	cfg config.Settings,
	op *OperationRecord,
	reqAct release.ActionKind,
	plans []resolvedTargetPlan,
	startBatch int,
	verified *release.VerifiedIndex,
	failureAction string,
	initialUndos ...appliedTargetUndo,
) Result[OperationRecord] {
	totalBatches := countDistinctBatches(plans)
	appliedUndos := slices.Clone(initialUndos)
	var undoMu sync.Mutex

	shouldRollbackOnFail := cfg.RollbackOnTargetFailure && failureAction != "halt"

	for batchIdx := startBatch; batchIdx < totalBatches; batchIdx++ {
		if s.isOperationCancelRequested(ctx, op.OperationID) {
			s.finalizeOperation(ctx, cfg, op, "cancelled", "cancelled_by_admin")
			return Result[OperationRecord]{Value: *op, Outcome: OutcomeOK}
		}

		s.setOperationBatch(ctx, op, batchIdx)

		var batchPlans []resolvedTargetPlan
		for _, pl := range plans {
			if pl.batchIndex == batchIdx {
				batchPlans = append(batchPlans, pl)
			}
		}

		// If this batch contains a managed_daemon target, hand over cleanly to the host supervisor.
		hasDaemon := false
		for _, pl := range batchPlans {
			if pl.target.Driver == release.DriverManagedDaemon {
				hasDaemon = true
				break
			}
		}
		if hasDaemon {
			for _, pl := range batchPlans {
				if pl.target.Driver != release.DriverManagedDaemon {
					// Execute any non-daemon sibling in the same batch before triggering process restart.
					if err := s.applySingleNonDaemonTarget(ctx, cfg, op, reqAct, pl, verified, &appliedUndos, &undoMu); err != nil {
						s.handleBatchFailure(ctx, cfg, op, batchIdx, shouldRollbackOnFail, appliedUndos, err.Error())
						return mapExecutionFailure(err, *op)
					}
				}
			}
			for _, pl := range batchPlans {
				if pl.target.Driver != release.DriverManagedDaemon {
					continue
				}
				now := s.now()
				drainingReceipt := s.buildOperationReceipt(op, release.PhaseReceipt{
					OperationID: op.OperationID,
					TargetID:    pl.target.TargetID,
					Component:   pl.target.Component,
					Driver:      release.DriverManagedDaemon,
					Phase:       release.ExecPhaseDraining,
					Status:      release.PhaseStatusRunning,
					Percent:     60,
					Summary:     "handing over generation switch to host supervisor",
					Timestamp:   now,
				}, nil, "handover_restarting")
				op.Status = "handover_restarting"
				op.CurrentBatch = batchIdx

				if err := s.Host.RequestSwitch(ctx, release.SwitchIntent{
					OperationID:    op.OperationID,
					TargetID:       pl.target.TargetID,
					Component:      pl.target.Component,
					Action:         reqAct,
					TargetVersion:  pl.targetVer,
					ManagedDaemons: pl.target.ManagedDaemons,
					Hooks:          pl.target.Hooks,
					RequestedAt:    now,
				}); err != nil {
					s.handleBatchFailure(ctx, cfg, op, batchIdx, shouldRollbackOnFail, appliedUndos, "daemon_switch_rejected")
					return mapHostError[OperationRecord](err)
				}
				// Persist updated operation before broadcasting handover_restarting to SSE clients.
				_ = s.Store.UpdateOperation(ctx, *op)
				s.bus().publishHandover(*op, &drainingReceipt)
				s.emitNotifyWebhook(ctx, cfg, "handover_restarting", *op)
				return Result[OperationRecord]{Value: *op, Outcome: OutcomeOK}
			}
		}

		// Pure non-daemon batch: execute targets in parallel within the batch.
		g, gCtx := errgroup.WithContext(ctx)
		for _, pl := range batchPlans {
			planCopy := pl
			g.Go(func() error {
				return s.applySingleNonDaemonTarget(gCtx, cfg, op, reqAct, planCopy, verified, &appliedUndos, &undoMu)
			})
		}
		if err := g.Wait(); err != nil {
			s.handleBatchFailure(ctx, cfg, op, batchIdx, shouldRollbackOnFail, appliedUndos, err.Error())
			return Result[OperationRecord]{Value: *op, Outcome: OutcomeOK}
		}
	}

	s.finalizeOperation(ctx, cfg, op, "succeeded", "")
	return Result[OperationRecord]{Value: *op, Outcome: OutcomeOK}
}

func (s *Service) handleBatchFailure(
	ctx context.Context,
	cfg config.Settings,
	op *OperationRecord,
	failedBatchIdx int,
	shouldRollback bool,
	appliedUndos []appliedTargetUndo,
	failureCode string,
) {
	committedDaemons := s.committedDaemonSnapshotsBefore(op, failedBatchIdx)
	if !shouldRollback {
		if len(committedDaemons) > 0 || len(appliedUndos) > 0 {
			s.finalizeOperation(ctx, cfg, op, "manual_intervention_required", failureCode)
			return
		}
		s.finalizeOperation(ctx, cfg, op, "failed", failureCode)
		return
	}

	allRolledBack := true
	if len(appliedUndos) > 0 {
		allRolledBack = s.rollbackAppliedTargets(ctx, cfg, op, appliedUndos)
	}
	for _, dm := range committedDaemons {
		obsVer := dm.ObservedVersion
		if obsVer == "" {
			obsVer = op.TargetVersion
		}
		s.appendOperationReceipt(ctx, op, release.PhaseReceipt{
			OperationID:     op.OperationID,
			TargetID:        dm.TargetID,
			Component:       dm.Component,
			Driver:          release.DriverManagedDaemon,
			Phase:           release.ExecPhaseVerifyingRollback,
			Status:          release.PhaseStatusFailed,
			ObservedVersion: obsVer,
			ReasonCode:      "daemon_already_committed_manual_rollback_required",
			Summary:         "prior managed daemon batch committed across restart and requires explicit supervisor rollback",
			Timestamp:       s.now(),
		}, nil)
		s.updateTargetSnapshotStatusWithCode(ctx, op, dm.TargetID, "manual_intervention_required", release.ExecPhaseVerifyingRollback, obsVer, "daemon_already_committed_manual_rollback_required")
	}

	if !allRolledBack || len(committedDaemons) > 0 {
		s.finalizeOperation(ctx, cfg, op, "manual_intervention_required", failureCode)
		return
	}
	if len(appliedUndos) > 0 {
		s.finalizeOperation(ctx, cfg, op, "rolled_back", failureCode)
		return
	}
	s.finalizeOperation(ctx, cfg, op, "failed", failureCode)
}

func (s *Service) committedDaemonSnapshotsBefore(op *OperationRecord, batchIdx int) []TargetProgressSnapshot {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	var out []TargetProgressSnapshot
	for _, snap := range op.Targets {
		if snap.Driver == release.DriverManagedDaemon && snap.BatchIndex < batchIdx && snap.Status == "succeeded" {
			out = append(out, snap)
		}
	}
	return out
}

func (s *Service) applySingleNonDaemonTarget(
	ctx context.Context,
	cfg config.Settings,
	op *OperationRecord,
	reqAct release.ActionKind,
	pl resolvedTargetPlan,
	verified *release.VerifiedIndex,
	undos *[]appliedTargetUndo,
	undoMu *sync.Mutex,
) error {
	t := pl.target
	fromVer := t.CurrentVersion

	if t.Hooks != nil && t.Hooks.BeforeSwitch != nil {
		if err := s.runTargetHook(ctx, cfg, op, t, reqAct, release.ExecPhaseDraining, fromVer, pl.targetVer, pl.stagedDir, "", *t.Hooks.BeforeSwitch); err != nil {
			return err
		}
	}

	switch t.Driver {
	case release.DriverHostedDirectory:
		retain := t.RetainGenerations
		if retain <= 0 {
			retain = cfg.DefaultBundleRetainGenerations
		}
		s.appendOperationReceipt(ctx, op, release.PhaseReceipt{
			OperationID: op.OperationID,
			TargetID:    t.TargetID,
			Component:   t.Component,
			Driver:      t.Driver,
			Phase:       release.ExecPhaseSwitching,
			Status:      release.PhaseStatusRunning,
			Percent:     65,
			Timestamp:   s.now(),
		}, nil)
		prevVer, activeDir, err := s.Host.ActivateHostedBundle(ctx, t.TargetID, pl.targetVer, retain)
		if err != nil {
			s.appendOperationReceipt(ctx, op, release.PhaseReceipt{
				OperationID: op.OperationID,
				TargetID:    t.TargetID,
				Component:   t.Component,
				Driver:      t.Driver,
				Phase:       release.ExecPhaseSwitching,
				Status:      release.PhaseStatusFailed,
				ReasonCode:  "bundle_activation_failed",
				Timestamp:   s.now(),
			}, nil)
			return errors.New("bundle_activation_failed")
		}
		s.recordTargetUndoFromVersion(op, t.TargetID, prevVer)
		undoMu.Lock()
		*undos = append(*undos, appliedTargetUndo{target: t, previousVersion: prevVer})
		undoMu.Unlock()

		s.appendOperationReceipt(ctx, op, release.PhaseReceipt{
			OperationID:     op.OperationID,
			TargetID:        t.TargetID,
			Component:       t.Component,
			Driver:          t.Driver,
			Phase:           release.ExecPhaseSwitching,
			Status:          release.PhaseStatusSucceeded,
			Percent:         80,
			ObservedVersion: pl.targetVer,
			Timestamp:       s.now(),
		}, nil)

		if _, err := os.Stat(activeDir); err != nil {
			return errors.New("bundle_readiness_failed")
		}
		if t.Hooks != nil && t.Hooks.ValidateService != nil {
			if err := s.runTargetHook(ctx, cfg, op, t, reqAct, release.ExecPhaseVerifyingHealth, fromVer, pl.targetVer, pl.stagedDir, activeDir, *t.Hooks.ValidateService); err != nil {
				return err
			}
		} else {
			s.appendOperationReceipt(ctx, op, release.PhaseReceipt{
				OperationID:     op.OperationID,
				TargetID:        t.TargetID,
				Component:       t.Component,
				Driver:          t.Driver,
				Phase:           release.ExecPhaseVerifyingHealth,
				Status:          release.PhaseStatusSucceeded,
				Percent:         92,
				ObservedVersion: pl.targetVer,
				Timestamp:       s.now(),
			}, nil)
		}
		if t.Hooks != nil && t.Hooks.AfterSwitch != nil {
			if err := s.runTargetHook(ctx, cfg, op, t, reqAct, release.ExecPhasePostSwitch, fromVer, pl.targetVer, pl.stagedDir, activeDir, *t.Hooks.AfterSwitch); err != nil {
				return err
			}
		}

	case release.DriverCustomScript:
		if t.Hooks == nil || t.Hooks.Apply == nil || strings.TrimSpace(t.Hooks.Apply.ScriptID) == "" {
			return errors.New("custom_script_apply_hook_missing")
		}
		if err := s.runTargetHook(ctx, cfg, op, t, reqAct, release.ExecPhaseSwitching, fromVer, pl.targetVer, pl.stagedDir, pl.stagedDir, *t.Hooks.Apply); err != nil {
			return err
		}
		undoMu.Lock()
		*undos = append(*undos, appliedTargetUndo{target: t, previousVersion: fromVer})
		undoMu.Unlock()

		if t.Hooks.ValidateService != nil {
			if err := s.runTargetHook(ctx, cfg, op, t, reqAct, release.ExecPhaseVerifyingHealth, fromVer, pl.targetVer, pl.stagedDir, pl.stagedDir, *t.Hooks.ValidateService); err != nil {
				return err
			}
		} else {
			s.appendOperationReceipt(ctx, op, release.PhaseReceipt{
				OperationID:     op.OperationID,
				TargetID:        t.TargetID,
				Component:       t.Component,
				Driver:          t.Driver,
				Phase:           release.ExecPhaseVerifyingHealth,
				Status:          release.PhaseStatusSucceeded,
				Percent:         92,
				ObservedVersion: pl.targetVer,
				Timestamp:       s.now(),
			}, nil)
		}
		if t.Hooks.AfterSwitch != nil {
			if err := s.runTargetHook(ctx, cfg, op, t, reqAct, release.ExecPhasePostSwitch, fromVer, pl.targetVer, pl.stagedDir, pl.stagedDir, *t.Hooks.AfterSwitch); err != nil {
				return err
			}
		}

	case release.DriverRemoteWebhook:
		if t.Remote == nil || strings.TrimSpace(t.Remote.ApplyWebhookURL) == "" {
			return errors.New("remote_webhook_url_missing")
		}
		var dispRes *remoteDispatchResource
		if pl.hasResource && verified != nil {
			urls, err := s.Feed.ResolveResourceURLs(ctx, verified.EffectiveDocURL, verified.EffectiveBase, pl.resource)
			if err != nil {
				return errors.New("remote_resource_url_invalid")
			}
			dispRes = &remoteDispatchResource{
				ID:      pl.resource.ID,
				Version: pl.targetVer,
				URLs:    urls,
				Digest:  pl.resource.Digest,
				Size:    pl.resource.Size,
				Format:  pl.resource.Format,
			}
		}
		leaseExp := s.now().Add(time.Duration(cfg.DefaultPhaseLeaseSeconds) * time.Second)
		wait := s.ensureRemoteWaiter(op.OperationID, t.TargetID, leaseExp)
		defer s.unregisterRemoteWaiter(op.OperationID, t.TargetID)

		s.appendOperationReceipt(ctx, op, release.PhaseReceipt{
			OperationID:  op.OperationID,
			TargetID:     t.TargetID,
			Component:    t.Component,
			Driver:       t.Driver,
			Phase:        release.ExecPhaseSwitching,
			Status:       release.PhaseStatusRunning,
			Percent:      55,
			LeaseSeconds: cfg.DefaultPhaseLeaseSeconds,
			Summary:      "dispatching signed remote update webhook",
			Timestamp:    s.now(),
		}, &leaseExp)

		err := s.dispatchRemoteWebhook(ctx, cfg, t.Remote.ApplyWebhookURL, t.Remote, remoteDispatchPayload{
			OperationID:     op.OperationID,
			TargetID:        t.TargetID,
			Component:       t.Component,
			Action:          string(reqAct),
			FromVersion:     fromVer,
			TargetVersion:   pl.targetVer,
			FeedbackPath:    "/api/v1/system-update/hooks/" + op.OperationID + "/feedback",
			Resource:        dispRes,
			RequestedAtUnix: s.now().Unix(),
		})
		if err != nil {
			s.appendOperationReceipt(ctx, op, release.PhaseReceipt{
				OperationID: op.OperationID,
				TargetID:    t.TargetID,
				Component:   t.Component,
				Driver:      t.Driver,
				Phase:       release.ExecPhaseSwitching,
				Status:      release.PhaseStatusFailed,
				ReasonCode:  "remote_webhook_dispatch_failed",
				Timestamp:   s.now(),
			}, nil)
			return errors.New("remote_webhook_dispatch_failed")
		}
		undoMu.Lock()
		*undos = append(*undos, appliedTargetUndo{target: t, previousVersion: fromVer})
		undoMu.Unlock()

		obsVer, failReason, converged := s.awaitRemoteConvergence(ctx, cfg, op.OperationID, t, pl.targetVer, wait, func(probedVer, streak string) {
			s.appendOperationReceipt(ctx, op, release.PhaseReceipt{
				OperationID:     op.OperationID,
				TargetID:        t.TargetID,
				Component:       t.Component,
				Driver:          t.Driver,
				Phase:           release.ExecPhaseVerifyingHealth,
				Status:          release.PhaseStatusRunning,
				Percent:         85,
				ObservedVersion: probedVer,
				ProbeStreak:     streak,
				Timestamp:       s.now(),
			}, nil)
		})
		if !converged {
			if failReason == "" {
				failReason = "remote_convergence_failed"
			}
			s.appendOperationReceipt(ctx, op, release.PhaseReceipt{
				OperationID:     op.OperationID,
				TargetID:        t.TargetID,
				Component:       t.Component,
				Driver:          t.Driver,
				Phase:           release.ExecPhaseVerifyingHealth,
				Status:          release.PhaseStatusFailed,
				ObservedVersion: obsVer,
				ReasonCode:      failReason,
				Timestamp:       s.now(),
			}, nil)
			return errors.New(failReason)
		}
		if t.Hooks != nil && t.Hooks.ValidateService != nil {
			if err := s.runTargetHook(ctx, cfg, op, t, reqAct, release.ExecPhaseVerifyingHealth, fromVer, pl.targetVer, "", "", *t.Hooks.ValidateService); err != nil {
				return err
			}
		}
		if t.Hooks != nil && t.Hooks.AfterSwitch != nil {
			if err := s.runTargetHook(ctx, cfg, op, t, reqAct, release.ExecPhasePostSwitch, fromVer, pl.targetVer, "", "", *t.Hooks.AfterSwitch); err != nil {
				return err
			}
		}
	}

	s.markTargetCompleted(ctx, op, t, pl.targetVer)
	return nil
}

func (s *Service) runTargetHook(
	ctx context.Context,
	cfg config.Settings,
	op *OperationRecord,
	t TargetRecord,
	action release.ActionKind,
	phase release.ExecutionPhase,
	fromVer, targetVer, extractedDir, activeDir string,
	binding release.HookBinding,
) error {
	if binding.TimeoutSeconds <= 0 {
		binding.TimeoutSeconds = cfg.DefaultScriptTimeoutSeconds
	}
	s.appendOperationReceipt(ctx, op, release.PhaseReceipt{
		OperationID: op.OperationID,
		TargetID:    t.TargetID,
		Component:   t.Component,
		Driver:      t.Driver,
		Phase:       phase,
		Status:      release.PhaseStatusRunning,
		Summary:     "running lifecycle script " + binding.ScriptID,
		Timestamp:   s.now(),
	}, nil)

	res, err := s.Host.ExecuteScript(ctx, release.ScriptExecRequest{
		OperationID:   op.OperationID,
		TargetID:      t.TargetID,
		Component:     t.Component,
		Action:        action,
		Phase:         phase,
		FromVersion:   fromVer,
		TargetVersion: targetVer,
		ExtractedDir:  extractedDir,
		ActiveDir:     activeDir,
		Binding:       binding,
		OnPhaseReceipt: func(rc release.PhaseReceipt) {
			rc.OperationID = op.OperationID
			rc.TargetID = t.TargetID
			rc.Component = t.Component
			rc.Driver = t.Driver
			if rc.Phase == "" {
				rc.Phase = phase
			}
			if rc.Timestamp.IsZero() {
				rc.Timestamp = s.now()
			}
			s.appendOperationReceipt(ctx, op, rc, nil)
		},
	})
	exitCode := res.ExitCode
	if err != nil {
		if binding.OnFailure == release.HookFailWarnContinue {
			s.appendOperationReceipt(ctx, op, release.PhaseReceipt{
				OperationID: op.OperationID,
				TargetID:    t.TargetID,
				Component:   t.Component,
				Driver:      t.Driver,
				Phase:       phase,
				Status:      release.PhaseStatusWarning,
				ExitCode:    &exitCode,
				DurationMs:  res.DurationMs,
				ReasonCode:  "hook_warn_continue",
				Summary:     res.Summary,
				Timestamp:   s.now(),
			}, nil)
			return nil
		}
		s.appendOperationReceipt(ctx, op, release.PhaseReceipt{
			OperationID: op.OperationID,
			TargetID:    t.TargetID,
			Component:   t.Component,
			Driver:      t.Driver,
			Phase:       phase,
			Status:      release.PhaseStatusFailed,
			ExitCode:    &exitCode,
			DurationMs:  res.DurationMs,
			ReasonCode:  "script_execution_failed",
			Summary:     res.Summary,
			Timestamp:   s.now(),
		}, nil)
		return errors.New("script_execution_failed:" + binding.ScriptID)
	}
	s.appendOperationReceipt(ctx, op, release.PhaseReceipt{
		OperationID:     op.OperationID,
		TargetID:        t.TargetID,
		Component:       t.Component,
		Driver:          t.Driver,
		Phase:           phase,
		Status:          release.PhaseStatusSucceeded,
		ExitCode:        &exitCode,
		DurationMs:      res.DurationMs,
		ObservedVersion: res.ObservedVersion,
		Summary:         res.Summary,
		Timestamp:       s.now(),
	}, nil)
	return nil
}

func (s *Service) rollbackAppliedTargets(ctx context.Context, cfg config.Settings, op *OperationRecord, undos []appliedTargetUndo) bool {
	allRolledBack := true
	for i := len(undos) - 1; i >= 0; i-- {
		u := undos[i]
		t := u.target
		s.appendOperationReceipt(ctx, op, release.PhaseReceipt{
			OperationID: op.OperationID,
			TargetID:    t.TargetID,
			Component:   t.Component,
			Driver:      t.Driver,
			Phase:       release.ExecPhaseRollingBack,
			Status:      release.PhaseStatusRunning,
			Summary:     "reverting target after batch failure",
			Timestamp:   s.now(),
		}, nil)

		targetOK := false
		failCode := ""
		observedVer := u.previousVersion
		hasRollbackHook := t.Hooks != nil && t.Hooks.Rollback != nil && strings.TrimSpace(t.Hooks.Rollback.ScriptID) != ""

		switch t.Driver {
		case release.DriverHostedDirectory:
			if u.previousVersion == "" {
				failCode = "bundle_previous_version_missing"
			} else if _, err := s.Host.RollbackHostedBundle(ctx, t.TargetID, u.previousVersion); err != nil {
				failCode = "bundle_rollback_failed"
			} else {
				targetOK = true
			}

		case release.DriverCustomScript:
			if !hasRollbackHook {
				failCode = "custom_script_rollback_hook_missing"
			} else {
				targetOK = true
			}

		case release.DriverRemoteWebhook:
			hasRollbackURL := t.Remote != nil && strings.TrimSpace(t.Remote.RollbackWebhookURL) != "" && u.previousVersion != ""
			if !hasRollbackURL && !hasRollbackHook {
				failCode = "remote_rollback_unconfigured"
			} else if hasRollbackURL {
				s.unregisterRemoteWaiter(op.OperationID, t.TargetID)
				leaseExp := s.now().Add(time.Duration(cfg.DefaultPhaseLeaseSeconds) * time.Second)
				wait := s.ensureRemoteWaiter(op.OperationID, t.TargetID, leaseExp)

				dispErr := s.dispatchRemoteWebhook(ctx, cfg, t.Remote.RollbackWebhookURL, t.Remote, remoteDispatchPayload{
					OperationID:     op.OperationID,
					TargetID:        t.TargetID,
					Component:       t.Component,
					Action:          string(release.ActionRollback),
					FromVersion:     op.TargetVersion,
					TargetVersion:   u.previousVersion,
					FeedbackPath:    "/api/v1/system-update/hooks/" + op.OperationID + "/feedback",
					RequestedAtUnix: s.now().Unix(),
				})
				if dispErr != nil {
					s.unregisterRemoteWaiter(op.OperationID, t.TargetID)
					failCode = "remote_rollback_dispatch_failed"
					s.appendOperationReceipt(ctx, op, release.PhaseReceipt{
						OperationID: op.OperationID,
						TargetID:    t.TargetID,
						Component:   t.Component,
						Driver:      t.Driver,
						Phase:       release.ExecPhaseRollingBack,
						Status:      release.PhaseStatusFailed,
						ReasonCode:  failCode,
						Timestamp:   s.now(),
					}, nil)
				} else {
					obsVer, convCode, converged := s.awaitRemoteConvergence(ctx, cfg, op.OperationID, t, u.previousVersion, wait, func(probedVer, streak string) {
						s.appendOperationReceipt(ctx, op, release.PhaseReceipt{
							OperationID:     op.OperationID,
							TargetID:        t.TargetID,
							Component:       t.Component,
							Driver:          t.Driver,
							Phase:           release.ExecPhaseVerifyingRollback,
							Status:          release.PhaseStatusRunning,
							Percent:         85,
							ObservedVersion: probedVer,
							ProbeStreak:     streak,
							Timestamp:       s.now(),
						}, nil)
					})
					s.unregisterRemoteWaiter(op.OperationID, t.TargetID)
					if obsVer != "" {
						observedVer = obsVer
					}
					if !converged {
						if convCode != "" {
							failCode = convCode
						} else {
							failCode = "remote_rollback_convergence_failed"
						}
					} else {
						targetOK = true
					}
				}
			} else {
				targetOK = true
			}
		}

		if targetOK && hasRollbackHook {
			if hookErr := s.runTargetHook(ctx, cfg, op, t, release.ActionRollback, release.ExecPhaseRollingBack, op.TargetVersion, u.previousVersion, "", "", *t.Hooks.Rollback); hookErr != nil {
				targetOK = false
				failCode = "rollback_hook_failed"
			}
		}

		if !targetOK {
			allRolledBack = false
			if failCode == "" {
				failCode = "rollback_verification_failed"
			}
			s.appendOperationReceipt(ctx, op, release.PhaseReceipt{
				OperationID:     op.OperationID,
				TargetID:        t.TargetID,
				Component:       t.Component,
				Driver:          t.Driver,
				Phase:           release.ExecPhaseVerifyingRollback,
				Status:          release.PhaseStatusFailed,
				ObservedVersion: op.TargetVersion,
				ReasonCode:      failCode,
				Timestamp:       s.now(),
			}, nil)
			s.updateTargetSnapshotStatusWithCode(ctx, op, t.TargetID, "manual_intervention_required", release.ExecPhaseVerifyingRollback, op.TargetVersion, failCode)
			continue
		}

		if u.previousVersion != "" {
			s.restorePersistedTargetVersion(ctx, t, u.previousVersion)
		}
		s.appendOperationReceipt(ctx, op, release.PhaseReceipt{
			OperationID:     op.OperationID,
			TargetID:        t.TargetID,
			Component:       t.Component,
			Driver:          t.Driver,
			Phase:           release.ExecPhaseVerifyingRollback,
			Status:          release.PhaseStatusSucceeded,
			Percent:         100,
			ObservedVersion: observedVer,
			Timestamp:       s.now(),
		}, nil)
		s.updateTargetSnapshotStatus(ctx, op, t.TargetID, "rolled_back", release.ExecPhaseVerifyingRollback, observedVer)
	}
	return allRolledBack
}

func (s *Service) restorePersistedTargetVersion(ctx context.Context, t TargetRecord, previousVersion string) {
	if s.Store == nil || previousVersion == "" {
		return
	}
	if existing, found, err := s.Store.GetTarget(ctx, t.TargetID); err == nil && found {
		existing.CurrentVersion = previousVersion
		existing.UpdatedAt = s.now()
		// Persisting reverted target version metadata is idempotent after verified rollback.
		_ = s.Store.UpsertTarget(ctx, existing)
		return
	}
	t.CurrentVersion = previousVersion
	t.UpdatedAt = s.now()
	// Persisting reverted target version is idempotent and non-fatal during rollback cleanup.
	_ = s.Store.UpsertTarget(ctx, t)
}

func (s *Service) recordTargetUndoFromVersion(op *OperationRecord, targetID, fromVer string) {
	if fromVer == "" {
		return
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	for i := range op.Targets {
		if op.Targets[i].TargetID == targetID && op.Targets[i].FromVersion == "" {
			op.Targets[i].FromVersion = fromVer
		}
	}
}

func (s *Service) markTargetCompleted(ctx context.Context, op *OperationRecord, t TargetRecord, newVer string) {
	s.appendOperationReceipt(ctx, op, release.PhaseReceipt{
		OperationID:     op.OperationID,
		TargetID:        t.TargetID,
		Component:       t.Component,
		Driver:          t.Driver,
		Phase:           release.ExecPhasePostSwitch,
		Status:          release.PhaseStatusSucceeded,
		Percent:         100,
		ObservedVersion: newVer,
		Timestamp:       s.now(),
	}, nil)
	s.updateTargetSnapshotStatus(ctx, op, t.TargetID, "succeeded", release.ExecPhasePostSwitch, newVer)

	if existing, found, err := s.Store.GetTarget(ctx, t.TargetID); err == nil && found {
		existing.CurrentVersion = newVer
		existing.UpdatedAt = s.now()
		// Updating persisted target version metadata is idempotent after successful target switch.
		_ = s.Store.UpsertTarget(ctx, existing)
	}
}

func (s *Service) appendOperationReceipt(ctx context.Context, op *OperationRecord, rc release.PhaseReceipt, leaseExp *time.Time) release.PhaseReceipt {
	s.opMu.Lock()
	pushed := s.buildOperationReceiptLocked(op, rc, leaseExp, "")
	opSnapshot := cloneOperationRecord(*op)
	s.opMu.Unlock()

	// Operation receipt persistence runs synchronously on bounded ledger document.
	_ = s.Store.UpdateOperation(ctx, opSnapshot)
	s.bus().publishReceipt(opSnapshot, pushed)
	return pushed
}

func (s *Service) buildOperationReceipt(op *OperationRecord, rc release.PhaseReceipt, leaseExp *time.Time, forceTargetStatus string) release.PhaseReceipt {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	return s.buildOperationReceiptLocked(op, rc, leaseExp, forceTargetStatus)
}

func (s *Service) buildOperationReceiptLocked(op *OperationRecord, rc release.PhaseReceipt, leaseExp *time.Time, forceTargetStatus string) release.PhaseReceipt {
	op.LastReceiptSeq++
	rc.Seq = op.LastReceiptSeq
	if rc.Timestamp.IsZero() {
		rc.Timestamp = s.now()
	}
	op.Receipts = append(op.Receipts, rc)
	if len(op.Receipts) > 256 {
		op.Receipts = op.Receipts[len(op.Receipts)-256:]
	}
	for i := range op.Targets {
		if op.Targets[i].TargetID != rc.TargetID {
			continue
		}
		op.Targets[i].Phase = rc.Phase
		if rc.Percent > op.Targets[i].Percent {
			op.Targets[i].Percent = rc.Percent
		}
		if rc.DownloadedBytes > 0 {
			op.Targets[i].DownloadedBytes = rc.DownloadedBytes
		}
		if rc.TotalBytes > 0 {
			op.Targets[i].TotalBytes = rc.TotalBytes
		}
		if rc.SpeedBytesPerSec > 0 {
			op.Targets[i].SpeedBytesPerSec = rc.SpeedBytesPerSec
		}
		if rc.ActiveURL != "" {
			op.Targets[i].ActiveURL = rc.ActiveURL
		}
		if rc.ObservedVersion != "" {
			op.Targets[i].ObservedVersion = rc.ObservedVersion
		}
		if rc.ReasonCode != "" {
			op.Targets[i].ReasonCode = rc.ReasonCode
		}
		if rc.Summary != "" {
			op.Targets[i].Summary = rc.Summary
		}
		if leaseExp != nil {
			ts := *leaseExp
			op.Targets[i].LeaseExpiresAt = &ts
		}
		if forceTargetStatus != "" {
			op.Targets[i].Status = forceTargetStatus
		} else if rc.Status == release.PhaseStatusFailed {
			op.Targets[i].Status = "failed"
		} else if rc.Phase == release.ExecPhasePostSwitch && rc.Status == release.PhaseStatusSucceeded {
			op.Targets[i].Status = "succeeded"
			op.Targets[i].Percent = 100
		} else if op.Targets[i].Status == "pending" {
			op.Targets[i].Status = "running"
		}
		op.Targets[i].UpdatedAt = rc.Timestamp
	}
	recomputeOverallPercentLocked(op)
	return rc
}

func (s *Service) updateTargetSnapshotStatus(ctx context.Context, op *OperationRecord, targetID, status string, phase release.ExecutionPhase, observedVer string) {
	s.updateTargetSnapshotStatusWithCode(ctx, op, targetID, status, phase, observedVer, "")
}

func (s *Service) updateTargetSnapshotStatusWithCode(ctx context.Context, op *OperationRecord, targetID, status string, phase release.ExecutionPhase, observedVer, reasonCode string) {
	s.opMu.Lock()
	for i := range op.Targets {
		if op.Targets[i].TargetID == targetID {
			op.Targets[i].Status = status
			op.Targets[i].Phase = phase
			if status == "succeeded" {
				op.Targets[i].Percent = 100
			}
			if observedVer != "" {
				op.Targets[i].ObservedVersion = observedVer
			}
			if reasonCode != "" {
				op.Targets[i].ReasonCode = reasonCode
			}
			op.Targets[i].UpdatedAt = s.now()
		}
	}
	recomputeOverallPercentLocked(op)
	snap := cloneOperationRecord(*op)
	s.opMu.Unlock()
	// Snapshot status sync to datastore is idempotent across target transitions.
	_ = s.Store.UpdateOperation(ctx, snap)
}

func (s *Service) setOperationBatch(ctx context.Context, op *OperationRecord, batchIdx int) {
	s.opMu.Lock()
	op.CurrentBatch = batchIdx
	op.Status = "running"
	snap := cloneOperationRecord(*op)
	s.opMu.Unlock()
	// Batch cursor persistence is idempotent before launching target batch workers.
	_ = s.Store.UpdateOperation(ctx, snap)
}

func (s *Service) finalizeOperation(ctx context.Context, cfg config.Settings, op *OperationRecord, status, reason string) {
	now := s.now()
	s.opMu.Lock()
	op.Status = status
	op.FailureReason = reason
	if status == "succeeded" {
		op.Percent = 100
	}
	op.CompletedAt = &now
	snap := cloneOperationRecord(*op)
	s.opMu.Unlock()

	// Final operation ledger persistence records terminal status and completion timestamp.
	_ = s.Store.UpdateOperation(ctx, snap)
	s.bus().publishCompleted(snap)
	switch status {
	case "succeeded", "rolled_back", "failed":
		s.emitNotifyWebhook(ctx, cfg, status, snap)
	case "manual_intervention_required":
		s.emitNotifyWebhook(ctx, cfg, "failed", snap)
	}
}

func recomputeOverallPercentLocked(op *OperationRecord) {
	if len(op.Targets) == 0 {
		return
	}
	sum := 0
	for _, t := range op.Targets {
		sum += t.Percent
	}
	op.Percent = sum / len(op.Targets)
}

func cloneOperationRecord(op OperationRecord) OperationRecord {
	out := op
	out.Targets = slices.Clone(op.Targets)
	out.Receipts = slices.Clone(op.Receipts)
	return out
}

func (s *Service) isOperationCancelRequested(ctx context.Context, opID string) bool {
	if s.Store == nil {
		return false
	}
	op, exists, err := s.Store.GetOperation(ctx, opID)
	if err != nil || !exists {
		return false
	}
	return op.CancelRequested
}

func (s *Service) ensureNodeID(ctx context.Context, rec *SourceRecord, exists bool) string {
	if rec.NodeID != "" {
		return rec.NodeID
	}
	id, err := entropy.UUIDv7At(s.Random, s.now())
	if err != nil || id == "" {
		return "dokidoki-default-node"
	}
	rec.NodeID = id
	if exists && s.Store != nil {
		// Backfilling persistent rollout node identity preserves existing source configuration.
		_ = s.Store.SaveConfig(ctx, *rec)
	}
	return id
}

func mapExecutionFailure(err error, op OperationRecord) Result[OperationRecord] {
	if err == nil {
		return Result[OperationRecord]{Value: op, Outcome: OutcomeOK}
	}
	if strings.HasPrefix(err.Error(), "script_execution_failed") {
		return Result[OperationRecord]{Value: op, Outcome: OutcomeScriptExecutionFailed, Err: err}
	}
	return Result[OperationRecord]{Value: op, Outcome: OutcomeServiceUnavailable, Err: err}
}

// reconcileAndResumeOperations imports supervisor NDJSON switch receipts after a daemon restart
// and automatically continues subsequent target batches when Batch 0 daemon upgrade succeeded.
func (s *Service) reconcileAndResumeOperations(ctx context.Context) {
	if s.Store == nil || s.Host == nil {
		return
	}
	hostSt, err := s.Host.Status(ctx)
	if err != nil {
		return
	}
	pending, err := s.Store.ListPendingOperations(ctx)
	if err != nil || len(pending) == 0 {
		return
	}
	cfg := s.loadSettings(ctx)

	for _, op := range pending {
		if op.Status != "handover_restarting" && op.Status != "switching" {
			continue
		}
		if switchReceipts, rErr := s.Host.ReadSwitchReceipts(ctx, op.OperationID); rErr == nil && len(switchReceipts) > 0 {
			s.mergeImportedReceipts(&op, switchReceipts)
		}

		if hostSt.LastRolledBackFrom != "" && op.TargetVersion == hostSt.LastRolledBackFrom {
			for i := range op.Targets {
				if op.Targets[i].Driver == release.DriverManagedDaemon {
					op.Targets[i].Status = "rolled_back"
					op.Targets[i].Phase = release.ExecPhaseVerifyingRollback
					op.Targets[i].ReasonCode = hostSt.LastFailureReason
				}
			}
			priorUndos := s.rehydrateAppliedUndos(ctx, op, hostSt, op.CurrentBatch)
			if len(priorUndos) > 0 {
				if !cfg.RollbackOnTargetFailure || !s.rollbackAppliedTargets(ctx, cfg, &op, priorUndos) {
					s.finalizeOperation(ctx, cfg, &op, "manual_intervention_required", hostSt.LastFailureReason)
					continue
				}
			}
			s.finalizeOperation(ctx, cfg, &op, "rolled_back", hostSt.LastFailureReason)
			continue
		}

		if hostSt.ActiveVersion != op.TargetVersion {
			continue
		}

		// Daemon handover succeeded! Mark managed_daemon targets in CurrentBatch as succeeded.
		for i := range op.Targets {
			if op.Targets[i].Driver == release.DriverManagedDaemon && op.Targets[i].BatchIndex <= op.CurrentBatch {
				op.Targets[i].Status = "succeeded"
				op.Targets[i].Phase = release.ExecPhasePostSwitch
				op.Targets[i].Percent = 100
				op.Targets[i].ObservedVersion = hostSt.ActiveVersion
			}
		}

		if op.CurrentBatch+1 >= max(op.TotalBatches, 1) {
			s.finalizeOperation(ctx, cfg, &op, "succeeded", "")
			continue
		}

		// Multi-batch operation: rebuild remaining target plans and continue Batch (CurrentBatch + 1)..N in background.
		opCopy := op
		s.launchAsyncWork(func(bgCtx context.Context) {
			s.continueRemainingBatches(bgCtx, cfg, &opCopy, hostSt)
		})
	}
}

func (s *Service) mergeImportedReceipts(op *OperationRecord, imported []release.PhaseReceipt) {
	seen := make(map[string]bool, len(op.Receipts))
	for _, existing := range op.Receipts {
		key := string(existing.Phase) + ":" + string(existing.Status) + ":" + existing.Summary
		seen[key] = true
	}
	for _, rc := range imported {
		key := string(rc.Phase) + ":" + string(rc.Status) + ":" + rc.Summary
		if seen[key] {
			continue
		}
		seen[key] = true
		op.LastReceiptSeq++
		rc.Seq = op.LastReceiptSeq
		op.Receipts = append(op.Receipts, rc)
	}
	if len(op.Receipts) > 256 {
		op.Receipts = op.Receipts[len(op.Receipts)-256:]
	}
}

func (s *Service) continueRemainingBatches(ctx context.Context, cfg config.Settings, op *OperationRecord, hostSt release.HostStatus) {
	targets, err := s.effectiveTargetsForExecution(ctx, hostSt)
	if err != nil {
		s.finalizeOperation(ctx, cfg, op, "failed", "resume_targets_unavailable")
		return
	}
	targetIDSet := make(map[string]int, len(op.Targets))
	for _, snap := range op.Targets {
		targetIDSet[snap.TargetID] = snap.BatchIndex
	}

	var verifiedPtr *release.VerifiedIndex
	var matchedRel *release.ReleaseEntry
	if rec, exists, lErr := s.Store.LoadConfig(ctx); lErr == nil {
		if !exists {
			rec = s.defaultRecord()
		}
		if ep, out := s.resolveEndpoint(ctx, rec, cfg.RequireFeedExpiry); out == OutcomeOK {
			if vIdx, fErr := s.Feed.FetchIndex(ctx, ep); fErr == nil {
				verifiedPtr = &vIdx
				for i := range vIdx.Releases {
					if vIdx.Releases[i].Version == op.TargetVersion {
						matchedRel = &vIdx.Releases[i]
						break
					}
				}
			}
		}
	}

	plans := make([]resolvedTargetPlan, 0, len(op.Targets))
	failureAction := ""
	if matchedRel != nil {
		failureAction = matchedRel.Policy.Orchestration.FailureAction
	}
	for _, tv := range targets {
		bIdx, included := targetIDSet[tv.TargetID]
		if !included {
			continue
		}
		pl := resolvedTargetPlan{
			target:     tv.TargetRecord,
			targetVer:  op.TargetVersion,
			batchIndex: bIdx,
			cached:     slices.Contains(tv.CachedVersions, op.TargetVersion),
		}
		if matchedRel != nil {
			if res, ok, mErr := release.MatchResource(matchedRel.Resources, targetCoords(tv.TargetRecord, hostSt)); mErr == nil && ok {
				pl.resource = res
				pl.hasResource = true
				pl.targetVer = res.EffectiveVersion(op.TargetVersion)
			}
		}
		plans = append(plans, pl)
	}
	priorUndos := s.rehydrateAppliedUndos(ctx, *op, hostSt, op.CurrentBatch)
	_ = s.executeBatchesFrom(ctx, cfg, op, release.ActionKind(op.Action), plans, op.CurrentBatch+1, verifiedPtr, failureAction, priorUndos...)
}

func (s *Service) rehydrateAppliedUndos(ctx context.Context, op OperationRecord, hostSt release.HostStatus, maxBatchInclusive int) []appliedTargetUndo {
	targets, err := s.effectiveTargetsForExecution(ctx, hostSt)
	if err != nil {
		return nil
	}
	byID := make(map[string]TargetRecord, len(targets))
	for _, tv := range targets {
		byID[tv.TargetID] = tv.TargetRecord
	}
	var undos []appliedTargetUndo
	for _, snap := range op.Targets {
		if snap.Driver == release.DriverManagedDaemon || snap.BatchIndex > maxBatchInclusive || snap.Status != "succeeded" {
			continue
		}
		rec, ok := byID[snap.TargetID]
		if !ok {
			continue
		}
		prevVer := strings.TrimSpace(snap.FromVersion)
		if prevVer == "" {
			prevVer = strings.TrimSpace(op.FromVersion)
		}
		undos = append(undos, appliedTargetUndo{
			target:          rec,
			previousVersion: prevVer,
		})
	}
	return undos
}

// ServeHostedBundleFile resolves a clean relative file inside an active hosted_directory target bundle.
func (s *Service) ServeHostedBundleFile(ctx context.Context, targetID, requestedPath string) Result[HostedFileResult] {
	if s.Store == nil || s.Host == nil {
		return Result[HostedFileResult]{Outcome: OutcomeServiceUnavailable}
	}
	tid := strings.TrimSpace(targetID)
	if !release.ValidComponentIdentifier(tid) {
		return Result[HostedFileResult]{Outcome: OutcomeTargetNotFound}
	}
	target, found, err := s.Store.GetTarget(ctx, tid)
	if err != nil {
		return Result[HostedFileResult]{Outcome: OutcomeServiceUnavailable, Err: err}
	}
	if !found || target.Driver != release.DriverHostedDirectory || !target.ServeStatic {
		return Result[HostedFileResult]{Outcome: OutcomeBundleNotHosted}
	}
	activeDir, activeVer, ok := s.Host.ResolveHostedBundleDir(tid)
	if !ok || activeDir == "" {
		return Result[HostedFileResult]{Outcome: OutcomeBundleNotHosted}
	}

	rel := strings.TrimSpace(requestedPath)
	if rel == "" || rel == "/" {
		rel = "index.html"
	}
	rel = strings.TrimPrefix(rel, "/")
	if strings.Contains(rel, `\`) || strings.ContainsRune(rel, 0) {
		return Result[HostedFileResult]{Outcome: OutcomeBundleNotHosted}
	}
	cleaned := path.Clean(rel)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return Result[HostedFileResult]{Outcome: OutcomeBundleNotHosted}
	}

	candidatePath := filepath.Join(activeDir, filepath.FromSlash(cleaned))
	if !isPathWithinRoot(activeDir, candidatePath) {
		return Result[HostedFileResult]{Outcome: OutcomeBundleNotHosted}
	}

	fi, statErr := os.Lstat(candidatePath)
	if statErr == nil && fi.IsDir() {
		candidatePath = filepath.Join(candidatePath, "index.html")
		fi, statErr = os.Lstat(candidatePath)
	}
	if (statErr != nil || !fi.Mode().IsRegular()) && target.SpaFallback && path.Ext(cleaned) == "" {
		fallback := filepath.Join(activeDir, "index.html")
		if ffi, fErr := os.Lstat(fallback); fErr == nil && ffi.Mode().IsRegular() {
			candidatePath = fallback
			fi = ffi
			statErr = nil
		}
	}
	if statErr != nil || fi == nil || !fi.Mode().IsRegular() {
		return Result[HostedFileResult]{Outcome: OutcomeBundleNotHosted}
	}

	ctype := mime.TypeByExtension(strings.ToLower(filepath.Ext(candidatePath)))
	if ctype == "" {
		ctype = "application/octet-stream"
	}
	return Result[HostedFileResult]{
		Outcome: OutcomeOK,
		Value: HostedFileResult{
			FilePath:      candidatePath,
			ContentType:   ctype,
			BundleVersion: activeVer,
		},
	}
}

func isPathWithinRoot(rootDir, targetPath string) bool {
	absRoot, err1 := filepath.Abs(rootDir)
	absTarget, err2 := filepath.Abs(targetPath)
	if err1 != nil || err2 != nil {
		return false
	}
	rel, err := filepath.Rel(absRoot, absTarget)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
