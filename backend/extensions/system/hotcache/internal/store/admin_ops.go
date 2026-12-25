package store

import (
	"cmp"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
)

// Stats returns a point-in-time snapshot of all registered L1 cache namespaces on this node.
func (f *Factory) Stats() hotcache.FactoryStats {
	f.mu.Lock()
	list := append([]*namespace(nil), f.namespaces...)
	f.mu.Unlock()

	items := make([]hotcache.NamespaceStats, 0, len(list))
	for _, ns := range list {
		entries := 0
		if ns.cache != nil {
			entries = ns.cache.EstimatedSize()
		}
		items = append(items, hotcache.NamespaceStats{
			Name:         ns.name,
			Enabled:      ns.activeEnabled(),
			Weighted:     ns.weighted,
			Entries:      entries,
			MaxEntries:   int(ns.maxEntries.Load()),
			DefaultTTLMs: ns.activeDefaultTTL().Milliseconds(),
			Hits:         ns.hitsCount.Load(),
			Misses:       ns.missesCount.Load(),
			Loads:        ns.loadsCount.Load(),
			Errors:       ns.errorsCount.Load(),
			Evictions:    ns.evictionsCount.Load(),
		})
	}
	slices.SortFunc(items, func(a, b hotcache.NamespaceStats) int {
		return cmp.Compare(a.Name, b.Name)
	})
	return hotcache.FactoryStats{
		Enabled:    f.isEnabled(),
		NodeID:     f.nodeID,
		Namespaces: items,
	}
}

// FlushNamespace purges one named L1 namespace locally and broadcasts coherence invalidation.
func (f *Factory) FlushNamespace(name string) bool {
	target := strings.TrimSpace(name)
	if target == "" {
		return false
	}
	f.mu.Lock()
	list := append([]*namespace(nil), f.namespaces...)
	f.mu.Unlock()

	found := false
	for _, ns := range list {
		if ns.name == target {
			ns.Purge()
			found = true
		}
	}
	return found
}
