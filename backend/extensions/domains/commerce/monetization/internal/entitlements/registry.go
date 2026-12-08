// Package entitlements manages passive commerce.entitlement-providers@1 contributions
// and exposes the unified cross-leaf commerce.entitlements@1.0.0 Evaluator.
package entitlements

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/api"
)

// Providers collects passive commerce.entitlement-providers@1 contributions during assembly
// before BindEntitlements seals them into an immutable read-only Registry.
type Providers struct {
	mu     sync.Mutex
	sealed bool
	byName map[string]entitlement.Provider
}

// NewProviders constructs an empty passive contribution receiver for commerce.entitlement-providers@1.
func NewProviders() *Providers {
	return &Providers{}
}

// Name returns the stable slot identity required by extcatalog.
func (*Providers) Name(spec entitlement.Provider) string {
	return strings.ToLower(strings.TrimSpace(spec.Name))
}

// AddEntitlementProvider validates and registers one passive entitlement provider before sealing.
func (p *Providers) AddEntitlementProvider(spec entitlement.Provider) error {
	if p == nil {
		return errors.New("nil entitlement provider receiver")
	}
	name := strings.ToLower(strings.TrimSpace(spec.Name))
	if name == "" {
		return errors.New("entitlement provider requires a non-empty name")
	}
	if spec.CheckWorkAccess == nil && spec.GetPlaybackPolicy == nil {
		return errors.New("entitlement provider requires at least one evaluator callback")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.sealed {
		return errors.New("entitlement provider receiver is already sealed")
	}
	if p.byName == nil {
		p.byName = make(map[string]entitlement.Provider)
	}
	if _, dup := p.byName[name]; dup {
		return errors.New("duplicate entitlement provider name: " + name)
	}
	spec.Name = name
	p.byName[name] = spec
	return nil
}

// Seal freezes collected contributions into an immutable read-only Registry.
func (p *Providers) Seal() *Registry {
	if p == nil {
		return &Registry{byName: map[string]entitlement.Provider{}}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sealed = true
	names := slices.Sorted(maps.Keys(p.byName))
	byName := make(map[string]entitlement.Provider, len(names))
	for _, n := range names {
		byName[n] = p.byName[n]
	}
	p.byName = nil
	return &Registry{
		byName: byName,
		names:  names,
	}
}

// Registry is an immutable, sealed collection of commerce.entitlement-providers@1 contributors.
type Registry struct {
	byName map[string]entitlement.Provider
	names  []string
}

// Names returns registered provider names in deterministic ascending order.
func (r *Registry) Names() []string {
	if r == nil {
		return nil
	}
	return slices.Clone(r.names)
}

// SponsorshipReader is the narrow subset of monetization.store@1 needed for entitlement evaluation.
type SponsorshipReader interface {
	GetActiveSponsorshipForAccess(ctx context.Context, subscriberAccountID, creatorAccountID string, now int64) (api.Sponsorship, bool, error)
	GetSponsorshipTier(ctx context.Context, tierID string) (api.SponsorshipTier, bool, error)
}

// Aggregator implements entitlement.Evaluator ("commerce.entitlements@1.0.0") by combining
// owner bypass, trial preview, creator sponsorship tiers, and passive commerce providers.
type Aggregator struct {
	Store     SponsorshipReader
	Providers *Registry
	Clock     clock.Source
}

// CheckWorkAccess evaluates whether req.ViewerAccountID may access the gated work or chapter.
func (a *Aggregator) CheckWorkAccess(ctx context.Context, req entitlement.WorkAccessRequest) (entitlement.WorkAccessDecision, error) {
	gate := strings.ToLower(strings.TrimSpace(req.RequiredGate))
	if gate == "" || gate == entitlement.GatePublic {
		return entitlement.WorkAccessDecision{
			Allowed: true,
			Reason:  "ok",
		}, nil
	}

	viewer := strings.TrimSpace(req.ViewerAccountID)
	creator := strings.TrimSpace(req.CreatorAccountID)
	reqTierID := strings.TrimSpace(req.RequiredTierID)

	// Owner always bypasses content gates with full original download privilege.
	if viewer != "" && creator != "" && viewer == creator {
		return entitlement.WorkAccessDecision{
			Allowed:               true,
			Reason:                "owner",
			MatchedSource:         "owner",
			AllowOriginalDownload: true,
		}, nil
	}

	// Trial preview allows read/playback without unlocking original downloads.
	if req.IsTrialPreview {
		return entitlement.WorkAccessDecision{
			Allowed:               true,
			Reason:                "trial_preview",
			MatchedSource:         "trial",
			AllowOriginalDownload: false,
		}, nil
	}

	// Creator sponsorship gate evaluation.
	if gate == entitlement.GateSponsorsOnly {
		dec, err := a.evaluateSponsorGate(ctx, viewer, creator, reqTierID)
		if err != nil {
			return entitlement.WorkAccessDecision{
				Allowed:        false,
				Reason:         "entitlement_unavailable",
				RequiredTierID: reqTierID,
			}, err
		}
		if dec.Allowed {
			return dec, nil
		}
		// Allow passive providers (e.g. site-wide override/bundle) to grant access if registered.
		if a.Providers != nil && len(a.Providers.names) > 0 {
			pDec, handled, _ := a.checkProviders(ctx, req)
			if handled && pDec.Allowed {
				return pDec, nil
			}
		}
		return dec, nil
	}

	// Delegate VIP, paid column/course/PPV, or custom gates to passive entitlement providers.
	if a.Providers != nil && len(a.Providers.names) > 0 {
		dec, handled, err := a.checkProviders(ctx, req)
		if handled {
			return dec, nil
		}
		if err != nil {
			return entitlement.WorkAccessDecision{
				Allowed: false,
				Reason:  "entitlement_unavailable",
			}, err
		}
	}

	switch gate {
	case entitlement.GateVIPOnly:
		return entitlement.WorkAccessDecision{
			Allowed: false,
			Reason:  "vip_required",
		}, nil
	case entitlement.GatePaid:
		return entitlement.WorkAccessDecision{
			Allowed: false,
			Reason:  "purchase_required",
		}, nil
	default:
		return entitlement.WorkAccessDecision{
			Allowed: false,
			Reason:  "entitlement_unavailable",
		}, nil
	}
}

func (a *Aggregator) evaluateSponsorGate(ctx context.Context, viewer, creator, requiredTierID string) (entitlement.WorkAccessDecision, error) {
	if viewer == "" || creator == "" {
		return entitlement.WorkAccessDecision{
			Allowed:        false,
			Reason:         "sponsor_required",
			RequiredTierID: requiredTierID,
		}, nil
	}
	if a.Store == nil {
		return entitlement.WorkAccessDecision{
			Allowed:        false,
			Reason:         "entitlement_unavailable",
			RequiredTierID: requiredTierID,
		}, api.ErrStorageUnavailable
	}
	now := clock.Now(a.Clock).UnixMilli()
	sub, ok, err := a.Store.GetActiveSponsorshipForAccess(ctx, viewer, creator, now)
	if err != nil {
		return entitlement.WorkAccessDecision{}, err
	}
	if !ok {
		return entitlement.WorkAccessDecision{
			Allowed:        false,
			Reason:         "sponsor_required",
			RequiredTierID: requiredTierID,
		}, nil
	}
	allowOrig := sub.AllowOriginalDownload
	subRank := sub.TierRank
	if sub.TierID != "" {
		if tier, found, tierErr := a.Store.GetSponsorshipTier(ctx, sub.TierID); tierErr == nil && found {
			allowOrig = tier.AllowOriginalDownload
			if tier.Rank > 0 {
				subRank = tier.Rank
			}
		}
	}
	if requiredTierID != "" {
		reqTier, found, err := a.Store.GetSponsorshipTier(ctx, requiredTierID)
		if err != nil {
			return entitlement.WorkAccessDecision{}, err
		}
		if !found || reqTier.CreatorAccountID != creator {
			return entitlement.WorkAccessDecision{
				Allowed:        false,
				Reason:         "sponsor_required",
				RequiredTierID: requiredTierID,
			}, nil
		}
		if subRank < reqTier.Rank {
			return entitlement.WorkAccessDecision{
				Allowed:        false,
				Reason:         "sponsor_required",
				RequiredTierID: requiredTierID,
			}, nil
		}
	}
	return entitlement.WorkAccessDecision{
		Allowed:               true,
		Reason:                "ok",
		MatchedSource:         "sponsorship",
		AllowOriginalDownload: allowOrig,
		RequiredTierID:        requiredTierID,
	}, nil
}

func (a *Aggregator) checkProviders(ctx context.Context, req entitlement.WorkAccessRequest) (entitlement.WorkAccessDecision, bool, error) {
	var firstDenial *entitlement.WorkAccessDecision
	var firstErr error
	for _, name := range a.Providers.names {
		spec := a.Providers.byName[name]
		if spec.CheckWorkAccess == nil {
			continue
		}
		dec, handled, err := spec.CheckWorkAccess(ctx, req)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if !handled {
			continue
		}
		if dec.Allowed {
			return dec, true, nil
		}
		if firstDenial == nil {
			copyDec := dec
			firstDenial = &copyDec
		}
	}
	if firstDenial != nil {
		return *firstDenial, true, nil
	}
	return entitlement.WorkAccessDecision{}, false, firstErr
}

// GetPlaybackPolicy aggregates sponsorship status and passive provider VIP/playback policies.
func (a *Aggregator) GetPlaybackPolicy(ctx context.Context, viewerAccountID, creatorAccountID, videoUUID string) (entitlement.PlaybackPolicy, error) {
	viewer := strings.TrimSpace(viewerAccountID)
	creator := strings.TrimSpace(creatorAccountID)
	policy := entitlement.PlaybackPolicy{}

	if viewer != "" && creator != "" {
		if viewer == creator {
			policy.IsSponsor = true
			policy.AllowHDR = true
		} else if a.Store != nil {
			now := clock.Now(a.Clock).UnixMilli()
			if _, ok, err := a.Store.GetActiveSponsorshipForAccess(ctx, viewer, creator, now); err == nil && ok {
				policy.IsSponsor = true
			}
		}
	}

	if a.Providers != nil {
		for _, name := range a.Providers.names {
			spec := a.Providers.byName[name]
			if spec.GetPlaybackPolicy == nil {
				continue
			}
			pPol, handled, err := spec.GetPlaybackPolicy(ctx, viewer, creator, videoUUID)
			if err != nil || !handled {
				continue
			}
			policy.IsVIP = policy.IsVIP || pPol.IsVIP
			policy.IsSponsor = policy.IsSponsor || pPol.IsSponsor
			policy.AllowHDR = policy.AllowHDR || pPol.AllowHDR
			policy.VIPRequiresHDR = policy.VIPRequiresHDR || pPol.VIPRequiresHDR
			if pPol.VIPMinHeight > 0 {
				policy.VIPMinHeight = pPol.VIPMinHeight
			}
			if pPol.VIPMinFPS > 0 {
				policy.VIPMinFPS = pPol.VIPMinFPS
			}
			if pPol.MaxHeight > policy.MaxHeight {
				policy.MaxHeight = pPol.MaxHeight
			}
			if pPol.MaxFPS > policy.MaxFPS {
				policy.MaxFPS = pPol.MaxFPS
			}
		}
	}

	return policy, nil
}
