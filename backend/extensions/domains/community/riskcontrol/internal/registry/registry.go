// Package registry collects passive risk.rollback-hooks@1 contributions during assembly
// and seals them into an immutable counter rollback hook lookup table.
package registry

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/api"
)

// RollbackHooks collects passive risk.rollback-hooks@1 contributions before sealing.
type RollbackHooks struct {
	mu     sync.Mutex
	sealed bool
	byKind map[string]content.CounterRollbackHook
}

// NewRollbackHooks constructs an empty passive contribution receiver for risk.rollback-hooks@1.
func NewRollbackHooks() *RollbackHooks {
	return &RollbackHooks{}
}

// Kind returns the stable contribution identity required by slot risk.rollback-hooks@1.
func (*RollbackHooks) Kind(spec content.CounterRollbackHook) string {
	return strings.ToLower(strings.TrimSpace(spec.Kind))
}

// AddCounterRollbackHook validates and registers one counter rollback hook before sealing.
func (r *RollbackHooks) AddCounterRollbackHook(spec content.CounterRollbackHook) error {
	if r == nil {
		return errors.New("nil rollback hook receiver")
	}
	kind := r.Kind(spec)
	if kind == "" {
		return errors.New("counter rollback hook requires a non-empty kind")
	}
	if spec.Rollback == nil {
		return errors.New("counter rollback hook requires a Rollback callback")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sealed {
		return errors.New("rollback hook receiver is already sealed")
	}
	if r.byKind == nil {
		r.byKind = make(map[string]content.CounterRollbackHook)
	}
	if _, dup := r.byKind[kind]; dup {
		return errors.New("duplicate counter rollback hook kind")
	}
	spec.Kind = kind
	r.byKind[kind] = spec
	return nil
}

// Seal freezes collected contributions into an immutable Registry.
func (r *RollbackHooks) Seal() *Registry {
	if r == nil {
		return &Registry{byKind: map[string]content.CounterRollbackHook{}}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sealed = true
	kinds := slices.Sorted(maps.Keys(r.byKind))
	byKind := make(map[string]content.CounterRollbackHook, len(kinds))
	for _, k := range kinds {
		byKind[k] = r.byKind[k]
	}
	r.byKind = nil
	return &Registry{
		byKind: byKind,
		kinds:  kinds,
	}
}

// Registry is an immutable, sealed table of risk.rollback-hooks@1 contributors.
type Registry struct {
	byKind map[string]content.CounterRollbackHook
	kinds  []string
}

// Get returns the rollback hook registered under an exact normalized kind.
func (r *Registry) Get(kind string) (content.CounterRollbackHook, bool) {
	if r == nil {
		return content.CounterRollbackHook{}, false
	}
	hook, ok := r.byKind[strings.ToLower(strings.TrimSpace(kind))]
	return hook, ok
}

// Resolve selects the best matching CounterRollbackHook for an incident's (incidentKind, targetKind).
// Lookup priority:
//  1. "<targetKind>.<metric>" (e.g. "video.views", "video.likes", "creator.follows")
//  2. "<targetKind>:<incidentKind>" (e.g. "video:fake_views")
//  3. "<incidentKind>" (e.g. "fake_views", "fake_likes", "fake_follows")
//  4. "<metric>" (e.g. "views", "likes", "follows")
//  5. "<targetKind>" (e.g. "video", "creator")
func (r *Registry) Resolve(incidentKind, targetKind string) (content.CounterRollbackHook, bool) {
	if r == nil || len(r.byKind) == 0 {
		return content.CounterRollbackHook{}, false
	}
	inc := strings.ToLower(strings.TrimSpace(incidentKind))
	tgt := strings.ToLower(strings.TrimSpace(targetKind))
	metric := metricForIncidentKind(inc)

	candidates := make([]string, 0, 5)
	if tgt != "" && metric != "" {
		candidates = append(candidates, tgt+"."+metric)
	}
	if tgt != "" && inc != "" {
		candidates = append(candidates, tgt+":"+inc)
	}
	if inc != "" {
		candidates = append(candidates, inc)
	}
	if metric != "" {
		candidates = append(candidates, metric)
	}
	if tgt != "" {
		candidates = append(candidates, tgt)
	}
	for _, key := range candidates {
		if hook, ok := r.byKind[key]; ok {
			return hook, true
		}
	}
	return content.CounterRollbackHook{}, false
}

// Kinds returns all registered rollback hook kinds in ascending order.
func (r *Registry) Kinds() []string {
	if r == nil {
		return nil
	}
	return slices.Clone(r.kinds)
}

func metricForIncidentKind(incidentKind string) string {
	switch incidentKind {
	case api.IncidentKindFakeViews:
		return "views"
	case api.IncidentKindFakeLikes:
		return "likes"
	case api.IncidentKindFakeFollows:
		return "follows"
	default:
		return ""
	}
}
