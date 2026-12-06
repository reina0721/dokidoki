package store

import (
	"context"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
)

const (
	policyCacheName       = "blocking-policy"
	policyCacheTTL        = 60 * time.Second
	policyCacheMaxEntries = 8192
	policyCacheMaxBytes   = 16 << 20
)

type PolicyCache struct {
	ns hotcache.Namespace
}

func NewPolicyCache(factory hotcache.Factory) (*PolicyCache, error) {
	if factory == nil {
		return &PolicyCache{}, nil
	}
	ns, err := factory.Namespace(hotcache.Spec{
		Name:       policyCacheName,
		MaxEntries: policyCacheMaxEntries,
		MaxBytes:   policyCacheMaxBytes,
		DefaultTTL: policyCacheTTL,
	})
	if err != nil {
		return nil, err
	}
	return &PolicyCache{ns: ns}, nil
}

func estimatePolicyBytes(p api.CachedPolicy) int64 {
	size := int64(256 + len(p.Rules.Authors)*48 + len(p.Rules.Tags)*8 + len(p.Rules.Keywords)*48 + len(p.Rules.Expressions)*256)
	if size < 256 {
		return 256
	}
	return size
}

func (c *PolicyCache) Load(ctx context.Context, accountID string, load func(context.Context) (api.CachedPolicy, error)) (api.CachedPolicy, error) {
	if c == nil || c.ns == nil || accountID == "" {
		return load(ctx)
	}
	return hotcache.Load(ctx, c.ns, accountID, func(loadCtx context.Context) (api.CachedPolicy, int64, time.Duration, error) {
		policy, err := load(loadCtx)
		if err != nil {
			return api.CachedPolicy{}, 0, 0, err
		}
		return policy, estimatePolicyBytes(policy), 0, nil
	})
}

func (c *PolicyCache) Invalidate(accountID string) {
	if c == nil || c.ns == nil || accountID == "" {
		return
	}
	c.ns.Delete(accountID)
}
