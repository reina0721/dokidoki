package targets

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
)

// Targets collects passive comments.targets@1 contributions before binding seals them.
type Targets struct {
	mu         sync.Mutex
	sealed     bool
	byType     map[string]content.TargetResolver
}

// NewTargets constructs an empty passive contribution receiver for comments.targets@1.
func NewTargets() *Targets {
	return &Targets{}
}

// TargetType returns the stable contribution identity required by the slot contract.
func (*Targets) TargetType(spec content.TargetResolver) string {
	return strings.ToLower(strings.TrimSpace(spec.TargetType))
}

// AddTargetResolver validates and registers one target resolver before sealing.
func (t *Targets) AddTargetResolver(spec content.TargetResolver) error {
	if t == nil {
		return errors.New("nil comment target receiver")
	}
	kind := strings.ToLower(strings.TrimSpace(spec.TargetType))
	if kind == "" {
		return errors.New("comment target resolver requires a non-empty target type")
	}
	if spec.Resolve == nil {
		return errors.New("comment target resolver requires a non-nil Resolve function")
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.sealed {
		return errors.New("comment target receiver is already sealed")
	}
	if t.byType == nil {
		t.byType = make(map[string]content.TargetResolver)
	}
	if _, dup := t.byType[kind]; dup {
		return errors.New("duplicate comment target resolver type: " + kind)
	}
	spec.TargetType = kind
	t.byType[kind] = spec
	return nil
}

// Seal freezes collected target resolvers into an immutable read-only Registry.
func (t *Targets) Seal() *Registry {
	if t == nil {
		return &Registry{byType: map[string]content.TargetResolver{}}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.sealed = true
	types := slices.Sorted(maps.Keys(t.byType))
	byType := make(map[string]content.TargetResolver, len(types))
	for _, k := range types {
		byType[k] = t.byType[k]
	}
	t.byType = nil
	return &Registry{
		byType: byType,
		types:  types,
	}
}

// Registry is an immutable, sealed collection of comments.targets@1 resolvers.
type Registry struct {
	byType map[string]content.TargetResolver
	types  []string
}

// Has reports whether a resolver is registered for targetType.
func (r *Registry) Has(targetType string) bool {
	if r == nil {
		return false
	}
	_, ok := r.byType[strings.ToLower(strings.TrimSpace(targetType))]
	return ok
}

// TargetTypes returns all registered target types in deterministic ascending order.
func (r *Registry) TargetTypes() []string {
	if r == nil {
		return nil
	}
	return slices.Clone(r.types)
}

// Resolve looks up a commentable entity by targetType and ref using the matching resolver.
func (r *Registry) Resolve(ctx context.Context, targetType, ref, viewerAccountID, unlockToken string) (content.ResolvedTarget, bool, error) {
	if r == nil {
		return content.ResolvedTarget{}, false, nil
	}
	kind := strings.ToLower(strings.TrimSpace(targetType))
	ref = strings.TrimSpace(ref)
	if kind == "" || ref == "" {
		return content.ResolvedTarget{}, false, nil
	}
	resolver, ok := r.byType[kind]
	if !ok || resolver.Resolve == nil {
		return content.ResolvedTarget{}, false, nil
	}
	target, found, err := resolver.Resolve(ctx, ref, viewerAccountID, unlockToken)
	if err != nil || !found {
		return content.ResolvedTarget{}, false, err
	}
	if target.TargetType == "" {
		target.TargetType = kind
	}
	if target.TargetID == "" {
		target.TargetID = ref
	}
	return target, true, nil
}
