// Package registry collects and seals passive embed.metadata@1 providers.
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

// Providers collects passive embed.metadata@1 contributions before binding seals them.
type Providers struct {
	mu     sync.Mutex
	sealed bool
	byKind map[string]content.EmbedMetadataProvider
}

// NewProviders constructs an empty passive contribution receiver for embed.metadata@1.
func NewProviders() *Providers {
	return &Providers{}
}

// Kind returns the stable slot contribution identity required by extcatalog.
func (*Providers) Kind(spec content.EmbedMetadataProvider) string {
	return strings.ToLower(strings.TrimSpace(spec.Kind))
}

// AddEmbedMetadataProvider validates and registers one metadata provider before sealing.
func (p *Providers) AddEmbedMetadataProvider(spec content.EmbedMetadataProvider) error {
	if p == nil {
		return errors.New("nil embed metadata provider receiver")
	}
	kind := strings.ToLower(strings.TrimSpace(spec.Kind))
	if kind == "" {
		return errors.New("embed metadata provider requires a non-empty kind")
	}
	if spec.Resolve == nil {
		return errors.New("embed metadata provider requires a resolve function")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.sealed {
		return errors.New("embed metadata provider receiver is already sealed")
	}
	if p.byKind == nil {
		p.byKind = make(map[string]content.EmbedMetadataProvider)
	}
	if _, dup := p.byKind[kind]; dup {
		return errors.New("duplicate embed metadata provider kind")
	}
	spec.Kind = kind
	p.byKind[kind] = spec
	return nil
}

// Seal freezes collected contributions into a read-only Registry.
func (p *Providers) Seal() *Registry {
	if p == nil {
		return &Registry{byKind: map[string]content.EmbedMetadataProvider{}}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sealed = true
	kinds := slices.Sorted(maps.Keys(p.byKind))
	byKind := make(map[string]content.EmbedMetadataProvider, len(kinds))
	for _, k := range kinds {
		byKind[k] = p.byKind[k]
	}
	p.byKind = nil
	return &Registry{
		byKind: byKind,
		kinds:  kinds,
	}
}

// Registry is an immutable, sealed collection of embed.metadata@1 providers.
type Registry struct {
	byKind map[string]content.EmbedMetadataProvider
	kinds  []string
}

// Get returns the provider registered for kind.
func (r *Registry) Get(kind string) (content.EmbedMetadataProvider, bool) {
	if r == nil {
		return content.EmbedMetadataProvider{}, false
	}
	p, ok := r.byKind[strings.ToLower(strings.TrimSpace(kind))]
	return p, ok
}

// Kinds returns all registered provider kinds in deterministic ascending order.
func (r *Registry) Kinds() []string {
	if r == nil {
		return nil
	}
	return slices.Clone(r.kinds)
}

// Resolve queries the registered provider for kind if one exists.
func (r *Registry) Resolve(ctx context.Context, kind, ref string) (content.EmbedMetadata, bool, error) {
	p, ok := r.Get(kind)
	if !ok || p.Resolve == nil {
		return content.EmbedMetadata{}, false, nil
	}
	meta, found, err := p.Resolve(ctx, ref)
	if err != nil || !found {
		return content.EmbedMetadata{}, false, err
	}
	if meta.Kind == "" {
		meta.Kind = p.Kind
	}
	if meta.ID == "" {
		meta.ID = ref
	}
	return meta, true, nil
}
