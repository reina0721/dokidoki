// Package gc implements a two-round zero-false-positive orphan media garbage collector.
package gc

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace          = "assets.gc"
	HandlerID          = "assets.orphan-gc"
	ScheduleID         = "assets.orphan-gc-schedule"
	JobKindOrphanGC    = "assets.orphan_gc"
	DefaultCronExpr    = "0 3 * * *"
	ActionDeleted      = "deleted"
	ActionDryRun       = "dry_run_confirmed"
	ActionAlreadyGone  = "already_missing"
)

// Policy controls the two-round orphan GC schedule and safety interlocks.
type Policy struct {
	Enabled           bool
	DryRun            bool
	GraceHours        int
	BatchLimit        int
	MinObjectAgeHours int
}

type policyJSON struct {
	Enabled           bool `json:"enabled"`
	DryRun            bool `json:"dryRun"`
	GraceHours        int  `json:"graceHours"`
	BatchLimit        int  `json:"batchLimit"`
	MinObjectAgeHours int  `json:"minObjectAgeHours"`
}

func loadPolicy(ctx context.Context, reader runtimecfg.Reader) (Policy, error) {
	def := DefaultPolicy()
	raw, _, err := runtimecfg.Load(ctx, reader, Namespace, policyJSON{
		Enabled:           def.Enabled,
		DryRun:            def.DryRun,
		GraceHours:        def.GraceHours,
		BatchLimit:        def.BatchLimit,
		MinObjectAgeHours: def.MinObjectAgeHours,
	})
	if err != nil {
		return Policy{}, err
	}
	return normalizePolicy(Policy{
		Enabled:           raw.Enabled,
		DryRun:            raw.DryRun,
		GraceHours:        raw.GraceHours,
		BatchLimit:        raw.BatchLimit,
		MinObjectAgeHours: raw.MinObjectAgeHours,
	}), nil
}

// DefaultPolicy returns safe-by-default interlocks (enabled=false, dryRun=true).
func DefaultPolicy() Policy {
	return Policy{
		Enabled:           false,
		DryRun:            true,
		GraceHours:        24,
		BatchLimit:        200,
		MinObjectAgeHours: 2,
	}
}

func normalizePolicy(p Policy) Policy {
	if p.GraceHours < 1 {
		p.GraceHours = 24
	}
	if p.BatchLimit < 1 {
		p.BatchLimit = 200
	}
	if p.MinObjectAgeHours < 1 {
		p.MinObjectAgeHours = 2
	}
	return p
}

// SchemaSpec declares the runtimecfg.schemas@1 specification for namespace "assets.gc".
func SchemaSpec() runtimecfg.SchemaSpec {
	minOne := 1.0
	maxGrace := 720.0
	maxBatch := 10000.0
	maxMinAge := 168.0
	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.assets",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "enabled",
				Type:           runtimecfg.TypeBool,
				Default:        false,
				HotReload:      true,
				DescriptionKey: "assets.gc.enabled",
			},
			{
				Key:            "dryRun",
				Type:           runtimecfg.TypeBool,
				Default:        true,
				HotReload:      true,
				DescriptionKey: "assets.gc.dry_run",
			},
			{
				Key:            "graceHours",
				Type:           runtimecfg.TypeInt,
				Default:        24,
				Min:            &minOne,
				Max:            &maxGrace,
				HotReload:      true,
				DescriptionKey: "assets.gc.grace_hours",
			},
			{
				Key:            "batchLimit",
				Type:           runtimecfg.TypeInt,
				Default:        200,
				Min:            &minOne,
				Max:            &maxBatch,
				HotReload:      true,
				DescriptionKey: "assets.gc.batch_limit",
			},
			{
				Key:            "minObjectAgeHours",
				Type:           runtimecfg.TypeInt,
				Default:        2,
				Min:            &minOne,
				Max:            &maxMinAge,
				HotReload:      true,
				DescriptionKey: "assets.gc.min_object_age_hours",
			},
		},
	}
}

// Candidate tracks an object suspected unreferenced during Round 1 shadow inventory.
type Candidate struct {
	ObjectKey   string
	Size        int64
	Round       int
	FirstSeenAt time.Time
	LastSeenAt  time.Time
}

// LedgerEntry is an immutable audit record emitted during Round 2 confirmation/destruction.
type LedgerEntry struct {
	ObjectKey   string
	Size        int64
	Driver      string
	Action      string // "deleted", "dry_run_confirmed", or "already_missing"
	Round       int
	FirstSeenAt time.Time
	RecordedAt  time.Time
}

// Repository abstracts persistence for orphan GC candidate tracking, ledger writes, and active uploads.
type Repository interface {
	ActiveReservationFingerprints(ctx context.Context, now time.Time) ([]string, error)
	ActiveMultipartFingerprints(ctx context.Context, now time.Time) ([]string, error)
	UpsertOrphanCandidate(ctx context.Context, cand Candidate) error
	DeleteOrphanCandidate(ctx context.Context, objectKey string) error
	MarkOrphanCandidateRound(ctx context.Context, objectKey string, round int, seenAt time.Time) error
	ListAllOrphanCandidates(ctx context.Context, limit int) ([]Candidate, error)
	ListMaturedOrphanCandidates(ctx context.Context, cutoff time.Time, limit int) ([]Candidate, error)
	AppendOrphanGCLedger(ctx context.Context, entry LedgerEntry) error
}

// RunSummary captures counters from one two-round GC pass.
type RunSummary struct {
	SkippedDisabled  bool
	ScannedObjects   int
	MarkedCandidates int
	Rescued          int
	DryRunConfirmed  int
	Deleted          int
	AlreadyMissing   int
}

// Sweeper executes the two-round zero-false-positive orphan media GC algorithm.
type Sweeper struct {
	Repo       Repository
	Objects    objectstore.Store
	Sources    []media.Source
	RuntimeCfg runtimecfg.Reader
	Clock      clock.Source
	Logger     *slog.Logger
}

// HandlerSpec builds the heavy background job handler contributed to jobs.heavy-handlers@1.
func (s Sweeper) HandlerSpec() jobs.HandlerSpec {
	return jobs.HandlerSpec{
		ID:    HandlerID,
		Queue: jobs.QueueHeavy,
		Kind:  JobKindOrphanGC,
		Lease: 30 * time.Minute,
		Handle: func(ctx context.Context, job jobs.JobContext) error {
			_, err := s.Run(ctx, job.Heartbeat)
			return err
		},
	}
}

// ScheduleSpec builds the daily heavy job schedule contributed to jobs.heavy-schedules@1.
func ScheduleSpec() jobs.ScheduleSpec {
	return jobs.ScheduleSpec{
		ID:       ScheduleID,
		Queue:    jobs.QueueHeavy,
		Kind:     JobKindOrphanGC,
		CronExpr: DefaultCronExpr,
	}
}

// Run executes Round 1 (Shadow Inventory) followed by Round 2 (Confirmed Destruction / Dry-Run).
// Any reference-scan failure fails closed before mutating candidates or deleting objects.
func (s Sweeper) Run(ctx context.Context, heartbeat func(context.Context, int, string) error) (RunSummary, error) {
	if s.Repo == nil || s.Objects == nil {
		return RunSummary{}, objectstore.ErrUnavailable
	}
	policy, err := loadPolicy(ctx, s.RuntimeCfg)
	if err != nil {
		return RunSummary{}, err
	}
	if !policy.Enabled && !policy.DryRun {
		return RunSummary{SkippedDisabled: true}, nil
	}

	now := clock.Now(s.Clock).UTC()
	reportHeartbeat(ctx, heartbeat, 5, "round1_collect_references")

	// Round 1: collect complete live reference set; fail closed on ANY scan error.
	live, err := s.collectLiveFingerprints(ctx, now)
	if err != nil {
		return RunSummary{}, err
	}

	var summary RunSummary

	// Rescue any previously suspected candidates that are now referenced.
	existing, err := s.Repo.ListAllOrphanCandidates(ctx, policy.BatchLimit*4)
	if err != nil {
		return summary, err
	}
	for _, cand := range existing {
		if err := ctx.Err(); err != nil {
			return summary, err
		}
		if IsProtectedObjectKey(cand.ObjectKey) || isObjectReferenced(live, cand.ObjectKey) {
			if err := s.Repo.DeleteOrphanCandidate(ctx, cand.ObjectKey); err != nil {
				return summary, err
			}
			summary.Rescued++
		}
	}

	reportHeartbeat(ctx, heartbeat, 25, "round1_shadow_inventory")

	// Round 1 (Shadow Inventory): scan objects older than minObjectAgeHours; NEVER delete here.
	minAge := time.Duration(policy.MinObjectAgeHours) * time.Hour
	maxScanObjects := max(policy.BatchLimit*20, 4000)
	var continuation string
	for summary.MarkedCandidates < policy.BatchLimit && summary.ScannedObjects < maxScanObjects {
		if err := ctx.Err(); err != nil {
			return summary, err
		}
		pageSize := min(policy.BatchLimit, 200)
		listOut, err := s.Objects.ListPrefix(ctx, "", pageSize, continuation)
		if err != nil {
			return summary, err
		}
		for _, obj := range listOut.Objects {
			summary.ScannedObjects++
			if obj.Key == "" || IsProtectedObjectKey(obj.Key) {
				continue
			}
			if isObjectReferenced(live, obj.Key) {
				if err := s.Repo.DeleteOrphanCandidate(ctx, obj.Key); err != nil {
					return summary, err
				}
				continue
			}
			effectiveMinAge := minAge
			if isDerivedMediaObjectKey(obj.Key) && effectiveMinAge < derivedMediaSafetyMinAge {
				effectiveMinAge = derivedMediaSafetyMinAge
			}
			if !obj.LastModified.IsZero() && now.Sub(obj.LastModified.UTC()) < effectiveMinAge {
				continue
			}
			if err := s.Repo.UpsertOrphanCandidate(ctx, Candidate{
				ObjectKey:   obj.Key,
				Size:        obj.Size,
				Round:       1,
				FirstSeenAt: now,
				LastSeenAt:  now,
			}); err != nil {
				return summary, err
			}
			summary.MarkedCandidates++
			if summary.MarkedCandidates >= policy.BatchLimit {
				break
			}
		}
		if !listOut.Truncated || listOut.NextContinuationToken == "" {
			break
		}
		continuation = listOut.NextContinuationToken
	}

	reportHeartbeat(ctx, heartbeat, 60, "round2_reverify")

	// Round 2 (Confirmed Destruction): only candidates matured past graceHours.
	cutoff := now.Add(-time.Duration(policy.GraceHours) * time.Hour)
	matured, err := s.Repo.ListMaturedOrphanCandidates(ctx, cutoff, policy.BatchLimit)
	if err != nil {
		return summary, err
	}
	if len(matured) == 0 {
		reportHeartbeat(ctx, heartbeat, 100, "completed")
		return summary, nil
	}

	// Mandatory fresh re-verification pass against ALL sources + reservations + multipart uploads!
	freshLive, err := s.collectLiveFingerprints(ctx, now)
	if err != nil {
		return summary, err
	}

	reportHeartbeat(ctx, heartbeat, 80, "round2_execute")

	driver := s.Objects.DriverName()
	for _, cand := range matured {
		if err := ctx.Err(); err != nil {
			return summary, err
		}
		if IsProtectedObjectKey(cand.ObjectKey) || isObjectReferenced(freshLive, cand.ObjectKey) {
			if err := s.Repo.DeleteOrphanCandidate(ctx, cand.ObjectKey); err != nil {
				return summary, err
			}
			summary.Rescued++
			continue
		}

		// Verify object still exists before recording dry-run or deleting.
		info, headErr := s.Objects.HeadObject(ctx, cand.ObjectKey)
		if errors.Is(headErr, objectstore.ErrNotFound) {
			if err := s.Repo.DeleteOrphanCandidate(ctx, cand.ObjectKey); err != nil {
				return summary, err
			}
			if err := s.Repo.AppendOrphanGCLedger(ctx, LedgerEntry{
				ObjectKey:   cand.ObjectKey,
				Size:        cand.Size,
				Driver:      driver,
				Action:      ActionAlreadyGone,
				Round:       2,
				FirstSeenAt: cand.FirstSeenAt,
				RecordedAt:  now,
			}); err != nil {
				return summary, err
			}
			summary.AlreadyMissing++
			continue
		}
		if headErr != nil {
			return summary, headErr
		}
		size := cand.Size
		if info.Size > 0 {
			size = info.Size
		}

		if policy.Enabled && !policy.DryRun {
			if err := s.Objects.DeleteObject(ctx, cand.ObjectKey); err != nil && !errors.Is(err, objectstore.ErrNotFound) {
				return summary, err
			}
			if err := s.Repo.DeleteOrphanCandidate(ctx, cand.ObjectKey); err != nil {
				return summary, err
			}
			if err := s.Repo.AppendOrphanGCLedger(ctx, LedgerEntry{
				ObjectKey:   cand.ObjectKey,
				Size:        size,
				Driver:      driver,
				Action:      ActionDeleted,
				Round:       2,
				FirstSeenAt: cand.FirstSeenAt,
				RecordedAt:  now,
			}); err != nil {
				return summary, err
			}
			summary.Deleted++
		} else {
			if err := s.Repo.MarkOrphanCandidateRound(ctx, cand.ObjectKey, 2, now); err != nil {
				return summary, err
			}
			if err := s.Repo.AppendOrphanGCLedger(ctx, LedgerEntry{
				ObjectKey:   cand.ObjectKey,
				Size:        size,
				Driver:      driver,
				Action:      ActionDryRun,
				Round:       2,
				FirstSeenAt: cand.FirstSeenAt,
				RecordedAt:  now,
			}); err != nil {
				return summary, err
			}
			summary.DryRunConfirmed++
		}
	}

	if s.Logger != nil {
		s.Logger.InfoContext(ctx, "assets orphan gc pass completed",
			slog.Int("scanned", summary.ScannedObjects),
			slog.Int("marked", summary.MarkedCandidates),
			slog.Int("rescued", summary.Rescued),
			slog.Int("dryRunConfirmed", summary.DryRunConfirmed),
			slog.Int("deleted", summary.Deleted),
		)
	}
	reportHeartbeat(ctx, heartbeat, 100, "completed")
	return summary, nil
}

func (s Sweeper) collectLiveFingerprints(ctx context.Context, now time.Time) (map[string]struct{}, error) {
	live := make(map[string]struct{}, 256)

	ordered := slices.Clone(s.Sources)
	slices.SortFunc(ordered, func(a, b media.Source) int { return strings.Compare(a.ID, b.ID) })
	for _, src := range ordered {
		if src.Reader == nil {
			continue
		}
		var scanned uint64
		var scanErr error
		err := src.Reader.AssetUses(ctx, media.MaxPage, func(page media.Page) error {
			if scanErr != nil {
				return scanErr
			}
			if err := ctx.Err(); err != nil {
				scanErr = err
				return err
			}
			if len(page.Uses) == 0 || len(page.Uses) > media.MaxPage || page.Offset != scanned {
				scanErr = errors.New("asset use source repeated or skipped a page")
				return scanErr
			}
			for _, u := range page.Uses {
				if u.Fingerprint != "" {
					live[u.Fingerprint] = struct{}{}
				}
			}
			scanned += uint64(len(page.Uses))
			return nil
		})
		if err != nil {
			return nil, err
		}
		if scanErr != nil {
			return nil, scanErr
		}
	}

	resFPs, err := s.Repo.ActiveReservationFingerprints(ctx, now)
	if err != nil {
		return nil, err
	}
	for _, fp := range resFPs {
		if fp != "" {
			live[fp] = struct{}{}
		}
	}

	mpFPs, err := s.Repo.ActiveMultipartFingerprints(ctx, now)
	if err != nil {
		return nil, err
	}
	for _, fp := range mpFPs {
		if fp != "" {
			live[fp] = struct{}{}
		}
	}

	return live, nil
}

const derivedMediaSafetyMinAge = 24 * time.Hour

var protectedObjectPrefixes = []string{
	"backups/",
	"audit-archives/",
	"data-exports/",
}

var derivedMediaPrefixes = []string{
	"renditions/",
	"sprites/",
	"covers/",
}

// IsProtectedObjectKey reports whether objectKey belongs to a non-asset system archive prefix
// (panoramic backups, cold audit archives, user data exports, or internal dot/underscore metadata)
// that must never be marked or deleted by orphan_gc.
func IsProtectedObjectKey(objectKey string) bool {
	cleaned := strings.TrimLeft(strings.TrimSpace(objectKey), "/")
	if cleaned == "" {
		return true
	}
	if strings.HasPrefix(cleaned, ".") || strings.HasPrefix(cleaned, "_") {
		return true
	}
	for _, p := range protectedObjectPrefixes {
		if strings.HasPrefix(cleaned, p) {
			return true
		}
	}
	return false
}

func isDerivedMediaObjectKey(objectKey string) bool {
	cleaned := strings.TrimLeft(strings.TrimSpace(objectKey), "/")
	for _, p := range derivedMediaPrefixes {
		if strings.HasPrefix(cleaned, p) {
			return true
		}
	}
	return false
}

// isObjectReferenced checks direct object key fingerprint, ancestor directory prefix fingerprints
// (such as "renditions/<videoUuid>/"), and derivative parent protection for image variants stored
// under "variants/<parentKey>/<preset>.<format>".
func isObjectReferenced(live map[string]struct{}, objectKey string) bool {
	if _, ok := live[media.Fingerprint(objectKey)]; ok {
		return true
	}
	for idx := 0; idx < len(objectKey); idx++ {
		if objectKey[idx] == '/' {
			if _, prefixLive := live[media.Fingerprint(objectKey[:idx+1])]; prefixLive {
				return true
			}
		}
	}
	if rest, ok := strings.CutPrefix(objectKey, "variants/"); ok {
		if idx := strings.LastIndexByte(rest, '/'); idx > 0 {
			parentKey := rest[:idx]
			if _, parentLive := live[media.Fingerprint(parentKey)]; parentLive {
				return true
			}
		}
	}
	return false
}

func reportHeartbeat(ctx context.Context, fn func(context.Context, int, string) error, pct int, stage string) {
	if fn == nil {
		return
	}
	// Job progress heartbeats are advisory; lease expiry is handled by the worker loop.
	_ = fn(ctx, pct, stage)
}
