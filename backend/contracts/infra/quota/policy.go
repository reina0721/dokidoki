// Package quota defines the unified runtime governance contracts for instance-wide
// and per-namespace cache budgets ("system.cache.policy"), purpose-by-tier upload
// and HTTP request body limits ("platform.upload.policy"), and background queue /
// outbox / cold-archive lifecycle parameters ("system.async.policy").
package quota

import (
	"maps"
	"slices"
	"strings"
	"time"
)

const (
	NamespaceCachePolicy  = "system.cache.policy"
	NamespaceUploadPolicy = "platform.upload.policy"
	NamespaceAsyncPolicy  = "system.async.policy"
)

// User quota tiers ordered from least to most privileged.
const (
	TierMember  = "member"
	TierCreator = "creator"
	TierVIP     = "vip"
	TierAdmin   = "admin"
)

const (
	MiB = int64(1 << 20)
	GiB = int64(1 << 30)
)

// CacheNamespaceRule configures hot-reloadable overrides for a single cache namespace.
type CacheNamespaceRule struct {
	Enabled            *bool `json:"enabled,omitempty"`
	MaxEntries         int   `json:"maxEntries,omitempty"`
	MaxBytes           int64 `json:"maxBytes,omitempty"`
	DefaultTTLSeconds  int64 `json:"defaultTtlSeconds,omitempty"`
	NegativeTTLSeconds int64 `json:"negativeTtlSeconds,omitempty"`
	UseRemoteL2        *bool `json:"useRemoteL2,omitempty"`
}

// CachePolicy governs global L1 memory ceilings, L2 circuit-breaker bypass, and per-namespace rules.
type CachePolicy struct {
	Enabled              bool                          `json:"enabled"`
	MaxTotalBytes        int64                         `json:"maxTotalBytes"`
	DefaultLoadTimeoutMs int64                         `json:"defaultLoadTimeoutMs"`
	L2CircuitFailures    int                           `json:"l2CircuitFailures"`
	L2CircuitOpenSeconds int                           `json:"l2CircuitOpenSeconds"`
	L2AsyncQueueSize     int                           `json:"l2AsyncQueueSize"`
	Namespaces           map[string]CacheNamespaceRule `json:"namespaces,omitempty"`
}

// ResolvedCacheRule is the effective cache budget computed for a namespace.
type ResolvedCacheRule struct {
	Enabled      bool
	MaxEntries   int
	MaxBytes     int64
	DefaultTTL   time.Duration
	NegativeTTL  time.Duration
	LoadTimeout  time.Duration
	UseRemoteL2  bool
}

// DefaultCachePolicy returns balanced production defaults for multi-tier caching.
func DefaultCachePolicy() CachePolicy {
	return CachePolicy{
		Enabled:              true,
		MaxTotalBytes:        512 * MiB,
		DefaultLoadTimeoutMs: 5000,
		L2CircuitFailures:    5,
		L2CircuitOpenSeconds: 15,
		L2AsyncQueueSize:     2048,
		Namespaces: map[string]CacheNamespaceRule{
			"accounts-session":  {MaxEntries: 16384, DefaultTTLSeconds: 60},
			"rbac-permissions":  {MaxEntries: 8192, DefaultTTLSeconds: 60},
			"profiles-card":     {MaxEntries: 16384, DefaultTTLSeconds: 60},
			"blocking-policy":   {MaxEntries: 8192, DefaultTTLSeconds: 60},
			"videos-detail":       {MaxEntries: 8192, DefaultTTLSeconds: 30},
			"votes-summary":       {MaxEntries: 16384, DefaultTTLSeconds: 5},
			"videos-view-dedup":   {MaxEntries: 65536, DefaultTTLSeconds: 21600},
			"articles-view-dedup": {MaxEntries: 65536, DefaultTTLSeconds: 21600},
		},
	}
}

// ResolveNamespace computes effective cache bounds from p overlaid on caller defaults.
func (p CachePolicy) ResolveNamespace(name string, baseMaxEntries int, baseMaxBytes int64, baseTTL time.Duration) ResolvedCacheRule {
	loadTimeout := 5 * time.Second
	if p.DefaultLoadTimeoutMs > 0 {
		loadTimeout = time.Duration(p.DefaultLoadTimeoutMs) * time.Millisecond
	}
	res := ResolvedCacheRule{
		Enabled:     p.Enabled,
		MaxEntries:  max(baseMaxEntries, 1),
		MaxBytes:    max(baseMaxBytes, 0),
		DefaultTTL:  baseTTL,
		NegativeTTL: 3 * time.Second,
		LoadTimeout: loadTimeout,
		UseRemoteL2: true,
	}
	if rule, ok := p.Namespaces[strings.TrimSpace(name)]; ok {
		if rule.Enabled != nil {
			res.Enabled = p.Enabled && *rule.Enabled
		}
		if rule.MaxEntries > 0 {
			res.MaxEntries = rule.MaxEntries
		}
		if rule.MaxBytes > 0 {
			res.MaxBytes = rule.MaxBytes
		}
		if rule.DefaultTTLSeconds > 0 {
			res.DefaultTTL = time.Duration(rule.DefaultTTLSeconds) * time.Second
		}
		if rule.NegativeTTLSeconds >= 0 {
			res.NegativeTTL = time.Duration(rule.NegativeTTLSeconds) * time.Second
		}
		if rule.UseRemoteL2 != nil {
			res.UseRemoteL2 = *rule.UseRemoteL2
		}
	}
	if p.MaxTotalBytes > 0 && res.MaxBytes > p.MaxTotalBytes {
		res.MaxBytes = p.MaxTotalBytes
	}
	return res
}

// PurposeUploadRule defines upload size, allowed MIME formats, chunking, and daily quota for one asset purpose.
type PurposeUploadRule struct {
	MaxFileBytes        int64    `json:"maxFileBytes"`
	CreatorMaxFileBytes int64    `json:"creatorMaxFileBytes,omitempty"`
	VIPMaxFileBytes     int64    `json:"vipMaxFileBytes,omitempty"`
	AdminMaxFileBytes   int64    `json:"adminMaxFileBytes,omitempty"`
	AllowedMIMEs        []string `json:"allowedMimes,omitempty"`
	PartSizeBytes       int64    `json:"partSizeBytes,omitempty"`
	DailyQuotaBytes     int64    `json:"dailyQuotaBytes,omitempty"`
}

// EffectivePurposeQuota is the user-tier-resolved upload contract served to both backend validators and frontend uploaders.
type EffectivePurposeQuota struct {
	Purpose         string   `json:"purpose"`
	MaxFileBytes    int64    `json:"maxFileBytes"`
	AllowedMIMEs    []string `json:"allowedMimes"`
	PartSizeBytes   int64    `json:"partSizeBytes"`
	DailyQuotaBytes int64    `json:"dailyQuotaBytes"`
}

// UploadPolicy centralizes all previously hardcoded upload sizes, JSON request body caps,
// multipart batch presigning limits, and background transfer QoS bandwidth limits.
type UploadPolicy struct {
	UploadTransportMode      string                       `json:"uploadTransportMode"`
	DefaultJSONMaxBytes      int64                        `json:"defaultJsonMaxBytes"`
	RichJSONMaxBytes          int64                        `json:"richJsonMaxBytes"`
	StreamIdleTimeoutSeconds  int                          `json:"streamIdleTimeoutSeconds"`
	DirectSignTTLSeconds      int                          `json:"directSignTtlSeconds"`
	MultipartSessionHours     int                          `json:"multipartSessionHours"`
	PartSignTTLMinutes        int                          `json:"partSignTtlMinutes"`
	MaxBatchSignParts         int                          `json:"maxBatchSignParts"`
	DefaultPartSizeBytes      int64                        `json:"defaultPartSizeBytes"`
	BackgroundBandwidthBps    int64                        `json:"backgroundBandwidthBps"`
	PeakBandwidthBps          int64                        `json:"peakBandwidthBps"`
	PeakStartHourUTC          int                          `json:"peakStartHourUtc"`
	PeakEndHourUTC            int                          `json:"peakEndHourUtc"`
	Purposes                  map[string]PurposeUploadRule `json:"purposes"`
}

var (
	stdImages  = []string{"image/jpeg", "image/png", "image/webp", "image/avif", "image/gif"}
	richImages = []string{"image/jpeg", "image/png", "image/webp", "image/avif", "image/gif", "image/tiff"}
	stdVideos  = []string{"video/mp4", "video/webm", "video/quicktime", "video/x-matroska"}
	subMIMEs               = []string{"text/vtt", "application/x-subrip", "text/plain", "application/json"}
	docMIMEs               = []string{"application/pdf", "application/zip", "image/jpeg", "image/png", "image/webp", "video/mp4"}
	articleAttachmentMIMEs = []string{
		"application/pdf",
		"application/zip",
		"application/x-zip-compressed",
		"application/x-7z-compressed",
		"application/gzip",
		"application/x-gzip",
		"application/x-tar",
		"application/epub+zip",
		"application/json",
		"text/csv",
		"text/plain",
		"text/markdown",
	}
)

// DefaultUploadPolicy returns the canonical upload quota matrix covering all 36 asset purposes across tiers.
func DefaultUploadPolicy() UploadPolicy {
	imgRule := func(memberMB, creatorMB, vipMB, adminMB int64) PurposeUploadRule {
		return PurposeUploadRule{
			MaxFileBytes:        memberMB * MiB,
			CreatorMaxFileBytes: creatorMB * MiB,
			VIPMaxFileBytes:     vipMB * MiB,
			AdminMaxFileBytes:   adminMB * MiB,
			AllowedMIMEs:        slices.Clone(stdImages),
			PartSizeBytes:       8 * MiB,
			DailyQuotaBytes:     2 * GiB,
		}
	}
	purposes := map[string]PurposeUploadRule{
		"avatar":             imgRule(10, 15, 20, 50),
		"profile-banner":     imgRule(15, 25, 30, 60),
		"video-cover":        imgRule(15, 25, 30, 60),
		"group-cover":        imgRule(10, 20, 25, 50),
		"favorite-cover":     imgRule(10, 20, 25, 50),
		"circle-icon":        imgRule(10, 15, 20, 50),
		"circle-banner":      imgRule(15, 25, 30, 60),
		"circle-image":       imgRule(20, 35, 50, 100),
		"topic-cover":        imgRule(15, 25, 30, 60),
		"banner-image":       imgRule(20, 30, 40, 100),
		"watermark-image":    imgRule(10, 15, 20, 50),
		"moment-image":       imgRule(20, 40, 50, 100),
		"article-cover":      imgRule(15, 30, 40, 80),
		"article-image":      imgRule(20, 40, 50, 100),
		"article-attachment": {MaxFileBytes: 25 * MiB, CreatorMaxFileBytes: 100 * MiB, VIPMaxFileBytes: 150 * MiB, AdminMaxFileBytes: 250 * MiB, AllowedMIMEs: slices.Clone(articleAttachmentMIMEs), PartSizeBytes: 8 * MiB, DailyQuotaBytes: 5 * GiB},
		"comment-image":      imgRule(15, 25, 30, 60),
		"collection-cover":   imgRule(15, 25, 30, 60),
		"qa-image":           imgRule(20, 35, 50, 100),
		"wiki-image":         imgRule(20, 35, 50, 100),
		"poll-image":         imgRule(15, 25, 30, 60),
		"commerce-cover":     imgRule(20, 40, 50, 100),
		"merch-image":        imgRule(20, 40, 50, 100),
		"promo-creative":     imgRule(25, 50, 60, 120),
		"illustration-image": {MaxFileBytes: 40 * MiB, CreatorMaxFileBytes: 80 * MiB, VIPMaxFileBytes: 100 * MiB, AdminMaxFileBytes: 200 * MiB, AllowedMIMEs: slices.Clone(richImages), PartSizeBytes: 8 * MiB, DailyQuotaBytes: 10 * GiB},
		"manga-page":         {MaxFileBytes: 30 * MiB, CreatorMaxFileBytes: 60 * MiB, VIPMaxFileBytes: 80 * MiB, AdminMaxFileBytes: 150 * MiB, AllowedMIMEs: slices.Clone(richImages), PartSizeBytes: 8 * MiB, DailyQuotaBytes: 10 * GiB},
		"photo-original":     {MaxFileBytes: 50 * MiB, CreatorMaxFileBytes: 100 * MiB, VIPMaxFileBytes: 120 * MiB, AdminMaxFileBytes: 250 * MiB, AllowedMIMEs: slices.Clone(richImages), PartSizeBytes: 10 * MiB, DailyQuotaBytes: 15 * GiB},
		"moment-live-video":  {MaxFileBytes: 25 * MiB, CreatorMaxFileBytes: 60 * MiB, VIPMaxFileBytes: 80 * MiB, AdminMaxFileBytes: 150 * MiB, AllowedMIMEs: slices.Clone(stdVideos), PartSizeBytes: 8 * MiB, DailyQuotaBytes: 5 * GiB},
		"video-stream":       {MaxFileBytes: 2 * GiB, CreatorMaxFileBytes: 16 * GiB, VIPMaxFileBytes: 24 * GiB, AdminMaxFileBytes: 64 * GiB, AllowedMIMEs: slices.Clone(stdVideos), PartSizeBytes: 16 * MiB, DailyQuotaBytes: 64 * GiB},
		"subtitle-file":      {MaxFileBytes: 10 * MiB, CreatorMaxFileBytes: 20 * MiB, VIPMaxFileBytes: 25 * MiB, AdminMaxFileBytes: 50 * MiB, AllowedMIMEs: slices.Clone(subMIMEs), PartSizeBytes: 5 * MiB, DailyQuotaBytes: 500 * MiB},
		"form-attachment":    {MaxFileBytes: 25 * MiB, CreatorMaxFileBytes: 50 * MiB, VIPMaxFileBytes: 80 * MiB, AdminMaxFileBytes: 200 * MiB, AllowedMIMEs: slices.Clone(docMIMEs), PartSizeBytes: 8 * MiB, DailyQuotaBytes: 2 * GiB},
		"appeal-evidence":    {MaxFileBytes: 30 * MiB, CreatorMaxFileBytes: 50 * MiB, VIPMaxFileBytes: 80 * MiB, AdminMaxFileBytes: 200 * MiB, AllowedMIMEs: slices.Clone(docMIMEs), PartSizeBytes: 8 * MiB, DailyQuotaBytes: 2 * GiB},
		"copyright-evidence": {MaxFileBytes: 50 * MiB, CreatorMaxFileBytes: 100 * MiB, VIPMaxFileBytes: 120 * MiB, AdminMaxFileBytes: 250 * MiB, AllowedMIMEs: slices.Clone(docMIMEs), PartSizeBytes: 8 * MiB, DailyQuotaBytes: 4 * GiB},
		"commerce-asset":     {MaxFileBytes: 500 * MiB, CreatorMaxFileBytes: 4 * GiB, VIPMaxFileBytes: 8 * GiB, AdminMaxFileBytes: 16 * GiB, AllowedMIMEs: nil, PartSizeBytes: 16 * MiB, DailyQuotaBytes: 32 * GiB},
		"data-export":        {MaxFileBytes: 4 * GiB, CreatorMaxFileBytes: 8 * GiB, VIPMaxFileBytes: 16 * GiB, AdminMaxFileBytes: 32 * GiB, PartSizeBytes: 16 * MiB, DailyQuotaBytes: 32 * GiB},
		"studio-report":      {MaxFileBytes: 500 * MiB, CreatorMaxFileBytes: 1 * GiB, VIPMaxFileBytes: 2 * GiB, AdminMaxFileBytes: 4 * GiB, PartSizeBytes: 8 * MiB, DailyQuotaBytes: 8 * GiB},
		"form-export":        {MaxFileBytes: 500 * MiB, CreatorMaxFileBytes: 1 * GiB, VIPMaxFileBytes: 2 * GiB, AdminMaxFileBytes: 4 * GiB, PartSizeBytes: 8 * MiB, DailyQuotaBytes: 8 * GiB},
	}
	return UploadPolicy{
		UploadTransportMode:      "auto",
		DefaultJSONMaxBytes:      1 * MiB,
		RichJSONMaxBytes:         8 * MiB,
		StreamIdleTimeoutSeconds: 60,
		DirectSignTTLSeconds:     660,
		MultipartSessionHours:    6,
		PartSignTTLMinutes:       30,
		MaxBatchSignParts:        50,
		DefaultPartSizeBytes:     8 * MiB,
		BackgroundBandwidthBps:   0, // 0 = unthrottled off-peak
		PeakBandwidthBps:         50 * MiB,
		PeakStartHourUTC:         10,
		PeakEndHourUTC:           16,
		Purposes:                 purposes,
	}
}

// ClassifyTier resolves an account's highest effective upload quota tier from its RBAC role names.
func ClassifyTier(roles []string) string {
	tier := TierMember
	rank := 1
	for _, raw := range roles {
		r := strings.ToLower(strings.TrimSpace(raw))
		switch {
		case r == "super_admin" || r == "admin" || strings.HasPrefix(r, "admin.") || r == "moderator":
			return TierAdmin
		case (r == "vip" || r == "premium" || r == "supporter" || strings.Contains(r, "vip")) && rank < 3:
			tier = TierVIP
			rank = 3
		case (r == "creator" || r == "verified_creator" || r == "author") && rank < 2:
			tier = TierCreator
			rank = 2
		}
	}
	return tier
}

// ResolveForTier computes the effective upload quota for (purpose, tier).
func (p UploadPolicy) ResolveForTier(purpose, tier string) (EffectivePurposeQuota, bool) {
	def := DefaultUploadPolicy()
	rule, ok := p.Purposes[purpose]
	if !ok {
		rule, ok = def.Purposes[purpose]
		if !ok {
			return EffectivePurposeQuota{}, false
		}
	}
	maxBytes := rule.MaxFileBytes
	if maxBytes <= 0 {
		if base, hasBase := def.Purposes[purpose]; hasBase {
			maxBytes = base.MaxFileBytes
		} else {
			maxBytes = 20 * MiB
		}
	}
	switch strings.ToLower(strings.TrimSpace(tier)) {
	case TierAdmin:
		if rule.AdminMaxFileBytes > maxBytes {
			maxBytes = rule.AdminMaxFileBytes
		} else if rule.VIPMaxFileBytes > maxBytes {
			maxBytes = rule.VIPMaxFileBytes
		}
	case TierVIP:
		if rule.VIPMaxFileBytes > maxBytes {
			maxBytes = rule.VIPMaxFileBytes
		} else if rule.CreatorMaxFileBytes > maxBytes {
			maxBytes = rule.CreatorMaxFileBytes
		}
	case TierCreator:
		if rule.CreatorMaxFileBytes > maxBytes {
			maxBytes = rule.CreatorMaxFileBytes
		}
	}
	partSize := rule.PartSizeBytes
	if partSize <= 0 {
		partSize = p.DefaultPartSizeBytes
	}
	if partSize <= 0 {
		partSize = 8 * MiB
	}
	daily := rule.DailyQuotaBytes
	if strings.EqualFold(tier, TierAdmin) && daily > 0 {
		daily *= 4
	} else if (strings.EqualFold(tier, TierVIP) || strings.EqualFold(tier, TierCreator)) && daily > 0 {
		daily *= 2
	}
	return EffectivePurposeQuota{
		Purpose:         purpose,
		MaxFileBytes:    maxBytes,
		AllowedMIMEs:    slices.Clone(rule.AllowedMIMEs),
		PartSizeBytes:   partSize,
		DailyQuotaBytes: daily,
	}, true
}

// ResolveAllForTier resolves the complete map of purposes for a given user tier.
func (p UploadPolicy) ResolveAllForTier(tier string) map[string]EffectivePurposeQuota {
	def := DefaultUploadPolicy()
	keys := make(map[string]struct{}, len(def.Purposes)+len(p.Purposes))
	for k := range def.Purposes {
		keys[k] = struct{}{}
	}
	for k := range p.Purposes {
		keys[k] = struct{}{}
	}
	out := make(map[string]EffectivePurposeQuota, len(keys))
	for k := range keys {
		if eff, ok := p.ResolveForTier(k, tier); ok {
			out[k] = eff
		}
	}
	return out
}

// AllowsMIME reports whether contentType satisfies q.AllowedMIMEs (empty AllowedMIMEs permits any non-empty type).
func (q EffectivePurposeQuota) AllowsMIME(contentType string) bool {
	ct := strings.ToLower(strings.TrimSpace(contentType))
	if idx := strings.IndexByte(ct, ';'); idx >= 0 {
		ct = strings.TrimSpace(ct[:idx])
	}
	if ct == "" {
		return len(q.AllowedMIMEs) == 0
	}
	if len(q.AllowedMIMEs) == 0 {
		return true
	}
	ctWildcardPrefix, ctIsWildcard := strings.CutSuffix(ct, "/*")
	for _, allowed := range q.AllowedMIMEs {
		a := strings.ToLower(strings.TrimSpace(allowed))
		if a == "*/*" || ct == "*/*" || a == ct {
			return true
		}
		if prefix, ok := strings.CutSuffix(a, "/*"); ok && strings.HasPrefix(ct, prefix+"/") {
			return true
		}
		if ctIsWildcard && (a == ct || strings.HasPrefix(a, ctWildcardPrefix+"/")) {
			return true
		}
	}
	return false
}

// EffectiveBandwidthBps returns the active background QoS bandwidth cap in bytes/sec at nowUTC (0 = unlimited).
func (p UploadPolicy) EffectiveBandwidthBps(nowUTC time.Time) int64 {
	hour := nowUTC.UTC().Hour()
	inPeak := false
	if p.PeakStartHourUTC != p.PeakEndHourUTC {
		if p.PeakStartHourUTC < p.PeakEndHourUTC {
			inPeak = hour >= p.PeakStartHourUTC && hour < p.PeakEndHourUTC
		} else {
			inPeak = hour >= p.PeakStartHourUTC || hour < p.PeakEndHourUTC
		}
	}
	if inPeak && p.PeakBandwidthBps > 0 {
		return p.PeakBandwidthBps
	}
	if p.BackgroundBandwidthBps > 0 {
		return p.BackgroundBandwidthBps
	}
	return 0
}

// AsyncPolicy governs background job retention, outbox adaptive backoff, and audit cold archiving.
type AsyncPolicy struct {
	JobFinishedRetentionDays int  `json:"jobFinishedRetentionDays"`
	JobMaxAttempts           int  `json:"jobMaxAttempts"`
	OutboxActivePollMs       int  `json:"outboxActivePollMs"`
	OutboxIdleMaxPollMs      int  `json:"outboxIdleMaxPollMs"`
	OutboxBatchLimit         int  `json:"outboxBatchLimit"`
	OutboxMaxRetries         int  `json:"outboxMaxRetries"`
	AuditHotRetentionDays    int  `json:"auditHotRetentionDays"`
	AuditColdArchiveEnabled  bool `json:"auditColdArchiveEnabled"`
}

// DefaultAsyncPolicy returns production defaults eliminating 250ms idle outbox polling storms.
func DefaultAsyncPolicy() AsyncPolicy {
	return AsyncPolicy{
		JobFinishedRetentionDays: 30,
		JobMaxAttempts:           5,
		OutboxActivePollMs:       100,
		OutboxIdleMaxPollMs:      15000,
		OutboxBatchLimit:         64,
		OutboxMaxRetries:         5,
		AuditHotRetentionDays:    90,
		AuditColdArchiveEnabled:  true,
	}
}

// CloneUploadPurposes returns a deep copy of a purpose map.
func CloneUploadPurposes(src map[string]PurposeUploadRule) map[string]PurposeUploadRule {
	if src == nil {
		return nil
	}
	out := maps.Clone(src)
	for k, v := range out {
		v.AllowedMIMEs = slices.Clone(v.AllowedMIMEs)
		out[k] = v
	}
	return out
}
