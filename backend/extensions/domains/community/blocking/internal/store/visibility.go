package store

import (
	"context"
	"math"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/store/visibility"
)

type Visibility struct {
	Observer    telemetry.Observer
	Store       datastore.Store
	Cache       api.PolicyCache
	TagResolver TagResolver
}

func (v Visibility) BlockRelations(ctx context.Context, viewer, target string, uid int64) (bool, bool, bool, error) {
	s, err := BlockRelations(ctx, v.Store, viewer, target, uid)
	return s.Blocked, s.ByOther, s.Hidden, err
}

func (v Visibility) loadPolicy(ctx context.Context, accountID string) (api.CachedPolicy, error) {
	if accountID == "" {
		return api.CachedPolicy{}, nil
	}
	fetch := func(loadCtx context.Context) (api.CachedPolicy, error) {
		compiled, err := visibility.CompiledForAccount(loadCtx, v.Store, accountID, v.Observer)
		if err != nil {
			return api.CachedPolicy{}, err
		}
		if v.TagResolver != nil && len(compiled.Rules.Tags) > 0 {
			compiled.Rules.Tags = expandRuleSetTags(loadCtx, v.TagResolver, compiled.Rules.Tags)
		}
		return compiled, nil
	}
	if v.Cache != nil {
		return v.Cache.Load(ctx, accountID, fetch)
	}
	return fetch(ctx)
}

func expandRuleSetTags(ctx context.Context, resolver TagResolver, rawTags []float64) []float64 {
	if resolver == nil || len(rawTags) == 0 {
		return rawTags
	}
	ids := make([]int64, 0, len(rawTags))
	seen := make(map[int64]struct{}, len(rawTags))
	var passthrough []float64
	for _, raw := range rawTags {
		if math.IsNaN(raw) || math.IsInf(raw, 0) || raw <= 0 || math.Trunc(raw) != raw {
			passthrough = append(passthrough, raw)
			continue
		}
		id := int64(raw)
		if _, dup := seen[id]; !dup {
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return rawTags
	}
	expanded, err := resolver.ExpandQueryIDs(ctx, ids, false)
	if err != nil || len(expanded) == 0 {
		return rawTags
	}
	out := make([]float64, 0, len(expanded)+len(ids)+len(passthrough))
	emitted := make(map[int64]struct{}, len(expanded)+len(ids))
	for _, id := range expanded {
		if id <= 0 {
			continue
		}
		if _, dup := emitted[id]; !dup {
			emitted[id] = struct{}{}
			out = append(out, float64(id))
		}
	}
	for _, id := range ids {
		if _, dup := emitted[id]; !dup {
			emitted[id] = struct{}{}
			out = append(out, float64(id))
		}
	}
	out = append(out, passthrough...)
	return out
}

func (v Visibility) ForAccount(ctx context.Context, accountID string) (api.RuleSet, error) {
	cp, err := v.loadPolicy(ctx, accountID)
	if err != nil {
		return api.RuleSet{}, err
	}
	return cp.Rules, nil
}

func (v Visibility) TextFilter(ctx context.Context, accountID string) (func(string) bool, error) {
	cp, err := v.loadPolicy(ctx, accountID)
	if err != nil {
		return nil, err
	}
	return cp.MatchText, nil
}
