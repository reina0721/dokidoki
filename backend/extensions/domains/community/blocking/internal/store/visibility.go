package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/store/visibility"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type Visibility struct {
	Observer telemetry.Observer
	DB       docconn.Connection
	Cache    api.PolicyCache
}

func (v Visibility) BlockRelations(ctx context.Context, viewer, target string, uid int64) (bool, bool, bool, error) {
	s, err := BlockRelations(ctx, docconn.Database(v.DB), viewer, target, uid)
	return s.Blocked, s.ByOther, s.Hidden, err
}

func (v Visibility) loadPolicy(ctx context.Context, accountID string) (api.CachedPolicy, error) {
	if accountID == "" {
		return api.CachedPolicy{}, nil
	}
	fetch := func(loadCtx context.Context) (api.CachedPolicy, error) {
		return visibility.CompiledForAccount(loadCtx, docconn.Database(v.DB), accountID, v.Observer)
	}
	if v.Cache != nil {
		return v.Cache.Load(ctx, accountID, fetch)
	}
	return fetch(ctx)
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
