// Package registry collects passive moderation.targets@1 contributions during assembly
// and seals them into an immutable read-only target table.
package registry

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
)

// Targets collects passive moderation.targets@1 contributions before sealing.
type Targets struct {
	mu     sync.Mutex
	sealed bool
	byType map[string]content.ModerationTarget
}

// NewTargets constructs an empty passive contribution receiver for moderation.targets@1.
func NewTargets() *Targets {
	return &Targets{}
}

// TargetType returns the stable contribution identity required by slot moderation.targets@1.
func (*Targets) TargetType(spec content.ModerationTarget) string {
	return strings.ToLower(strings.TrimSpace(spec.TargetType))
}

// AddModerationTarget validates and registers one polymorphic moderation target handler before sealing.
func (t *Targets) AddModerationTarget(spec content.ModerationTarget) error {
	if t == nil {
		return errors.New("nil moderation target receiver")
	}
	kind := t.TargetType(spec)
	if kind == "" {
		return errors.New("moderation target requires a non-empty targetType")
	}
	if spec.Snapshot == nil && spec.Remove == nil && spec.Restore == nil {
		return errors.New("moderation target requires at least one callback")
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.sealed {
		return errors.New("moderation target receiver is already sealed")
	}
	if t.byType == nil {
		t.byType = make(map[string]content.ModerationTarget)
	}
	if _, dup := t.byType[kind]; dup {
		return errors.New("duplicate moderation target type")
	}
	spec.TargetType = kind
	t.byType[kind] = spec
	return nil
}

// Seal freezes collected contributions into an immutable Registry.
func (t *Targets) Seal() *Registry {
	if t == nil {
		return &Registry{byType: map[string]content.ModerationTarget{}}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.sealed = true
	types := slices.Sorted(maps.Keys(t.byType))
	byType := make(map[string]content.ModerationTarget, len(types))
	for _, k := range types {
		byType[k] = t.byType[k]
	}
	t.byType = nil
	return &Registry{
		byType: byType,
		types:  types,
	}
}

// Registry is an immutable, sealed table of moderation.targets@1 contributors.
type Registry struct {
	byType map[string]content.ModerationTarget
	types  []string
}

// Get returns the moderation target handler for a normalized target type if registered.
func (r *Registry) Get(targetType string) (content.ModerationTarget, bool) {
	if r == nil {
		return content.ModerationTarget{}, false
	}
	h, ok := r.byType[strings.ToLower(strings.TrimSpace(targetType))]
	return h, ok
}

// Types returns all registered target types in ascending order.
func (r *Registry) Types() []string {
	if r == nil {
		return nil
	}
	return slices.Clone(r.types)
}
