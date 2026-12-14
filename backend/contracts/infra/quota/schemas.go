package quota

import (
	"maps"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

func f64(v float64) *float64 { return &v }

// CachePolicySchemaSpec declares the runtimecfg.schemas@1 specification for "system.cache.policy".
func CachePolicySchemaSpec() runtimecfg.SchemaSpec {
	def := DefaultCachePolicy()
	return runtimecfg.SchemaSpec{
		Namespace: NamespaceCachePolicy,
		Owner:     "system.hotcache",
		Fields: []runtimecfg.FieldSpec{
			{Key: "enabled", Type: runtimecfg.TypeBool, Default: def.Enabled, HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "cache", DescriptionKey: "system.cache.policy.enabled"},
			{Key: "maxTotalBytes", Type: runtimecfg.TypeInt, Default: def.MaxTotalBytes, Min: f64(float64(16 * MiB)), Max: f64(float64(64 * GiB)), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "cache", DescriptionKey: "system.cache.policy.maxTotalBytes"},
			{Key: "defaultLoadTimeoutMs", Type: runtimecfg.TypeInt, Default: def.DefaultLoadTimeoutMs, Min: f64(100), Max: f64(60000), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "cache", DescriptionKey: "system.cache.policy.defaultLoadTimeoutMs"},
			{Key: "l2CircuitFailures", Type: runtimecfg.TypeInt, Default: def.L2CircuitFailures, Min: f64(1), Max: f64(100), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "cache", DescriptionKey: "system.cache.policy.l2CircuitFailures"},
			{Key: "l2CircuitOpenSeconds", Type: runtimecfg.TypeInt, Default: def.L2CircuitOpenSeconds, Min: f64(1), Max: f64(300), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "cache", DescriptionKey: "system.cache.policy.l2CircuitOpenSeconds"},
			{Key: "l2AsyncQueueSize", Type: runtimecfg.TypeInt, Default: def.L2AsyncQueueSize, Min: f64(64), Max: f64(65536), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "cache", DescriptionKey: "system.cache.policy.l2AsyncQueueSize"},
			{Key: "namespaces", Type: runtimecfg.TypeJSON, Default: def.Namespaces, HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "cache", DescriptionKey: "system.cache.policy.namespaces"},
		},
	}
}

// UploadPolicySchemaSpec declares the runtimecfg.schemas@1 specification for "platform.upload.policy".
func UploadPolicySchemaSpec() runtimecfg.SchemaSpec {
	def := DefaultUploadPolicy()
	return runtimecfg.SchemaSpec{
		Namespace: NamespaceUploadPolicy,
		Owner:     "platform.webpolicy",
		Fields: []runtimecfg.FieldSpec{
			{Key: "uploadTransportMode", Type: runtimecfg.TypeString, Default: def.UploadTransportMode, Enum: []string{"auto", "proxy", "direct"}, HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "upload", DescriptionKey: "platform.upload.policy.uploadTransportMode"},
			{Key: "defaultJsonMaxBytes", Type: runtimecfg.TypeInt, Default: def.DefaultJSONMaxBytes, Min: f64(65536), Max: f64(float64(64 * MiB)), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "http", DescriptionKey: "platform.upload.policy.defaultJsonMaxBytes"},
			{Key: "richJsonMaxBytes", Type: runtimecfg.TypeInt, Default: def.RichJSONMaxBytes, Min: f64(float64(1 * MiB)), Max: f64(float64(128 * MiB)), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "http", DescriptionKey: "platform.upload.policy.richJsonMaxBytes"},
			{Key: "streamIdleTimeoutSeconds", Type: runtimecfg.TypeInt, Default: int64(def.StreamIdleTimeoutSeconds), Min: f64(10), Max: f64(3600), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "upload", DescriptionKey: "platform.upload.policy.streamIdleTimeoutSeconds"},
			{Key: "directSignTtlSeconds", Type: runtimecfg.TypeInt, Default: int64(def.DirectSignTTLSeconds), Min: f64(60), Max: f64(7200), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "upload", DescriptionKey: "platform.upload.policy.directSignTtlSeconds"},
			{Key: "multipartSessionHours", Type: runtimecfg.TypeInt, Default: int64(def.MultipartSessionHours), Min: f64(1), Max: f64(72), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "upload", DescriptionKey: "platform.upload.policy.multipartSessionHours"},
			{Key: "partSignTtlMinutes", Type: runtimecfg.TypeInt, Default: int64(def.PartSignTTLMinutes), Min: f64(5), Max: f64(240), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "upload", DescriptionKey: "platform.upload.policy.partSignTtlMinutes"},
			{Key: "maxBatchSignParts", Type: runtimecfg.TypeInt, Default: int64(def.MaxBatchSignParts), Min: f64(1), Max: f64(500), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "upload", DescriptionKey: "platform.upload.policy.maxBatchSignParts"},
			{Key: "defaultPartSizeBytes", Type: runtimecfg.TypeInt, Default: def.DefaultPartSizeBytes, Min: f64(float64(5 * MiB)), Max: f64(float64(512 * MiB)), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "upload", DescriptionKey: "platform.upload.policy.defaultPartSizeBytes"},
			{Key: "backgroundBandwidthBps", Type: runtimecfg.TypeInt, Default: def.BackgroundBandwidthBps, Min: f64(0), Max: f64(float64(10 * GiB)), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "qos", DescriptionKey: "platform.upload.policy.backgroundBandwidthBps"},
			{Key: "peakBandwidthBps", Type: runtimecfg.TypeInt, Default: def.PeakBandwidthBps, Min: f64(0), Max: f64(float64(10 * GiB)), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "qos", DescriptionKey: "platform.upload.policy.peakBandwidthBps"},
			{Key: "peakStartHourUtc", Type: runtimecfg.TypeInt, Default: int64(def.PeakStartHourUTC), Min: f64(0), Max: f64(23), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "qos", DescriptionKey: "platform.upload.policy.peakStartHourUtc"},
			{Key: "peakEndHourUtc", Type: runtimecfg.TypeInt, Default: int64(def.PeakEndHourUTC), Min: f64(0), Max: f64(23), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "qos", DescriptionKey: "platform.upload.policy.peakEndHourUtc"},
			{Key: "purposes", Type: runtimecfg.TypeJSON, Default: def.Purposes, HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "upload", DescriptionKey: "platform.upload.policy.purposes"},
		},
	}
}

// AsyncPolicySchemaSpec declares the runtimecfg.schemas@1 specification for "system.async.policy".
func AsyncPolicySchemaSpec() runtimecfg.SchemaSpec {
	def := DefaultAsyncPolicy()
	return runtimecfg.SchemaSpec{
		Namespace: NamespaceAsyncPolicy,
		Owner:     "system.eventbus",
		Fields: []runtimecfg.FieldSpec{
			{Key: "jobFinishedRetentionDays", Type: runtimecfg.TypeInt, Default: int64(def.JobFinishedRetentionDays), Min: f64(1), Max: f64(365), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "jobs", DescriptionKey: "system.async.policy.jobFinishedRetentionDays"},
			{Key: "jobMaxAttempts", Type: runtimecfg.TypeInt, Default: int64(def.JobMaxAttempts), Min: f64(1), Max: f64(50), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "jobs", DescriptionKey: "system.async.policy.jobMaxAttempts"},
			{Key: "outboxActivePollMs", Type: runtimecfg.TypeInt, Default: int64(def.OutboxActivePollMs), Min: f64(20), Max: f64(5000), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "outbox", DescriptionKey: "system.async.policy.outboxActivePollMs"},
			{Key: "outboxIdleMaxPollMs", Type: runtimecfg.TypeInt, Default: int64(def.OutboxIdleMaxPollMs), Min: f64(100), Max: f64(120000), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "outbox", DescriptionKey: "system.async.policy.outboxIdleMaxPollMs"},
			{Key: "outboxBatchLimit", Type: runtimecfg.TypeInt, Default: int64(def.OutboxBatchLimit), Min: f64(1), Max: f64(1000), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "outbox", DescriptionKey: "system.async.policy.outboxBatchLimit"},
			{Key: "outboxMaxRetries", Type: runtimecfg.TypeInt, Default: int64(def.OutboxMaxRetries), Min: f64(1), Max: f64(50), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "outbox", DescriptionKey: "system.async.policy.outboxMaxRetries"},
			{Key: "auditHotRetentionDays", Type: runtimecfg.TypeInt, Default: int64(def.AuditHotRetentionDays), Min: f64(7), Max: f64(3650), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "ilm", DescriptionKey: "system.async.policy.auditHotRetentionDays"},
			{Key: "auditColdArchiveEnabled", Type: runtimecfg.TypeBool, Default: def.AuditColdArchiveEnabled, HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "ilm", DescriptionKey: "system.async.policy.auditColdArchiveEnabled"},
			{Key: "blobAutoTierThresholdPct", Type: runtimecfg.TypeInt, Default: int64(def.BlobAutoTierThresholdPct), Min: f64(50), Max: f64(99), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "ilm", DescriptionKey: "system.async.policy.blobAutoTierThresholdPct"},
			{Key: "blobColdAgeDays", Type: runtimecfg.TypeInt, Default: int64(def.BlobColdAgeDays), Min: f64(1), Max: f64(3650), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "ilm", DescriptionKey: "system.async.policy.blobColdAgeDays"},
		},
	}
}

// BindCachePolicy returns an O(1) map-safe live getter and optional change watcher for "system.cache.policy".
func BindCachePolicy(reader runtimecfg.Reader, onChange func(CachePolicy)) (get func() CachePolicy, unsub func()) {
	base := DefaultCachePolicy()
	baseNoMap := base
	baseNoMap.Namespaces = nil
	snap := runtimecfg.NewSnapshot[CachePolicy](reader, NamespaceCachePolicy, baseNoMap)
	resolve := func(cur CachePolicy) CachePolicy {
		merged := DefaultCachePolicy().Namespaces
		if len(cur.Namespaces) > 0 {
			maps.Copy(merged, cur.Namespaces)
		}
		cur.Namespaces = merged
		return cur
	}
	var u func()
	if onChange != nil {
		u = snap.Watch(func(_, next CachePolicy) {
			onChange(resolve(next))
		})
	} else {
		u = func() {}
	}
	return func() CachePolicy { return resolve(snap.Get()) }, u
}

// BindUploadPolicy returns an O(1) map-safe live getter for "platform.upload.policy".
func BindUploadPolicy(reader runtimecfg.Reader) func() UploadPolicy {
	if reader == nil {
		def := DefaultUploadPolicy()
		return func() UploadPolicy {
			cp := def
			cp.Purposes = CloneUploadPurposes(def.Purposes)
			return cp
		}
	}
	base := DefaultUploadPolicy()
	baseNoMap := base
	baseNoMap.Purposes = nil
	snap := runtimecfg.NewSnapshot[UploadPolicy](reader, NamespaceUploadPolicy, baseNoMap)
	return func() UploadPolicy {
		cur := snap.Get()
		merged := DefaultUploadPolicy().Purposes
		for k, v := range cur.Purposes {
			merged[k] = v
		}
		cur.Purposes = merged
		if cur.UploadTransportMode == "" {
			cur.UploadTransportMode = "auto"
		}
		if cur.DefaultJSONMaxBytes <= 0 {
			cur.DefaultJSONMaxBytes = MiB
		}
		if cur.RichJSONMaxBytes <= 0 {
			cur.RichJSONMaxBytes = 8 * MiB
		}
		return cur
	}
}

// BindAsyncPolicy returns an O(1) live getter for "system.async.policy".
func BindAsyncPolicy(reader runtimecfg.Reader) func() AsyncPolicy {
	if reader == nil {
		def := DefaultAsyncPolicy()
		return func() AsyncPolicy { return def }
	}
	snap := runtimecfg.NewSnapshot[AsyncPolicy](reader, NamespaceAsyncPolicy, DefaultAsyncPolicy())
	return func() AsyncPolicy { return snap.Get() }
}
