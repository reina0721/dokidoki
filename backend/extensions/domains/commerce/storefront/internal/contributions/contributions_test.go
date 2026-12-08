package contributions_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/internal/contributions"
)

type fixedClock struct{ t time.Time }

func (f fixedClock) Now() time.Time { return f.t }

type fakeRuntimeCfg struct {
	raw []byte
}

func (f fakeRuntimeCfg) GetRaw(_ context.Context, _ string) ([]byte, int64, bool, error) {
	if len(f.raw) == 0 {
		return nil, 0, false, nil
	}
	return f.raw, 1, true, nil
}

type stubStore struct {
	api.Store
	vips      map[string]bool
	offerings map[string]api.PaidOffering
	purchases map[string]bool // "buyer|offering"
	counters  map[string]int64
	cleaned   string
}

func (s *stubStore) IsAccountEffectiveVIP(_ context.Context, accountID string, _ int64) (bool, error) {
	return s.vips[accountID], nil
}

func (s *stubStore) FindOfferingByWork(_ context.Context, _ string, workID string) (api.PaidOffering, bool, error) {
	off, ok := s.offerings[workID]
	return off, ok, nil
}

func (s *stubStore) HasPaidOfferingAccess(_ context.Context, buyerAccountID, offeringID string) (bool, error) {
	return s.purchases[buyerAccountID+"|"+offeringID], nil
}

func (s *stubStore) CollectAnalyticsCounters(_ context.Context, _ string) (map[string]int64, error) {
	return s.counters, nil
}

func (s *stubStore) ExportAccountData(_ context.Context, _ string) (api.ExportBundle, error) {
	return api.ExportBundle{
		VIPSubscription: &api.VIPSubscription{PlanID: "vip-m", Status: api.VIPStatusActive},
	}, nil
}

func (s *stubStore) CleanupAccountData(_ context.Context, accountID string) error {
	s.cleaned = accountID
	return nil
}

func TestEntitlementProviderPlaybackPolicyAndWorkAccess(t *testing.T) {
	st := &stubStore{
		vips: map[string]bool{"vip-user": true},
		offerings: map[string]api.PaidOffering{
			"vid-paid-1": {
				OfferingID:       "off-1",
				CreatorAccountID: "creator-1",
				Chapters: []api.CourseChapter{
					{ChapterID: "ch-trial", TargetKind: "video", TargetID: "vid-paid-1", IsTrialPreview: true},
					{ChapterID: "ch-locked", TargetKind: "video", TargetID: "vid-paid-2", IsTrialPreview: false},
				},
			},
			"vid-paid-2": {
				OfferingID:       "off-1",
				CreatorAccountID: "creator-1",
				Chapters: []api.CourseChapter{
					{ChapterID: "ch-trial", TargetKind: "video", TargetID: "vid-paid-1", IsTrialPreview: true},
					{ChapterID: "ch-locked", TargetKind: "video", TargetID: "vid-paid-2", IsTrialPreview: false},
				},
			},
		},
		purchases: map[string]bool{"buyer-1|off-1": true},
		counters:  map[string]int64{"storefront_active_vips": 42},
	}

	clk := fixedClock{t: time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)}
	prov := contributions.NewEntitlementProvider(st, fakeRuntimeCfg{}, clk)

	// 1. VIP playback policy -> 4320p / 120fps / AllowHDR=true.
	polVIP, handled, err := prov.GetPlaybackPolicy(t.Context(), "vip-user", "creator-1", "v1")
	if err != nil || !handled || !polVIP.IsVIP || !polVIP.AllowHDR || polVIP.MaxHeight != 4320 || polVIP.MaxFPS != 120 {
		t.Fatalf("unexpected VIP playback policy: %+v handled=%v err=%v", polVIP, handled, err)
	}

	// 2. Non-VIP playback policy -> defaults from runtimecfg (1080p, 60fps, HDR requires VIP).
	polFree, handled, err := prov.GetPlaybackPolicy(t.Context(), "free-user", "creator-1", "v1")
	if err != nil || !handled || polFree.IsVIP || polFree.VIPMinHeight != 1080 || polFree.VIPMinFPS != 60 || !polFree.VIPRequiresHDR || polFree.AllowHDR {
		t.Fatalf("unexpected free playback policy: %+v handled=%v err=%v", polFree, handled, err)
	}

	// 3. Custom runtimecfg override (vipRequiresHdr=false, vipHighBitrateMinHeight=2160).
	provCustom := contributions.NewEntitlementProvider(st, fakeRuntimeCfg{
		raw: []byte(`{"vipRequiresHdr":false,"vipHighBitrateMinHeight":2160,"vipHighBitrateMinFps":120}`),
	}, clk)
	polCustom, _, _ := provCustom.GetPlaybackPolicy(t.Context(), "free-user", "creator-1", "v1")
	if polCustom.VIPMinHeight != 2160 || polCustom.VIPMinFPS != 120 || polCustom.VIPRequiresHDR || !polCustom.AllowHDR {
		t.Fatalf("runtimecfg override not applied: %+v", polCustom)
	}

	// 4. GateVIPOnly: allows VIP, denies free user.
	decVIP, handled, err := prov.CheckWorkAccess(t.Context(), entitlement.WorkAccessRequest{
		ViewerAccountID: "vip-user", RequiredGate: entitlement.GateVIPOnly, WorkKind: "video", WorkID: "v-vip",
	})
	if err != nil || !handled || !decVIP.Allowed || decVIP.MatchedSource != "vip" {
		t.Fatalf("expected VIP allowed, got %+v handled=%v err=%v", decVIP, handled, err)
	}
	decNoVIP, handled, _ := prov.CheckWorkAccess(t.Context(), entitlement.WorkAccessRequest{
		ViewerAccountID: "free-user", RequiredGate: entitlement.GateVIPOnly, WorkKind: "video", WorkID: "v-vip",
	})
	if !handled || decNoVIP.Allowed || decNoVIP.Reason != "vip_required" {
		t.Fatalf("expected vip_required denial, got %+v", decNoVIP)
	}

	// 5. GatePaid: trial preview passes for anonymous/free user, locked chapter requires purchase, purchaser passes!
	decTrial, handled, _ := prov.CheckWorkAccess(t.Context(), entitlement.WorkAccessRequest{
		ViewerAccountID: "", RequiredGate: entitlement.GatePaid, WorkKind: "video", WorkID: "vid-paid-1", ChapterID: "ch-trial",
	})
	if !handled || !decTrial.Allowed || decTrial.Reason != "trial_preview" {
		t.Fatalf("expected trial preview allowed, got %+v", decTrial)
	}
	decLocked, handled, _ := prov.CheckWorkAccess(t.Context(), entitlement.WorkAccessRequest{
		ViewerAccountID: "free-user", RequiredGate: entitlement.GatePaid, WorkKind: "video", WorkID: "vid-paid-2", ChapterID: "ch-locked",
	})
	if !handled || decLocked.Allowed || decLocked.Reason != "purchase_required" || decLocked.RequiredOfferingID != "off-1" {
		t.Fatalf("expected purchase_required with offeringId, got %+v", decLocked)
	}
	decOwned, handled, _ := prov.CheckWorkAccess(t.Context(), entitlement.WorkAccessRequest{
		ViewerAccountID: "buyer-1", RequiredGate: entitlement.GatePaid, WorkKind: "video", WorkID: "vid-paid-2", ChapterID: "ch-locked",
	})
	if !handled || !decOwned.Allowed || decOwned.MatchedSource != "paid_purchase" {
		t.Fatalf("expected paid_purchase allowed, got %+v", decOwned)
	}

	// 6. GateSponsorsOnly must be passed through (handled=false) to sibling provider.
	_, handledSponsor, err := prov.CheckWorkAccess(t.Context(), entitlement.WorkAccessRequest{
		ViewerAccountID: "free-user", RequiredGate: entitlement.GateSponsorsOnly, WorkKind: "video", WorkID: "v-sp",
	})
	if err != nil || handledSponsor {
		t.Fatalf("expected handled=false for GateSponsorsOnly, got handled=%v err=%v", handledSponsor, err)
	}

	// 7. Analytics collector, export source & cleanup hook.
	col := contributions.NewAnalyticsCollector(st)
	cnts, err := col.Collect(t.Context(), "2026-12-08")
	if err != nil || col.Name != "storefront" || cnts["storefront_active_vips"] != 42 {
		t.Fatalf("unexpected analytics collector result: %+v err=%v", cnts, err)
	}

	expSrc := contributions.NewExportSource(st)
	raw, err := expSrc.Export(t.Context(), "vip-user")
	if err != nil || expSrc.ID != "storefront" {
		t.Fatalf("export failed: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil || parsed["vipSubscription"] == nil {
		t.Fatalf("unexpected export json: %s", string(raw))
	}

	cleanHook := contributions.NewCleanupHook(st)
	if err := cleanHook.AnonymizeAccount(t.Context(), "bye-user"); err != nil || st.cleaned != "bye-user" {
		t.Fatalf("cleanup hook failed: cleaned=%q err=%v", st.cleaned, err)
	}
}
