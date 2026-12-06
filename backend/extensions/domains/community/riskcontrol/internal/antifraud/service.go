package antifraud

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/internal/registry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/internal/signal"
)

const (
	maxSweepEventsScan = 100000
	systemActorID      = "system:antifraud"
)

// Service orchestrates anti-fraud telemetry sweeps, auto-rollback with actor quarantine,
// and idempotent admin incident rollbacks and dismissals.
type Service struct {
	Store      api.Store
	Hooks      *registry.Registry
	RuntimeCfg runtimecfg.Reader
	Clock      clock.Source
	Logger     *slog.Logger
}

// Sweep analyzes risk-telemetry-events across the configured lookback window, persists
// findings in risk-antifraud-incidents, and when autoRollbackEnabled is true with sufficient
// confidence, idempotently executes matching counter rollback hooks and quarantines suspects.
func (s *Service) Sweep(ctx context.Context, heartbeat func(context.Context, int, string) error) (api.SweepSummary, error) {
	if s == nil || s.Store == nil {
		return api.SweepSummary{}, api.ErrStorageUnavailable
	}
	if err := ctx.Err(); err != nil {
		return api.SweepSummary{}, err
	}

	cfg := config.Load(ctx, s.RuntimeCfg)
	nowMillis := clock.Now(s.Clock).UTC().UnixMilli()
	windowMillis := int64(cfg.AntifraudWindowMinutes) * int64(time.Minute/time.Millisecond)
	windowStart := nowMillis - windowMillis
	baselineStart := windowStart - 3*windowMillis

	reportHeartbeat(ctx, heartbeat, 10, "load_events")
	events, err := s.Store.ListTelemetryEvents(ctx, baselineStart, nowMillis, maxSweepEventsScan)
	if err != nil {
		return api.SweepSummary{}, err
	}

	reportHeartbeat(ctx, heartbeat, 40, "analyze_events")
	findings := AnalyzeWindow(events, cfg, windowStart, nowMillis)

	summary := api.SweepSummary{
		EventsScanned: len(events),
		WindowStart:   windowStart,
		WindowEnd:     nowMillis,
	}

	reportHeartbeat(ctx, heartbeat, 65, "persist_incidents")
	for _, inc := range findings {
		saved, created, upsertErr := s.Store.UpsertDetectedIncident(ctx, inc)
		if upsertErr != nil {
			return summary, upsertErr
		}
		if created {
			summary.IncidentsCreated++
		}

		if cfg.AutoRollbackEnabled &&
			saved.Confidence >= cfg.AutoRollbackConfidence &&
			saved.Status == api.IncidentStatusDetected {
			outcome, rbErr := s.RollbackIncident(ctx, saved.IncidentID, systemActorID, "auto_rollback:"+saved.Kind)
			switch {
			case rbErr == nil && outcome.Applied:
				summary.AutoRolledBack++
			case rbErr != nil && errors.Is(rbErr, api.ErrRollbackHookMissing):
				if s.Logger != nil {
					s.Logger.WarnContext(ctx, "no rollback hook registered for auto-rollback incident",
						slog.String("incidentId", saved.IncidentID),
						slog.String("kind", saved.Kind),
						slog.String("targetKind", saved.TargetKind),
					)
				}
			case rbErr != nil:
				return summary, rbErr
			}

			quarantined, qErr := s.quarantineSuspects(ctx, saved, cfg, nowMillis)
			if qErr != nil {
				return summary, qErr
			}
			summary.ActorsQuarantined += quarantined
		}
	}

	if s.Logger != nil {
		s.Logger.InfoContext(ctx, "riskcontrol antifraud sweep completed",
			slog.Int("eventsScanned", summary.EventsScanned),
			slog.Int("incidentsCreated", summary.IncidentsCreated),
			slog.Int("autoRolledBack", summary.AutoRolledBack),
			slog.Int("actorsQuarantined", summary.ActorsQuarantined),
		)
	}
	reportHeartbeat(ctx, heartbeat, 100, "completed")
	return summary, nil
}

// RollbackIncident idempotently executes the matching CounterRollbackHook for an incident
// and transitions its status to rolled_back. Replaying a rolled-back incident returns
// AlreadyRolledBack=true without invoking the hook again.
func (s *Service) RollbackIncident(ctx context.Context, incidentID, actorAccountID, reason string) (api.RollbackOutcome, error) {
	if s == nil || s.Store == nil {
		return api.RollbackOutcome{}, api.ErrStorageUnavailable
	}
	id := strings.TrimSpace(incidentID)
	if id == "" {
		return api.RollbackOutcome{}, api.ErrNotFound
	}
	nowMillis := clock.Now(s.Clock).UTC().UnixMilli()

	inc, alreadyRolledBack, err := s.Store.ClaimIncidentRollback(ctx, id, nowMillis)
	if err != nil {
		return api.RollbackOutcome{}, err
	}
	if alreadyRolledBack {
		return api.RollbackOutcome{
			Incident:          inc,
			Applied:           false,
			AlreadyRolledBack: true,
		}, nil
	}

	hook, ok := s.Hooks.Resolve(inc.Kind, inc.TargetKind)
	if !ok {
		_ = s.Store.ReleaseIncidentRollbackClaim(ctx, id, nowMillis)
		return api.RollbackOutcome{}, api.ErrRollbackHookMissing
	}

	rbReason := strings.TrimSpace(reason)
	if rbReason == "" {
		rbReason = "antifraud_rollback:" + inc.IncidentID
	}
	if err := hook.Rollback(ctx, inc.TargetID, inc.EstimatedFakeDelta, rbReason); err != nil {
		_ = s.Store.ReleaseIncidentRollbackClaim(ctx, id, nowMillis)
		return api.RollbackOutcome{}, err
	}

	completed, err := s.Store.CompleteIncidentRollback(
		ctx,
		id,
		inc.EstimatedFakeDelta,
		hook.Kind,
		strings.TrimSpace(actorAccountID),
		rbReason,
		clock.Now(s.Clock).UTC().UnixMilli(),
	)
	if err != nil {
		return api.RollbackOutcome{}, err
	}
	return api.RollbackOutcome{
		Incident:          completed,
		Applied:           true,
		AlreadyRolledBack: false,
	}, nil
}

// DismissIncident transitions a detected incident to dismissed.
func (s *Service) DismissIncident(ctx context.Context, incidentID, actorAccountID, reason string) (api.Incident, error) {
	if s == nil || s.Store == nil {
		return api.Incident{}, api.ErrStorageUnavailable
	}
	id := strings.TrimSpace(incidentID)
	if id == "" {
		return api.Incident{}, api.ErrNotFound
	}
	return s.Store.DismissIncident(ctx, id, strings.TrimSpace(actorAccountID), strings.TrimSpace(reason), clock.Now(s.Clock).UTC().UnixMilli())
}

func (s *Service) quarantineSuspects(ctx context.Context, inc api.Incident, cfg config.Settings, nowMillis int64) (int, error) {
	expiresAt := nowMillis + int64(cfg.QuarantineTTLHours)*int64(time.Hour/time.Millisecond)
	reason := "antifraud:" + inc.Kind
	count := 0

	for _, acct := range inc.SuspectAccountIDs {
		actorKey := signal.AccountActorKey(acct)
		if actorKey == "" {
			continue
		}
		if _, err := s.Store.UpsertQuarantinedActor(ctx, api.QuarantinedActor{
			ActorKey:      actorKey,
			ActorKind:     api.ActorKindAccount,
			AccountID:     strings.TrimSpace(acct),
			Reason:        reason,
			IncidentID:    inc.IncidentID,
			RiskScore:     inc.Confidence,
			QuarantinedAt: nowMillis,
			ExpiresAt:     &expiresAt,
			UpdatedAt:     nowMillis,
		}); err != nil {
			return count, err
		}
		count++
	}
	for _, prefix := range inc.SuspectPeerPrefixes {
		actorKey := signal.PrefixActorKey(prefix)
		if actorKey == "" {
			continue
		}
		if _, err := s.Store.UpsertQuarantinedActor(ctx, api.QuarantinedActor{
			ActorKey:      actorKey,
			ActorKind:     api.ActorKindPrefix,
			RemotePeer:    strings.TrimSpace(prefix),
			Reason:        reason,
			IncidentID:    inc.IncidentID,
			RiskScore:     inc.Confidence,
			QuarantinedAt: nowMillis,
			ExpiresAt:     &expiresAt,
			UpdatedAt:     nowMillis,
		}); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

func reportHeartbeat(ctx context.Context, fn func(context.Context, int, string) error, pct int, stage string) {
	if fn == nil {
		return
	}
	_ = fn(ctx, pct, stage)
}
