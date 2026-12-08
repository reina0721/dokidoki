// Package collector manages passive analytics.collectors@1 contributions that supply
// live point-in-time BI counters (such as moderation backlog) without cross-leaf imports.
package collector

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/reina0721/dokidoki/backend/extensions/domains/site/analytics/api"
)

// Collectors collects passive analytics.collectors@1 contributions before binding seals them.
type Collectors struct {
	mu     sync.Mutex
	sealed bool
	byName map[string]api.CollectorSpec
}

// NewCollectors constructs an empty passive contribution receiver for analytics.collectors@1.
func NewCollectors() *Collectors {
	return &Collectors{}
}

// Name returns the stable slot contribution identity required by extcatalog.
func (*Collectors) Name(spec api.CollectorSpec) string {
	return strings.ToLower(strings.TrimSpace(spec.Name))
}

// AddCollector validates and registers one live counter collector before sealing.
func (c *Collectors) AddCollector(spec api.CollectorSpec) error {
	if c == nil {
		return errors.New("nil analytics collector receiver")
	}
	name := strings.ToLower(strings.TrimSpace(spec.Name))
	if name == "" {
		return errors.New("analytics collector requires a non-empty name")
	}
	if spec.Collect == nil {
		return errors.New("analytics collector requires a non-nil Collect function")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sealed {
		return errors.New("analytics collector receiver is already sealed")
	}
	if c.byName == nil {
		c.byName = make(map[string]api.CollectorSpec)
	}
	if _, dup := c.byName[name]; dup {
		return errors.New("duplicate analytics collector name: " + name)
	}
	spec.Name = name
	c.byName[name] = spec
	return nil
}

// Seal freezes collected contributions into an immutable read-only Registry.
func (c *Collectors) Seal() *Registry {
	if c == nil {
		return &Registry{byName: map[string]api.CollectorSpec{}}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sealed = true
	names := slices.Sorted(maps.Keys(c.byName))
	byName := make(map[string]api.CollectorSpec, len(names))
	for _, n := range names {
		byName[n] = c.byName[n]
	}
	c.byName = nil
	return &Registry{
		byName: byName,
		names:  names,
	}
}

// Registry is an immutable, sealed collection of analytics.collectors@1 contributors.
type Registry struct {
	byName map[string]api.CollectorSpec
	names  []string
}

// Names returns all registered collector names in deterministic ascending order.
func (r *Registry) Names() []string {
	if r == nil {
		return nil
	}
	return slices.Clone(r.names)
}

// CollectAll executes every registered collector in deterministic name order and merges
// their point-in-time counters. Distinct keys are preserved intact, and identical keys
// emitted by multiple collectors are summed so sibling collectors do not overwrite each
// other. Individual collector errors are reported via onError without aborting remaining
// collectors.
func (r *Registry) CollectAll(ctx context.Context, dayKey string, onError func(name string, err error)) map[string]int64 {
	if r == nil || len(r.names) == 0 {
		return map[string]int64{}
	}
	merged := make(map[string]int64)
	for _, name := range r.names {
		if ctx.Err() != nil {
			break
		}
		spec := r.byName[name]
		if spec.Collect == nil {
			continue
		}
		counters, err := spec.Collect(ctx, dayKey)
		if err != nil {
			if onError != nil {
				onError(name, err)
			}
			continue
		}
		for k, v := range counters {
			key := strings.TrimSpace(k)
			if key == "" {
				continue
			}
			merged[key] += v
		}
	}
	return merged
}
