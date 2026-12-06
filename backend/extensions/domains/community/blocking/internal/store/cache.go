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
		DefaultTTL: policyCacheTTL,
	})
	if err != nil {
		return nil, err
	}
	return &PolicyCache{ns: ns}, nil
}

func (c *PolicyCache) Load(ctx context.Context, accountID string, load func(context.Context) (api.CachedPolicy, error)) (api.CachedPolicy, error) {
	if c == nil || c.ns == nil || accountID == "" {
		return load(ctx)
	}
	return hotcache.GetOrLoad(ctx, c.ns, accountID, load)
}

func (c *PolicyCache) Invalidate(accountID string) {
	if c == nil || c.ns == nil || accountID == "" {
		return
	}
	c.ns.Delete(accountID)
}
