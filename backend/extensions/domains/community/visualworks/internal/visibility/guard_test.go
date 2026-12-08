package visibility

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/api"
)

type stubFollowing map[[2]string]bool

func (s stubFollowing) IsFollowing(_ context.Context, follower, target string) (bool, error) {
	return s[[2]string{follower, target}], nil
}

type stubBlocking map[[2]string]bool

func (s stubBlocking) BlockRelations(_ context.Context, viewer, target string, _ int64) (bool, bool, bool, error) {
	return s[[2]string{viewer, target}], s[[2]string{target, viewer}], false, nil
}

type stubPrivacy map[string]InteractionPrivacy

func (s stubPrivacy) InteractionPrivacy(_ context.Context, accountID string) (InteractionPrivacy, error) {
	return s[accountID], nil
}

type stubEntitlements struct {
	allow map[string]bool
	reqs  []entitlement.WorkAccessRequest
}

func (s *stubEntitlements) CheckWorkAccess(_ context.Context, req entitlement.WorkAccessRequest) (entitlement.WorkAccessDecision, error) {
	s.reqs = append(s.reqs, req)
	key := req.ViewerAccountID + ":" + req.RequiredGate + ":" + req.RequiredTierID
	if s.allow[key] {
		return entitlement.WorkAccessDecision{Allowed: true, Reason: "ok"}, nil
	}
	return entitlement.WorkAccessDecision{Allowed: false, Reason: "denied"}, nil
}

func (s *stubEntitlements) GetPlaybackPolicy(context.Context, string, string, string) (entitlement.PlaybackPolicy, error) {
	return entitlement.PlaybackPolicy{}, nil
}

func TestCanDownloadOriginalPoliciesAndFailClosed(t *testing.T) {
	ent := &stubEntitlements{
		allow: map[string]bool{
			"sponsor-1:sponsors_only:tier-gold": true,
			"buyer-1:paid:":                     true,
		},
	}
	chk := Checker{
		Following: stubFollowing{{"follower-1", "author-1"}: true},
		Blocking:  stubBlocking{{"author-1", "blocked-1"}: true},
		Privacy: stubPrivacy{
			"author-1": {DefaultOriginalImageDownload: "followers"},
			"author-2": {DefaultOriginalImageDownload: "allow"},
		},
		Entitlements: ent,
	}

	baseWork := api.VisualWork{
		WorkID:            "w-1",
		AuthorAccountID:   "author-1",
		AuthorUID:         100,
		Status:            api.StatusPublished,
		Visibility:        api.VisibilityPublic,
		SensitivityRating: api.SensitivityAllAges,
		DownloadPolicy:    api.DownloadPolicyInheritProfile,
	}

	// 1. Owner always bypasses deny/followers/sponsors policies.
	denyWork := baseWork
	denyWork.DownloadPolicy = api.DownloadPolicyDeny
	dec, err := chk.CanDownloadOriginal(t.Context(), "author-1", denyWork, false)
	if err != nil || !dec.Allowed || dec.Reason != "owner" {
		t.Fatalf("expected owner bypass, got %+v err=%v", dec, err)
	}

	// 2. inherit_profile resolves to author-1's "followers" default.
	dec, err = chk.CanDownloadOriginal(t.Context(), "follower-1", baseWork, false)
	if err != nil || !dec.Allowed || dec.EffectivePolicy != api.DownloadPolicyFollowers {
		t.Fatalf("expected follower allowed via inherit_profile, got %+v err=%v", dec, err)
	}
	dec, err = chk.CanDownloadOriginal(t.Context(), "stranger-1", baseWork, false)
	if err != nil || dec.Allowed || dec.Reason != "followers_only" {
		t.Fatalf("expected stranger denied by followers_only, got %+v err=%v", dec, err)
	}
	dec, err = chk.CanDownloadOriginal(t.Context(), "", baseWork, false)
	if err != nil || dec.Allowed || dec.Reason != "auth_required" {
		t.Fatalf("expected guest auth_required on followers download, got %+v err=%v", dec, err)
	}

	// 3. Blocked viewer is rejected even on allow policy.
	allowWork := baseWork
	allowWork.DownloadPolicy = api.DownloadPolicyAllow
	dec, err = chk.CanDownloadOriginal(t.Context(), "blocked-1", allowWork, false)
	if err != nil || dec.Allowed || dec.Reason != "blocked" {
		t.Fatalf("expected blocked viewer rejected, got %+v err=%v", dec, err)
	}

	// 4. Youth mode blocks sensitive_mask download.
	sensWork := allowWork
	sensWork.SensitivityRating = api.SensitivitySensitiveMask
	dec, err = chk.CanDownloadOriginal(t.Context(), "follower-1", sensWork, true)
	if err != nil || dec.Allowed || dec.Reason != "youth_mode_restricted" {
		t.Fatalf("expected youth mode rejection, got %+v err=%v", dec, err)
	}

	// 5. Sponsors policy with requiredTierId passes for sponsor-1, denies stranger.
	sponsorWork := baseWork
	sponsorWork.DownloadPolicy = api.DownloadPolicySponsors
	sponsorWork.RequiredTierID = "tier-gold"
	dec, err = chk.CanDownloadOriginal(t.Context(), "sponsor-1", sponsorWork, false)
	if err != nil || !dec.Allowed {
		t.Fatalf("expected sponsor allowed, got %+v err=%v", dec, err)
	}
	dec, err = chk.CanDownloadOriginal(t.Context(), "stranger-1", sponsorWork, false)
	if err != nil || dec.Allowed || dec.Reason != "entitlement_required" {
		t.Fatalf("expected non-sponsor denied, got %+v err=%v", dec, err)
	}

	// 6. Paid policy fails closed when Entitlements evaluator is nil!
	paidWork := baseWork
	paidWork.DownloadPolicy = api.DownloadPolicyPaid
	noEntChk := Checker{Following: chk.Following, Blocking: chk.Blocking, Privacy: chk.Privacy}
	dec, err = noEntChk.CanDownloadOriginal(t.Context(), "buyer-1", paidWork, false)
	if err != nil || dec.Allowed || dec.Reason != "entitlement_required" {
		t.Fatalf("expected fail-closed when entitlements nil, got %+v err=%v", dec, err)
	}
	dec, err = chk.CanDownloadOriginal(t.Context(), "buyer-1", paidWork, false)
	if err != nil || !dec.Allowed {
		t.Fatalf("expected buyer allowed when entitlements approves, got %+v err=%v", dec, err)
	}
}
