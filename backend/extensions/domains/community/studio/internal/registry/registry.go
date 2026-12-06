// Package registry collects passive studio.publish-hooks@1 contributions during assembly
// and seals them into an immutable read-only publish hook table.
package registry

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
)

// PublishHooks collects passive studio.publish-hooks@1 contributions before sealing.
type PublishHooks struct {
	mu     sync.Mutex
	sealed bool
	byKind map[string]content.PublishHook
}

// NewPublishHooks constructs an empty passive contribution receiver for studio.publish-hooks@1.
func NewPublishHooks() *PublishHooks {
	return &PublishHooks{}
}

// Kind returns the stable contribution identity required by slot studio.publish-hooks@1.
func (*PublishHooks) Kind(spec content.PublishHook) string {
	return strings.ToLower(strings.TrimSpace(spec.Kind))
}

// AddPublishHook validates and registers one cross-genre publish hook before sealing.
func (p *PublishHooks) AddPublishHook(spec content.PublishHook) error {
	if p == nil {
		return errors.New("nil publish hook receiver")
	}
	kind := p.Kind(spec)
	if kind == "" {
		return errors.New("publish hook requires a non-empty kind")
	}
	if spec.Publish == nil {
		return errors.New("publish hook requires a Publish callback")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.sealed {
		return errors.New("publish hook receiver is already sealed")
	}
	if p.byKind == nil {
		p.byKind = make(map[string]content.PublishHook)
	}
	if _, dup := p.byKind[kind]; dup {
		return errors.New("duplicate publish hook kind")
	}
	spec.Kind = kind
	p.byKind[kind] = spec
	return nil
}

// Seal freezes collected contributions into an immutable Registry.
func (p *PublishHooks) Seal() *Registry {
	if p == nil {
		return &Registry{byKind: map[string]content.PublishHook{}}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sealed = true
	kinds := slices.Sorted(maps.Keys(p.byKind))
	byKind := make(map[string]content.PublishHook, len(kinds))
	for _, k := range kinds {
		byKind[k] = p.byKind[k]
	}
	p.byKind = nil
	return &Registry{
		byKind: byKind,
		kinds:  kinds,
	}
}

// Registry is an immutable, sealed table of studio.publish-hooks@1 contributors.
type Registry struct {
	byKind map[string]content.PublishHook
	kinds  []string
}

// Get returns the publish hook for a normalized content kind if registered.
func (r *Registry) Get(kind string) (content.PublishHook, bool) {
	if r == nil {
		return content.PublishHook{}, false
	}
	hook, ok := r.byKind[strings.ToLower(strings.TrimSpace(kind))]
	return hook, ok
}

// Kinds returns all registered publish hook kinds in ascending order.
func (r *Registry) Kinds() []string {
	if r == nil {
		return nil
	}
	return slices.Clone(r.kinds)
}
