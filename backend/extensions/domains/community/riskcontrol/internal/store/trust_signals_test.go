package store

import (
	"errors"
	"math"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/api"
)

func almostEqual(a, b, eps float64) bool {
	return math.Abs(a-b) <= eps
}

func TestComputeWorkTrustSignalCleanWork(t *testing.T) {
	sig := ComputeWorkTrustSignal(" Video ", " work-1 ", " creator-1 ", 1000, 2000, nil, false)
	if sig.TargetKind != "video" || sig.TargetID != "work-1" || sig.CreatorAccountID != "creator-1" {
		t.Fatalf("unexpected identity fields: %+v", sig)
	}
	if sig.FraudFactor != 1.0 {
		t.Fatalf("expected FraudFactor=1.0 for clean work, got %v", sig.FraudFactor)
	}
	if sig.EstimatedFakeViews != 0 || sig.CreatorQuarantined || sig.IncidentCount != 0 {
		t.Fatalf("expected clean signal counters, got %+v", sig)
	}
}

func TestComputeWorkTrustSignalIncidentFoldingAndFiltering(t *testing.T) {
	incidents := []api.Incident{
		{
			IncidentID:         "inc-1",
			Kind:               api.IncidentKindFakeViews,
			TargetKind:         "video",
			TargetID:           "w-100",
			EstimatedFakeDelta: 450,
			Confidence:         0.50,
			Status:             api.IncidentStatusDetected,
			DetectedAt:         1000, // inclusive window start
		},
		{
			IncidentID:         "inc-2",
			Kind:               api.IncidentKindFakeViews,
			TargetKind:         "VIDEO",
			TargetID:           "w-100",
			EstimatedFakeDelta: 250,
			Confidence:         0.20,
			Status:             api.IncidentStatusRolledBack, // rolled_back is non-dismissed and still counts
			DetectedAt:         2000,                         // inclusive window end
		},
		{
			IncidentID:         "inc-3",
			Kind:               api.IncidentKindFakeLikes,
			TargetKind:         "video",
			TargetID:           "w-100",
			EstimatedFakeDelta: 999, // non-view incident must NOT add to EstimatedFakeViews
			Confidence:         0.50,
			Status:             api.IncidentStatusDetected,
			DetectedAt:         1500,
		},
		{
			IncidentID:         "inc-dismissed",
			Kind:               api.IncidentKindFakeViews,
			TargetKind:         "video",
			TargetID:           "w-100",
			EstimatedFakeDelta: 5000,
			Confidence:         0.90,
			Status:             api.IncidentStatusDismissed, // must be ignored
			DetectedAt:         1500,
		},
		{
			IncidentID:         "inc-before-window",
			Kind:               api.IncidentKindFakeViews,
			TargetKind:         "video",
			TargetID:           "w-100",
			EstimatedFakeDelta: 300,
			Confidence:         0.80,
			Status:             api.IncidentStatusDetected,
			DetectedAt:         999, // outside window
		},
		{
			IncidentID:         "inc-after-window",
			Kind:               api.IncidentKindFakeViews,
			TargetKind:         "video",
			TargetID:           "w-100",
			EstimatedFakeDelta: 300,
			Confidence:         0.80,
			Status:             api.IncidentStatusDetected,
			DetectedAt:         2001, // outside window
		},
		{
			IncidentID:         "inc-other-target",
			Kind:               api.IncidentKindFakeViews,
			TargetKind:         "video",
			TargetID:           "w-other",
			EstimatedFakeDelta: 1000,
			Confidence:         0.90,
			Status:             api.IncidentStatusDetected,
			DetectedAt:         1500,
		},
		{
			IncidentID:         "inc-other-kind",
			Kind:               api.IncidentKindFakeViews,
			TargetKind:         "article",
			TargetID:           "w-100",
			EstimatedFakeDelta: 1000,
			Confidence:         0.90,
			Status:             api.IncidentStatusDetected,
			DetectedAt:         1500,
		},
	}

	sig := ComputeWorkTrustSignal("video", "w-100", "creator-9", 1000, 2000, incidents, false)
	if sig.IncidentCount != 3 {
		t.Fatalf("expected IncidentCount=3, got %d (%+v)", sig.IncidentCount, sig)
	}
	if sig.EstimatedFakeViews != 700 {
		t.Fatalf("expected EstimatedFakeViews=700 (450+250), got %d", sig.EstimatedFakeViews)
	}
	// Expected FraudFactor = 1.0 * (1-0.50) * (1-0.20) * (1-0.50) = 0.20
	if !almostEqual(sig.FraudFactor, 0.20, 1e-9) {
		t.Fatalf("expected FraudFactor=0.20, got %.12f", sig.FraudFactor)
	}
	if sig.CreatorQuarantined {
		t.Fatalf("expected CreatorQuarantined=false, got true")
	}
}

func TestComputeWorkTrustSignalClampingAndQuarantineCap(t *testing.T) {
	t.Run("confidence clamped to [0, 0.95]", func(t *testing.T) {
		incidents := []api.Incident{
			{
				Kind:               api.IncidentKindFakeViews,
				TargetKind:         "video",
				TargetID:           "v1",
				EstimatedFakeDelta: 100,
				Confidence:         0.99, // clamped to 0.95 -> factor 0.05
				Status:             api.IncidentStatusDetected,
				DetectedAt:         1500,
			},
			{
				Kind:               api.IncidentKindFakeLikes,
				TargetKind:         "video",
				TargetID:           "v1",
				EstimatedFakeDelta: -50,
				Confidence:         -0.4, // clamped to 0.0 -> factor 1.0
				Status:             api.IncidentStatusDetected,
				DetectedAt:         1500,
			},
			{
				Kind:       api.IncidentKindFakeFollows,
				TargetKind: "video",
				TargetID:   "v1",
				Confidence: math.NaN(), // clamped to 0.0 -> factor 1.0
				Status:     api.IncidentStatusDetected,
				DetectedAt: 1500,
			},
		}
		sig := ComputeWorkTrustSignal("video", "v1", "c1", 1000, 2000, incidents, false)
		if sig.IncidentCount != 3 {
			t.Fatalf("expected IncidentCount=3, got %d", sig.IncidentCount)
		}
		if sig.EstimatedFakeViews != 100 {
			t.Fatalf("expected EstimatedFakeViews=100, got %d", sig.EstimatedFakeViews)
		}
		if !almostEqual(sig.FraudFactor, 0.05, 1e-9) {
			t.Fatalf("expected FraudFactor=0.05, got %.12f", sig.FraudFactor)
		}
	})

	t.Run("quarantined creator caps clean work to 0.1", func(t *testing.T) {
		sig := ComputeWorkTrustSignal("video", "v1", "c-quarantined", 0, 0, nil, true)
		if !sig.CreatorQuarantined {
			t.Fatalf("expected CreatorQuarantined=true")
		}
		if !almostEqual(sig.FraudFactor, 0.1, 1e-9) {
			t.Fatalf("expected FraudFactor=0.1, got %.12f", sig.FraudFactor)
		}
	})

	t.Run("quarantined creator preserves lower incident factor", func(t *testing.T) {
		incidents := []api.Incident{
			{
				Kind:               api.IncidentKindFakeViews,
				TargetKind:         "video",
				TargetID:           "v1",
				EstimatedFakeDelta: 800,
				Confidence:         1.2, // clamped to 0.95 -> factor 0.05 < 0.1
				Status:             api.IncidentStatusDetected,
				DetectedAt:         1200,
			},
		}
		sig := ComputeWorkTrustSignal("video", "v1", "c-quarantined", 1000, 2000, incidents, true)
		if !sig.CreatorQuarantined {
			t.Fatalf("expected CreatorQuarantined=true")
		}
		if !almostEqual(sig.FraudFactor, 0.05, 1e-9) {
			t.Fatalf("expected FraudFactor=0.05 (not raised to 0.1), got %.12f", sig.FraudFactor)
		}
	})

	t.Run("inverted window matches no incidents but still honors quarantine", func(t *testing.T) {
		incidents := []api.Incident{
			{
				Kind:               api.IncidentKindFakeViews,
				TargetKind:         "video",
				TargetID:           "v1",
				EstimatedFakeDelta: 100,
				Confidence:         0.8,
				Status:             api.IncidentStatusDetected,
				DetectedAt:         1500,
			},
		}
		sig := ComputeWorkTrustSignal("video", "v1", "c1", 2000, 1000, incidents, true)
		if sig.IncidentCount != 0 || sig.EstimatedFakeViews != 0 {
			t.Fatalf("expected 0 incidents for inverted window, got %+v", sig)
		}
		if !almostEqual(sig.FraudFactor, 0.1, 1e-9) {
			t.Fatalf("expected FraudFactor=0.1 from quarantine, got %.12f", sig.FraudFactor)
		}
	})

	t.Run("unbounded window includes all non-dismissed target incidents", func(t *testing.T) {
		incidents := []api.Incident{
			{
				Kind:               api.IncidentKindFakeViews,
				TargetKind:         "article",
				TargetID:           "a1",
				EstimatedFakeDelta: 120,
				Confidence:         0.5,
				Status:             api.IncidentStatusDetected,
				WindowEnd:          500,
			},
		}
		sig := ComputeWorkTrustSignal("article", "a1", "c1", 0, 0, incidents, false)
		if sig.IncidentCount != 1 || sig.EstimatedFakeViews != 120 || !almostEqual(sig.FraudFactor, 0.5, 1e-9) {
			t.Fatalf("unexpected unbounded window signal: %+v", sig)
		}
	})
}

func TestHasActiveAccountQuarantine(t *testing.T) {
	now := int64(10_000)
	expiredAt := now
	pastAt := now - 1
	futureAt := now + 1

	cases := []struct {
		name      string
		accountID string
		actors    []api.QuarantinedActor
		want      bool
	}{
		{
			name:      "empty account id",
			accountID: "   ",
			actors:    []api.QuarantinedActor{{ActorKey: "account:u1", ExpiresAt: &futureAt}},
			want:      false,
		},
		{
			name:      "expired at exact now boundary",
			accountID: "u1",
			actors:    []api.QuarantinedActor{{ActorKey: "account:u1", ActorKind: api.ActorKindAccount, AccountID: "u1", ExpiresAt: &expiredAt}},
			want:      false,
		},
		{
			name:      "expired in the past",
			accountID: "u1",
			actors:    []api.QuarantinedActor{{ActorKey: "account:u1", ActorKind: api.ActorKindAccount, AccountID: "u1", ExpiresAt: &pastAt}},
			want:      false,
		},
		{
			name:      "active timed quarantine",
			accountID: "u1",
			actors:    []api.QuarantinedActor{{ActorKey: "account:u1", ActorKind: api.ActorKindAccount, AccountID: "u1", ExpiresAt: &futureAt}},
			want:      true,
		},
		{
			name:      "active indefinite quarantine",
			accountID: "u1",
			actors:    []api.QuarantinedActor{{ActorKey: "account:u1", ActorKind: api.ActorKindAccount, AccountID: "u1", ExpiresAt: nil}},
			want:      true,
		},
		{
			name:      "different account quarantined",
			accountID: "u1",
			actors:    []api.QuarantinedActor{{ActorKey: "account:u2", ActorKind: api.ActorKindAccount, AccountID: "u2", ExpiresAt: &futureAt}},
			want:      false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := HasActiveAccountQuarantine(tc.actors, tc.accountID, now); got != tc.want {
				t.Fatalf("HasActiveAccountQuarantine(%q)=%v, want %v", tc.accountID, got, tc.want)
			}
		})
	}
}

func TestRiskStoreEvaluateWorkTrustRequiresDatabase(t *testing.T) {
	st := &RiskStore{}
	_, err := st.EvaluateWorkTrust(t.Context(), "video", "v1", "c1", 1000, 2000)
	if !errors.Is(err, api.ErrStorageUnavailable) {
		t.Fatalf("expected ErrStorageUnavailable with nil DB, got %v", err)
	}
}
