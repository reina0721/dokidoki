package topology

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

const (
	defaultBackupSchedulerTick = 15 * time.Second
	clusterBackupFenceTTL      = 30 * time.Minute
)

var errSkipCASMutation = errors.New("skip migrations namespace mutation")

// CronSchedule evaluates standard 5-field UTC cron expressions and @hourly/@daily/@weekly/@monthly/@yearly/@every macros.
type CronSchedule struct {
	every    time.Duration
	minute   uint64 // bits 0..59
	hour     uint64 // bits 0..23
	dom      uint64 // bits 1..31
	month    uint64 // bits 1..12
	dow      uint64 // bits 0..6 (0 = Sunday)
	domWild  bool
	dowWild  bool
	raw      string
}

func cronMonthAlias(token string) (int, bool) {
	switch token {
	case "jan":
		return 1, true
	case "feb":
		return 2, true
	case "mar":
		return 3, true
	case "apr":
		return 4, true
	case "may":
		return 5, true
	case "jun":
		return 6, true
	case "jul":
		return 7, true
	case "aug":
		return 8, true
	case "sep":
		return 9, true
	case "oct":
		return 10, true
	case "nov":
		return 11, true
	case "dec":
		return 12, true
	default:
		return 0, false
	}
}

func cronDowAlias(token string) (int, bool) {
	switch token {
	case "sun":
		return 0, true
	case "mon":
		return 1, true
	case "tue":
		return 2, true
	case "wed":
		return 3, true
	case "thu":
		return 4, true
	case "fri":
		return 5, true
	case "sat":
		return 6, true
	default:
		return 0, false
	}
}

// ParseCronSchedule parses a 5-field UTC cron expression (e.g. "0 3 * * *") or a standard macro (@hourly, @daily, @weekly, @monthly, @yearly, @every <dur>).
func ParseCronSchedule(expr string) (CronSchedule, error) {
	trimmed := strings.TrimSpace(expr)
	if trimmed == "" {
		return CronSchedule{}, errors.New("empty cron schedule")
	}
	lower := strings.ToLower(trimmed)
	if after, ok := strings.CutPrefix(lower, "@every "); ok {
		d, err := time.ParseDuration(strings.TrimSpace(after))
		if err != nil || d < time.Minute {
			return CronSchedule{}, fmt.Errorf("invalid @every duration %q (minimum 1m)", trimmed)
		}
		return CronSchedule{every: d, raw: trimmed}, nil
	}
	switch lower {
	case "@yearly", "@annually":
		lower = "0 0 1 1 *"
	case "@monthly":
		lower = "0 0 1 * *"
	case "@weekly":
		lower = "0 0 * * 0"
	case "@daily", "@midnight":
		lower = "0 0 * * *"
	case "@hourly":
		lower = "0 * * * *"
	}

	fields := strings.Fields(lower)
	if len(fields) != 5 {
		return CronSchedule{}, fmt.Errorf("expected 5 cron fields, got %d in %q", len(fields), trimmed)
	}
	minMask, _, err := parseCronField(fields[0], 0, 59, nil, false)
	if err != nil {
		return CronSchedule{}, fmt.Errorf("minute field %q: %w", fields[0], err)
	}
	hourMask, _, err := parseCronField(fields[1], 0, 23, nil, false)
	if err != nil {
		return CronSchedule{}, fmt.Errorf("hour field %q: %w", fields[1], err)
	}
	domMask, domWild, err := parseCronField(fields[2], 1, 31, nil, false)
	if err != nil {
		return CronSchedule{}, fmt.Errorf("day-of-month field %q: %w", fields[2], err)
	}
	monMask, _, err := parseCronField(fields[3], 1, 12, cronMonthAlias, false)
	if err != nil {
		return CronSchedule{}, fmt.Errorf("month field %q: %w", fields[3], err)
	}
	dowMask, dowWild, err := parseCronField(fields[4], 0, 7, cronDowAlias, true)
	if err != nil {
		return CronSchedule{}, fmt.Errorf("day-of-week field %q: %w", fields[4], err)
	}
	return CronSchedule{
		minute:  minMask,
		hour:    hourMask,
		dom:     domMask,
		month:   monMask,
		dow:     dowMask,
		domWild: domWild,
		dowWild: dowWild,
		raw:     trimmed,
	}, nil
}

func parseCronField(field string, minVal, maxVal int, aliases func(string) (int, bool), mapSevenToZero bool) (uint64, bool, error) {
	if field == "*" {
		var mask uint64
		limit := maxVal
		if mapSevenToZero {
			limit = 6
		}
		for v := minVal; v <= limit; v++ {
			mask |= uint64(1) << uint(v)
		}
		return mask, true, nil
	}
	var mask uint64
	for part := range strings.SplitSeq(field, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return 0, false, errors.New("empty list item")
		}
		step := 1
		rangePart := part
		if base, stepStr, hasStep := strings.Cut(part, "/"); hasStep {
			s, err := strconv.Atoi(stepStr)
			if err != nil || s <= 0 {
				return 0, false, fmt.Errorf("invalid step %q", stepStr)
			}
			step = s
			rangePart = base
		}
		var start, end int
		if rangePart == "*" {
			start = minVal
			end = maxVal
			if mapSevenToZero {
				end = 6
			}
		} else if loStr, hiStr, isRange := strings.Cut(rangePart, "-"); isRange {
			lo, err := parseCronAtom(loStr, minVal, maxVal, aliases)
			if err != nil {
				return 0, false, err
			}
			hi, err := parseCronAtom(hiStr, minVal, maxVal, aliases)
			if err != nil {
				return 0, false, err
			}
			if lo > hi {
				return 0, false, fmt.Errorf("range %d-%d out of order", lo, hi)
			}
			start, end = lo, hi
		} else {
			val, err := parseCronAtom(rangePart, minVal, maxVal, aliases)
			if err != nil {
				return 0, false, err
			}
			start = val
			if strings.Contains(part, "/") {
				end = maxVal
				if mapSevenToZero && end == 7 {
					end = 6
				}
			} else {
				end = val
			}
		}
		for v := start; v <= end; v += step {
			bit := v
			if mapSevenToZero && bit == 7 {
				bit = 0
			}
			mask |= uint64(1) << uint(bit)
		}
	}
	if mask == 0 {
		return 0, false, errors.New("field matched zero values")
	}
	return mask, false, nil
}

func parseCronAtom(token string, minVal, maxVal int, aliases func(string) (int, bool)) (int, error) {
	if aliases != nil {
		if v, ok := aliases(token); ok {
			return v, nil
		}
	}
	v, err := strconv.Atoi(token)
	if err != nil {
		return 0, fmt.Errorf("invalid value %q", token)
	}
	if v < minVal || v > maxVal {
		return 0, fmt.Errorf("value %d outside [%d, %d]", v, minVal, maxVal)
	}
	return v, nil
}

// Matches reports whether now (evaluated in UTC) satisfies s and returns the quantized UTC epoch minute slot key.
func (s CronSchedule) Matches(now time.Time) (bool, int64) {
	u := now.UTC()
	if s.every > 0 {
		sec := int64(s.every / time.Second)
		if sec < 60 {
			sec = 60
		}
		quantizedSec := (u.Unix() / sec) * sec
		return true, quantizedSec / 60
	}
	if (s.minute & (uint64(1) << uint(u.Minute()))) == 0 {
		return false, 0
	}
	if (s.hour & (uint64(1) << uint(u.Hour()))) == 0 {
		return false, 0
	}
	if (s.month & (uint64(1) << uint(int(u.Month())))) == 0 {
		return false, 0
	}
	domMatch := (s.dom & (uint64(1) << uint(u.Day()))) != 0
	dowMatch := (s.dow & (uint64(1) << uint(int(u.Weekday())))) != 0
	var dayMatch bool
	if !s.domWild && !s.dowWild {
		dayMatch = domMatch || dowMatch
	} else {
		dayMatch = domMatch && dowMatch
	}
	if !dayMatch {
		return false, 0
	}
	return true, u.Unix() / 60
}

func defaultMigrationsValues() map[string]any {
	return map[string]any{
		"activeFenceId":        "",
		"fenceScope":           "",
		"fenceExpiresAt":       int64(0),
		"freezeToken":          "",
		"freezeScopeKind":      "",
		"freezeTarget":         "",
		"freezeSourceStoreId":  "",
		"freezeSharedOwners":   []string{},
		"freezeExpiresAt":      int64(0),
		"backupFenceId":        "",
		"backupFenceExpiresAt": int64(0),
		"backupLastSlotMinute": int64(0),
	}
}

func asInt64(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	default:
		return 0
	}
}

func asStringSlice(v any) []string {
	switch raw := v.(type) {
	case []string:
		out := make([]string, 0, len(raw))
		for _, s := range raw {
			if t := strings.TrimSpace(s); t != "" {
				out = append(out, t)
			}
		}
		return out
	case []any:
		out := make([]string, 0, len(raw))
		for _, item := range raw {
			if s, ok := item.(string); ok {
				if t := strings.TrimSpace(s); t != "" {
					out = append(out, t)
				}
			}
		}
		return out
	default:
		return nil
	}
}

// updateMigrationsNamespaceCAS performs an optimistic-concurrency read-modify-write over NamespaceMigrations,
// preserving unrelated coordination keys (migration lease, cross-process write freeze, and scheduled backup fence).
func (m *Manager) updateMigrationsNamespaceCAS(
	ctx context.Context,
	actor, note string,
	mutate func(vals map[string]any) error,
) error {
	for attempt := 0; attempt < 8; attempt++ {
		rec, found, err := m.admin.GetNamespace(ctx, NamespaceMigrations)
		if err != nil {
			return err
		}
		vals := defaultMigrationsValues()
		var expectedVer int64
		if found {
			expectedVer = rec.Version
			maps.Copy(vals, runtimecfg.CloneValues(rec.Values))
		}
		if err := mutate(vals); err != nil {
			if errors.Is(err, errSkipCASMutation) {
				return nil
			}
			return err
		}
		_, err = m.admin.PutNamespace(ctx, NamespaceMigrations, vals, runtimecfg.PutNamespaceOptions{
			ExpectedVersion: &expectedVer,
			ActorAccountID:  strings.TrimSpace(actor),
			ChangeNote:      note,
		})
		if err == nil {
			return nil
		}
		if errors.Is(err, runtimecfg.ErrVersionConflict) {
			continue
		}
		return err
	}
	return runtimecfg.ErrVersionConflict
}

// EvalBackupTick evaluates BackupPolicy against the current UTC clock, claims the cluster CAS fence in
// controlconfig so at most one replica executes each scheduled slot, creates an auto_scheduled backup,
// and prunes older auto_scheduled snapshots beyond RetainCount.
func (m *Manager) EvalBackupTick(ctx context.Context) (bool, storageport.BackupRecord, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return false, storageport.BackupRecord{}, err
	}
	pol, err := m.GetBackupPolicy(ctx)
	if err != nil || !pol.Enabled {
		return false, storageport.BackupRecord{}, err
	}
	sched, err := ParseCronSchedule(pol.CronSchedule)
	if err != nil {
		return false, storageport.BackupRecord{}, err
	}
	nowUTC := clock.Now(m.clock).UTC()
	matched, slotMinute := sched.Matches(nowUTC)
	if !matched {
		return false, storageport.BackupRecord{}, nil
	}

	nowMs := nowUTC.UnixMilli()
	fenceID := m.nextGovernanceID("bkpfence")
	claimed := false
	err = m.updateMigrationsNamespaceCAS(ctx, "system.storage.scheduler", fmt.Sprintf("claim scheduled backup slot %d", slotMinute), func(vals map[string]any) error {
		activeMigFence, _ := vals["activeFenceId"].(string)
		if strings.TrimSpace(activeMigFence) != "" && asInt64(vals["fenceExpiresAt"]) > nowMs {
			return errSkipCASMutation
		}
		activeFreeze, _ := vals["freezeToken"].(string)
		if strings.TrimSpace(activeFreeze) != "" && asInt64(vals["freezeExpiresAt"]) > nowMs {
			return errSkipCASMutation
		}
		activeBkpFence, _ := vals["backupFenceId"].(string)
		if strings.TrimSpace(activeBkpFence) != "" && asInt64(vals["backupFenceExpiresAt"]) > nowMs {
			return errSkipCASMutation
		}
		if asInt64(vals["backupLastSlotMinute"]) >= slotMinute {
			return errSkipCASMutation
		}
		vals["backupFenceId"] = fenceID
		vals["backupFenceExpiresAt"] = nowMs + clusterBackupFenceTTL.Milliseconds()
		vals["backupLastSlotMinute"] = slotMinute
		claimed = true
		return nil
	})
	if err != nil || !claimed {
		return false, storageport.BackupRecord{}, err
	}

	defer func() {
		relCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		// Best-effort backup fence release; TTL expiry auto-reclaims the fence if control store is unreachable.
		_ = m.updateMigrationsNamespaceCAS(relCtx, "system.storage.scheduler", "release scheduled backup fence "+fenceID, func(vals map[string]any) error {
			curFence, _ := vals["backupFenceId"].(string)
			if curFence != fenceID {
				return errSkipCASMutation
			}
			vals["backupFenceId"] = ""
			vals["backupFenceExpiresAt"] = int64(0)
			return nil
		})
	}()

	rec, bkpErr := m.CreateBackup(ctx, storageport.BackupRequest{
		Label:             "auto-scheduled",
		IncludeBlobs:      pol.IncludeBlobs,
		VerifyRestore:     pol.VerifyAfterBackup,
		TargetBlobStoreID: pol.TargetBlobStoreID,
		Trigger:           "auto_scheduled",
	}, "system.storage.scheduler")
	if bkpErr != nil {
		return false, rec, bkpErr
	}
	if pol.RetainCount > 0 {
		m.pruneScheduledBackups(ctx, pol.RetainCount)
	}
	return true, rec, nil
}

func (m *Manager) pruneScheduledBackups(ctx context.Context, retain int) {
	if retain <= 0 {
		return
	}
	m.backupGCMu.Lock()
	defer m.backupGCMu.Unlock()

	items, err := m.ListBackups(ctx, 0)
	if err != nil {
		return
	}
	scheduledSeen := 0
	for _, item := range items {
		if item.Trigger != "auto_scheduled" && item.Trigger != "scheduled" {
			continue
		}
		scheduledSeen++
		if scheduledSeen <= retain || item.ID == "" {
			continue
		}
		// Best-effort retention cleanup of expired scheduled snapshot directory and remote manifest mirror.
		_ = os.RemoveAll(filepath.Join(m.backupsRootDir(), filepath.Base(item.ID)))
		if m.objects != nil {
			// Best-effort remote manifest mirror cleanup when pruning scheduled backups.
			_ = m.objects.DeleteObject(ctx, "backups/"+filepath.Base(item.ID)+"/backup-manifest.json")
		}
	}
	m.gcUnreferencedCASBlobsLocked()
}

// RunBackupScheduler supervises periodic scheduled backup evaluations until ctx is canceled.
func (m *Manager) RunBackupScheduler(ctx context.Context) error {
	interval := m.schedulerInterval
	if interval <= 0 {
		interval = defaultBackupSchedulerTick
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if _, _, err := m.EvalBackupTick(ctx); err != nil && !errors.Is(err, context.Canceled) && m.logger != nil {
				m.logger.Warn("scheduled panoramic backup tick failed", "error", err)
			}
		}
	}
}
