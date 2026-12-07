// Package store implements multi-engine ConfigStore persistence (embedded SQLite,
// PostgreSQL with LISTEN/NOTIFY, and dedicated MongoDB control store) along with
// monotonic change-journal watermark synchronization across stateless replicas.
package store

import (
	"context"
	"hash/fnv"
	"slices"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

// ChangeEvent records one durable control-plane mutation ordered by strictly increasing Seq.
type ChangeEvent struct {
	Seq           int64
	Kind          string // "namespace" or "flag"
	TargetKey     string
	TargetVersion int64
	ReloadMode    runtimecfg.ReloadMode
	CreatedAt     int64
}

// Backend abstracts control-plane storage across SQLite, PostgreSQL, and dedicated MongoDB.
type Backend interface {
	Open(ctx context.Context) error
	Close(ctx context.Context) error
	Ping(ctx context.Context) error

	GetNamespace(ctx context.Context, namespace string) (runtimecfg.NamespaceRecord, bool, error)
	SaveNamespace(ctx context.Context, rec runtimecfg.NamespaceRecord, rev runtimecfg.NamespaceRevision, expectedVersion *int64, reloadMode runtimecfg.ReloadMode) (changeSeq int64, err error)
	GetNamespaceRevision(ctx context.Context, namespace string, version int64) (runtimecfg.NamespaceRevision, bool, error)
	ListNamespaceRevisions(ctx context.Context, namespace string, page, pageSize int) ([]runtimecfg.NamespaceRevision, int64, error)

	ListFlags(ctx context.Context, page, pageSize int) ([]runtimecfg.FeatureFlag, int64, error)
	GetFlag(ctx context.Context, key string) (runtimecfg.FeatureFlag, bool, error)
	InsertFlag(ctx context.Context, flag runtimecfg.FeatureFlag, rev runtimecfg.FeatureFlagRevision) (changeSeq int64, err error)
	SaveFlag(ctx context.Context, flag runtimecfg.FeatureFlag, rev runtimecfg.FeatureFlagRevision, expectedVersion *int64) (changeSeq int64, err error)
	DeleteFlag(ctx context.Context, key string, rev runtimecfg.FeatureFlagRevision) (changeSeq int64, err error)

	LatestChangeSeq(ctx context.Context) (int64, error)
	ListChangeEventsSince(ctx context.Context, afterSeq int64, limit int) ([]ChangeEvent, error)
}

// PushWatcher is optionally implemented by cluster-capable backends (PostgreSQL LISTEN/NOTIFY,
// MongoDB ChangeStream) to deliver low-latency wakeup signals to stateless replicas.
type PushWatcher interface {
	WatchPush(ctx context.Context, onWakeup func(seq int64)) error
}

// RolloutBucket computes a deterministic bucket in [0, 99] using FNV-1a 64-bit hashing.
func RolloutBucket(flagKey, identity string) int {
	h := fnv.New64a()
	_, _ = h.Write([]byte(flagKey))
	_, _ = h.Write([]byte{':'})
	_, _ = h.Write([]byte(identity))
	return int(h.Sum64() % 100)
}

// EvaluateFlag deterministically evaluates one feature flag for subject.
func EvaluateFlag(flag runtimecfg.FeatureFlag, subject runtimecfg.FlagSubject) runtimecfg.FlagResult {
	if flag.KillSwitch {
		return runtimecfg.FlagResult{Key: flag.Key, Enabled: false, Reason: "kill_switch", KillSwitched: true}
	}
	if !flag.Enabled {
		return runtimecfg.FlagResult{Key: flag.Key, Enabled: false, Reason: "disabled"}
	}
	if subject.UID > 0 && slices.Contains(flag.DenyUIDs, subject.UID) {
		return runtimecfg.FlagResult{Key: flag.Key, Enabled: false, Reason: "deny_uid"}
	}
	if subject.UID > 0 && slices.Contains(flag.AllowUIDs, subject.UID) {
		return runtimecfg.FlagResult{Key: flag.Key, Enabled: true, Reason: "allow_uid", Variant: flag.Variant}
	}
	if len(flag.AllowRoles) > 0 && len(subject.Roles) > 0 {
		for _, role := range subject.Roles {
			if slices.Contains(flag.AllowRoles, role) {
				return runtimecfg.FlagResult{Key: flag.Key, Enabled: true, Reason: "allow_role", Variant: flag.Variant}
			}
		}
	}
	if flag.RolloutPercent <= 0 {
		return runtimecfg.FlagResult{Key: flag.Key, Enabled: false, Reason: "rollout_zero"}
	}
	if flag.RolloutPercent >= 100 {
		return runtimecfg.FlagResult{Key: flag.Key, Enabled: true, Reason: "rollout_full", Variant: flag.Variant}
	}
	identity := bucketIdentity(subject)
	if identity == "" {
		return runtimecfg.FlagResult{Key: flag.Key, Enabled: false, Reason: "anonymous_excluded"}
	}
	if RolloutBucket(flag.Key, identity) < flag.RolloutPercent {
		return runtimecfg.FlagResult{Key: flag.Key, Enabled: true, Reason: "rollout_hit", Variant: flag.Variant}
	}
	return runtimecfg.FlagResult{Key: flag.Key, Enabled: false, Reason: "rollout_miss"}
}

func bucketIdentity(subject runtimecfg.FlagSubject) string {
	if id := strings.TrimSpace(subject.AccountID); id != "" {
		return "acc:" + id
	}
	if subject.UID > 0 {
		return "uid:" + strconv.FormatInt(subject.UID, 10)
	}
	return ""
}

func normalizeRoles(roles []string) []string {
	if len(roles) == 0 {
		return nil
	}
	out := make([]string, 0, len(roles))
	for _, r := range roles {
		r = strings.TrimSpace(r)
		if r == "" || slices.Contains(out, r) {
			continue
		}
		out = append(out, r)
	}
	slices.Sort(out)
	return out
}

func normalizeUIDs(uids []int64) []int64 {
	if len(uids) == 0 {
		return nil
	}
	out := make([]int64, 0, len(uids))
	for _, id := range uids {
		if id <= 0 || slices.Contains(out, id) {
			continue
		}
		out = append(out, id)
	}
	slices.Sort(out)
	return out
}
