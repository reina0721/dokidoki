package quota_test

import (
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/quota"
)

func TestCachePolicyResolution(t *testing.T) {
	pol := quota.DefaultCachePolicy()
	pol.MaxTotalBytes = 64 * quota.MiB
	disabled := false
	pol.Namespaces["videos-detail"] = quota.CacheNamespaceRule{
		Enabled:           &disabled,
		MaxEntries:        4096,
		MaxBytes:          128 * quota.MiB, // exceeds MaxTotalBytes -> capped to 64 MiB
		DefaultTTLSeconds: 45,
	}

	eff := pol.ResolveNamespace("videos-detail", 1024, 0, 10*time.Second)
	if eff.Enabled {
		t.Fatal("expected videos-detail namespace to be disabled by override")
	}
	if eff.MaxEntries != 4096 || eff.MaxBytes != 64*quota.MiB || eff.DefaultTTL != 45*time.Second {
		t.Fatalf("unexpected resolved cache rule: %+v", eff)
	}
}

func TestUploadPolicyTierMatrixAndQoS(t *testing.T) {
	pol := quota.DefaultUploadPolicy()

	if got := quota.ClassifyTier([]string{"member", "creator"}); got != quota.TierCreator {
		t.Fatalf("ClassifyTier creator = %q, want %q", got, quota.TierCreator)
	}
	if got := quota.ClassifyTier([]string{"super_admin"}); got != quota.TierAdmin {
		t.Fatalf("ClassifyTier super_admin = %q, want %q", got, quota.TierAdmin)
	}

	memberVid, ok := pol.ResolveForTier("video-stream", quota.TierMember)
	if !ok || memberVid.MaxFileBytes != 2*quota.GiB {
		t.Fatalf("member video-stream = (%+v, %v), want 2 GiB", memberVid, ok)
	}
	creatorVid, ok := pol.ResolveForTier("video-stream", quota.TierCreator)
	if !ok || creatorVid.MaxFileBytes != 16*quota.GiB {
		t.Fatalf("creator video-stream = (%+v, %v), want 16 GiB", creatorVid, ok)
	}
	if !memberVid.AllowsMIME("video/mp4; codecs=avc1") || memberVid.AllowsMIME("application/x-msdownload") {
		t.Fatal("unexpected MIME enforcement outcome")
	}

	peakTime := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	offPeakTime := time.Date(2026, 12, 14, 3, 0, 0, 0, time.UTC)
	if bps := pol.EffectiveBandwidthBps(peakTime); bps != 50*quota.MiB {
		t.Fatalf("peak bandwidth = %d, want %d", bps, 50*quota.MiB)
	}
	if bps := pol.EffectiveBandwidthBps(offPeakTime); bps != 0 {
		t.Fatalf("off-peak bandwidth = %d, want 0 (unthrottled)", bps)
	}
}
