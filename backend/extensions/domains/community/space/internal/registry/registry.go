package registry

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
)

// Providers collects passive space.works@1 contributions before binding seals them.
type Providers struct {
	mu     sync.Mutex
	sealed bool
	byKind map[string]content.SpaceProvider
}

// NewProviders constructs an empty passive contribution receiver for space.works@1.
func NewProviders() *Providers {
	return &Providers{}
}

// ProviderID returns the stable contribution identity required by the slot contract.
func (*Providers) ProviderID(spec content.SpaceProvider) string {
	return strings.TrimSpace(spec.Kind)
}

// AddSpaceProvider validates and registers one content genre provider before sealing.
func (p *Providers) AddSpaceProvider(spec content.SpaceProvider) error {
	if p == nil {
		return errors.New("nil space provider receiver")
	}
	kind := strings.TrimSpace(spec.Kind)
	if kind == "" {
		return errors.New("space provider requires a non-empty kind")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.sealed {
		return errors.New("space provider receiver is already sealed")
	}
	if p.byKind == nil {
		p.byKind = make(map[string]content.SpaceProvider)
	}
	if _, dup := p.byKind[kind]; dup {
		return errors.New("duplicate space provider kind")
	}
	spec.Kind = kind
	p.byKind[kind] = spec
	return nil
}

// Seal freezes collected contributions into a read-only Registry.
func (p *Providers) Seal() *Registry {
	if p == nil {
		return &Registry{byKind: map[string]content.SpaceProvider{}}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sealed = true
	kinds := slices.Sorted(maps.Keys(p.byKind))
	byKind := make(map[string]content.SpaceProvider, len(kinds))
	ordered := make([]content.SpaceProvider, 0, len(kinds))
	for _, k := range kinds {
		prov := p.byKind[k]
		byKind[k] = prov
		ordered = append(ordered, prov)
	}
	p.byKind = nil
	return &Registry{
		byKind:  byKind,
		ordered: ordered,
		kinds:   kinds,
	}
}

// Registry is an immutable, sealed collection of space.works@1 providers.
type Registry struct {
	byKind  map[string]content.SpaceProvider
	ordered []content.SpaceProvider
	kinds   []string
}

func fallbackSpaceKinds(kind string) []string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "post":
		return []string{"post", "article", "circle_post"}
	case "circle_post":
		return []string{"circle_post", "article", "post"}
	default:
		return []string{strings.TrimSpace(kind)}
	}
}

// Get returns the provider for kind if registered.
func (r *Registry) Get(kind string) (content.SpaceProvider, bool) {
	if r == nil {
		return content.SpaceProvider{}, false
	}
	for _, cand := range fallbackSpaceKinds(kind) {
		if p, ok := r.byKind[cand]; ok {
			return p, true
		}
	}
	return content.SpaceProvider{}, false
}

// All returns all registered providers in deterministic kind order.
func (r *Registry) All() []content.SpaceProvider {
	if r == nil {
		return nil
	}
	return slices.Clone(r.ordered)
}

// Kinds returns all registered genre kinds in deterministic ascending order.
func (r *Registry) Kinds() []string {
	if r == nil {
		return nil
	}
	return slices.Clone(r.kinds)
}

// ResolveWork looks up one work by kind and ID using the matching space.works@1 provider.
func (r *Registry) ResolveWork(ctx context.Context, viewerAccountID, kind, id string) (content.WorkSummary, bool, error) {
	if r == nil {
		return content.WorkSummary{}, false, nil
	}
	kind = strings.TrimSpace(kind)
	id = strings.TrimSpace(id)
	if kind == "" || id == "" {
		return content.WorkSummary{}, false, nil
	}
	for _, cand := range fallbackSpaceKinds(kind) {
		prov, ok := r.byKind[cand]
		if !ok || prov.ResolveWorks == nil {
			continue
		}
		foundMap, err := prov.ResolveWorks(ctx, viewerAccountID, []string{id})
		if err != nil {
			return content.WorkSummary{}, false, err
		}
		summary, found := foundMap[id]
		if !found {
			continue
		}
		if summary.Kind == "" {
			summary.Kind = kind
		}
		if summary.ID == "" {
			summary.ID = id
		}
		return summary, true, nil
	}
	return content.WorkSummary{}, false, nil
}
