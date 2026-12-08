package entitlements

import (
	"context"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/api"
)

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

type stubSponsorReader struct {
	subs  map[string]api.Sponsorship
	tiers map[string]api.SponsorshipTier
}

func (s *stubSponsorReader) GetActiveSponsorshipForAccess(_ context.Context, sub, creator string, _ int64) (api.Sponsorship, bool, error) {
	v, ok := s.subs[sub+"->"+creator]
	return v, ok, nil
}

func (s *stubSponsorReader) GetSponsorshipTier(_ context.Context, tierID string) (api.SponsorshipTier, bool, error) {
	v, ok := s.tiers[tierID]
	return v, ok, nil
}

func TestProvidersRegistrySealAndDuplicateGuard(t *testing.T) {
	p := NewProviders()
	if err := p.AddEntitlementProvider(entitlement.Provider{Name: ""}); err == nil {
		t.Fatal("expected error for empty provider name")
	}
	if err := p.AddEntitlementProvider(entitlement.Provider{Name: "storefront"}); err == nil {
		t.Fatal("expected error when both callbacks are nil")
	}
	spec := entitlement.Provider{
		Name: "Storefront",
		CheckWorkAccess: func(_ context.Context, _ entitlement.WorkAccessRequest) (entitlement.WorkAccessDecision, bool, error) {
			return entitlement.WorkAccessDecision{}, false, nil
		},
	}
	if p.Name(spec) != "storefront" {
		t.Fatalf("unexpected normalized Name: %q", p.Name(spec))
	}
	if err := p.AddEntitlementProvider(spec); err != nil {
		t.Fatal(err)
	}
	if err := p.AddEntitlementProvider(spec); err == nil {
		t.Fatal("expected duplicate provider error")
	}
	reg := p.Seal()
	if len(reg.Names()) != 1 || reg.Names()[0] != "storefront" {
		t.Fatalf("unexpected sealed names: %v", reg.Names())
	}
	if err := p.AddEntitlementProvider(entitlement.Provider{
		Name: "late",
		CheckWorkAccess: func(_ context.Context, _ entitlement.WorkAccessRequest) (entitlement.WorkAccessDecision, bool, error) {
			return entitlement.WorkAccessDecision{}, false, nil
		},
	}); err == nil {
		t.Fatal("expected error adding provider after Seal")
	}
}

func TestAggregatorOwnerTrialSponsorTierRankAndPassiveProviders(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	sr := &stubSponsorReader{
		tiers: map[string]api.SponsorshipTier{
			"tier-bronze": {TierID: "tier-bronze", CreatorAccountID: "creator-1", Rank: 1, AllowOriginalDownload: false},
			"tier-gold":   {TierID: "tier-gold", CreatorAccountID: "creator-1", Rank: 2, AllowOriginalDownload: true},
		},
		subs: map[string]api.Sponsorship{
			"fan-bronze->creator-1": {SubscriberAccountID: "fan-bronze", CreatorAccountID: "creator-1", TierID: "tier-bronze", TierRank: 1, AllowOriginalDownload: false},
			"fan-gold->creator-1":   {SubscriberAccountID: "fan-gold", CreatorAccountID: "creator-1", TierID: "tier-gold", TierRank: 2, AllowOriginalDownload: true},
		},
	}

	providers := NewProviders()
	if err := providers.AddEntitlementProvider(entitlement.Provider{
		Name: "storefront",
		CheckWorkAccess: func(_ context.Context, req entitlement.WorkAccessRequest) (entitlement.WorkAccessDecision, bool, error) {
			switch req.RequiredGate {
			case entitlement.GateVIPOnly:
				if req.ViewerAccountID == "vip-user" {
					return entitlement.WorkAccessDecision{Allowed: true, Reason: "ok", MatchedSource: "vip"}, true, nil
				}
				return entitlement.WorkAccessDecision{Allowed: false, Reason: "vip_required"}, true, nil
			case entitlement.GatePaid:
				if req.ViewerAccountID == "buyer-1" && req.WorkID == "col-1" {
					return entitlement.WorkAccessDecision{Allowed: true, Reason: "ok", MatchedSource: "paid_purchase", AllowOriginalDownload: true}, true, nil
				}
				return entitlement.WorkAccessDecision{Allowed: false, Reason: "purchase_required", RequiredOfferingID: "off-col-1"}, true, nil
			default:
				return entitlement.WorkAccessDecision{}, false, nil
			}
		},
		GetPlaybackPolicy: func(_ context.Context, viewer, _, _ string) (entitlement.PlaybackPolicy, bool, error) {
			if viewer == "vip-user" {
				return entitlement.PlaybackPolicy{IsVIP: true, AllowHDR: true, MaxHeight: 2160, MaxFPS: 60, VIPMinHeight: 1080, VIPMinFPS: 60, VIPRequiresHDR: true}, true, nil
			}
			return entitlement.PlaybackPolicy{MaxHeight: 1080, MaxFPS: 30, VIPMinHeight: 1080, VIPMinFPS: 60, VIPRequiresHDR: true}, true, nil
		},
	}); err != nil {
		t.Fatal(err)
	}

	agg := &Aggregator{Store: sr, Providers: providers.Seal(), Clock: fixedClock{t: now}}

	// 1. Owner bypass.
	dec, err := agg.CheckWorkAccess(t.Context(), entitlement.WorkAccessRequest{
		ViewerAccountID: "creator-1", CreatorAccountID: "creator-1", RequiredGate: entitlement.GateSponsorsOnly, RequiredTierID: "tier-gold",
	})
	if err != nil || !dec.Allowed || dec.MatchedSource != "owner" || !dec.AllowOriginalDownload {
		t.Fatalf("owner bypass failed: %+v err=%v", dec, err)
	}

	// 2. Trial preview bypass (never enables original download).
	dec, err = agg.CheckWorkAccess(t.Context(), entitlement.WorkAccessRequest{
		ViewerAccountID: "guest", CreatorAccountID: "creator-1", RequiredGate: entitlement.GatePaid, IsTrialPreview: true,
	})
	if err != nil || !dec.Allowed || dec.MatchedSource != "trial" || dec.AllowOriginalDownload {
		t.Fatalf("trial preview bypass failed: %+v err=%v", dec, err)
	}

	// 3. Bronze sponsor passes bronze gate, denied gold gate.
	dec, err = agg.CheckWorkAccess(t.Context(), entitlement.WorkAccessRequest{
		ViewerAccountID: "fan-bronze", CreatorAccountID: "creator-1", RequiredGate: entitlement.GateSponsorsOnly, RequiredTierID: "tier-bronze",
	})
	if err != nil || !dec.Allowed || dec.MatchedSource != "sponsorship" || dec.AllowOriginalDownload {
		t.Fatalf("bronze sponsor access failed: %+v err=%v", dec, err)
	}
	dec, err = agg.CheckWorkAccess(t.Context(), entitlement.WorkAccessRequest{
		ViewerAccountID: "fan-bronze", CreatorAccountID: "creator-1", RequiredGate: entitlement.GateSponsorsOnly, RequiredTierID: "tier-gold",
	})
	if err != nil || dec.Allowed || dec.Reason != "sponsor_required" {
		t.Fatalf("bronze sponsor should be denied gold gate: %+v err=%v", dec, err)
	}

	// 4. Gold sponsor passes both bronze and gold gates with AllowOriginalDownload=true.
	dec, err = agg.CheckWorkAccess(t.Context(), entitlement.WorkAccessRequest{
		ViewerAccountID: "fan-gold", CreatorAccountID: "creator-1", RequiredGate: entitlement.GateSponsorsOnly, RequiredTierID: "tier-bronze",
	})
	if err != nil || !dec.Allowed || !dec.AllowOriginalDownload {
		t.Fatalf("gold sponsor should pass bronze gate with download: %+v err=%v", dec, err)
	}

	// 5. Passive storefront provider handles VIP & Paid gates.
	dec, err = agg.CheckWorkAccess(t.Context(), entitlement.WorkAccessRequest{
		ViewerAccountID: "vip-user", CreatorAccountID: "creator-1", RequiredGate: entitlement.GateVIPOnly,
	})
	if err != nil || !dec.Allowed || dec.MatchedSource != "vip" {
		t.Fatalf("VIP delegation failed: %+v err=%v", dec, err)
	}
	dec, err = agg.CheckWorkAccess(t.Context(), entitlement.WorkAccessRequest{
		ViewerAccountID: "stranger", CreatorAccountID: "creator-1", WorkID: "col-1", RequiredGate: entitlement.GatePaid,
	})
	if err != nil || dec.Allowed || dec.Reason != "purchase_required" || dec.RequiredOfferingID != "off-col-1" {
		t.Fatalf("paid denial delegation failed: %+v err=%v", dec, err)
	}

	// 6. Playback policy merges sponsor and VIP flags cleanly.
	pol, err := agg.GetPlaybackPolicy(t.Context(), "vip-user", "creator-1", "vid-1")
	if err != nil || !pol.IsVIP || !pol.AllowHDR || pol.MaxHeight != 2160 || pol.IsSponsor {
		t.Fatalf("unexpected VIP playback policy: %+v err=%v", pol, err)
	}
	pol2, err := agg.GetPlaybackPolicy(t.Context(), "fan-gold", "creator-1", "vid-1")
	if err != nil || !pol2.IsSponsor || pol2.IsVIP || pol2.MaxHeight != 1080 {
		t.Fatalf("unexpected sponsor playback policy: %+v err=%v", pol2, err)
	}
}
